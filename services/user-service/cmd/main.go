package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/thangdoan/e-commerce/pkg/config"
	"github.com/thangdoan/e-commerce/pkg/database"
	"github.com/thangdoan/e-commerce/pkg/httputil"
	"github.com/thangdoan/e-commerce/pkg/jwt"
	"github.com/thangdoan/e-commerce/pkg/logger"
	"golang.org/x/crypto/bcrypt"
)

type User struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	FullName  string    `json:"full_name"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

type registerReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	FullName string `json:"full_name"`
}

type loginReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type authResp struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}

func main() {
	log := logger.New("user-service", slog.LevelInfo)
	port := config.GetEnv("GRPC_PORT", "50051")
	dsn := config.GetEnv("POSTGRES_DSN", "postgres://postgres:postgres@postgres:5432/user_db?sslmode=disable")
	jwtSecret := config.GetEnv("JWT_SECRET", "super-secret-dev-key")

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

	jwtMgr := jwt.NewManager(jwtSecret, 24*time.Hour)
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		_ = httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "user-service"})
	})

	mux.HandleFunc("POST /register", func(w http.ResponseWriter, r *http.Request) {
		var req registerReq
		if err := httputil.ReadJSON(w, r, &req); err != nil {
			httputil.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		if req.Email == "" || req.Password == "" || req.FullName == "" {
			httputil.WriteError(w, http.StatusBadRequest, "email, password, and full_name are required")
			return
		}

		hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if err != nil {
			httputil.WriteError(w, http.StatusInternalServerError, "failed to hash password")
			return
		}

		const q = `
			INSERT INTO users (email, password_hash, full_name)
			VALUES ($1, $2, $3)
			RETURNING id, email, full_name, role, created_at
		`
		var u User
		if err := pool.QueryRow(r.Context(), q, req.Email, string(hash), req.FullName).
			Scan(&u.ID, &u.Email, &u.FullName, &u.Role, &u.CreatedAt); err != nil {
			httputil.WriteError(w, http.StatusConflict, "email already exists or invalid data")
			return
		}

		token, err := jwtMgr.Generate(u.ID, u.Role)
		if err != nil {
			httputil.WriteError(w, http.StatusInternalServerError, "failed to generate token")
			return
		}
		_ = httputil.WriteJSON(w, http.StatusCreated, authResp{Token: token, User: u})
	})

	mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		var req loginReq
		if err := httputil.ReadJSON(w, r, &req); err != nil {
			httputil.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}

		const q = `SELECT id, email, password_hash, full_name, role, created_at FROM users WHERE email = $1`
		var u User
		var hash string
		err := pool.QueryRow(r.Context(), q, req.Email).
			Scan(&u.ID, &u.Email, &hash, &u.FullName, &u.Role, &u.CreatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			httputil.WriteError(w, http.StatusUnauthorized, "invalid email or password")
			return
		}
		if err != nil {
			httputil.WriteError(w, http.StatusInternalServerError, err.Error())
			return
		}

		if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)); err != nil {
			httputil.WriteError(w, http.StatusUnauthorized, "invalid email or password")
			return
		}

		token, err := jwtMgr.Generate(u.ID, u.Role)
		if err != nil {
			httputil.WriteError(w, http.StatusInternalServerError, "failed to generate token")
			return
		}
		_ = httputil.WriteJSON(w, http.StatusOK, authResp{Token: token, User: u})
	})

	mux.HandleFunc("GET /users/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		const q = `SELECT id, email, full_name, role, created_at FROM users WHERE id = $1`
		var u User
		err := pool.QueryRow(r.Context(), q, id).
			Scan(&u.ID, &u.Email, &u.FullName, &u.Role, &u.CreatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			httputil.WriteError(w, http.StatusNotFound, "user not found")
			return
		}
		if err != nil {
			httputil.WriteError(w, http.StatusInternalServerError, err.Error())
			return
		}
		_ = httputil.WriteJSON(w, http.StatusOK, u)
	})

	srv := &http.Server{Addr: ":" + port, Handler: mux}
	go func() {
		log.Info("user-service listening", slog.String("port", port))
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

func ensureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	const ddl = `
		CREATE TABLE IF NOT EXISTS users (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			email VARCHAR(255) NOT NULL UNIQUE,
			password_hash VARCHAR(255) NOT NULL,
			full_name VARCHAR(255) NOT NULL,
			role VARCHAR(50) NOT NULL DEFAULT 'customer',
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
	`
	_, err := pool.Exec(ctx, ddl)
	return err
}
