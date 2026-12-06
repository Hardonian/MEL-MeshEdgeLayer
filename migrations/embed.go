package migrations

import "embed"

// Files contains the SQL migrations shipped with the binary.
//
//go:embed *.sql
var Files embed.FS
