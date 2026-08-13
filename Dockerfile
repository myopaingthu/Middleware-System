# syntax=docker/dockerfile:1

# Build stage — the toolchain never ships to production.
FROM golang:1.25-alpine AS builder

ARG VERSION=dev

WORKDIR /src

# Dependencies are copied first so the module layer is reused whenever only the
# application sources change.
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .

# CGO is disabled so the result is a static binary with no runtime dependencies.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags "-s -w -X main.version=${VERSION}" \
    -o /out/api ./cmd/api

# Runtime stage. Alpine rather than distroless: busybox wget gives the container a
# real HEALTHCHECK, which docker compose uses to order startup.
FROM alpine:3.22 AS runtime

RUN apk add --no-cache ca-certificates tzdata && \
    adduser -D -H -u 10001 appuser

WORKDIR /app

COPY --from=builder /out/api /app/api

EXPOSE 8080

USER appuser

HEALTHCHECK --interval=10s --timeout=3s --start-period=10s --retries=5 \
    CMD wget --quiet --tries=1 --spider http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["/app/api"]
