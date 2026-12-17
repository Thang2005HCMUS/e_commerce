# Build stage
FROM golang:1.23-alpine AS builder

WORKDIR /app

RUN apk add --no-cache git ca-certificates

COPY pkg/go.mod pkg/go.sum* ./pkg/
COPY proto/go.mod proto/go.sum* ./proto/
COPY services/payment-service/go.mod services/payment-service/go.sum* ./services/payment-service/

RUN cd /app/services/payment-service && go mod download

COPY pkg/ ./pkg/
COPY proto/ ./proto/
COPY services/payment-service/ ./services/payment-service/

RUN cd /app/services/payment-service && go mod tidy && CGO_ENABLED=0 GOOS=linux go build -o /app/bin/payment-service ./cmd/main.go

# Runtime stage
FROM alpine:3.20

WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata

COPY --from=builder /app/bin/payment-service /app/payment-service

EXPOSE 50054 9094

ENTRYPOINT ["/app/payment-service"]
