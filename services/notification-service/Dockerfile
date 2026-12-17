# Build stage
FROM golang:1.23-alpine AS builder

WORKDIR /app

RUN apk add --no-cache git ca-certificates

COPY pkg/go.mod pkg/go.sum* ./pkg/
COPY services/notification-service/go.mod services/notification-service/go.sum* ./services/notification-service/

RUN cd /app/services/notification-service && go mod download

COPY pkg/ ./pkg/
COPY services/notification-service/ ./services/notification-service/

RUN cd /app/services/notification-service && go mod tidy && CGO_ENABLED=0 GOOS=linux go build -o /app/bin/notification-service ./cmd/main.go

# Runtime stage
FROM alpine:3.20

WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata

COPY --from=builder /app/bin/notification-service /app/notification-service

EXPOSE 9095

ENTRYPOINT ["/app/notification-service"]
