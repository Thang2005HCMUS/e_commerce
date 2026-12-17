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

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/thangdoan/e-commerce/pkg/config"
	"github.com/thangdoan/e-commerce/pkg/database"
	"github.com/thangdoan/e-commerce/pkg/httputil"
	"github.com/thangdoan/e-commerce/pkg/kafka"
	"github.com/thangdoan/e-commerce/pkg/logger"
)

type CartItem struct {
	ProductID   string `json:"product_id"`
	ProductName string `json:"product_name"`
	UnitPrice   int64  `json:"unit_price"`
	Quantity    int    `json:"quantity"`
}

type Order struct {
	ID          string    `json:"id"`
	UserID      string    `json:"user_id"`
	Status      string    `json:"status"`
	TotalAmount int64     `json:"total_amount"`
	CreatedAt   time.Time `json:"created_at"`
}

type createOrderReq struct {
	UserID    string     `json:"user_id"`
	UserEmail string     `json:"user_email"`
	Items     []CartItem `json:"items"`
}

type updateStatusReq struct {
	Status string `json:"status"`
}

func main() {
	log := logger.New("order-service", slog.LevelInfo)
	port := config.GetEnv("GRPC_PORT", "50053")
	dsn := config.GetEnv("POSTGRES_DSN", "postgres://postgres:postgres@postgres:5432/order_db?sslmode=disable")
	redisAddr := config.GetEnv("REDIS_ADDR", "redis:6379")
	productAddr := config.GetEnv("PRODUCT_SERVICE_ADDR", "product-service:50052")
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

	rdb, err := database.NewRedisClient(ctx, redisAddr, "", 0)
	if err != nil {
		log.Error("failed to connect redis", slog.Any("error", err))
		os.Exit(1)
	}
	defer rdb.Close()

	producer := kafka.NewProducer(kafkaBrokers, "order.created")
	defer producer.Close()

	httpClient := &http.Client{Timeout: 5 * time.Second}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		_ = httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "order-service"})
	})

	mux.HandleFunc("GET /cart", func(w http.ResponseWriter, r *http.Request) {
		userID := r.URL.Query().Get("user_id")
		if userID == "" {
			httputil.WriteError(w, http.StatusBadRequest, "user_id is required")
			return
		}
		items, err := getCart(r.Context(), rdb, userID)
		if err != nil {
			httputil.WriteError(w, http.StatusInternalServerError, err.Error())
			return
		}
		_ = httputil.WriteJSON(w, http.StatusOK, items)
	})

	mux.HandleFunc("POST /cart", func(w http.ResponseWriter, r *http.Request) {
		userID := r.URL.Query().Get("user_id")
		if userID == "" {
			httputil.WriteError(w, http.StatusBadRequest, "user_id is required")
			return
		}
		var item CartItem
		if err := httputil.ReadJSON(w, r, &item); err != nil || item.ProductID == "" || item.Quantity <= 0 {
			httputil.WriteError(w, http.StatusBadRequest, "invalid cart item")
			return
		}

		items, err := getCart(r.Context(), rdb, userID)
		if err != nil {
			httputil.WriteError(w, http.StatusInternalServerError, err.Error())
			return
		}

		found := false
		for i := range items {
			if items[i].ProductID == item.ProductID {
				items[i].Quantity += item.Quantity
				found = true
				break
			}
		}
		if !found {
			items = append(items, item)
		}

		if err := saveCart(r.Context(), rdb, userID, items); err != nil {
			httputil.WriteError(w, http.StatusInternalServerError, err.Error())
			return
		}
		_ = httputil.WriteJSON(w, http.StatusOK, items)
	})

	mux.HandleFunc("DELETE /cart", func(w http.ResponseWriter, r *http.Request) {
		userID := r.URL.Query().Get("user_id")
		if userID == "" {
			httputil.WriteError(w, http.StatusBadRequest, "user_id is required")
			return
		}
		_ = rdb.Del(r.Context(), "cart:"+userID).Err()
		_ = httputil.WriteJSON(w, http.StatusOK, []CartItem{})
	})

	mux.HandleFunc("POST /orders", func(w http.ResponseWriter, r *http.Request) {
		var req createOrderReq
		if err := httputil.ReadJSON(w, r, &req); err != nil {
			httputil.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		if req.UserID == "" || len(req.Items) == 0 {
			httputil.WriteError(w, http.StatusBadRequest, "user_id and items are required")
			return
		}

		var total int64
		for _, item := range req.Items {
			if err := reserveStock(r.Context(), httpClient, productAddr, item.ProductID, item.Quantity); err != nil {
				httputil.WriteError(w, http.StatusConflict, err.Error())
				return
			}
			total += item.UnitPrice * int64(item.Quantity)
		}

		tx, err := pool.Begin(r.Context())
		if err != nil {
			httputil.WriteError(w, http.StatusInternalServerError, err.Error())
			return
		}
		defer func() { _ = tx.Rollback(r.Context()) }()

		var order Order
		const insertOrder = `
			INSERT INTO orders (user_id, status, total_amount)
			VALUES ($1, 'pending', $2)
			RETURNING id, user_id, status, total_amount, created_at
		`
		if err := tx.QueryRow(r.Context(), insertOrder, req.UserID, total).
			Scan(&order.ID, &order.UserID, &order.Status, &order.TotalAmount, &order.CreatedAt); err != nil {
			httputil.WriteError(w, http.StatusInternalServerError, err.Error())
			return
		}

		const insertItem = `
			INSERT INTO order_items (order_id, product_id, sku, quantity, unit_price)
			VALUES ($1, $2, $3, $4, $5)
		`
		for _, item := range req.Items {
			if _, err := tx.Exec(r.Context(), insertItem, order.ID, item.ProductID, item.ProductName, item.Quantity, item.UnitPrice); err != nil {
				httputil.WriteError(w, http.StatusInternalServerError, err.Error())
				return
			}
		}

		if err := tx.Commit(r.Context()); err != nil {
			httputil.WriteError(w, http.StatusInternalServerError, err.Error())
			return
		}

		// Clear cart in Redis after order created
		_ = rdb.Del(r.Context(), "cart:"+req.UserID).Err()

		// Publish order.created event to Kafka (async)
		if err := producer.Publish(r.Context(), order.ID, map[string]any{
			"event":        "order.created",
			"order_id":     order.ID,
			"user_id":      order.UserID,
			"user_email":   req.UserEmail,
			"total_amount": order.TotalAmount,
			"created_at":   order.CreatedAt,
		}); err != nil {
			log.Warn("failed to publish order.created event", slog.Any("error", err))
		}

		_ = httputil.WriteJSON(w, http.StatusCreated, order)
	})

	mux.HandleFunc("GET /orders", func(w http.ResponseWriter, r *http.Request) {
		userID := r.URL.Query().Get("user_id")
		if userID == "" {
			httputil.WriteError(w, http.StatusBadRequest, "user_id is required")
			return
		}
		const q = `SELECT id, user_id, status, total_amount, created_at FROM orders WHERE user_id = $1 ORDER BY created_at DESC`
		rows, err := pool.Query(r.Context(), q, userID)
		if err != nil {
			httputil.WriteError(w, http.StatusInternalServerError, err.Error())
			return
		}
		defer rows.Close()

		orders := make([]Order, 0)
		for rows.Next() {
			var o Order
			if err := rows.Scan(&o.ID, &o.UserID, &o.Status, &o.TotalAmount, &o.CreatedAt); err != nil {
				httputil.WriteError(w, http.StatusInternalServerError, err.Error())
				return
			}
			orders = append(orders, o)
		}
		_ = httputil.WriteJSON(w, http.StatusOK, orders)
	})

	mux.HandleFunc("PATCH /orders/{id}/status", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		var req updateStatusReq
		if err := httputil.ReadJSON(w, r, &req); err != nil || req.Status == "" {
			httputil.WriteError(w, http.StatusBadRequest, "status is required")
			return
		}
		const q = `UPDATE orders SET status = $1, updated_at = NOW() WHERE id = $2`
		if _, err := pool.Exec(r.Context(), q, req.Status, id); err != nil {
			httputil.WriteError(w, http.StatusInternalServerError, err.Error())
			return
		}
		_ = httputil.WriteJSON(w, http.StatusOK, map[string]string{"id": id, "status": req.Status})
	})

	srv := &http.Server{Addr: ":" + port, Handler: mux}
	go func() {
		log.Info("order-service listening", slog.String("port", port))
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

func getCart(ctx context.Context, rdb *redis.Client, userID string) ([]CartItem, error) {
	val, err := rdb.Get(ctx, "cart:"+userID).Result()
	if errors.Is(err, redis.Nil) {
		return []CartItem{}, nil
	}
	if err != nil {
		return nil, err
	}
	var items []CartItem
	if err := json.Unmarshal([]byte(val), &items); err != nil {
		return []CartItem{}, nil
	}
	return items, nil
}

func saveCart(ctx context.Context, rdb *redis.Client, userID string, items []CartItem) error {
	data, err := json.Marshal(items)
	if err != nil {
		return err
	}
	return rdb.Set(ctx, "cart:"+userID, data, 24*time.Hour).Err()
}

func reserveStock(ctx context.Context, client *http.Client, productAddr, productID string, qty int) error {
	body, _ := json.Marshal(map[string]int{"quantity": qty})
	url := fmt.Sprintf("http://%s/products/%s/reserve", productAddr, productID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("product-service unavailable: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("insufficient stock or product not found (status %d)", resp.StatusCode)
	}
	return nil
}

func ensureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	const ddl = `
		CREATE TABLE IF NOT EXISTS orders (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			user_id UUID NOT NULL,
			status VARCHAR(50) NOT NULL DEFAULT 'pending',
			total_amount BIGINT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
		CREATE TABLE IF NOT EXISTS order_items (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			order_id UUID NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
			product_id VARCHAR(64) NOT NULL,
			sku VARCHAR(100) NOT NULL,
			quantity INT NOT NULL CHECK (quantity > 0),
			unit_price BIGINT NOT NULL
		);
	`
	_, err := pool.Exec(ctx, ddl)
	return err
}
