# Build stage
FROM golang:1.23-alpine AS builder

WORKDIR /app

RUN apk add --no-cache git ca-certificates

# 1. Copy go.mod/go.sum trước để tận dụng Docker layer cache cho dependencies
COPY pkg/go.mod pkg/go.sum* ./pkg/
COPY proto/go.mod proto/go.sum* ./proto/
COPY services/api-gateway/go.mod services/api-gateway/go.sum* ./services/api-gateway/

RUN cd /app/services/api-gateway && go mod download

# 2. Chỉ copy source code của pkg, proto và riêng api-gateway
COPY pkg/ ./pkg/
COPY proto/ ./proto/
COPY services/api-gateway/ ./services/api-gateway/

RUN cd /app/services/api-gateway && go mod tidy && CGO_ENABLED=0 GOOS=linux go build -o /app/bin/api-gateway ./cmd/main.go

# Runtime stage
FROM alpine:3.20

WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata

COPY --from=builder /app/bin/api-gateway /app/api-gateway

EXPOSE 8080

ENTRYPOINT ["/app/api-gateway"]
