package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/thangdoan/e-commerce/pkg/config"
	"github.com/thangdoan/e-commerce/pkg/database"
	"github.com/thangdoan/e-commerce/pkg/logger"
	"github.com/thangdoan/e-commerce/services/test/internal/handler"
	"github.com/thangdoan/e-commerce/services/test/internal/repository"
)

func main() {
	log := logger.New("test-service", slog.LevelInfo)

	dsn := config.GetEnv("POSTGRES_DSN", "postgres://postgres:postgres@localhost:5432/test?sslmode=disable")
	port := config.GetEnv("HTTP_PORT", "8088")

	ctx := context.Background()
	pool, err := database.NewPostgresPool(ctx, dsn)
	if err != nil {
		log.Error("failed to connect to postgres", slog.Any("error", err))
		os.Exit(1)
	}
	defer pool.Close()

	repo := repository.NewTestRepo(pool)
	h := handler.NewHTTPHandler(repo)

	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	srv := &http.Server{
		Addr:         ":" + port,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	go func() {
		log.Info("test-service listening", slog.String("port", port))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("http server error", slog.Any("error", err))
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("failed to shutdown gracefully", slog.Any("error", err))
	}
	log.Info("test-service stopped")
}
