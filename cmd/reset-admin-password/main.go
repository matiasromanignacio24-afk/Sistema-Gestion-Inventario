// Command reset-admin-password cambia la contraseña de un rol administrador de PostgreSQL.
package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"golang.org/x/term"
)

func main() {
	adminUser := strings.TrimSpace(os.Getenv("PGADMIN_USER"))
	if adminUser == "" {
		adminUser = "postgres"
	}
	adminHost := strings.TrimSpace(os.Getenv("PGADMIN_HOST"))
	if adminHost == "" {
		adminHost = "127.0.0.1"
	}
	adminPort := strings.TrimSpace(os.Getenv("PGADMIN_PORT"))
	if adminPort == "" {
		adminPort = "5432"
	}

	fmt.Printf("Usuario administrador: %s\n", adminUser)
	currentPassword := readSecret("Contraseña ACTUAL de PostgreSQL (no se mostrará): ")
	newPassword := readSecret("Nueva contraseña de PostgreSQL (mínimo 12 caracteres): ")
	if utf8.RuneCount(newPassword) < 12 {
		clear(currentPassword)
		clear(newPassword)
		fatal("la nueva contraseña debe tener al menos 12 caracteres")
	}
	confirmation := readSecret("Repite la nueva contraseña de PostgreSQL: ")
	if string(newPassword) != string(confirmation) {
		clear(currentPassword)
		clear(newPassword)
		clear(confirmation)
		fatal("las contraseñas no coinciden")
	}
	defer clear(currentPassword)
	defer clear(newPassword)
	defer clear(confirmation)

	dsn := "postgres://" + net.JoinHostPort(adminHost, adminPort) + "/postgres?sslmode=disable"
	adminConfig, err := pgx.ParseConfig(dsn)
	if err != nil {
		fatal("configurar conexión a PostgreSQL: %v", err)
	}
	adminConfig.User = adminUser
	adminConfig.Password = string(currentPassword)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	conn, err := pgx.ConnectConfig(ctx, adminConfig)
	if err != nil {
		fatal("conectar a PostgreSQL: %v", err)
	}
	defer conn.Close(context.Background())

	var alterSQL string
	if err := conn.QueryRow(ctx, `SELECT format('ALTER ROLE %I LOGIN PASSWORD %L', $1::text, $2::text)`, adminUser, string(newPassword)).Scan(&alterSQL); err != nil {
		fatal("preparar cambio de contraseña: %v", err)
	}
	if _, err := conn.Exec(ctx, alterSQL); err != nil {
		fatal("cambiar contraseña de PostgreSQL: %v", err)
	}
	fmt.Println("Contraseña del administrador de PostgreSQL actualizada. .env y los datos de SGI no se modificaron.")
	fmt.Println("Actualiza también la contraseña guardada en HeidiSQL para esta sesión.")
}

// readSecret solicita una contraseña sin mostrar los caracteres escritos.
func readSecret(prompt string) []byte {
	fmt.Print(prompt)
	value, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		fatal("leer contraseña: %v", err)
	}
	return value
}

// clear borra el contenido temporal de una contraseña de memoria.
func clear(value []byte) {
	for i := range value {
		value[i] = 0
	}
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
