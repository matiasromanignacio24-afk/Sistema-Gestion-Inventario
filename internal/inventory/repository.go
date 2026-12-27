package inventory

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type Product struct {
	ID    string
	SKU   string
	Name  string
	Stock int
}
type Supplier struct {
	ID   string
	Name string
}
type Movement struct {
	CreatedAt time.Time
	SKU       string
	Product   string
	Type      string
	Delta     int
	Reason    string
	Reference string
	User      string
}
type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

// FormOptions trae productos y proveedores activos para el formulario de movimientos.
func (r *Repository) FormOptions(ctx context.Context) ([]Product, []Supplier, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id::text,sku,name,stock FROM products WHERE is_active=TRUE ORDER BY name`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var ps []Product
	for rows.Next() {
		var p Product
		if err := rows.Scan(&p.ID, &p.SKU, &p.Name, &p.Stock); err != nil {
			return nil, nil, err
		}
		ps = append(ps, p)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	srows, err := r.db.QueryContext(ctx, `SELECT id::text,name FROM suppliers WHERE is_active=TRUE ORDER BY name`)
	if err != nil {
		return nil, nil, err
	}
	defer srows.Close()
	var ss []Supplier
	for srows.Next() {
		var s Supplier
		if err := srows.Scan(&s.ID, &s.Name); err != nil {
			return nil, nil, err
		}
		ss = append(ss, s)
	}
	return ps, ss, srows.Err()
}

// List devuelve los movimientos más recientes para el historial de solo lectura.
func (r *Repository) List(ctx context.Context) ([]Movement, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT m.created_at,p.sku,p.name,m.movement_type,m.stock_delta,m.reason,m.reference,u.full_name FROM stock_movements m JOIN products p ON p.id=m.product_id JOIN users u ON u.id=m.user_id ORDER BY m.created_at DESC LIMIT 300`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Movement
	for rows.Next() {
		var m Movement
		if err := rows.Scan(&m.CreatedAt, &m.SKU, &m.Product, &m.Type, &m.Delta, &m.Reason, &m.Reference, &m.User); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Create cambia el stock y registra el movimiento y su auditoría dentro de una transacción.
func (r *Repository) Create(ctx context.Context, userID, productID, typ string, qty, direction int, supplierID, reason, reference string) error {
	if qty < 1 {
		return fmt.Errorf("la cantidad debe ser mayor que cero")
	}
	if typ != "entrada" && typ != "salida" && typ != "ajuste" {
		return fmt.Errorf("tipo de movimiento inválido")
	}
	if typ == "ajuste" && direction != 1 && direction != -1 {
		return fmt.Errorf("dirección del ajuste inválida")
	}
	if typ != "entrada" {
		supplierID = ""
	}
	delta := qty
	if typ == "salida" || typ == "ajuste" && direction < 0 {
		delta = -qty
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var stock int
	var active bool
	if err := tx.QueryRowContext(ctx, `SELECT stock,is_active FROM products WHERE id=$1 FOR UPDATE`, productID).Scan(&stock, &active); err != nil {
		return fmt.Errorf("buscar producto: %w", err)
	}
	if !active {
		return fmt.Errorf("el producto está inactivo")
	}
	after := stock + delta
	if after < 0 {
		return fmt.Errorf("stock insuficiente: hay %d unidades", stock)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE products SET stock=$2,updated_at=now() WHERE id=$1`, productID, after); err != nil {
		return err
	}
	var supplier any
	if supplierID != "" {
		supplier = supplierID
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO stock_movements(product_id,user_id,supplier_id,movement_type,quantity,stock_delta,stock_after,reason,reference) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, productID, userID, supplier, typ, qty, delta, after, reason, reference); err != nil {
		return fmt.Errorf("registrar movimiento: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO audit_logs(user_id,action,entity,entity_id,details) VALUES($1,'stock.'||$2,'product',$3,jsonb_build_object('quantity',$4::int,'stock_after',$5::int))`, userID, typ, productID, qty, after); err != nil {
		return fmt.Errorf("auditar movimiento: %w", err)
	}
	return tx.Commit()
}
