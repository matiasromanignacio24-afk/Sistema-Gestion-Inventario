package products

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var ErrNotFound = errors.New("producto no encontrado")

type Product struct {
	ID           string
	SKU          string
	Name         string
	Description  string
	CategoryID   sql.NullString
	Category     string
	UnitCost     sql.NullFloat64
	Stock        int
	MinimumStock int
	IsActive     bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func (p Product) Status() string {
	if !p.IsActive {
		return "Inactivo"
	}
	if p.Stock == 0 {
		return "Sin stock"
	}
	if p.MinimumStock > 0 && p.Stock <= p.MinimumStock {
		return "Stock bajo"
	}
	return "Disponible"
}

type Category struct {
	ID   string
	Name string
}

type Movement struct {
	CreatedAt  time.Time
	Type       string
	Quantity   int
	Delta      int
	StockAfter int
	Reason     string
	Reference  string
	UserName   string
}

type FormData struct {
	SKU          string
	Name         string
	Description  string
	CategoryID   string
	UnitCost     string
	MinimumStock string
	Error        string
}

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

func (r *Repository) List(ctx context.Context) ([]Product, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT p.id::text, p.sku, p.name, p.description, p.category_id::text,
		       COALESCE(c.name, 'Sin categoría'), p.unit_cost, p.stock, p.minimum_stock,
		       p.is_active, p.created_at, p.updated_at
		FROM products AS p
		LEFT JOIN categories AS c ON c.id = p.category_id
		ORDER BY p.name, p.sku`)
	if err != nil {
		return nil, fmt.Errorf("listar productos: %w", err)
	}
	defer rows.Close()
	var result []Product
	for rows.Next() {
		var p Product
		if err := rows.Scan(&p.ID, &p.SKU, &p.Name, &p.Description, &p.CategoryID, &p.Category, &p.UnitCost, &p.Stock, &p.MinimumStock, &p.IsActive, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, fmt.Errorf("leer producto: %w", err)
		}
		result = append(result, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("recorrer productos: %w", err)
	}
	return result, nil
}

func (r *Repository) Categories(ctx context.Context) ([]Category, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id::text, name FROM categories WHERE is_active = TRUE ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("listar categorías: %w", err)
	}
	defer rows.Close()
	var result []Category
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, fmt.Errorf("leer categoría: %w", err)
		}
		result = append(result, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("recorrer categorías: %w", err)
	}
	return result, nil
}

func (r *Repository) Create(ctx context.Context, actorID string, form FormData, cost any, minimumStock int, categoryID any) (string, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("iniciar alta de producto: %w", err)
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRowContext(ctx, `
		INSERT INTO products (sku, name, description, category_id, unit_cost, minimum_stock)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id::text`, form.SKU, form.Name, form.Description, categoryID, cost, minimumStock).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("crear producto: %w", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO audit_logs (user_id, action, entity, entity_id, details)
		VALUES ($1, 'product.created', 'product', $2, jsonb_build_object('sku', $3::text, 'name', $4::text))`, actorID, id, form.SKU, form.Name)
	if err != nil {
		return "", fmt.Errorf("registrar auditoría del producto: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("confirmar producto: %w", err)
	}
	return id, nil
}

func (r *Repository) Get(ctx context.Context, id string) (Product, error) {
	var p Product
	err := r.db.QueryRowContext(ctx, `
		SELECT p.id::text, p.sku, p.name, p.description, p.category_id::text,
		       COALESCE(c.name, 'Sin categoría'), p.unit_cost, p.stock, p.minimum_stock,
		       p.is_active, p.created_at, p.updated_at
		FROM products AS p
		LEFT JOIN categories AS c ON c.id = p.category_id
		WHERE p.id = $1`, id).
		Scan(&p.ID, &p.SKU, &p.Name, &p.Description, &p.CategoryID, &p.Category, &p.UnitCost, &p.Stock, &p.MinimumStock, &p.IsActive, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Product{}, ErrNotFound
	}
	if err != nil {
		return Product{}, fmt.Errorf("consultar producto: %w", err)
	}
	return p, nil
}

func (r *Repository) Movements(ctx context.Context, productID string) ([]Movement, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT m.created_at, m.movement_type, m.quantity, m.stock_delta, m.stock_after,
		       m.reason, m.reference, u.full_name
		FROM stock_movements AS m
		JOIN users AS u ON u.id = m.user_id
		WHERE m.product_id = $1
		ORDER BY m.created_at DESC`, productID)
	if err != nil {
		return nil, fmt.Errorf("listar movimientos del producto: %w", err)
	}
	defer rows.Close()
	var result []Movement
	for rows.Next() {
		var m Movement
		if err := rows.Scan(&m.CreatedAt, &m.Type, &m.Quantity, &m.Delta, &m.StockAfter, &m.Reason, &m.Reference, &m.UserName); err != nil {
			return nil, fmt.Errorf("leer movimiento: %w", err)
		}
		result = append(result, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("recorrer movimientos: %w", err)
	}
	return result, nil
}
