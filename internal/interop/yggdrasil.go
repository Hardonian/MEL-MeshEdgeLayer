// Package interop reads diagnostics from local mesh implementations.
package interop

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxYggdrasilResponse = 1 << 20

type YggdrasilSnapshot struct {
	SchemaVersion string          `json:"schema_version"`
	Protocol      string          `json:"protocol"`
	Scope         string          `json:"scope"`
	State         string          `json:"state"`
	CheckedAt     time.Time       `json:"checked_at"`
	Node          *YggdrasilNode  `json:"node,omitempty"`
	Peers         *YggdrasilPeers `json:"peers,omitempty"`
	Reason        string          `json:"reason,omitempty"`
}

type YggdrasilNode struct {
	RoutingEntries uint64 `json:"routing_entries"`
}

type YggdrasilPeers struct {
	Reported int `json:"reported"`
	Up       int `json:"up"`
	Down     int `json:"down"`
}

// ValidYggdrasilSocket accepts only absolute local filesystem paths.
func ValidYggdrasilSocket(socket string) bool {
	return filepath.IsAbs(socket) && !strings.ContainsRune(socket, 0)
}

// ObserveYggdrasil reads only getSelf and getPeers. Results are the local daemon's
// current view, with no addresses, keys, endpoints, or raw daemon errors.
func ObserveYggdrasil(ctx context.Context, socket string) (out YggdrasilSnapshot) {
	out = YggdrasilSnapshot{
		SchemaVersion: "1.0", Protocol: "yggdrasil", Scope: "local_daemon_diagnostics",
		State: "unavailable",
	}
	defer func() { out.CheckedAt = time.Now().UTC() }()
	if socket == "" {
		out.State = "disabled"
		out.Reason = "socket_not_configured"
		return out
	}
	if !ValidYggdrasilSocket(socket) {
		out.Reason = "invalid_socket_path"
		return out
	}
	info, err := os.Stat(socket)
	if err != nil || info.Mode()&os.ModeSocket == 0 {
		out.Reason = "socket_unavailable"
		return out
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	var self struct {
		RoutingEntries *uint64 `json:"routing_entries"`
	}
	if out.Reason = readYggdrasil(ctx, socket, "getSelf", &self); out.Reason != "" {
		return out
	}
	if self.RoutingEntries == nil {
		out.Reason = "incomplete_node_response"
		return out
	}
	out.Node = &YggdrasilNode{RoutingEntries: *self.RoutingEntries}
	out.State = "partial"

	var peers struct {
		Peers []struct {
			Up *bool `json:"up"`
		} `json:"peers"`
	}
	if out.Reason = readYggdrasil(ctx, socket, "getPeers", &peers); out.Reason != "" {
		return out
	}
	if peers.Peers == nil {
		out.Reason = "incomplete_peer_response"
		return out
	}

	counts := YggdrasilPeers{Reported: len(peers.Peers)}
	for _, peer := range peers.Peers {
		if peer.Up == nil {
			out.Reason = "incomplete_peer_response"
			return out
		}
		if *peer.Up {
			counts.Up++
		}
	}
	counts.Down = counts.Reported - counts.Up
	out.Peers = &counts
	out.State = "observed"
	return out
}

func readYggdrasil(ctx context.Context, socket, method string, target any) string {
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", socket)
	if err != nil {
		return yggdrasilFailure(err, "socket_unavailable")
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			return "socket_unavailable"
		}
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })
	defer stop()

	request := struct {
		Method string `json:"request"`
	}{Method: method}
	if err := json.NewEncoder(conn).Encode(request); err != nil {
		return yggdrasilFailure(err, "request_failed")
	}
	raw, err := io.ReadAll(io.LimitReader(conn, maxYggdrasilResponse+1))
	if err != nil {
		return yggdrasilFailure(err, "response_unavailable")
	}
	if len(raw) > maxYggdrasilResponse {
		return "response_too_large"
	}

	var reply struct {
		Status  string `json:"status"`
		Request struct {
			Method string `json:"request"`
		} `json:"request"`
		Response json.RawMessage `json:"response"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil || reply.Request.Method != method || reply.Status == "" {
		return "invalid_response"
	}
	if reply.Status != "success" {
		return "request_rejected"
	}
	if err := json.Unmarshal(reply.Response, target); err != nil {
		return "invalid_response"
	}
	return ""
}

func yggdrasilFailure(err error, fallback string) string {
	var networkErr net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &networkErr) && networkErr.Timeout()) {
		return "timeout"
	}
	return fallback
}
