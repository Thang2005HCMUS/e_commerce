# Build stage
FROM golang:1.23-alpine AS builder

WORKDIR /app

RUN apk add --no-cache git ca-certificates

COPY pkg/go.mod pkg/go.sum* ./pkg/
COPY proto/go.mod proto/go.sum* ./proto/
COPY services/order-service/go.mod services/order-service/go.sum* ./services/order-service/

RUN cd /app/services/order-service && go mod download

COPY pkg/ ./pkg/
COPY proto/ ./proto/
COPY services/order-service/ ./services/order-service/

RUN cd /app/services/order-service && go mod tidy && CGO_ENABLED=0 GOOS=linux go build -o /app/bin/order-service ./cmd/main.go

# Runtime stage
FROM alpine:3.20

WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata

COPY --from=builder /app/bin/order-service /app/order-service

EXPOSE 50053 9093

ENTRYPOINT ["/app/order-service"]
