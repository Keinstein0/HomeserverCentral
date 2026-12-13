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
    go build -trimpath -ldflags="-s -w" -o /out/matrixadapter ./cmd/matrixadapter

# =============================================================================
# Runtime stage - minimal Alpine image (non-root user, busybox wget for healthcheck).
# =============================================================================
FROM alpine:3

RUN apk add --no-cache ca-certificates && \
    addgroup -S app && adduser -S -G app app

COPY --from=builder /out/matrixadapter /usr/local/bin/matrixadapter

USER app
EXPOSE 5002

ENTRYPOINT ["matrixadapter"]
