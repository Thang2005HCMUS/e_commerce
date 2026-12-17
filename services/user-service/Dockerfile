# Build stage
FROM golang:1.23-alpine AS builder

WORKDIR /app

RUN apk add --no-cache git ca-certificates

COPY pkg/go.mod pkg/go.sum* ./pkg/
COPY proto/go.mod proto/go.sum* ./proto/
COPY services/user-service/go.mod services/user-service/go.sum* ./services/user-service/

RUN cd /app/services/user-service && go mod download

COPY pkg/ ./pkg/
COPY proto/ ./proto/
COPY services/user-service/ ./services/user-service/

RUN cd /app/services/user-service && go mod tidy && CGO_ENABLED=0 GOOS=linux go build -o /app/bin/user-service ./cmd/main.go

# Runtime stage
FROM alpine:3.20

WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata

COPY --from=builder /app/bin/user-service /app/user-service

EXPOSE 50051 9091

ENTRYPOINT ["/app/user-service"]
