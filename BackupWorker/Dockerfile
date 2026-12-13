# syntax=docker/dockerfile:1

# =============================================================================
# Builder stage - compile a statically linked, CGO-disabled Go binary.
# =============================================================================
FROM golang:1.26-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux \
    go build -trimpath -ldflags="-s -w" -o /out/backupworker ./cmd/backupworker

# =============================================================================
# Runtime stage - minimal Alpine image with restic + ca-certificates (non-root).
# =============================================================================
FROM alpine:3

RUN apk add --no-cache ca-certificates restic tzdata && \
    addgroup -S app && adduser -S -G app app && \
    mkdir -p /cache/restic /restic-repo && \
    chown -R app:app /cache /restic-repo

COPY --from=builder /out/backupworker /usr/local/bin/backupworker

ENV RESTIC_CACHE_DIR=/cache/restic

USER app
EXPOSE 5003

ENTRYPOINT ["backupworker"]
