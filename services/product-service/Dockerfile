# Build stage
FROM golang:1.23-alpine AS builder

WORKDIR /app

RUN apk add --no-cache git ca-certificates

COPY pkg/go.mod pkg/go.sum* ./pkg/
COPY proto/go.mod proto/go.sum* ./proto/
COPY services/product-service/go.mod services/product-service/go.sum* ./services/product-service/

RUN cd /app/services/product-service && go mod download

COPY pkg/ ./pkg/
COPY proto/ ./proto/
COPY services/product-service/ ./services/product-service/

RUN cd /app/services/product-service && go mod tidy && CGO_ENABLED=0 GOOS=linux go build -o /app/bin/product-service ./cmd/main.go

# Runtime stage
FROM alpine:3.20

WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata

COPY --from=builder /app/bin/product-service /app/product-service

EXPOSE 50052 9092

ENTRYPOINT ["/app/product-service"]
