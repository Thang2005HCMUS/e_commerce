package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/thangdoan/e-commerce/pkg/config"
	"github.com/thangdoan/e-commerce/pkg/database"
	"github.com/thangdoan/e-commerce/pkg/httputil"
	"github.com/thangdoan/e-commerce/pkg/kafka"
	"github.com/thangdoan/e-commerce/pkg/logger"
)

type Payment struct {
	ID             string    `json:"id"`
	OrderID        string    `json:"order_id"`
	IdempotencyKey string    `json:"idempotency_key"`
	Amount         int64     `json:"amount"`
	Provider       string    `json:"provider"`
	Status         string    `json:"status"`
	CreatedAt      time.Time `json:"created_at"`
}

type createPaymentReq struct {
	OrderID        string `json:"order_id"`
	IdempotencyKey string `json:"idempotency_key"`
	Amount         int64  `json:"amount"`
	Provider       string `json:"provider"`
	UserEmail      string `json:"user_email"`
}

func main() {
	log := logger.New("payment-service", slog.LevelInfo)
	port := config.GetEnv("GRPC_PORT", "50054")
	dsn := config.GetEnv("POSTGRES_DSN", "postgres://postgres:postgres@postgres:5432/payment_db?sslmode=disable")
	orderAddr := config.GetEnv("ORDER_SERVICE_ADDR", "order-service:50053")
	kafkaBrokers := strings.Split(config.GetEnv("KAFKA_BROKERS", "kafka:29092"), ",")

	ctx := context.Background()
	pool, err := database.NewPostgresPool(ctx, dsn)
	if err != nil {
		log.Error("failed to connect postgres", slog.Any("error", err))
		os.Exit(1)
	}
	defer pool.Close()

	if err := ensureSchema(ctx, pool); err != nil {
		log.Error("failed to ensure schema", slog.Any("error", err))
		os.Exit(1)
	}

	producer := kafka.NewProducer(kafkaBrokers, "payment.succeeded")
	defer producer.Close()

	httpClient := &http.Client{Timeout: 5 * time.Second}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		_ = httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "payment-service"})
	})

	mux.HandleFunc("POST /payments", func(w http.ResponseWriter, r *http.Request) {
		var req createPaymentReq
		if err := httputil.ReadJSON(w, r, &req); err != nil {
			httputil.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		if req.OrderID == "" || req.IdempotencyKey == "" || req.Amount <= 0 {
			httputil.WriteError(w, http.StatusBadRequest, "order_id, idempotency_key, and amount > 0 are required")
			return
		}
		if req.Provider == "" {
			req.Provider = "mock-vnpay"
		}

		// Idempotency check: return existing payment if key was already processed
		const findExisting = `
			SELECT id, order_id, idempotency_key, amount, provider, status, created_at
			FROM payments WHERE idempotency_key = $1
		`
		var p Payment
		err := pool.QueryRow(r.Context(), findExisting, req.IdempotencyKey).
			Scan(&p.ID, &p.OrderID, &p.IdempotencyKey, &p.Amount, &p.Provider, &p.Status, &p.CreatedAt)
		if err == nil {
			_ = httputil.WriteJSON(w, http.StatusOK, p)
			return
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			httputil.WriteError(w, http.StatusInternalServerError, err.Error())
			return
		}

		const insertPayment = `
			INSERT INTO payments (order_id, idempotency_key, amount, provider, status)
			VALUES ($1, $2, $3, $4, 'succeeded')
			RETURNING id, order_id, idempotency_key, amount, provider, status, created_at
		`
		if err := pool.QueryRow(r.Context(), insertPayment, req.OrderID, req.IdempotencyKey, req.Amount, req.Provider).
			Scan(&p.ID, &p.OrderID, &p.IdempotencyKey, &p.Amount, &p.Provider, &p.Status, &p.CreatedAt); err != nil {
			httputil.WriteError(w, http.StatusInternalServerError, err.Error())
			return
		}

		// Update order status to paid
		markOrderPaid(r.Context(), httpClient, orderAddr, p.OrderID, log)

		// Publish payment.succeeded event to Kafka
		if err := producer.Publish(r.Context(), p.OrderID, map[string]any{
			"event":      "payment.succeeded",
			"payment_id": p.ID,
			"order_id":   p.OrderID,
			"amount":     p.Amount,
			"provider":   p.Provider,
			"user_email": req.UserEmail,
			"created_at": p.CreatedAt,
		}); err != nil {
			log.Warn("failed to publish payment.succeeded", slog.Any("error", err))
		}

		_ = httputil.WriteJSON(w, http.StatusCreated, p)
	})

	srv := &http.Server{Addr: ":" + port, Handler: mux}
	go func() {
		log.Info("payment-service listening", slog.String("port", port))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("server error", slog.Any("error", err))
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}

func markOrderPaid(ctx context.Context, client *http.Client, orderAddr, orderID string, log *slog.Logger) {
	body, _ := json.Marshal(map[string]string{"status": "paid"})
	url := fmt.Sprintf("http://%s/orders/%s/status", orderAddr, orderID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPatch, url, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		log.Warn("failed to update order status", slog.Any("error", err))
		return
	}
	_ = resp.Body.Close()
}

func ensureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	const ddl = `
		CREATE TABLE IF NOT EXISTS payments (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			order_id UUID NOT NULL,
			idempotency_key VARCHAR(255) NOT NULL UNIQUE,
			amount BIGINT NOT NULL,
			provider VARCHAR(50) NOT NULL,
			status VARCHAR(50) NOT NULL DEFAULT 'pending',
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
	`
	_, err := pool.Exec(ctx, ddl)
	return err
}
