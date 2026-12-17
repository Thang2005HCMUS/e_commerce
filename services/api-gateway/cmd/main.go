package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/thangdoan/e-commerce/pkg/config"
	"github.com/thangdoan/e-commerce/pkg/httputil"
	"github.com/thangdoan/e-commerce/pkg/jwt"
	"github.com/thangdoan/e-commerce/pkg/logger"
)

type ctxKey string

const userIDKey ctxKey = "user_id"

func main() {
	log := logger.New("api-gateway", slog.LevelInfo)
	port := config.GetEnv("HTTP_PORT", "8080")
	userAddr := config.GetEnv("USER_SERVICE_ADDR", "user-service:50051")
	productAddr := config.GetEnv("PRODUCT_SERVICE_ADDR", "product-service:50052")
	orderAddr := config.GetEnv("ORDER_SERVICE_ADDR", "order-service:50053")
	paymentAddr := config.GetEnv("PAYMENT_SERVICE_ADDR", "payment-service:50054")
	jwtSecret := config.GetEnv("JWT_SECRET", "super-secret-dev-key")

	jwtMgr := jwt.NewManager(jwtSecret, 24*time.Hour)
	client := &http.Client{Timeout: 10 * time.Second}

	mux := http.NewServeMux()

	healthHandler := func(w http.ResponseWriter, r *http.Request) {
		_ = httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "api-gateway"})
	}
	mux.HandleFunc("GET /health", healthHandler)
	mux.HandleFunc("GET /api/health", healthHandler)

	// Auth routes (public)
	mux.HandleFunc("POST /api/v1/auth/register", proxySimple(client, "http://"+userAddr+"/register"))
	mux.HandleFunc("POST /api/v1/auth/login", proxySimple(client, "http://"+userAddr+"/login"))

	// Product routes
	mux.HandleFunc("GET /api/v1/products", func(w http.ResponseWriter, r *http.Request) {
		target := "http://" + productAddr + "/products"
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		forwardRequest(w, r, client, http.MethodGet, target, r.Body)
	})
	mux.HandleFunc("POST /api/v1/products", proxySimple(client, "http://"+productAddr+"/products"))

	// Cart routes (protected by JWT)
	mux.Handle("GET /api/v1/cart", requireAuth(jwtMgr, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uid := r.Context().Value(userIDKey).(string)
		forwardRequest(w, r, client, http.MethodGet, fmt.Sprintf("http://%s/cart?user_id=%s", orderAddr, uid), nil)
	})))
	mux.Handle("POST /api/v1/cart", requireAuth(jwtMgr, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uid := r.Context().Value(userIDKey).(string)
		forwardRequest(w, r, client, http.MethodPost, fmt.Sprintf("http://%s/cart?user_id=%s", orderAddr, uid), r.Body)
	})))
	mux.Handle("DELETE /api/v1/cart", requireAuth(jwtMgr, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uid := r.Context().Value(userIDKey).(string)
		forwardRequest(w, r, client, http.MethodDelete, fmt.Sprintf("http://%s/cart?user_id=%s", orderAddr, uid), nil)
	})))

	// Order routes (protected by JWT)
	mux.Handle("GET /api/v1/orders", requireAuth(jwtMgr, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uid := r.Context().Value(userIDKey).(string)
		forwardRequest(w, r, client, http.MethodGet, fmt.Sprintf("http://%s/orders?user_id=%s", orderAddr, uid), nil)
	})))
	mux.Handle("POST /api/v1/orders", requireAuth(jwtMgr, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uid := r.Context().Value(userIDKey).(string)
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			httputil.WriteError(w, http.StatusBadRequest, "invalid json body")
			return
		}
		body["user_id"] = uid
		raw, _ := json.Marshal(body)
		forwardRequest(w, r, client, http.MethodPost, "http://"+orderAddr+"/orders", bytes.NewReader(raw))
	})))

	// Payment route (protected by JWT)
	mux.Handle("POST /api/v1/payments", requireAuth(jwtMgr, proxySimple(client, "http://"+paymentAddr+"/payments")))

	srv := &http.Server{
		Addr:    ":" + port,
		Handler: withCORS(withLogging(log, mux)),
	}

	go func() {
		log.Info("api-gateway listening", slog.String("port", port))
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

func proxySimple(client *http.Client, targetURL string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		forwardRequest(w, r, client, r.Method, targetURL, r.Body)
	}
}

func forwardRequest(w http.ResponseWriter, r *http.Request, client *http.Client, method, targetURL string, body io.Reader) {
	req, err := http.NewRequestWithContext(r.Context(), method, targetURL, body)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		httputil.WriteError(w, http.StatusBadGateway, "upstream service unavailable: "+err.Error())
		return
	}
	defer resp.Body.Close()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func requireAuth(jwtMgr *jwt.Manager, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "Bearer ") {
			httputil.WriteError(w, http.StatusUnauthorized, "missing bearer token")
			return
		}
		claims, err := jwtMgr.Verify(strings.TrimPrefix(auth, "Bearer "))
		if err != nil {
			httputil.WriteError(w, http.StatusUnauthorized, "invalid or expired token")
			return
		}
		ctx := context.WithValue(r.Context(), userIDKey, claims.UserID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func withLogging(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Info("http request",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Duration("duration", time.Since(start)),
		)
	})
}
