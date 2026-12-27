package main

import (
	"context"
	"log"

	"sgi/internal/config"
	"sgi/internal/database"
)

// main conecta con PostgreSQL y aplica, en orden, las migraciones pendientes.
func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	if cfg.DatabaseURL == "" {
		log.Fatal("DATABASE_URL no está configurada; ejecuta primero go run ./cmd/setup-db")
	}

	ctx := context.Background()
	db, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("conectar con PostgreSQL: %v", err)
	}
	defer db.Close()

	if err := database.ApplyMigrations(ctx, db, "migrations"); err != nil {
		log.Fatalf("aplicar migraciones: %v", err)
	}
	log.Println("Migraciones aplicadas correctamente.")
}
