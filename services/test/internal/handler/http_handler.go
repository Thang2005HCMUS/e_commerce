package handler

import (
	"errors"
	"net/http"

	"github.com/thangdoan/e-commerce/pkg/httputil"
	"github.com/thangdoan/e-commerce/services/test/internal/domain"
	"github.com/thangdoan/e-commerce/services/test/internal/repository"
)

// HTTPHandler exposes REST endpoints for testing queries and models.
type HTTPHandler struct {
	repo *repository.TestRepo
}

// NewHTTPHandler creates a new HTTPHandler.
func NewHTTPHandler(repo *repository.TestRepo) *HTTPHandler {
	return &HTTPHandler{repo: repo}
}

// RegisterRoutes registers all endpoints on a standard Go 1.22+ ServeMux.
func (h *HTTPHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /health", h.health)
	mux.HandleFunc("POST /users", h.createUser)
	mux.HandleFunc("GET /users", h.listUsers)
	mux.HandleFunc("POST /products", h.createProduct)
	mux.HandleFunc("GET /products", h.listProducts)
	mux.HandleFunc("POST /orders", h.createOrder)
	mux.HandleFunc("GET /orders", h.listOrders)
}

func (h *HTTPHandler) health(w http.ResponseWriter, r *http.Request) {
	_ = httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "test"})
}

func (h *HTTPHandler) createUser(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateUserRequest
	if err := httputil.ReadJSON(w, r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	user, err := h.repo.CreateUser(r.Context(), req)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = httputil.WriteJSON(w, http.StatusCreated, user)
}

func (h *HTTPHandler) listUsers(w http.ResponseWriter, r *http.Request) {
	users, err := h.repo.ListUsers(r.Context())
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = httputil.WriteJSON(w, http.StatusOK, users)
}

func (h *HTTPHandler) createProduct(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateProductRequest
	if err := httputil.ReadJSON(w, r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	product, err := h.repo.CreateProduct(r.Context(), req)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = httputil.WriteJSON(w, http.StatusCreated, product)
}

func (h *HTTPHandler) listProducts(w http.ResponseWriter, r *http.Request) {
	products, err := h.repo.ListProducts(r.Context())
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = httputil.WriteJSON(w, http.StatusOK, products)
}

func (h *HTTPHandler) createOrder(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateOrderRequest
	if err := httputil.ReadJSON(w, r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	order, err := h.repo.CreateOrder(r.Context(), req)
	if err != nil {
		if errors.Is(err, repository.ErrInsufficientStock) {
			httputil.WriteError(w, http.StatusConflict, err.Error())
			return
		}
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = httputil.WriteJSON(w, http.StatusCreated, order)
}

func (h *HTTPHandler) listOrders(w http.ResponseWriter, r *http.Request) {
	orders, err := h.repo.ListOrders(r.Context())
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = httputil.WriteJSON(w, http.StatusOK, orders)
}
