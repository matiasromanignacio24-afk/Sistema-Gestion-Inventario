package main

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"golang.org/x/term"
)

func main() {
	lines, mode, err := readEnv()
	if err != nil {
		fatal("no se pudo leer .env: %v", err)
	}
	connectionLine := -1
	var databaseURL *url.URL
	for i, line := range lines {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || strings.TrimSpace(key) != "DATABASE_URL" {
			continue
		}
		parsed, parseErr := url.Parse(strings.TrimSpace(value))
		if parseErr != nil || parsed.Scheme != "postgres" || parsed.User == nil || parsed.User.Username() != "sgi_app" {
			fatal("DATABASE_URL no tiene el formato esperado para sgi_app")
		}
		connectionLine, databaseURL = i, parsed
		break
	}
	if connectionLine < 0 {
		fatal("no se encontró DATABASE_URL en .env")
	}

	adminUser := strings.TrimSpace(os.Getenv("PGADMIN_USER"))
	if adminUser == "" {
		adminUser = "postgres"
	}
	fmt.Printf("Usando el usuario administrador de PostgreSQL: %s\n", adminUser)
	adminPassword := readSecret("Contraseña ACTUAL del administrador de PostgreSQL (no se mostrará): ")
	newPassword := readSecret("Nueva contraseña para SGI (mínimo 12 caracteres): ")
	if utf8.RuneCount(newPassword) < 12 {
		clear(adminPassword)
		clear(newPassword)
		fatal("la contraseña de SGI debe tener al menos 12 caracteres")
	}
	confirmation := readSecret("Repite la nueva contraseña de SGI: ")
	if string(newPassword) != string(confirmation) {
		clear(adminPassword)
		clear(newPassword)
		clear(confirmation)
		fatal("las contraseñas de SGI no coinciden")
	}
	defer clear(adminPassword)
	defer clear(newPassword)
	defer clear(confirmation)

	newURL := *databaseURL
	newURL.User = url.UserPassword("sgi_app", string(newPassword))
	lines[connectionLine] = "DATABASE_URL=" + newURL.String()
	content := strings.Join(lines, "\n")
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}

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

	var alterSQL string
	if err := conn.QueryRow(ctx, `SELECT format('ALTER ROLE sgi_app LOGIN PASSWORD %L', $1::text)`, string(newPassword)).Scan(&alterSQL); err != nil {
		fatal("preparar cambio de contraseña: %v", err)
	}
	// Solo crea el archivo temporal después de autenticar al administrador.
	temp, err := os.CreateTemp(".", ".env-reset-*")
	if err != nil {
		fatal("preparar actualización de .env: %v", err)
	}
	tempName := temp.Name()
	if err := temp.Chmod(mode); err != nil {
		_ = temp.Close()
		fatalWithTemp(tempName, "proteger archivo temporal de configuración: %v", err)
	}
	if _, err := temp.WriteString(content); err != nil {
		_ = temp.Close()
		fatalWithTemp(tempName, "preparar nueva configuración: %v", err)
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		fatalWithTemp(tempName, "guardar nueva configuración temporal: %v", err)
	}
	if err := temp.Close(); err != nil {
		fatalWithTemp(tempName, "cerrar configuración temporal: %v", err)
	}
	if _, err := conn.Exec(ctx, alterSQL); err != nil {
		fatalWithTemp(tempName, "cambiar contraseña de sgi_app: %v", err)
	}
	if err := os.Rename(tempName, ".env"); err != nil {
		fatalWithTemp(tempName, "la contraseña de sgi_app se actualizó, pero no se pudo reemplazar .env: %v. Conserva esta nueva contraseña y avísame para reparar la conexión.", err)
	}
	removeOldEnvBackups()
	fmt.Println("Contraseña de sgi_app actualizada y conexión guardada en .env. La base de datos y sus datos no se modificaron.")
}

// fatalWithTemp limpia el archivo provisional antes de terminar por error.
func fatalWithTemp(path, format string, args ...any) {
	_ = os.Remove(path)
	fatal(format, args...)
}

// removeOldEnvBackups borra copias antiguas que podrían conservar la contraseña anterior.
func removeOldEnvBackups() {
	files, err := filepath.Glob(".env-reset-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, "Aviso: no se pudieron buscar copias antiguas de .env.")
		return
	}
	for _, path := range files {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			fmt.Fprintln(os.Stderr, "Aviso: no se pudo quitar una copia antigua de .env; bórrala manualmente después de verificar el cambio de contraseña.")
		}
	}
}

// readEnv carga .env y conserva sus permisos para reemplazarlo sin exponer secretos.
func readEnv() ([]string, os.FileMode, error) {
	info, err := os.Stat(".env")
	if err != nil {
		return nil, 0, err
	}
	file, err := os.Open(".env")
	if err != nil {
		return nil, 0, err
	}
	defer file.Close()
	var lines []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return nil, 0, err
	}
	return lines, info.Mode().Perm(), nil
}

// readSecret solicita una clave en la terminal sin mostrar los caracteres escritos.
func readSecret(prompt string) []byte {
	fmt.Print(prompt)
	value, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		fatal("leer contraseña: %v", err)
	}
	return value
}

func clear(value []byte) {
	for i := range value {
		value[i] = 0
	}
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
