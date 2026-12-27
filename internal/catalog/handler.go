package catalog

import (
	"errors"
	"html/template"
	"log"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"sgi/internal/auth"
)

type Handler struct {
	repo *Repository
	list *template.Template
	form *template.Template
}
type View struct {
	CurrentUser auth.User
	Categories  []Category
	Suppliers   []Supplier
	IsSupplier  bool
}
type Form struct {
	IsSupplier                                                      bool
	Name, Description, TaxID, Contact, Email, Phone, Address, Error string
}

func NewHandler(repo *Repository, dir string) (*Handler, error) {
	list, err := template.ParseFiles(dir + "/categories_suppliers.html")
	if err != nil {
		return nil, err
	}
	form, err := template.ParseFiles(dir + "/catalog_new.html")
	if err != nil {
		return nil, err
	}
	return &Handler{repo: repo, list: list, form: form}, nil
}
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	cats, err := h.repo.Categories(r.Context())
	if err != nil {
		log.Printf("categorías: %v", err)
		http.Error(w, "No se pudieron cargar las categorías.", 500)
		return
	}
	sups, err := h.repo.Suppliers(r.Context())
	if err != nil {
		log.Printf("proveedores: %v", err)
		http.Error(w, "No se pudieron cargar los proveedores.", 500)
		return
	}
	u, _ := auth.UserFromContext(r.Context())
	if err := h.list.ExecuteTemplate(w, "categories_suppliers.html", View{CurrentUser: u, Categories: cats, Suppliers: sups, IsSupplier: r.URL.Path == "/suppliers"}); err != nil {
		log.Printf("render catálogo auxiliar: %v", err)
	}
}
func (h *Handler) NewForm(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFromContext(r.Context())
	if u.RoleCode != "admin" {
		http.Error(w, "No tienes permiso para crear registros.", 403)
		return
	}
	isSupplier := r.URL.Path == "/suppliers/new"
	if err := h.form.ExecuteTemplate(w, "catalog_new.html", Form{IsSupplier: isSupplier}); err != nil {
		log.Printf("render formulario catálogo: %v", err)
	}
}
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFromContext(r.Context())
	if u.RoleCode != "admin" {
		http.Error(w, "No tienes permiso para crear registros.", 403)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32*1024)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulario inválido.", 400)
		return
	}
	f := Form{IsSupplier: r.URL.Path == "/suppliers", Name: strings.TrimSpace(r.FormValue("name")), Description: strings.TrimSpace(r.FormValue("description")), TaxID: strings.TrimSpace(r.FormValue("tax_id")), Contact: strings.TrimSpace(r.FormValue("contact")), Email: strings.ToLower(strings.TrimSpace(r.FormValue("email"))), Phone: strings.TrimSpace(r.FormValue("phone")), Address: strings.TrimSpace(r.FormValue("address"))}
	maxName := 100
	if f.IsSupplier {
		maxName = 160
	}
	if f.Name == "" || len(f.Name) > maxName {
		f.Error = "El nombre es obligatorio y no puede superar el límite permitido."
		h.renderError(w, f)
		return
	}
	var err error
	if f.IsSupplier {
		err = h.repo.CreateSupplier(r.Context(), u.ID, Supplier{Name: f.Name, TaxID: f.TaxID, Contact: f.Contact, Email: f.Email, Phone: f.Phone, Address: f.Address})
	} else {
		err = h.repo.CreateCategory(r.Context(), u.ID, f.Name, f.Description)
	}
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			f.Error = "Ya existe un registro con ese nombre o identificador."
			h.renderError(w, f)
			return
		}
		log.Printf("crear registro de catálogo: %v", err)
		http.Error(w, "No se pudo guardar el registro.", 500)
		return
	}
	if f.IsSupplier {
		http.Redirect(w, r, "/suppliers", http.StatusSeeOther)
	} else {
		http.Redirect(w, r, "/categories", http.StatusSeeOther)
	}
}
func (h *Handler) renderError(w http.ResponseWriter, f Form) {
	w.WriteHeader(http.StatusUnprocessableEntity)
	if err := h.form.ExecuteTemplate(w, "catalog_new.html", f); err != nil {
		log.Printf("render error catálogo: %v", err)
	}
}
