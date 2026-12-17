package handlers

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"rav/db"
	"rav/domain"
	"rav/models"
)

// GetActiveSupplierCodes returns supplier codes from the suppliers table,
// keeping ASCD, RENOWN, OTHER first and then sorting alphabetically.
// Falls back to ["ASCD", "RENOWN", "OTHER"] if the table is empty or unavailable.
func GetActiveSupplierCodes() []string {
	fallback := []string{"ASCD", "RENOWN", "OTHER"}
	if db.DB == nil {
		return fallback
	}
	var codes []string
	err := db.DB.Select(&codes, `
		SELECT code
		FROM suppliers
		ORDER BY
			CASE UPPER(code)
				WHEN 'ASCD' THEN 1
				WHEN 'RENOWN' THEN 2
				WHEN 'OTHER' THEN 3
				ELSE 4
			END,
			code ASC
	`)
	if err != nil || len(codes) == 0 {
		return fallback
	}
	return codes
}

const supplierStatsSelectSQL = `
	SELECT
		s.id, s.code, s.name, s.tin_no, s.address, s.contact_person,
		s.phone, s.email, s.payment_terms, s.notes, s.created_at,
		COALESCE((SELECT COUNT(*) FROM receiving_logs r WHERE UPPER(r.supplier) = UPPER(s.code)), 0) AS receiving_count,
		COALESCE((SELECT SUM(r.total_cost) FROM receiving_logs r WHERE UPPER(r.supplier) = UPPER(s.code)), 0.0) AS total_purchased,
		COALESCE((SELECT COUNT(*) FROM sales_details sd WHERE UPPER(sd.supplier) = UPPER(s.code)), 0) AS sales_count
	FROM suppliers s
`

// SuppliersHandler lists suppliers with search, filter, and sorting
func (app *App) SuppliersHandler(w http.ResponseWriter, r *http.Request) {
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	filter := r.URL.Query().Get("filter") // all, in_use, unused
	sort := r.URL.Query().Get("sort")     // code_asc, code_desc, name_asc, name_desc, purchases_desc

	query := supplierStatsSelectSQL
	var args []interface{}
	var whereClauses []string

	if search != "" {
		whereClauses = append(whereClauses, "(LOWER(s.code) LIKE LOWER(?) OR LOWER(s.name) LIKE LOWER(?) OR LOWER(s.tin_no) LIKE LOWER(?) OR LOWER(s.address) LIKE LOWER(?) OR LOWER(s.contact_person) LIKE LOWER(?))")
		term := "%" + search + "%"
		args = append(args, term, term, term, term, term)
	}

	if filter == "in_use" {
		whereClauses = append(whereClauses, "(EXISTS (SELECT 1 FROM receiving_logs r WHERE UPPER(r.supplier) = UPPER(s.code)) OR EXISTS (SELECT 1 FROM sales_details sd WHERE UPPER(sd.supplier) = UPPER(s.code)))")
	} else if filter == "unused" {
		whereClauses = append(whereClauses, "(NOT EXISTS (SELECT 1 FROM receiving_logs r WHERE UPPER(r.supplier) = UPPER(s.code)) AND NOT EXISTS (SELECT 1 FROM sales_details sd WHERE UPPER(sd.supplier) = UPPER(s.code)))")
	}

	if len(whereClauses) > 0 {
		query += " WHERE " + strings.Join(whereClauses, " AND ")
	}

	limit := GetLimitParam(r)

	switch sort {
	case "code_desc":
		query += " ORDER BY s.code DESC"
	case "name_asc":
		query += " ORDER BY s.name ASC"
	case "name_desc":
		query += " ORDER BY s.name DESC"
	case "purchases_desc":
		query += " ORDER BY total_purchased DESC, s.code ASC"
	default: // code_asc or empty
		query += " ORDER BY s.code ASC"
	}

	query += " LIMIT ?"
	selectArgs := append(args, limit)

	var suppliers []models.SupplierWithStats
	if err := db.DB.Select(&suppliers, query, selectArgs...); err != nil {
		http.Error(w, "Failed to load suppliers", http.StatusInternalServerError)
		return
	}

	data := struct {
		Suppliers []models.SupplierWithStats
	}{
		Suppliers: suppliers,
	}

	if r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-Target") != "main-content" {
		app.Render(w, "suppliers_results.html", data)
	} else {
		app.RenderPage(w, r, "suppliers.html", data)
	}
}

// AddSupplierHandler handles adding a supplier
func (app *App) AddSupplierHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	code := strings.TrimSpace(r.FormValue("code"))
	name := strings.TrimSpace(r.FormValue("name"))
	tinNo := strings.TrimSpace(r.FormValue("tin_no"))
	address := strings.TrimSpace(r.FormValue("address"))
	contactPerson := strings.TrimSpace(r.FormValue("contact_person"))
	phone := strings.TrimSpace(r.FormValue("phone"))
	email := strings.TrimSpace(r.FormValue("email"))
	paymentTerms := strings.TrimSpace(r.FormValue("payment_terms"))
	notes := strings.TrimSpace(r.FormValue("notes"))

	tx, err := db.DB.Beginx()
	if err != nil {
		setToastTrigger(w, "error", "Failed to start database transaction.")
		http.Error(w, "Database transaction failed", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	if code == "" {
		var maxID int
		_ = tx.Get(&maxID, "SELECT COALESCE(MAX(id), 0) FROM suppliers")
		code = fmt.Sprintf("SUP-%04d", maxID+1)
	}

	domSup, err := domain.NewSupplier(0, code, name, tinNo, address, contactPerson, phone, email, paymentTerms, notes)
	if err != nil {
		setToastTrigger(w, "error", err.Error())
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var newID int
	insertQuery := `
		INSERT INTO suppliers (code, name, tin_no, address, contact_person, phone, email, payment_terms, notes)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		RETURNING id
	`
	err = tx.QueryRow(insertQuery, domSup.Code, domSup.Name, domSup.TINNo, domSup.Address, domSup.ContactPerson, domSup.Phone, domSup.Email, domSup.PaymentTerms, domSup.Notes).Scan(&newID)
	if err != nil {
		setToastTrigger(w, "error", "Failed to add supplier. Code might already exist.")
		if isUniqueViolationErr(err) {
			http.Error(w, "Supplier code already exists", http.StatusConflict)
		} else {
			http.Error(w, "Failed to add supplier", http.StatusInternalServerError)
		}
		return
	}

	if err := tx.Commit(); err != nil {
		setToastTrigger(w, "error", "Failed to commit supplier creation.")
		http.Error(w, "Failed to commit supplier creation", http.StatusInternalServerError)
		return
	}

	app.LogActivity(r, "CREATE", "supplier", strconv.Itoa(newID), fmt.Sprintf("Added supplier %s (%s)", domSup.Name, domSup.Code))
	setToastTrigger(w, "success", "Supplier added successfully.", "supplier-added")
	w.WriteHeader(http.StatusOK)
}

// EditSupplierFormHandler returns the inline edit row
func (app *App) EditSupplierFormHandler(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var sup models.Supplier
	err := db.DB.Get(&sup, "SELECT id, code, name, tin_no, address, contact_person, phone, email, payment_terms, notes FROM suppliers WHERE id = ?", id)
	if err != nil {
		http.Error(w, "Supplier not found", http.StatusNotFound)
		return
	}
	app.Render(w, "supplier_edit_row.html", sup)
}

// UpdateSupplierHandler updates a supplier inline
func (app *App) UpdateSupplierHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid ID", http.StatusBadRequest)
		return
	}

	code := strings.TrimSpace(r.FormValue("code"))
	name := strings.TrimSpace(r.FormValue("name"))
	tinNo := strings.TrimSpace(r.FormValue("tin_no"))
	address := strings.TrimSpace(r.FormValue("address"))
	contactPerson := strings.TrimSpace(r.FormValue("contact_person"))
	phone := strings.TrimSpace(r.FormValue("phone"))
	email := strings.TrimSpace(r.FormValue("email"))
	paymentTerms := strings.TrimSpace(r.FormValue("payment_terms"))
	notes := strings.TrimSpace(r.FormValue("notes"))

	domSup, err := domain.NewSupplier(id, code, name, tinNo, address, contactPerson, phone, email, paymentTerms, notes)
	if err != nil {
		setToastTrigger(w, "error", err.Error())
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	tx, err := db.DB.Beginx()
	if err != nil {
		setToastTrigger(w, "error", "Failed to start database transaction.")
		http.Error(w, "Database transaction failed", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	var oldCode string
	_ = tx.Get(&oldCode, "SELECT code FROM suppliers WHERE id = ?", id)

	updateQuery := `
		UPDATE suppliers
		SET code = ?, name = ?, tin_no = ?, address = ?, contact_person = ?, phone = ?, email = ?, payment_terms = ?, notes = ?
		WHERE id = ?
	`
	_, err = tx.Exec(updateQuery, domSup.Code, domSup.Name, domSup.TINNo, domSup.Address, domSup.ContactPerson, domSup.Phone, domSup.Email, domSup.PaymentTerms, domSup.Notes, id)
	if err != nil {
		setToastTrigger(w, "error", "Failed to update supplier.")
		if isUniqueViolationErr(err) {
			http.Error(w, "Supplier code already exists", http.StatusConflict)
		} else {
			http.Error(w, "Failed to update supplier", http.StatusInternalServerError)
		}
		return
	}

	if oldCode != "" && oldCode != domSup.Code {
		if _, err := tx.Exec("UPDATE receiving_logs SET supplier = ? WHERE supplier = ?", domSup.Code, oldCode); err != nil {
			setToastTrigger(w, "error", "Failed to update supplier receiving logs.")
			http.Error(w, "Failed to update supplier receiving logs", http.StatusInternalServerError)
			return
		}
		if _, err := tx.Exec("UPDATE sales_details SET supplier = ? WHERE supplier = ?", domSup.Code, oldCode); err != nil {
			setToastTrigger(w, "error", "Failed to update supplier sales records.")
			http.Error(w, "Failed to update supplier sales records", http.StatusInternalServerError)
			return
		}
	}

	var sup models.SupplierWithStats
	if err := tx.Get(&sup, supplierStatsSelectSQL+" WHERE s.id = ?", id); err != nil {
		setToastTrigger(w, "error", "Failed to retrieve updated supplier.")
		http.Error(w, "Failed to retrieve updated supplier", http.StatusInternalServerError)
		return
	}

	if err := tx.Commit(); err != nil {
		setToastTrigger(w, "error", "Failed to commit supplier update.")
		http.Error(w, "Failed to commit supplier update", http.StatusInternalServerError)
		return
	}

	app.LogActivity(r, "UPDATE", "supplier", idStr, fmt.Sprintf("Updated supplier %s (%s)", domSup.Name, domSup.Code))
	setToastTrigger(w, "success", "Supplier updated successfully.")
	app.Render(w, "supplier_row.html", sup)
}

// SupplierRowHandler renders a single supplier row
func (app *App) SupplierRowHandler(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var sup models.SupplierWithStats
	err := db.DB.Get(&sup, supplierStatsSelectSQL+" WHERE s.id = ?", id)
	if err != nil {
		http.Error(w, "Supplier not found", http.StatusNotFound)
		return
	}
	app.Render(w, "supplier_row.html", sup)
}

// DeleteSupplierHandler deletes a supplier if unused in receiving_logs and sales_details
func (app *App) DeleteSupplierHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete && r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid supplier ID", http.StatusBadRequest)
		return
	}

	var sup models.SupplierWithStats
	if err := db.DB.Get(&sup, supplierStatsSelectSQL+" WHERE s.id = ?", id); err != nil {
		http.Error(w, "Supplier not found", http.StatusNotFound)
		return
	}

	if sup.ReceivingCount > 0 || sup.SalesCount > 0 {
		setToastTrigger(w, "error", "Cannot delete supplier: referenced by existing receiving or sales records.")
		http.Error(w, "Supplier is currently in use", http.StatusConflict)
		return
	}

	if _, err := db.DB.Exec("DELETE FROM suppliers WHERE id = ?", id); err != nil {
		setToastTrigger(w, "error", "Failed to delete supplier.")
		http.Error(w, "Failed to delete supplier", http.StatusInternalServerError)
		return
	}

	app.LogActivity(r, "DELETE", "supplier", idStr, fmt.Sprintf("Deleted supplier %s (%s)", sup.Name, sup.Code))
	setToastTrigger(w, "success", "Supplier deleted successfully.")
	w.WriteHeader(http.StatusOK)
}

// SelectSuppliersHandler returns <option> elements for dynamic supplier dropdown refreshes
func (app *App) SelectSuppliersHandler(w http.ResponseWriter, r *http.Request) {
	codes := GetActiveSupplierCodes()
	app.Render(w, "supplier_select.html", codes)
}

// SearchSuppliersHandler searches suppliers for fast debounced autocomplete in forms
func (app *App) SearchSuppliersHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	limit := 20
	if l, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && l > 0 {
		limit = l
	}
	if limit > 50 {
		limit = 50
	}

	suppliers := make([]models.Supplier, 0)
	var err error
	const baseCols = "SELECT id, code, name, tin_no, address, contact_person, phone, email, payment_terms, notes FROM suppliers"

	if q != "" {
		words := strings.Fields(q)
		var clauses []string
		var args []interface{}
		for _, word := range words {
			term := "%" + word + "%"
			clauses = append(clauses, "(LOWER(code) LIKE LOWER(?) OR LOWER(name) LIKE LOWER(?) OR LOWER(tin_no) LIKE LOWER(?) OR LOWER(contact_person) LIKE LOWER(?))")
			args = append(args, term, term, term, term)
		}
		query := baseCols + " WHERE " + strings.Join(clauses, " AND ") + " ORDER BY name ASC LIMIT ?"
		args = append(args, limit)
		err = db.DB.Select(&suppliers, query, args...)
	} else {
		query := baseCols + " ORDER BY name ASC LIMIT ?"
		err = db.DB.Select(&suppliers, query, limit)
	}

	if err != nil {
		http.Error(w, "Failed to search suppliers", http.StatusInternalServerError)
		return
	}

	if strings.Contains(r.Header.Get("Accept"), "application/json") || r.URL.Query().Get("format") == "json" {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(suppliers)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	for _, s := range suppliers {
		fmt.Fprintf(w, `<div class="dropdown-item" data-id="%d" data-code="%s" data-name="%s" data-tin="%s" data-address="%s" data-contact="%s" data-phone="%s" data-terms="%s" onmousedown="selectSupplierItem(this)"><span style="font-weight:600;">%s</span> <span style="font-size:0.75rem; color:var(--text-muted);">(%s)</span></div>`,
			s.ID, template.HTMLEscapeString(s.Code), template.HTMLEscapeString(s.Name), template.HTMLEscapeString(s.TINNo), template.HTMLEscapeString(s.Address), template.HTMLEscapeString(s.ContactPerson), template.HTMLEscapeString(s.Phone), template.HTMLEscapeString(s.PaymentTerms),
			template.HTMLEscapeString(s.Name), template.HTMLEscapeString(s.Code))
	}
}
