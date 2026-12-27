package users

import (
	"context"
	"database/sql"
	"fmt"
)

type User struct {
	ID, Name, Email, RoleCode, Role string
	Active                          bool
}
type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }
func (r *Repository) List(ctx context.Context) ([]User, error) {
	rows, e := r.db.QueryContext(ctx, `SELECT u.id::text,u.full_name,u.email,r.code,r.name,u.is_active FROM users u JOIN roles r ON r.id=u.role_id ORDER BY u.full_name`)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var u User
		if e := rows.Scan(&u.ID, &u.Name, &u.Email, &u.RoleCode, &u.Role, &u.Active); e != nil {
			return nil, e
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
func (r *Repository) Create(ctx context.Context, actorID, name, email, hash, role string, active bool) error {
	tx, e := r.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var id string
	e = tx.QueryRowContext(ctx, `INSERT INTO users(full_name,email,password_hash,role_id,is_active) VALUES($1,lower(btrim($2)),$3,(SELECT id FROM roles WHERE code=$4),$5) RETURNING id::text`, name, email, hash, role, active).Scan(&id)
	if e != nil {
		return fmt.Errorf("crear usuario: %w", e)
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO audit_logs(user_id,action,entity,entity_id,details) VALUES($1,'user.created','user',$2,jsonb_build_object('email',$3::text))`, actorID, id, email); e != nil {
		return e
	}
	return tx.Commit()
}
func (r *Repository) SetRole(ctx context.Context, actorID, targetID, role string) error {
	if actorID == targetID {
		return fmt.Errorf("no puedes cambiar tu propio rol")
	}
	tx, e := r.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	res, e := tx.ExecContext(ctx, `UPDATE users SET role_id=(SELECT id FROM roles WHERE code=$2),updated_at=now() WHERE id=$1`, targetID, role)
	if e != nil {
		return e
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO audit_logs(user_id,action,entity,entity_id,details) VALUES($1,'user.role_changed','user',$2,jsonb_build_object('role',$3::text))`, actorID, targetID, role); e != nil {
		return e
	}
	return tx.Commit()
}
func (r *Repository) SetActive(ctx context.Context, actorID, targetID string, active bool) error {
	if actorID == targetID {
		return fmt.Errorf("no puedes desactivar tu propia cuenta")
	}
	tx, e := r.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	res, e := tx.ExecContext(ctx, `UPDATE users SET is_active=$2,updated_at=now() WHERE id=$1`, targetID, active)
	if e != nil {
		return e
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	if !active {
		if _, e = tx.ExecContext(ctx, `UPDATE user_sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, targetID); e != nil {
			return e
		}
	}
	action := "user.activated"
	if !active {
		action = "user.deactivated"
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO audit_logs(user_id,action,entity,entity_id) VALUES($1,$2,'user',$3)`, actorID, action, targetID); e != nil {
		return e
	}
	return tx.Commit()
}
