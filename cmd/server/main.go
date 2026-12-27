package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"sgi/internal/auth"
	"sgi/internal/catalog"
	"sgi/internal/config"
	"sgi/internal/database"
	"sgi/internal/inventory"
	"sgi/internal/overview"
	"sgi/internal/products"
	"sgi/internal/settings"
	"sgi/internal/users"
)

const sessionCookieName = "sgi_session"

var loginLimiter = newRateLimiter(5, 15*time.Minute)

type loginAttempt struct {
	failures     int
	blockedUntil time.Time
}

type rateLimiter struct {
	mu       sync.Mutex
	limit    int
	lockTime time.Duration
	clients  map[string]loginAttempt
}

// newRateLimiter crea el contador de intentos fallidos usado por el inicio de sesión.
func newRateLimiter(limit int, lockTime time.Duration) *rateLimiter {
	return &rateLimiter{limit: limit, lockTime: lockTime, clients: make(map[string]loginAttempt)}
}

// Allow comprueba si una dirección puede intentar iniciar sesión.
func (l *rateLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	state := l.clients[key]
	if !state.blockedUntil.IsZero() && time.Now().Before(state.blockedUntil) {
		return false
	}
	if !state.blockedUntil.IsZero() {
		delete(l.clients, key)
	}
	return true
}

// Failure suma un fallo y bloquea temporalmente al llegar al límite.
func (l *rateLimiter) Failure(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	state := l.clients[key]
	state.failures++
	if state.failures >= l.limit {
		state.blockedUntil = time.Now().Add(l.lockTime)
	}
	l.clients[key] = state
}

// Success borra los fallos acumulados después de una autenticación correcta.
func (l *rateLimiter) Success(key string) {
	l.mu.Lock()
	delete(l.clients, key)
	l.mu.Unlock()
}

// main carga la configuración, conecta los módulos con PostgreSQL y registra las rutas.
func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	var store *auth.Store
	var appDB *sql.DB
	var productHandler *products.Handler
	var catalogHandler *catalog.Handler
	var movementHandler *inventory.Handler
	var overviewHandler *overview.Handler
	var userHandler *users.Handler
	var settingsHandler *settings.Handler
	if cfg.DatabaseURL != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		openedDB, err := database.Open(ctx, cfg.DatabaseURL)
		cancel()
		if err != nil {
			log.Fatalf("conectar con PostgreSQL: %v", err)
		}
		appDB = openedDB
		store = auth.NewStore(appDB)
		productHandler, err = products.NewHandler(products.NewRepository(appDB), "web/templates")
		if err != nil {
			log.Fatalf("preparar páginas de productos: %v", err)
		}
		catalogHandler, err = catalog.NewHandler(catalog.NewRepository(appDB), "web/templates")
		if err != nil {
			log.Fatalf("preparar páginas de catálogo: %v", err)
		}
		movementHandler, err = inventory.NewHandler(inventory.NewRepository(appDB), "web/templates")
		if err != nil {
			log.Fatalf("preparar páginas de movimientos: %v", err)
		}
		overviewHandler, err = overview.NewHandler(appDB, "web/templates")
		if err != nil {
			log.Fatalf("preparar páginas de resumen: %v", err)
		}
		userHandler, err = users.NewHandler(users.NewRepository(appDB), "web/templates")
		if err != nil {
			log.Fatalf("preparar páginas de usuarios: %v", err)
		}
		settingsHandler, err = settings.NewHandler(appDB, "web/templates")
		if err != nil {
			log.Fatalf("preparar configuración: %v", err)
		}
		defer appDB.Close()
	} else {
		log.Println("DATABASE_URL no configurada: vista previa sin autenticación ni persistencia")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	})
	mux.HandleFunc("GET /login", loginPage)
	mux.HandleFunc("POST /login", loginHandler(store, cfg.CookieSecure))
	mux.HandleFunc("POST /logout", logoutHandler(store, cfg.CookieSecure))

	protected := func(handler http.HandlerFunc) http.Handler {
		if store == nil {
			return handler
		}
		return requireSession(store, cfg.CookieSecure, handler)
	}
	if overviewHandler != nil {
		mux.Handle("GET /dashboard", protected(overviewHandler.Dashboard))
		mux.Handle("GET /reports", protected(overviewHandler.Reports))
		mux.Handle("GET /audit", protected(overviewHandler.AuditLog))
	} else {
		mux.Handle("GET /dashboard", protected(servePage("web/templates/dashboard.html")))
		mux.Handle("GET /reports", protected(servePage("web/templates/reports.html")))
		mux.Handle("GET /audit", protected(servePage("web/templates/audit.html")))
	}
	if productHandler != nil {
		mux.Handle("GET /products", protected(productHandler.List))
		mux.Handle("GET /products/new", protected(productHandler.NewForm))
		mux.Handle("POST /products", protected(productHandler.Create))
		mux.Handle("GET /products/{id}", protected(productHandler.Detail))
	} else {
		mux.Handle("GET /products", protected(servePage("web/templates/products.html")))
		mux.Handle("GET /products/new", protected(servePage("web/templates/product_new.html")))
		mux.Handle("GET /products/{id}", protected(servePage("web/templates/product_detail.html")))
	}
	if catalogHandler != nil {
		mux.Handle("GET /categories", protected(catalogHandler.List))
		mux.Handle("GET /suppliers", protected(catalogHandler.List))
		mux.Handle("GET /categories/new", protected(catalogHandler.NewForm))
		mux.Handle("GET /suppliers/new", protected(catalogHandler.NewForm))
		mux.Handle("POST /categories", protected(catalogHandler.Create))
		mux.Handle("POST /suppliers", protected(catalogHandler.Create))
	} else {
		mux.Handle("GET /categories", protected(servePage("web/templates/categories_suppliers.html")))
		mux.Handle("GET /suppliers", protected(servePage("web/templates/categories_suppliers.html")))
	}
	if movementHandler != nil {
		mux.Handle("GET /movements", protected(movementHandler.List))
		mux.Handle("POST /movements", protected(movementHandler.Create))
	} else {
		mux.Handle("GET /movements", protected(servePage("web/templates/movements.html")))
	}
	if userHandler != nil {
		mux.Handle("GET /users", protected(userHandler.List))
		mux.Handle("POST /users", protected(userHandler.Create))
		mux.Handle("POST /users/{id}/role", protected(userHandler.UpdateRole))
		mux.Handle("POST /users/{id}/status", protected(userHandler.Toggle))
	} else {
		mux.Handle("GET /users", protected(servePage("web/templates/users.html")))
	}
	if settingsHandler != nil {
		mux.Handle("GET /settings", protected(settingsHandler.Page))
		mux.Handle("POST /settings/profile", protected(settingsHandler.Profile))
		mux.Handle("POST /settings/company", protected(settingsHandler.Company))
		mux.Handle("POST /settings/sessions/revoke", protected(settingsHandler.RevokeSessions))
	} else {
		mux.Handle("GET /settings", protected(servePage("web/templates/settings.html")))
	}
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("web/static"))))

	server := &http.Server{Addr: cfg.AppAddr, Handler: securityHeaders(csrfProtection(mux)), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("SGI listo en http://%s/login", cfg.AppAddr)
	log.Fatal(server.ListenAndServe())
}

// csrfProtection rechaza solicitudes que cambian datos si no vienen del origen de SGI.
// csrfProtection requires browser unsafe requests to come from this site's origin.
// SameSite=Lax remains enabled as a second layer on the session cookie.
func csrfProtection(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch || r.Method == http.MethodDelete {
			if strings.EqualFold(r.Header.Get("Sec-Fetch-Site"), "cross-site") || !sameOrigin(r) {
				http.Error(w, "Solicitud rechazada.", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// sameOrigin compara el host de Origin o Referer con el host que recibió la solicitud.
func sameOrigin(r *http.Request) bool {
	value := r.Header.Get("Origin")
	if value == "" {
		value = r.Header.Get("Referer")
	}
	if value == "" || r.Host == "" {
		return false
	}
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

// securityHeaders agrega encabezados del navegador que reducen ataques comunes.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

// loginPage sirve la pantalla para iniciar sesión.
func loginPage(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, "web/templates/login.html")
}

// loginHandler valida credenciales, aplica el límite de intentos y crea la sesión.
func loginHandler(store *auth.Store, secure bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ip := clientIP(r)
		if !loginLimiter.Allow(ip) {
			http.Redirect(w, r, "/login?error=locked", http.StatusSeeOther)
			return
		}
		if store == nil {
			http.Redirect(w, r, "/login?error=setup", http.StatusSeeOther)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 8*1024)
		if err := r.ParseForm(); err != nil {
			http.Redirect(w, r, "/login?error=invalid", http.StatusSeeOther)
			return
		}
		user, err := store.Authenticate(r.Context(), r.FormValue("email"), r.FormValue("password"))
		if errors.Is(err, auth.ErrInvalidCredentials) {
			loginLimiter.Failure(ip)
			http.Redirect(w, r, "/login?error=invalid", http.StatusSeeOther)
			return
		}
		if err != nil {
			log.Printf("falló el acceso: %v", err)
			http.Redirect(w, r, "/login?error=setup", http.StatusSeeOther)
			return
		}
		token, expiresAt, err := store.CreateSession(r.Context(), user.ID)
		if err != nil {
			log.Printf("no se pudo crear la sesión: %v", err)
			http.Redirect(w, r, "/login?error=setup", http.StatusSeeOther)
			return
		}
		loginLimiter.Success(ip)
		http.SetCookie(w, &http.Cookie{Name: sessionCookieName, Value: token, Path: "/", Expires: expiresAt, MaxAge: int(time.Until(expiresAt).Seconds()), HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode})
		http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
	}
}

func clientIP(r *http.Request) string {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return ip
}

// logoutHandler revoca la sesión actual y elimina su cookie del navegador.
func logoutHandler(store *auth.Store, secure bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if store != nil {
			if cookie, err := r.Cookie(sessionCookieName); err == nil {
				if err := store.RevokeSession(r.Context(), cookie.Value); err != nil {
					log.Printf("no se pudo cerrar la sesión: %v", err)
				}
			}
		}
		http.SetCookie(w, &http.Cookie{Name: sessionCookieName, Value: "", Path: "/", MaxAge: -1, Expires: time.Unix(0, 0), HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode})
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	}
}

// requireSession valida la cookie y agrega el usuario autenticado al contexto de la solicitud.
func requireSession(store *auth.Store, secure bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookieName)
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		user, err := store.UserForSession(r.Context(), cookie.Value)
		if err != nil {
			http.SetCookie(w, &http.Cookie{Name: sessionCookieName, Value: "", Path: "/", MaxAge: -1, Expires: time.Unix(0, 0), HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode})
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		r = r.WithContext(auth.WithUser(r.Context(), user))
		next.ServeHTTP(w, r)
	})
}

func servePage(path string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, path) }
}
