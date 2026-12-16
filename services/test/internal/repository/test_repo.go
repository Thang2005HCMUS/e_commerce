package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/thangdoan/e-commerce/services/test/internal/domain"
)

var ErrInsufficientStock = errors.New("insufficient product stock")

// TestRepo handles SQL queries against the shared "test" database.
type TestRepo struct {
	db *pgxpool.Pool
}

// NewTestRepo creates a new TestRepo.
func NewTestRepo(db *pgxpool.Pool) *TestRepo {
	return &TestRepo{db: db}
}

// CreateUser inserts a new row into test_users and returns the created record.
func (r *TestRepo) CreateUser(ctx context.Context, req domain.CreateUserRequest) (*domain.TestUser, error) {
	const query = `
		INSERT INTO test_users (username, email, age)
		VALUES ($1, $2, $3)
		RETURNING id, username, email, age, created_at
	`
	var u domain.TestUser
	err := r.db.QueryRow(ctx, query, req.Username, req.Email, req.Age).Scan(
		&u.ID, &u.Username, &u.Email, &u.Age, &u.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("insert test_user: %w", err)
	}
	return &u, nil
}

// ListUsers returns all users ordered by id descending.
func (r *TestRepo) ListUsers(ctx context.Context) ([]domain.TestUser, error) {
	const query = `
		SELECT id, username, email, age, created_at
		FROM test_users
		ORDER BY id DESC
	`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("query test_users: %w", err)
	}
	defer rows.Close()

	users := make([]domain.TestUser, 0)
	for rows.Next() {
		var u domain.TestUser
		if err := rows.Scan(&u.ID, &u.Username, &u.Email, &u.Age, &u.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan test_user: %w", err)
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// CreateProduct inserts a new row into test_products.
func (r *TestRepo) CreateProduct(ctx context.Context, req domain.CreateProductRequest) (*domain.TestProduct, error) {
	const query = `
		INSERT INTO test_products (name, price, stock)
		VALUES ($1, $2, $3)
		RETURNING id, name, price, stock, created_at
	`
	var p domain.TestProduct
	err := r.db.QueryRow(ctx, query, req.Name, req.Price, req.Stock).Scan(
		&p.ID, &p.Name, &p.Price, &p.Stock, &p.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("insert test_product: %w", err)
	}
	return &p, nil
}

// ListProducts returns all products ordered by id descending.
func (r *TestRepo) ListProducts(ctx context.Context) ([]domain.TestProduct, error) {
	const query = `
		SELECT id, name, price, stock, created_at
		FROM test_products
		ORDER BY id DESC
	`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("query test_products: %w", err)
	}
	defer rows.Close()

	products := make([]domain.TestProduct, 0)
	for rows.Next() {
		var p domain.TestProduct
		if err := rows.Scan(&p.ID, &p.Name, &p.Price, &p.Stock, &p.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan test_product: %w", err)
		}
		products = append(products, p)
	}
	return products, rows.Err()
}

// CreateOrder creates an order and deducts product stock inside a single transaction.
func (r *TestRepo) CreateOrder(ctx context.Context, req domain.CreateOrderRequest) (*domain.TestOrder, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Lock row and deduct stock atomically if stock >= quantity
	const deductQuery = `
		UPDATE test_products
		SET stock = stock - $1
		WHERE id = $2 AND stock >= $1
		RETURNING price
	`
	var price int
	if err := tx.QueryRow(ctx, deductQuery, req.Quantity, req.ProductID).Scan(&price); err != nil {
		return nil, ErrInsufficientStock
	}

	total := price * req.Quantity
	const insertOrderQuery = `
		INSERT INTO test_orders (user_id, product_id, quantity, total, note)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, user_id, product_id, quantity, total, note, created_at
	`
	var o domain.TestOrder
	err = tx.QueryRow(ctx, insertOrderQuery, req.UserID, req.ProductID, req.Quantity, total, req.Note).Scan(
		&o.ID, &o.UserID, &o.ProductID, &o.Quantity, &o.Total, &o.Note, &o.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("insert test_order: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit tx: %w", err)
	}
	return &o, nil
}

// ListOrders returns orders joined with user and product names.
func (r *TestRepo) ListOrders(ctx context.Context) ([]domain.TestOrder, error) {
	const query = `
		SELECT o.id, o.user_id, u.username, o.product_id, p.name, o.quantity, o.total, o.note, o.created_at
		FROM test_orders o
		JOIN test_users u ON u.id = o.user_id
		JOIN test_products p ON p.id = o.product_id
		ORDER BY o.id DESC
	`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("query test_orders: %w", err)
	}
	defer rows.Close()

	orders := make([]domain.TestOrder, 0)
	for rows.Next() {
		var o domain.TestOrder
		if err := rows.Scan(
			&o.ID, &o.UserID, &o.Username, &o.ProductID, &o.ProductName,
			&o.Quantity, &o.Total, &o.Note, &o.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan test_order: %w", err)
		}
		orders = append(orders, o)
	}
	return orders, rows.Err()
}
