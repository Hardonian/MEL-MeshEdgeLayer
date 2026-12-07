# Build from the repository root.
FROM node:24-alpine AS console
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
COPY frontend/scripts/require-node24.mjs ./scripts/require-node24.mjs
RUN --mount=type=cache,target=/root/.npm npm ci
COPY frontend/ ./
RUN npm run build

FROM golang:1.26.11-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY migrations/ ./migrations/
RUN rm -rf internal/web/assets
COPY --from=console /src/frontend/dist/ ./internal/web/assets/
ARG MEL_GIT_COMMIT=dev
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -buildvcs=false \
    -ldflags "-X github.com/mel-project/mel/internal/version.GitCommit=${MEL_GIT_COMMIT} -X github.com/mel-project/mel/internal/version.BuildTime=$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
    -o /out/mel ./cmd/mel

FROM alpine:3.23
ARG MEL_GIT_COMMIT=dev
LABEL org.opencontainers.image.revision=${MEL_GIT_COMMIT}
RUN apk add --no-cache ca-certificates sqlite \
    && addgroup -S -g 10001 mel && adduser -S -u 10001 -G mel mel \
    && mkdir -p /data /config \
    && printf '{}\n' > /config/mel.json \
    && chown mel:mel /data /config/mel.json \
    && chmod 600 /config/mel.json
COPY --from=builder /out/mel /usr/local/bin/mel
WORKDIR /data
ENV MEL_DATA_DIR=/data MEL_DB_PATH=/data/mel.db
EXPOSE 8080
USER mel
ENTRYPOINT ["/usr/local/bin/mel"]
CMD ["serve", "--config", "/config/mel.json"]
