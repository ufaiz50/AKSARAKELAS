# ==============================================================================
# Multi-Stage Lightweight Containerization for Go Gin Backend (Image < 35MB)
# ==============================================================================
FROM golang:1.26-alpine AS builder

WORKDIR /app

RUN apk add --no-cache git ca-certificates tzdata

COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Statically compile Go binary with stripped debug symbols
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /app/bin/server ./cmd/server/main.go

# ------------------------------------------------------------------------------
# Stage 2: Minimal Runtime Stage
# ------------------------------------------------------------------------------
FROM alpine:3.20 AS runner

WORKDIR /app

# Install root certs, tzdata (Asia/Jakarta), and wget for healthchecks
RUN apk add --no-cache ca-certificates tzdata wget \
    && addgroup -S appgroup && adduser -S appuser -G appgroup

ENV TZ=Asia/Jakarta

COPY --from=builder /app/bin/server /app/server
COPY --from=builder /app/docs/openapi.yaml /app/docs/openapi.yaml
COPY --from=builder /app/pkg/database/kurmer_pondasi_v1_3.json /app/pkg/database/kurmer_pondasi_v1_3.json

RUN mkdir -p /app/data/uploads && chown -R appuser:appgroup /app

USER appuser

EXPOSE 8080

HEALTHCHECK --interval=10s --timeout=5s --retries=3 \
  CMD wget --no-verbose --tries=1 --spider http://localhost:8080/health || exit 1

ENTRYPOINT ["/app/server"]
