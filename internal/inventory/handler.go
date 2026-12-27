package inventory

import (
	"errors"
	"html/template"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"sgi/internal/auth"
)

type Handler struct {
	repo *Repository
	tmpl *template.Template
}
type View struct {
	CurrentUser auth.User
	Products    []Product
	Suppliers   []Supplier
	Movements   []Movement
	Error       string
}

func NewHandler(repo *Repository, dir string) (*Handler, error) {
	t, err := template.New("movements.html").Funcs(template.FuncMap{"dateTime": func(t interface{ Format(string) string }) string { return t.Format("02-01-2006 15:04") }, "signed": func(n int) string {
		if n > 0 {
			return "+" + strconv.Itoa(n)
		}
		return strconv.Itoa(n)
	}, "deltaClass": func(n int) string {
		if n > 0 {
			return "text-success"
		}
		if n < 0 {
			return "text-light-error"
		}
		return "text-light-on-surface"
	}}).ParseFiles(dir + "/movements.html")
	if err != nil {
		return nil, err
	}
	return &Handler{repo: repo, tmpl: t}, nil
}
func (h *Handler) render(w http.ResponseWriter, r *http.Request, message string) {
	ps, ss, err := h.repo.FormOptions(r.Context())
	if err != nil {
		log.Printf("opciones de movimiento: %v", err)
		http.Error(w, "No se pudo cargar el formulario.", 500)
		return
	}
	ms, err := h.repo.List(r.Context())
	if err != nil {
		log.Printf("historial movimientos: %v", err)
		http.Error(w, "No se pudo cargar el historial.", 500)
		return
	}
	u, _ := auth.UserFromContext(r.Context())
	if err := h.tmpl.ExecuteTemplate(w, "movements.html", View{CurrentUser: u, Products: ps, Suppliers: ss, Movements: ms, Error: message}); err != nil {
		log.Printf("render movimientos: %v", err)
	}
}
func (h *Handler) List(w http.ResponseWriter, r *http.Request) { h.render(w, r, "") }
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFromContext(r.Context())
	if u.RoleCode == "manager" {
		http.Error(w, "Tu rol permite consultar movimientos, pero no registrarlos.", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32*1024)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulario inválido.", 400)
		return
	}
	qty, err := strconv.Atoi(r.FormValue("quantity"))
	if err != nil || qty < 1 {
		h.render(w, r, "Ingresa una cantidad entera mayor que cero.")
		return
	}
	direction, _ := strconv.Atoi(r.FormValue("direction"))
	reason := strings.TrimSpace(r.FormValue("reason"))
	if reason == "" {
		h.render(w, r, "El motivo es obligatorio.")
		return
	}
	err = h.repo.Create(r.Context(), u.ID, r.FormValue("product_id"), r.FormValue("movement_type"), qty, direction, r.FormValue("supplier_id"), reason, strings.TrimSpace(r.FormValue("reference")))
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) {
			log.Printf("restricción de movimiento: %v", err)
		} else {
			log.Printf("crear movimiento: %v", err)
		}
		h.render(w, r, err.Error())
		return
	}
	http.Redirect(w, r, "/movements?success=1", http.StatusSeeOther)
}
