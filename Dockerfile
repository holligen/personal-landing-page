# syntax=docker/dockerfile:1

FROM golang:1.27-alpine AS builder
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go tool templ generate && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM litestream/litestream:0.3.13 AS litestream

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata && \
    adduser -D -u 10001 appuser && \
    mkdir -p /app /data && chown -R appuser:appuser /app /data

WORKDIR /app
COPY --from=litestream /usr/local/bin/litestream /usr/local/bin/litestream
COPY --from=builder /out/server /app/server
COPY etc/litestream.yml /etc/litestream.yml
COPY scripts/entrypoint.sh /app/entrypoint.sh
RUN chmod 0755 /app/server /app/entrypoint.sh

USER appuser
# Fallback defaults (overridden at runtime via --env-file .env, docker compose, or Cloud Run)
ENV PORT=8080 \
    DATA_DIR=/data \
    ENV=production \
    TRUST_PROXY=false

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget -qO- "http://127.0.0.1:${PORT:-8080}/healthz" >/dev/null || exit 1

ENTRYPOINT ["/app/entrypoint.sh"]
