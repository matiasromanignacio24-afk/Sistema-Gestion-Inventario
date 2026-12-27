// Package config carga la configuración desde el entorno y el archivo local .env.
package config

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

type Config struct {
	AppAddr      string
	DatabaseURL  string
	CookieSecure bool
	AppEnv       string
}

// Load resuelve los valores de configuración y valida las opciones de producción.
func Load() (Config, error) {
	if err := loadDotEnv(".env"); err != nil {
		return Config{}, err
	}
	cfg := Config{
		AppAddr:      strings.TrimSpace(os.Getenv("APP_ADDR")),
		DatabaseURL:  strings.TrimSpace(os.Getenv("DATABASE_URL")),
		CookieSecure: strings.EqualFold(strings.TrimSpace(os.Getenv("COOKIE_SECURE")), "true"),
		AppEnv:       strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV"))),
	}
	if cfg.AppAddr == "" {
		cfg.AppAddr = "localhost:8080"
	}
	if cfg.AppEnv == "production" && !cfg.CookieSecure {
		return Config{}, fmt.Errorf("COOKIE_SECURE=true es obligatorio cuando APP_ENV=production")
	}
	return cfg, nil
}

// loadDotEnv lee pares CLAVE=VALOR sin reemplazar valores ya definidos en el entorno.
func loadDotEnv(path string) error {
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("abrir .env: %w", err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(key) == "" {
			return fmt.Errorf("línea %d inválida en .env", lineNumber)
		}
		key = strings.TrimSpace(key)
		if os.Getenv(key) == "" {
			if err := os.Setenv(key, strings.TrimSpace(value)); err != nil {
				return fmt.Errorf("leer %s desde .env: %w", key, err)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("leer .env: %w", err)
	}
	return nil
}
