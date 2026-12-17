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

	"github.com/thangdoan/e-commerce/pkg/config"
	"github.com/thangdoan/e-commerce/pkg/database"
	"github.com/thangdoan/e-commerce/pkg/httputil"
	"github.com/thangdoan/e-commerce/pkg/logger"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type Product struct {
	ID          primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	Name        string             `bson:"name" json:"name"`
	Category    string             `bson:"category" json:"category"`
	Description string             `bson:"description" json:"description"`
	Price       int64              `bson:"price" json:"price"`
	Stock       int                `bson:"stock" json:"stock"`
	CreatedAt   time.Time          `bson:"created_at" json:"created_at"`
}

type createProductReq struct {
	Name        string `json:"name"`
	Category    string `json:"category"`
	Description string `json:"description"`
	Price       int64  `json:"price"`
	Stock       int    `json:"stock"`
}

type reserveReq struct {
	Quantity int `json:"quantity"`
}

func main() {
	log := logger.New("product-service", slog.LevelInfo)
	port := config.GetEnv("GRPC_PORT", "50052")
	mongoURI := config.GetEnv("MONGO_URI", "mongodb://root:root@mongo:27017/product_db?authSource=admin")

	ctx := context.Background()
	client, err := database.NewMongoClient(ctx, mongoURI)
	if err != nil {
		log.Error("failed to connect mongo", slog.Any("error", err))
		os.Exit(1)
	}
	defer func() { _ = client.Disconnect(context.Background()) }()

	col := client.Database("product_db").Collection("products")
	seedProducts(ctx, col, log)

	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		_ = httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "product-service"})
	})

	mux.HandleFunc("GET /products", func(w http.ResponseWriter, r *http.Request) {
		filter := bson.M{}
		if q := r.URL.Query().Get("q"); q != "" {
			filter["name"] = bson.M{"$regex": q, "$options": "i"}
		}

		opts := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}})
		cur, err := col.Find(r.Context(), filter, opts)
		if err != nil {
			httputil.WriteError(w, http.StatusInternalServerError, err.Error())
			return
		}
		defer cur.Close(r.Context())

		products := make([]Product, 0)
		if err := cur.All(r.Context(), &products); err != nil {
			httputil.WriteError(w, http.StatusInternalServerError, err.Error())
			return
		}
		_ = httputil.WriteJSON(w, http.StatusOK, products)
	})

	mux.HandleFunc("POST /products", func(w http.ResponseWriter, r *http.Request) {
		var req createProductReq
		if err := httputil.ReadJSON(w, r, &req); err != nil {
			httputil.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		if req.Name == "" || req.Price < 0 || req.Stock < 0 {
			httputil.WriteError(w, http.StatusBadRequest, "invalid product payload")
			return
		}

		p := Product{
			ID:          primitive.NewObjectID(),
			Name:        req.Name,
			Category:    req.Category,
			Description: req.Description,
			Price:       req.Price,
			Stock:       req.Stock,
			CreatedAt:   time.Now().UTC(),
		}
		if _, err := col.InsertOne(r.Context(), p); err != nil {
			httputil.WriteError(w, http.StatusInternalServerError, err.Error())
			return
		}
		_ = httputil.WriteJSON(w, http.StatusCreated, p)
	})

	mux.HandleFunc("POST /products/{id}/reserve", func(w http.ResponseWriter, r *http.Request) {
		oid, err := primitive.ObjectIDFromHex(r.PathValue("id"))
		if err != nil {
			httputil.WriteError(w, http.StatusBadRequest, "invalid product id")
			return
		}

		var req reserveReq
		if err := httputil.ReadJSON(w, r, &req); err != nil || req.Quantity <= 0 {
			httputil.WriteError(w, http.StatusBadRequest, "quantity must be > 0")
			return
		}

		// Atomic check-and-deduct to prevent overselling
		filter := bson.M{
			"_id":   oid,
			"stock": bson.M{"$gte": req.Quantity},
		}
		update := bson.M{
			"$inc": bson.M{"stock": -req.Quantity},
		}
		opts := options.FindOneAndUpdate().SetReturnDocument(options.After)

		var updated Product
		err = col.FindOneAndUpdate(r.Context(), filter, update, opts).Decode(&updated)
		if errors.Is(err, mongo.ErrNoDocuments) {
			httputil.WriteError(w, http.StatusConflict, "product not found or insufficient stock")
			return
		}
		if err != nil {
			httputil.WriteError(w, http.StatusInternalServerError, err.Error())
			return
		}
		_ = httputil.WriteJSON(w, http.StatusOK, updated)
	})

	srv := &http.Server{Addr: ":" + port, Handler: mux}
	go func() {
		log.Info("product-service listening", slog.String("port", port))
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

func seedProducts(ctx context.Context, col *mongo.Collection, log *slog.Logger) {
	count, err := col.CountDocuments(ctx, bson.M{})
	if err != nil || count > 0 {
		return
	}

	now := time.Now().UTC()
	samples := []any{
		Product{
			ID:          primitive.NewObjectID(),
			Name:        "Bàn phím cơ Keychron K2",
			Category:    "Gear",
			Description: "Bàn phím cơ không dây 75%, switch Brown",
			Price:       1850000,
			Stock:       15,
			CreatedAt:   now,
		},
		Product{
			ID:          primitive.NewObjectID(),
			Name:        "Chuột Logitech MX Master 3S",
			Category:    "Gear",
			Description: "Chuột công thái học yên tĩnh, cuộn MagSpeed",
			Price:       2490000,
			Stock:       20,
			CreatedAt:   now,
		},
		Product{
			ID:          primitive.NewObjectID(),
			Name:        "Màn hình LG UltraWide 29 inch",
			Category:    "Monitor",
			Description: "IPS 2560x1080, USB-C, phù hợp lập trình",
			Price:       5990000,
			Stock:       8,
			CreatedAt:   now,
		},
	}

	if _, err := col.InsertMany(ctx, samples); err != nil {
		log.Warn("failed to seed products", slog.Any("error", err))
	} else {
		log.Info("seeded 3 sample products")
	}
}
