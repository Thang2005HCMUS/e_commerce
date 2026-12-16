# Build stage
FROM golang:1.23-alpine AS builder

WORKDIR /app

RUN apk add --no-cache git ca-certificates

COPY pkg/go.mod pkg/go.sum* ./pkg/
COPY services/test/go.mod services/test/go.sum* ./services/test/

RUN cd /app/services/test && go mod download

COPY pkg/ ./pkg/
COPY services/test/ ./services/test/

RUN cd /app/services/test && CGO_ENABLED=0 GOOS=linux go build -o /app/bin/test-service ./cmd/main.go

# Runtime stage
FROM alpine:3.20

WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata

COPY --from=builder /app/bin/test-service /app/test-service

EXPOSE 8088

ENTRYPOINT ["/app/test-service"]
