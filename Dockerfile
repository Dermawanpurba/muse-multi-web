# Stage 1: Build React + Vite frontend into internal/web/dist
FROM node:22-alpine AS frontend-builder
WORKDIR /src/frontend
COPY frontend/package*.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

# Stage 2: Build static Go binary with embedded frontend assets
FROM golang:1.26-alpine AS go-builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY --from=frontend-builder /src/internal/web/dist ./internal/web/dist
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/muse-multi-web ./cmd/server

# Stage 3: Minimal runtime image (~30 MB) with curl + su-exec for Coolify volume permissions
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata wget curl su-exec \
    && addgroup -S muse && adduser -S -G muse muse \
    && mkdir -p /app/data && chown -R muse:muse /app

WORKDIR /app
COPY --from=go-builder /out/muse-multi-web /usr/local/bin/muse-multi-web

RUN printf '#!/bin/sh\nset -e\nDATA_PATH="${DATA_DIR:-/app/data}"\nmkdir -p "$DATA_PATH"\nchown -R muse:muse "$DATA_PATH" 2>/dev/null || true\nexec su-exec muse /usr/local/bin/muse-multi-web "$@"\n' > /usr/local/bin/entrypoint.sh \
    && chmod +x /usr/local/bin/entrypoint.sh

ENV APP_PORT=8080 \
    APP_ENV=production \
    DATA_DIR=/app/data \
    COOKIE_SECURE=true \
    SYNC_INTERVAL_SECONDS=300

EXPOSE 8080

HEALTHCHECK --interval=15s --timeout=5s --start-period=10s --retries=5 \
  CMD curl -fsS "http://127.0.0.1:${APP_PORT:-8080}/api/health" || exit 1

ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
