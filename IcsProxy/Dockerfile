# syntax=docker/dockerfile:1

# =============================================================================
# Builder stage - compile a statically linked, CGO-disabled Go binary.
# =============================================================================
FROM golang:1.27-alpine AS builder

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux \
    go build -trimpath -ldflags="-s -w" -o /out/icsproxy ./cmd/icsproxy

# =============================================================================
# Runtime stage - minimal scratch image with TLS roots and tzdata only.
# Healthchecks invoke `/icsproxy -healthcheck` directly (no shell/wget needed).
# =============================================================================
FROM scratch

COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo
COPY --from=builder /out/icsproxy /icsproxy

USER 65532:65532
EXPOSE 8080

ENTRYPOINT ["/icsproxy"]
