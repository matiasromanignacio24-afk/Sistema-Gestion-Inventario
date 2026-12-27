package overview

import (
	"database/sql"
	"html/template"
	"log"
	"net/http"
	"sgi/internal/auth"
	"time"
)

type Product struct {
	SKU, Name, Category string
	Stock, Minimum      int
	Cost                sql.NullFloat64
}
type Movement struct {
	At                       time.Time
	SKU, Product, Type, User string
	Delta                    int
}
type Audit struct {
	At                            time.Time
	User, Action, Entity, Details string
}
type Data struct {
	CurrentUser                                                                                                 auth.User
	ReportView, ReportPeriod                                                                                    string
	Products, Categories, Low, Out, Movements, Entries, Exits, Adjustments                                      int
	Today, TodayEntries, TodayExits, TodayAdjustments, Month, MonthEntries, MonthExits, MonthAdjustments, Units int
	Value                                                                                                       float64
	Recent                                                                                                      []Movement
	LowItems                                                                                                    []Product
	Inventory, AllLowItems                                                                                      []Product
	ReportMovements                                                                                             []Movement
	CategoryNames                                                                                               []string
	Audit                                                                                                       []Audit
}
type Handler struct {
	db                        *sql.DB
	dashboard, reports, audit *template.Template
}

func NewHandler(db *sql.DB, dir string) (*Handler, error) {
	funcs := template.FuncMap{"clp": func(v float64) string { return formatCLP(v) }, "mul": func(a float64, b int) float64 { return a * float64(b) }, "dateTime": func(t time.Time) string { return t.Format("02-01-2006 15:04") }, "signed": func(n int) string {
		if n > 0 {
			return "+" + itoa(n)
		}
		return itoa(n)
	}}
	d, e := template.New("dashboard.html").Funcs(funcs).ParseFiles(dir + "/dashboard.html")
	if e != nil {
		return nil, e
	}
	r, e := template.New("reports.html").Funcs(funcs).ParseFiles(dir + "/reports.html")
	if e != nil {
		return nil, e
	}
	a, e := template.New("audit.html").Funcs(funcs).ParseFiles(dir + "/audit.html")
	if e != nil {
		return nil, e
	}
	return &Handler{db, d, r, a}, nil
}

// load obtiene los indicadores, alertas, productos y últimos movimientos desde PostgreSQL.
func (h *Handler) load(r *http.Request) (Data, error) {
	var d Data
	err := h.db.QueryRowContext(r.Context(), `SELECT count(*) FILTER(WHERE is_active), (SELECT count(*) FROM categories WHERE is_active), count(*) FILTER(WHERE is_active AND minimum_stock>0 AND stock<=minimum_stock), count(*) FILTER(WHERE is_active AND stock=0), COALESCE(sum(stock*unit_cost) FILTER(WHERE is_active),0), COALESCE(sum(stock) FILTER(WHERE is_active),0)::int FROM products`).Scan(&d.Products, &d.Categories, &d.Low, &d.Out, &d.Value, &d.Units)
	if err != nil {
		return d, err
	}
	err = h.db.QueryRowContext(r.Context(), `SELECT
		count(*) FILTER(WHERE created_at>=date_trunc('day',now())),
		count(*) FILTER(WHERE created_at>=date_trunc('day',now()) AND movement_type='entrada'),
		count(*) FILTER(WHERE created_at>=date_trunc('day',now()) AND movement_type='salida'),
		count(*) FILTER(WHERE created_at>=date_trunc('day',now()) AND movement_type='ajuste'),
		count(*) FILTER(WHERE created_at>=now()-interval '7 days'),
		count(*) FILTER(WHERE created_at>=now()-interval '7 days' AND movement_type='entrada'),
		count(*) FILTER(WHERE created_at>=now()-interval '7 days' AND movement_type='salida'),
		count(*) FILTER(WHERE created_at>=now()-interval '7 days' AND movement_type='ajuste'),
		count(*) FILTER(WHERE created_at>=date_trunc('month',now())),
		count(*) FILTER(WHERE created_at>=date_trunc('month',now()) AND movement_type='entrada'),
		count(*) FILTER(WHERE created_at>=date_trunc('month',now()) AND movement_type='salida'),
		count(*) FILTER(WHERE created_at>=date_trunc('month',now()) AND movement_type='ajuste') FROM stock_movements`).Scan(&d.Today, &d.TodayEntries, &d.TodayExits, &d.TodayAdjustments, &d.Movements, &d.Entries, &d.Exits, &d.Adjustments, &d.Month, &d.MonthEntries, &d.MonthExits, &d.MonthAdjustments)
	if err != nil {
		return d, err
	}
	catRows, err := h.db.QueryContext(r.Context(), `SELECT name FROM categories WHERE is_active=TRUE ORDER BY name`)
	if err != nil {
		return d, err
	}
	for catRows.Next() {
		var name string
		if err := catRows.Scan(&name); err != nil {
			catRows.Close()
			return d, err
		}
		d.CategoryNames = append(d.CategoryNames, name)
	}
	if err := catRows.Err(); err != nil {
		catRows.Close()
		return d, err
	}
	catRows.Close()
	rows, err := h.db.QueryContext(r.Context(), `SELECT p.sku,p.name,COALESCE(c.name,'Sin categoría'),p.stock,p.minimum_stock,p.unit_cost FROM products p LEFT JOIN categories c ON c.id=p.category_id WHERE p.is_active AND p.minimum_stock>0 AND p.stock<=p.minimum_stock ORDER BY p.stock ASC,p.name LIMIT 8`)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var p Product
		if err := rows.Scan(&p.SKU, &p.Name, &p.Category, &p.Stock, &p.Minimum, &p.Cost); err != nil {
			rows.Close()
			return d, err
		}
		d.LowItems = append(d.LowItems, p)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return d, err
	}
	rows.Close()
	rows, err = h.db.QueryContext(r.Context(), `SELECT p.sku,p.name,COALESCE(c.name,'Sin categoría'),p.stock,p.minimum_stock,p.unit_cost FROM products p LEFT JOIN categories c ON c.id=p.category_id WHERE p.is_active ORDER BY p.name`)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var p Product
		if err := rows.Scan(&p.SKU, &p.Name, &p.Category, &p.Stock, &p.Minimum, &p.Cost); err != nil {
			rows.Close()
			return d, err
		}
		d.Inventory = append(d.Inventory, p)
		if p.Minimum > 0 && p.Stock <= p.Minimum {
			d.AllLowItems = append(d.AllLowItems, p)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return d, err
	}
	rows.Close()
	rows, err = h.db.QueryContext(r.Context(), `SELECT m.created_at,p.sku,p.name,m.movement_type,m.stock_delta,u.full_name FROM stock_movements m JOIN products p ON p.id=m.product_id JOIN users u ON u.id=m.user_id ORDER BY m.created_at DESC LIMIT 8`)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var m Movement
		if err := rows.Scan(&m.At, &m.SKU, &m.Product, &m.Type, &m.Delta, &m.User); err != nil {
			rows.Close()
			return d, err
		}
		d.Recent = append(d.Recent, m)
	}
	rows.Close()
	return d, nil
}

// Dashboard presenta el resumen calculado con los datos actuales del inventario.
func (h *Handler) Dashboard(w http.ResponseWriter, r *http.Request) {
	d, e := h.load(r)
	d.CurrentUser, _ = auth.UserFromContext(r.Context())
	if e != nil {
		log.Printf("dashboard: %v", e)
		http.Error(w, "No se pudo cargar el resumen.", 500)
		return
	}
	if e = h.dashboard.ExecuteTemplate(w, "dashboard.html", d); e != nil {
		log.Printf("render dashboard: %v", e)
	}
}

// Reports arma inventario, alertas o movimientos del período elegido en la URL.
func (h *Handler) Reports(w http.ResponseWriter, r *http.Request) {
	d, e := h.load(r)
	d.CurrentUser, _ = auth.UserFromContext(r.Context())
	if e != nil {
		log.Printf("reportes: %v", e)
		http.Error(w, "No se pudieron cargar los reportes.", 500)
		return
	}
	d.ReportView = r.URL.Query().Get("view")
	if d.ReportView != "low" && d.ReportView != "period" {
		d.ReportView = "stock"
	}
	d.ReportPeriod = r.URL.Query().Get("period")
	if d.ReportPeriod != "today" && d.ReportPeriod != "month" {
		d.ReportPeriod = "7d"
	}
	periodDays := 7
	if d.ReportPeriod == "today" {
		periodDays = 1
	} else if d.ReportPeriod == "month" {
		periodDays = 30
	}
	rows, e := h.db.QueryContext(r.Context(), `SELECT m.created_at,p.sku,p.name,m.movement_type,m.stock_delta,u.full_name FROM stock_movements m JOIN products p ON p.id=m.product_id JOIN users u ON u.id=m.user_id WHERE m.created_at >= now() - ($1 * interval '1 day') ORDER BY m.created_at DESC`, periodDays)
	if e != nil {
		log.Printf("movimientos del reporte: %v", e)
		http.Error(w, "No se pudieron cargar los movimientos del período.", 500)
		return
	}
	for rows.Next() {
		var movement Movement
		if e := rows.Scan(&movement.At, &movement.SKU, &movement.Product, &movement.Type, &movement.Delta, &movement.User); e != nil {
			rows.Close()
			http.Error(w, "No se pudieron leer los movimientos.", 500)
			return
		}
		d.ReportMovements = append(d.ReportMovements, movement)
	}
	if e := rows.Err(); e != nil {
		rows.Close()
		log.Printf("leer movimientos del reporte: %v", e)
		http.Error(w, "No se pudieron leer los movimientos.", 500)
		return
	}
	rows.Close()
	if e = h.reports.ExecuteTemplate(w, "reports.html", d); e != nil {
		log.Printf("render reportes: %v", e)
	}
}

// AuditLog muestra los eventos recientes solo a usuarios con rol administrador.
func (h *Handler) AuditLog(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok || user.RoleCode != "admin" {
		http.Error(w, "No tienes permiso para ver este registro.", http.StatusForbidden)
		return
	}
	rows, e := h.db.QueryContext(r.Context(), `SELECT a.created_at,u.full_name,a.action,a.entity,COALESCE(a.details::text,'{}') FROM audit_logs a JOIN users u ON u.id=a.user_id ORDER BY a.created_at DESC LIMIT 300`)
	if e != nil {
		log.Printf("auditoría: %v", e)
		http.Error(w, "No se pudo cargar la auditoría.", 500)
		return
	}
	defer rows.Close()
	var d Data
	d.CurrentUser = user
	for rows.Next() {
		var x Audit
		if e := rows.Scan(&x.At, &x.User, &x.Action, &x.Entity, &x.Details); e != nil {
			http.Error(w, "No se pudo leer la auditoría.", 500)
			return
		}
		d.Audit = append(d.Audit, x)
	}
	if e = h.audit.ExecuteTemplate(w, "audit.html", d); e != nil {
		log.Printf("render auditoría: %v", e)
	}
}
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := ""
	if n < 0 {
		neg = "-"
		n = -n
	}
	b := make([]byte, 0, 12)
	for n > 0 {
		b = append(b, byte('0'+n%10))
		n /= 10
	}
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
	return neg + string(b)
}
func formatCLP(v float64) string {
	n := int64(v + 0.5)
	raw := itoa(int(n))
	var parts []string
	for len(raw) > 3 {
		parts = append([]string{raw[len(raw)-3:]}, parts...)
		raw = raw[:len(raw)-3]
	}
	parts = append([]string{raw}, parts...)
	return "$ " + join(parts, ".")
}
func join(a []string, sep string) string {
	if len(a) == 0 {
		return ""
	}
	s := a[0]
	for _, x := range a[1:] {
		s += sep + x
	}
	return s
}
