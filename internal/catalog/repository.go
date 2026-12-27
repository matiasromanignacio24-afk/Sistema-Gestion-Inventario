package catalog

import (
	"context"
	"database/sql"
	"fmt"
)

type Category struct {
	ID           string
	Name         string
	Description  string
	ProductCount int
	Active       bool
}
type Supplier struct {
	ID      string
	Name    string
	TaxID   string
	Contact string
	Email   string
	Phone   string
	Address string
	Active  bool
}
type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

func (r *Repository) Categories(ctx context.Context) ([]Category, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT c.id::text,c.name,c.description,count(p.id)::int,c.is_active FROM categories c LEFT JOIN products p ON p.category_id=c.id GROUP BY c.id ORDER BY c.name`)
	if err != nil {
		return nil, fmt.Errorf("listar categorías: %w", err)
	}
	defer rows.Close()
	var out []Category
	for rows.Next() {
		var x Category
		if err := rows.Scan(&x.ID, &x.Name, &x.Description, &x.ProductCount, &x.Active); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
func (r *Repository) Suppliers(ctx context.Context) ([]Supplier, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id::text,name,COALESCE(tax_identifier,''),contact_name,email,phone,address,is_active FROM suppliers ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("listar proveedores: %w", err)
	}
	defer rows.Close()
	var out []Supplier
	for rows.Next() {
		var x Supplier
		if err := rows.Scan(&x.ID, &x.Name, &x.TaxID, &x.Contact, &x.Email, &x.Phone, &x.Address, &x.Active); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
func (r *Repository) CreateCategory(ctx context.Context, userID, name, description string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id string
	if err := tx.QueryRowContext(ctx, `INSERT INTO categories(name,description) VALUES($1,$2) RETURNING id::text`, name, description).Scan(&id); err != nil {
		return fmt.Errorf("crear categoría: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO audit_logs(user_id,action,entity,entity_id,details) VALUES($1,'category.created','category',$2,jsonb_build_object('name',$3::text))`, userID, id, name); err != nil {
		return fmt.Errorf("auditar categoría: %w", err)
	}
	return tx.Commit()
}
func (r *Repository) CreateSupplier(ctx context.Context, userID string, s Supplier) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id string
	if err := tx.QueryRowContext(ctx, `INSERT INTO suppliers(name,tax_identifier,contact_name,email,phone,address) VALUES($1,NULLIF($2,''),$3,$4,$5,$6) RETURNING id::text`, s.Name, s.TaxID, s.Contact, s.Email, s.Phone, s.Address).Scan(&id); err != nil {
		return fmt.Errorf("crear proveedor: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO audit_logs(user_id,action,entity,entity_id,details) VALUES($1,'supplier.created','supplier',$2,jsonb_build_object('name',$3::text))`, userID, id, s.Name); err != nil {
		return fmt.Errorf("auditar proveedor: %w", err)
	}
	return tx.Commit()
}
