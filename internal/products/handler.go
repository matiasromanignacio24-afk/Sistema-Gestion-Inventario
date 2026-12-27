package products

import (
	"errors"
	"fmt"
	"html/template"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"sgi/internal/auth"
)

type Handler struct {
	repository *Repository
	listTmpl   *template.Template
	newTmpl    *template.Template
	detailTmpl *template.Template
}

type listView struct {
	CurrentUser auth.User
	Products    []Product
	Categories  []Category
	Total       int
	CanCreate   bool
}
type detailView struct {
	CurrentUser auth.User
	Product     Product
	Movements   []Movement
}
type formView struct {
	CurrentUser auth.User
	FormData
	Categories []Category
}

func NewHandler(repository *Repository, templateDir string) (*Handler, error) {
	funcs := template.FuncMap{
		"clp": func(value float64) string { return "$ " + formatCLP(value) },
		"badgeClass": func(status string) string {
			switch status {
			case "Disponible":
				return "bg-success-container text-on-success-container"
			case "Stock bajo":
				return "bg-warning-container text-on-warning-container"
			default:
				return "bg-light-surface-container text-light-on-surface-variant"
			}
		},
		"statusIcon": func(status string) string {
			switch status {
			case "Disponible":
				return "check_circle"
			case "Stock bajo":
				return "warning"
			default:
				return "remove_circle"
			}
		},
		"signedQuantity": func(delta int) string {
			if delta > 0 {
				return fmt.Sprintf("+%d", delta)
			}
			return strconv.Itoa(delta)
		},
		"movementClass": func(delta int) string {
			if delta > 0 {
				return "text-success"
			}
			if delta < 0 {
				return "text-light-error"
			}
			return "text-light-on-surface"
		},
		"dateTime": func(value time.Time) string { return value.Format("02-01-2006 15:04") },
		"dateOnly": func(value time.Time) string { return value.Format("02-01-2006") },
		"selected": func(current, option string) string {
			if current == option {
				return "selected"
			}
			return ""
		},
	}
	parse := func(name string) (*template.Template, error) {
		return template.New(name).Funcs(funcs).ParseFiles(templateDir + "/" + name)
	}
	list, err := parse("products.html")
	if err != nil {
		return nil, err
	}
	newForm, err := parse("product_new.html")
	if err != nil {
		return nil, err
	}
	detail, err := parse("product_detail.html")
	if err != nil {
		return nil, err
	}
	return &Handler{repository: repository, listTmpl: list, newTmpl: newForm, detailTmpl: detail}, nil
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.repository.List(r.Context())
	if err != nil {
		log.Printf("listar productos: %v", err)
		http.Error(w, "No se pudo cargar el catálogo.", http.StatusInternalServerError)
		return
	}
	categories, err := h.repository.Categories(r.Context())
	if err != nil {
		log.Printf("categorías del catálogo: %v", err)
		http.Error(w, "No se pudieron cargar las categorías.", 500)
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	if err := h.listTmpl.ExecuteTemplate(w, "products.html", listView{CurrentUser: user, Products: items, Categories: categories, Total: len(items), CanCreate: user.RoleCode == "admin"}); err != nil {
		log.Printf("renderizar productos: %v", err)
	}
}

func (h *Handler) NewForm(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	if user.RoleCode != "admin" {
		http.Error(w, "No tienes permiso para crear productos.", http.StatusForbidden)
		return
	}
	categories, err := h.repository.Categories(r.Context())
	if err != nil {
		log.Printf("categorías de productos: %v", err)
		http.Error(w, "No se pudo cargar el formulario.", 500)
		return
	}
	if err := h.newTmpl.ExecuteTemplate(w, "product_new.html", formView{CurrentUser: user, Categories: categories}); err != nil {
		log.Printf("renderizar formulario: %v", err)
	}
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	if user.RoleCode != "admin" {
		http.Error(w, "No tienes permiso para crear productos.", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulario inválido.", http.StatusBadRequest)
		return
	}
	form := FormData{SKU: strings.ToUpper(strings.TrimSpace(r.FormValue("sku"))), Name: strings.TrimSpace(r.FormValue("name")), Description: strings.TrimSpace(r.FormValue("description")), CategoryID: strings.TrimSpace(r.FormValue("category_id")), UnitCost: strings.TrimSpace(r.FormValue("unit_cost")), MinimumStock: strings.TrimSpace(r.FormValue("minimum_stock"))}
	var issues []string
	if form.SKU == "" {
		issues = append(issues, "El SKU es obligatorio.")
	} else if len(form.SKU) > 64 {
		issues = append(issues, "El SKU no puede superar 64 caracteres.")
	}
	if form.Name == "" {
		issues = append(issues, "El nombre es obligatorio.")
	} else if len(form.Name) > 180 {
		issues = append(issues, "El nombre no puede superar 160 caracteres.")
	}
	var cost any
	if form.UnitCost != "" {
		parsed, err := strconv.ParseFloat(strings.ReplaceAll(form.UnitCost, ".", ""), 64)
		if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed < 0 {
			issues = append(issues, "El costo debe ser un número igual o mayor que cero.")
		} else {
			cost = parsed
		}
	}
	minimum, err := strconv.Atoi(form.MinimumStock)
	if form.MinimumStock == "" {
		minimum = 0
	} else if err != nil || minimum < 0 {
		issues = append(issues, "El stock mínimo debe ser un número igual o mayor que cero.")
	}
	var category any
	if form.CategoryID != "" {
		category = form.CategoryID
	}
	if len(issues) > 0 {
		form.Error = strings.Join(issues, " ")
		h.renderForm(w, r, form)
		return
	}
	id, err := h.repository.Create(r.Context(), user.ID, form, cost, minimum, category)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			form.Error = "Ya existe un producto con ese SKU."
			h.renderForm(w, r, form)
			return
		}
		log.Printf("crear producto: %v", err)
		http.Error(w, "No se pudo guardar el producto.", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/products/"+id, http.StatusSeeOther)
}

func (h *Handler) Detail(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	product, err := h.repository.Get(r.Context(), id)
	if errors.Is(err, ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("producto %s: %v", id, err)
		http.Error(w, "No se pudo cargar el producto.", 500)
		return
	}
	movements, err := h.repository.Movements(r.Context(), id)
	if err != nil {
		log.Printf("movimientos de producto %s: %v", id, err)
		http.Error(w, "No se pudo cargar el historial.", 500)
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	if err := h.detailTmpl.ExecuteTemplate(w, "product_detail.html", detailView{CurrentUser: user, Product: product, Movements: movements}); err != nil {
		log.Printf("renderizar producto: %v", err)
	}
}

func (h *Handler) renderForm(w http.ResponseWriter, r *http.Request, form FormData) {
	user, _ := auth.UserFromContext(r.Context())
	categories, err := h.repository.Categories(r.Context())
	if err != nil {
		log.Printf("categorías de productos: %v", err)
		http.Error(w, "No se pudo cargar el formulario.", 500)
		return
	}
	w.WriteHeader(http.StatusUnprocessableEntity)
	if err := h.newTmpl.ExecuteTemplate(w, "product_new.html", formView{CurrentUser: user, FormData: form, Categories: categories}); err != nil {
		log.Printf("renderizar formulario: %v", err)
	}
}

func formatCLP(value float64) string {
	whole := int64(math.Round(value))
	raw := strconv.FormatInt(whole, 10)
	if whole < 0 {
		raw = strconv.FormatInt(-whole, 10)
	}
	var parts []string
	for len(raw) > 3 {
		parts = append([]string{raw[len(raw)-3:]}, parts...)
		raw = raw[:len(raw)-3]
	}
	parts = append([]string{raw}, parts...)
	result := strings.Join(parts, ".")
	if whole < 0 {
		result = "-" + result
	}
	return result
}
