package users

import (
	"errors"
	"html/template"
	"log"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"
	"sgi/internal/auth"
)

type Handler struct {
	repo *Repository
	tmpl *template.Template
}
type View struct {
	CurrentUser                        auth.User
	Users                              []User
	Active, Admins, Operators, Readers int
	Error                              string
}

func NewHandler(repo *Repository, dir string) (*Handler, error) {
	t, e := template.New("users.html").ParseFiles(dir + "/users.html")
	if e != nil {
		return nil, e
	}
	return &Handler{repo, t}, nil
}
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFromContext(r.Context())
	if u.RoleCode != "admin" {
		http.Error(w, "No tienes permiso para administrar usuarios.", 403)
		return
	}
	list, e := h.repo.List(r.Context())
	if e != nil {
		log.Printf("listar usuarios: %v", e)
		http.Error(w, "No se pudieron cargar los usuarios.", 500)
		return
	}
	v := View{CurrentUser: u, Users: list}
	for _, x := range list {
		if x.Active {
			v.Active++
		}
		if x.RoleCode == "admin" {
			v.Admins++
		}
		if x.RoleCode == "operator" {
			v.Operators++
		}
		if x.RoleCode == "manager" {
			v.Readers++
		}
	}
	if e = h.tmpl.ExecuteTemplate(w, "users.html", v); e != nil {
		log.Printf("render usuarios: %v", e)
	}
}
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	actor, _ := auth.UserFromContext(r.Context())
	if actor.RoleCode != "admin" {
		http.Error(w, "No tienes permiso.", 403)
		return
	}
	if e := r.ParseForm(); e != nil {
		http.Error(w, "Formulario inválido.", 400)
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	pass := r.FormValue("password")
	role := r.FormValue("role")
	status := r.FormValue("status")
	if utf8.RuneCountInString(name) < 1 || utf8.RuneCountInString(name) > 120 || !strings.Contains(email, "@") || role != "admin" && role != "operator" && role != "manager" || status != "active" && status != "inactive" {
		http.Error(w, "Revisa los datos del usuario.", 400)
		return
	}
	hash, e := auth.HashPassword(pass)
	if e != nil {
		http.Error(w, e.Error(), 400)
		return
	}
	if e = h.repo.Create(r.Context(), actor.ID, name, email, hash, role, status == "active"); e != nil {
		var pe *pgconn.PgError
		if errors.As(e, &pe) && pe.Code == "23505" {
			http.Error(w, "Ese correo ya está registrado.", 409)
			return
		}
		log.Printf("crear usuario: %v", e)
		http.Error(w, "No se pudo crear el usuario.", 500)
		return
	}
	http.Redirect(w, r, "/users", http.StatusSeeOther)
}
func (h *Handler) UpdateRole(w http.ResponseWriter, r *http.Request) {
	actor, _ := auth.UserFromContext(r.Context())
	if actor.RoleCode != "admin" {
		http.Error(w, "No tienes permiso.", 403)
		return
	}
	if e := r.ParseForm(); e != nil {
		http.Error(w, "Formulario inválido.", 400)
		return
	}
	role := r.FormValue("role")
	if role != "admin" && role != "operator" && role != "manager" {
		http.Error(w, "Rol inválido.", 400)
		return
	}
	if e := h.repo.SetRole(r.Context(), actor.ID, r.PathValue("id"), role); e != nil {
		http.Error(w, e.Error(), 400)
		return
	}
	http.Redirect(w, r, "/users", http.StatusSeeOther)
}
func (h *Handler) Toggle(w http.ResponseWriter, r *http.Request) {
	actor, _ := auth.UserFromContext(r.Context())
	if actor.RoleCode != "admin" {
		http.Error(w, "No tienes permiso.", 403)
		return
	}
	if e := r.ParseForm(); e != nil {
		http.Error(w, "Formulario inválido.", 400)
		return
	}
	active, e := strconv.ParseBool(r.FormValue("active"))
	if e != nil {
		http.Error(w, "Estado inválido.", 400)
		return
	}
	if e = h.repo.SetActive(r.Context(), actor.ID, r.PathValue("id"), active); e != nil {
		http.Error(w, e.Error(), 400)
		return
	}
	http.Redirect(w, r, "/users", http.StatusSeeOther)
}
