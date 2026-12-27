package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"time"
)

var ErrInvalidCredentials = errors.New("correo o contraseña incorrectos")
var ErrInvalidSession = errors.New("sesión inválida o vencida")

type User struct {
	ID       string
	FullName string
	Email    string
	RoleCode string
	RoleName string
}

type Store struct {
	db *sql.DB
}

// NewStore conecta las operaciones de autenticación con la base de datos.
func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// Authenticate busca una cuenta activa y valida su hash de contraseña.
func (s *Store) Authenticate(ctx context.Context, email, password string) (User, error) {
	var user User
	var passwordHash string
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id::text, u.full_name, u.email, u.password_hash, r.code, r.name
		FROM users AS u
		JOIN roles AS r ON r.id = u.role_id
		WHERE u.email = lower(btrim($1)) AND u.is_active = TRUE`, email).
		Scan(&user.ID, &user.FullName, &user.Email, &passwordHash, &user.RoleCode, &user.RoleName)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrInvalidCredentials
	}
	if err != nil {
		return User{}, fmt.Errorf("buscar usuario: %w", err)
	}
	if !VerifyPassword(passwordHash, password) {
		return User{}, ErrInvalidCredentials
	}
	return user, nil
}

// CreateSession crea un token aleatorio y guarda en PostgreSQL solo su hash.
func (s *Store) CreateSession(ctx context.Context, userID string) (string, time.Time, error) {
	rawToken := make([]byte, 32)
	if _, err := rand.Read(rawToken); err != nil {
		return "", time.Time{}, fmt.Errorf("generar sesión: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(rawToken)
	tokenHash := sha256.Sum256([]byte(token))
	expiresAt := time.Now().Add(12 * time.Hour)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO user_sessions (user_id, token_hash, expires_at)
		VALUES ($1, $2, $3)`, userID, tokenHash[:], expiresAt)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("guardar sesión: %w", err)
	}
	return token, expiresAt, nil
}

// UserForSession valida el token, su vencimiento y que la cuenta siga activa.
func (s *Store) UserForSession(ctx context.Context, token string) (User, error) {
	rawToken, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(rawToken) != 32 {
		return User{}, ErrInvalidSession
	}
	tokenHash := sha256.Sum256([]byte(token))
	var user User
	err = s.db.QueryRowContext(ctx, `
		SELECT u.id::text, u.full_name, u.email, r.code, r.name
		FROM user_sessions AS s
		JOIN users AS u ON u.id = s.user_id
		JOIN roles AS r ON r.id = u.role_id
		WHERE s.token_hash = $1 AND s.revoked_at IS NULL
		  AND s.expires_at > now() AND u.is_active = TRUE`, tokenHash[:]).
		Scan(&user.ID, &user.FullName, &user.Email, &user.RoleCode, &user.RoleName)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrInvalidSession
	}
	if err != nil {
		return User{}, fmt.Errorf("consultar sesión: %w", err)
	}
	return user, nil
}

// RevokeSession marca como cerrada una sesión por su token.
func (s *Store) RevokeSession(ctx context.Context, token string) error {
	rawToken, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(rawToken) != 32 {
		return nil
	}
	tokenHash := sha256.Sum256([]byte(token))
	_, err = s.db.ExecContext(ctx, `UPDATE user_sessions SET revoked_at = now() WHERE token_hash = $1 AND revoked_at IS NULL`, tokenHash[:])
	if err != nil {
		return fmt.Errorf("revocar sesión: %w", err)
	}
	return nil
}
