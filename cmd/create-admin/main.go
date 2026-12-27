package main

import (
	"bufio"
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"golang.org/x/term"
	"sgi/internal/auth"
	"sgi/internal/config"
	"sgi/internal/database"
)

// main solicita los datos iniciales y crea la primera cuenta administradora.
func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	if cfg.DatabaseURL == "" {
		log.Fatal("DATABASE_URL no está configurada; ejecuta primero go run ./cmd/setup-db")
	}
	openCtx, cancelOpen := context.WithTimeout(context.Background(), 5*time.Second)
	db, err := database.Open(openCtx, cfg.DatabaseURL)
	cancelOpen()
	if err != nil {
		log.Fatalf("conectar con PostgreSQL: %v", err)
	}
	defer db.Close()

	checkCtx, cancelCheck := context.WithTimeout(context.Background(), 5*time.Second)
	var alreadyExists bool
	err = db.QueryRowContext(checkCtx, `SELECT EXISTS (SELECT 1 FROM users u JOIN roles r ON r.id=u.role_id WHERE r.code='admin')`).Scan(&alreadyExists)
	cancelCheck()
	if err != nil {
		log.Fatalf("consultar usuarios: %v (primero aplica las migraciones)", err)
	}
	if alreadyExists {
		log.Fatal("ya existe un administrador; este comando solo crea el primer administrador")
	}

	reader := bufio.NewReader(os.Stdin)
	fmt.Print("Nombre del administrador: ")
	name, err := reader.ReadString('\n')
	if err != nil && len(name) == 0 {
		log.Fatal("no se pudo leer el nombre")
	}
	name = strings.TrimSpace(name)
	fmt.Print("Correo del administrador: ")
	email, err := reader.ReadString('\n')
	if err != nil && len(email) == 0 {
		log.Fatal("no se pudo leer el correo")
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if name == "" || email == "" {
		log.Fatal("nombre y correo son obligatorios")
	}

	fmt.Print("Contraseña (12 caracteres o más; no se mostrará): ")
	password, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		log.Fatalf("leer contraseña: %v", err)
	}
	fmt.Print("Repite la contraseña: ")
	confirmation, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		log.Fatalf("confirmar contraseña: %v", err)
	}
	if string(password) != string(confirmation) {
		log.Fatal("las contraseñas no coinciden")
	}

	hash, err := auth.HashPassword(string(password))
	for i := range password {
		password[i] = 0
	}
	for i := range confirmation {
		confirmation[i] = 0
	}
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		log.Fatal(err)
	}
	defer tx.Rollback()
	var userID string
	err = tx.QueryRowContext(ctx, `
		INSERT INTO users (full_name, email, password_hash, role_id)
		SELECT $1, $2, $3, id FROM roles WHERE code = 'admin'
		RETURNING id::text`, name, email, hash).Scan(&userID)
	if err != nil {
		if err == sql.ErrNoRows {
			log.Fatal("no se encontró el rol admin; aplica primero las migraciones")
		}
		log.Fatalf("crear administrador: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO audit_logs (user_id, action, entity, entity_id, details) VALUES ($1, 'user.bootstrap', 'user', $1, jsonb_build_object('email', $2::text))`, userID, email); err != nil {
		log.Fatalf("registrar auditoría inicial: %v", err)
	}
	if err := tx.Commit(); err != nil {
		log.Fatalf("guardar administrador: %v", err)
	}
	fmt.Printf("Administrador creado: %s\n", email)
}
