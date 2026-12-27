package settings

import (
	"database/sql"
	"html/template"
	"log"
	"net/http"
	"sgi/internal/auth"
	"strings"
)

type Handler struct {
	db   *sql.DB
	tmpl *template.Template
}
type View struct {
	User                                            auth.User
	Company, Warehouse, Currency, Timezone, Message string
}

func NewHandler(db *sql.DB, dir string) (*Handler, error) {
	t, e := template.ParseFiles(dir + "/settings.html")
	if e != nil {
		return nil, e
	}
	return &Handler{db, t}, nil
}
func (h *Handler) load(r *http.Request) (View, error) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		return View{}, sql.ErrNoRows
	}
	v := View{User: u}
	rows, e := h.db.QueryContext(r.Context(), `SELECT key,value FROM system_settings`)
	if e != nil {
		return v, e
	}
	defer rows.Close()
	for rows.Next() {
		var k, x string
		if e := rows.Scan(&k, &x); e != nil {
			return v, e
		}
		switch k {
		case "company_name":
			v.Company = x
		case "warehouse_name":
			v.Warehouse = x
		case "currency":
			v.Currency = x
		case "timezone":
			v.Timezone = x
		}
	}
	return v, rows.Err()
}
func (h *Handler) Page(w http.ResponseWriter, r *http.Request) {
	v, e := h.load(r)
	if e != nil {
		log.Printf("settings: %v", e)
		http.Error(w, "No se pudo cargar configuración.", 500)
		return
	}
	if r.URL.Query().Get("saved") == "1" {
		v.Message = "Cambios guardados."
	}
	if e = h.tmpl.ExecuteTemplate(w, "settings.html", v); e != nil {
		log.Printf("render settings: %v", e)
	}
}
func (h *Handler) Profile(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFromContext(r.Context())
	_ = r.ParseForm()
	name := strings.TrimSpace(r.FormValue("name"))
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	if name == "" || email == "" {
		http.Error(w, "Nombre y correo son obligatorios.", 400)
		return
	}
	if _, e := h.db.ExecContext(r.Context(), `UPDATE users SET full_name=$2,email=$3,updated_at=now() WHERE id=$1`, u.ID, name, email); e != nil {
		http.Error(w, "No se pudo actualizar el perfil; comprueba que el correo no esté usado.", 409)
		return
	}
	http.Redirect(w, r, "/settings?saved=1", 303)
}
func (h *Handler) Company(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFromContext(r.Context())
	if u.RoleCode != "admin" {
		http.Error(w, "Solo un administrador puede cambiar los parámetros generales.", http.StatusForbidden)
		return
	}
	_ = r.ParseForm()
	vals := map[string]string{"company_name": strings.TrimSpace(r.FormValue("company_name")), "warehouse_name": strings.TrimSpace(r.FormValue("warehouse_name")), "currency": r.FormValue("currency"), "timezone": r.FormValue("timezone")}
	tx, e := h.db.BeginTx(r.Context(), nil)
	if e != nil {
		http.Error(w, "No se pudo guardar.", 500)
		return
	}
	defer tx.Rollback()
	for k, v := range vals {
		if _, e = tx.ExecContext(r.Context(), `INSERT INTO system_settings(key,value,updated_by,updated_at) VALUES($1,$2,$3,now()) ON CONFLICT(key) DO UPDATE SET value=excluded.value,updated_by=excluded.updated_by,updated_at=now()`, k, v, u.ID); e != nil {
			http.Error(w, "No se pudo guardar.", 500)
			return
		}
	}
	if e = tx.Commit(); e != nil {
		http.Error(w, "No se pudo guardar.", 500)
		return
	}
	http.Redirect(w, r, "/settings?saved=1", 303)
}

func (h *Handler) RevokeSessions(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if _, err := h.db.ExecContext(r.Context(), `UPDATE user_sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, u.ID); err != nil {
		log.Printf("revocar sesiones del usuario: %v", err)
		http.Error(w, "No se pudieron cerrar las demás sesiones.", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
