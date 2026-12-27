package main

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"golang.org/x/term"
)

// main prepara el rol y la base de datos y crea el .env local con permisos privados.
func main() {
	if _, err := os.Stat(".env"); err == nil {
		fatal("ya existe .env; no lo sobrescribí. Revísalo antes de repetir la configuración")
	} else if !os.IsNotExist(err) {
		fatal("no se pudo revisar .env: %v", err)
	}

	adminUser := strings.TrimSpace(os.Getenv("PGADMIN_USER"))
	if adminUser == "" {
		adminUser = "postgres"
	}
	fmt.Printf("Usando el usuario administrador de PostgreSQL: %s\n", adminUser)

	adminPassword := readSecret("Contraseña ACTUAL del usuario PostgreSQL (no se mostrará): ")
	appPassword := readSecret("Nueva contraseña para SGI (mínimo 12 caracteres): ")
	if utf8.RuneCount(appPassword) < 12 {
		fatal("la contraseña de SGI debe tener al menos 12 caracteres")
	}
	confirmation := readSecret("Repite la contraseña de SGI: ")
	if string(appPassword) != string(confirmation) {
		fatal("las contraseñas de SGI no coinciden")
	}
	defer clearBytes(adminPassword)
	defer clearBytes(appPassword)
	defer clearBytes(confirmation)

	adminHost := strings.TrimSpace(os.Getenv("PGADMIN_HOST"))
	if adminHost == "" {
		adminHost = "127.0.0.1"
	}
	adminDSN := "postgres://" + net.JoinHostPort(adminHost, "5432") + "/postgres?sslmode=disable"
	adminConfig, err := pgx.ParseConfig(adminDSN)
	if err != nil {
		fatal("configurar conexión a PostgreSQL: %v", err)
	}
	adminConfig.User = adminUser
	adminConfig.Password = string(adminPassword)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	conn, err := pgx.ConnectConfig(ctx, adminConfig)
	if err != nil {
		fatal("conectar a PostgreSQL: %v", err)
	}
	defer conn.Close(context.Background())

	var roleSQL string
	err = conn.QueryRow(ctx, `
		SELECT CASE WHEN EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'sgi_app')
		THEN format('ALTER ROLE sgi_app LOGIN PASSWORD %L', $1::text)
		ELSE format('CREATE ROLE sgi_app LOGIN PASSWORD %L', $1::text) END`, string(appPassword)).Scan(&roleSQL)
	if err != nil {
		fatal("preparar usuario SGI: %v", err)
	}
	if _, err := conn.Exec(ctx, roleSQL); err != nil {
		fatal("crear usuario SGI: %v", err)
	}

	var databaseExists bool
	if err := conn.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'sgi_inventory')`).Scan(&databaseExists); err != nil {
		fatal("consultar base SGI: %v", err)
	}
	if !databaseExists {
		if _, err := conn.Exec(ctx, `CREATE DATABASE sgi_inventory OWNER sgi_app`); err != nil {
			fatal("crear base SGI: %v", err)
		}
	}

	dsn := &url.URL{Scheme: "postgres", User: url.UserPassword("sgi_app", string(appPassword)), Host: "localhost:5432", Path: "/sgi_inventory"}
	query := dsn.Query()
	query.Set("sslmode", "disable")
	dsn.RawQuery = query.Encode()
	env := "DATABASE_URL=" + dsn.String() + "\nAPP_ADDR=localhost:8080\nCOOKIE_SECURE=false\n"
	file, err := os.OpenFile(".env", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		fatal("crear .env: %v", err)
	}
	if _, err := file.WriteString(env); err != nil {
		_ = file.Close()
		_ = os.Remove(".env")
		fatal("guardar .env: %v", err)
	}
	if err := file.Close(); err != nil {
		fatal("cerrar .env: %v", err)
	}
	fmt.Println("Base sgi_inventory y usuario sgi_app preparados. La conexión quedó guardada en .env, excluido de Git.")
}

func readSecret(prompt string) []byte {
	fmt.Print(prompt)
	value, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		fatal("leer contraseña: %v", err)
	}
	return value
}

func clearBytes(value []byte) {
	for i := range value {
		value[i] = 0
	}
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
