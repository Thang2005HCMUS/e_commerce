package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	port := os.Getenv("GRPC_PORT")
	if port == "" {
		port = "50054"
	}

	log.Printf("payment-service starting on gRPC port :%s", port)

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("payment-service shutting down")
}
