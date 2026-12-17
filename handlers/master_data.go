package handlers

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"rav/db"
	"rav/domain"
	"rav/models"
)

// BrandsHandler lists all brands
func (app *App) BrandsHandler(w http.ResponseWriter, r *http.Request) {
	search := r.URL.Query().Get("search")
	filter := r.URL.Query().Get("filter") // all, in_use, unused
	sort := r.URL.Query().Get("sort")     // code_asc, code_desc, name_asc, name_desc, items_asc, items_desc

	query := `
		SELECT b.id, b.code, b.name, COUNT(i.id) as item_count
		FROM brands b
		LEFT JOIN items i ON b.id = i.brand_id
	`
	var args []interface{}
	var whereClauses []string

	if search != "" {
		whereClauses = append(whereClauses, "(LOWER(b.code) LIKE LOWER(?) OR LOWER(b.name) LIKE LOWER(?))")
		args = append(args, "%"+search+"%", "%"+search+"%")
	}

	if len(whereClauses) > 0 {
		query += " WHERE " + strings.Join(whereClauses, " AND ")
	}

	query += " GROUP BY b.id, b.code, b.name"

	if filter == "in_use" {
		query += " HAVING COUNT(i.id) > 0"
	} else if filter == "unused" {
		query += " HAVING COUNT(i.id) = 0"
	}

	limit := GetLimitParam(r)

	switch sort {
	case "code_desc":
		query += " ORDER BY b.code DESC"
	case "name_asc":
		query += " ORDER BY b.name ASC"
	case "name_desc":
		query += " ORDER BY b.name DESC"
	case "items_asc":
		query += " ORDER BY item_count ASC, b.code ASC"
	case "items_desc":
		query += " ORDER BY item_count DESC, b.code ASC"
	default: // code_asc or empty
		query += " ORDER BY b.code ASC"
	}

	query += " LIMIT ?"
	selectArgs := append(args, limit)

	var brands []models.Brand
	err := db.DB.Select(&brands, query, selectArgs...)
	if err != nil {
		http.Error(w, "Failed to load brands", http.StatusInternalServerError)
		return
	}

	if r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-Target") != "main-content" {
		data := struct {
			Brands []models.Brand
		}{
			Brands: brands,
		}
		app.Render(w, "brands_results.html", data)
	} else {
		data := struct {
			Brands []models.Brand
		}{
			Brands: brands,
		}
		app.RenderPage(w, r, "brands.html", data)
	}
}

// AddBrandHandler adds a new brand via HTMX
func (app *App) AddBrandHandler(w http.ResponseWriter, r *http.Request) {
	code := r.FormValue("code")
	name := r.FormValue("name")

	domBrand, err := domain.NewBrand(0, code, name)
	if err != nil {
		setToastTrigger(w, "error", "Code and Name are required.")
		http.Error(w, "Code and Name are required", http.StatusBadRequest)
		return
	}

	_, err = db.DB.Exec("INSERT INTO brands (code, name) VALUES (?, ?)", domBrand.Code, domBrand.Name)
	if err != nil {
		setToastTrigger(w, "error", "Failed to add brand. Code might already be in use.")
		if isUniqueViolationErr(err) {
			http.Error(w, "Brand code already in use", http.StatusConflict)
		} else {
			http.Error(w, "Failed to insert brand", http.StatusInternalServerError)
		}
		return
	}

	setToastTrigger(w, "success", "Brand added successfully!", "brand-added")
	w.WriteHeader(http.StatusOK)
}

// EditBrandFormHandler renders the inline edit form for a brand
func (app *App) EditBrandFormHandler(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid brand ID", http.StatusBadRequest)
		return
	}

	var brand models.Brand
	err = db.DB.Get(&brand, `
		SELECT b.id, b.code, b.name, COUNT(i.id) as item_count
		FROM brands b
		LEFT JOIN items i ON b.id = i.brand_id
		WHERE b.id = ?
		GROUP BY b.id, b.code, b.name
	`, id)
	if err != nil {
		http.Error(w, "Brand not found", http.StatusNotFound)
		return
	}

	app.Render(w, "brand_edit_row.html", brand)
}

// UpdateBrandHandler updates a brand
func (app *App) UpdateBrandHandler(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid brand ID", http.StatusBadRequest)
		return
	}

	code := r.FormValue("code")
	name := r.FormValue("name")

	domBrand, err := domain.NewBrand(id, code, name)
	if err != nil {
		setToastTrigger(w, "error", "Code and Name are required.")
		http.Error(w, "Code and Name are required", http.StatusBadRequest)
		return
	}

	_, err = db.DB.Exec("UPDATE brands SET code = ?, name = ? WHERE id = ?", domBrand.Code, domBrand.Name, id)
	if err != nil {
		setToastTrigger(w, "error", "Failed to update brand. Code might already be in use.")
		if isUniqueViolationErr(err) {
			http.Error(w, "Brand code already in use", http.StatusConflict)
		} else {
			http.Error(w, "Failed to update brand", http.StatusInternalServerError)
		}
		return
	}

	var brand models.Brand
	err = db.DB.Get(&brand, `
		SELECT b.id, b.code, b.name, COUNT(i.id) as item_count
		FROM brands b
		LEFT JOIN items i ON b.id = i.brand_id
		WHERE b.id = ?
		GROUP BY b.id, b.code, b.name
	`, id)
	if err != nil {
		http.Error(w, "Failed to retrieve brand", http.StatusInternalServerError)
		return
	}

	setToastTrigger(w, "success", "Brand updated successfully!")
	app.Render(w, "brand_row.html", brand)
}

// BrandRowHandler renders a single brand row
func (app *App) BrandRowHandler(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid brand ID", http.StatusBadRequest)
		return
	}

	var brand models.Brand
	err = db.DB.Get(&brand, `
		SELECT b.id, b.code, b.name, COUNT(i.id) as item_count
		FROM brands b
		LEFT JOIN items i ON b.id = i.brand_id
		WHERE b.id = ?
		GROUP BY b.id, b.code, b.name
	`, id)
	if err != nil {
		http.Error(w, "Brand not found", http.StatusNotFound)
		return
	}

	app.Render(w, "brand_row.html", brand)
}

// DeleteBrandHandler deletes a brand
func (app *App) DeleteBrandHandler(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid brand ID", http.StatusBadRequest)
		return
	}

	_, err = db.DB.Exec("DELETE FROM brands WHERE id = ?", id)
	if err != nil {
		w.Header().Set("HX-Trigger", `{"show-toast": {"type": "error", "message": "Cannot delete brand. It is in use by one or more items."}}`)
		w.WriteHeader(http.StatusConflict)
		return
	}

	w.Header().Set("HX-Trigger", `{"show-toast": {"type": "success", "message": "Brand deleted successfully!"}}`)
	w.WriteHeader(http.StatusOK)
}

// CategoriesHandler lists all categories
func (app *App) CategoriesHandler(w http.ResponseWriter, r *http.Request) {
	search := r.URL.Query().Get("search")
	filter := r.URL.Query().Get("filter") // all, in_use, unused
	sort := r.URL.Query().Get("sort")     // code_asc, code_desc, name_asc, name_desc, items_asc, items_desc

	query := `
		SELECT c.id, c.code, c.name, COUNT(i.id) as item_count
		FROM categories c
		LEFT JOIN items i ON c.id = i.category_id
	`
	var args []interface{}
	var whereClauses []string

	if search != "" {
		whereClauses = append(whereClauses, "(LOWER(c.code) LIKE LOWER(?) OR LOWER(c.name) LIKE LOWER(?))")
		args = append(args, "%"+search+"%", "%"+search+"%")
	}

	if len(whereClauses) > 0 {
		query += " WHERE " + strings.Join(whereClauses, " AND ")
	}

	query += " GROUP BY c.id, c.code, c.name"

	if filter == "in_use" {
		query += " HAVING COUNT(i.id) > 0"
	} else if filter == "unused" {
		query += " HAVING COUNT(i.id) = 0"
	}

	limit := GetLimitParam(r)

	switch sort {
	case "code_desc":
		query += " ORDER BY c.code DESC"
	case "name_asc":
		query += " ORDER BY c.name ASC"
	case "name_desc":
		query += " ORDER BY c.name DESC"
	case "items_asc":
		query += " ORDER BY item_count ASC, c.code ASC"
	case "items_desc":
		query += " ORDER BY item_count DESC, c.code ASC"
	default: // code_asc or empty
		query += " ORDER BY c.code ASC"
	}

	query += " LIMIT ?"
	selectArgs := append(args, limit)

	var categories []models.Category
	err := db.DB.Select(&categories, query, selectArgs...)
	if err != nil {
		http.Error(w, "Failed to load categories", http.StatusInternalServerError)
		return
	}

	if r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-Target") != "main-content" {
		data := struct {
			Categories []models.Category
		}{
			Categories: categories,
		}
		app.Render(w, "categories_results.html", data)
	} else {
		data := struct {
			Categories []models.Category
		}{
			Categories: categories,
		}
		app.RenderPage(w, r, "categories.html", data)
	}
}

// AddCategoryHandler adds a new category via HTMX
func (app *App) AddCategoryHandler(w http.ResponseWriter, r *http.Request) {
	code := r.FormValue("code")
	name := r.FormValue("name")

	domCat, err := domain.NewCategory(0, code, name)
	if err != nil {
		setToastTrigger(w, "error", "Code and Name are required.")
		http.Error(w, "Code and Name are required", http.StatusBadRequest)
		return
	}

	_, err = db.DB.Exec("INSERT INTO categories (code, name) VALUES (?, ?)", domCat.Code, domCat.Name)
	if err != nil {
		setToastTrigger(w, "error", "Failed to add category. Code might already be in use.")
		if isUniqueViolationErr(err) {
			http.Error(w, "Category code already in use", http.StatusConflict)
		} else {
			http.Error(w, "Failed to insert category", http.StatusInternalServerError)
		}
		return
	}

	setToastTrigger(w, "success", "Category added successfully!", "category-added")
	w.WriteHeader(http.StatusOK)
}

// EditCategoryFormHandler renders the inline edit form for a category
func (app *App) EditCategoryFormHandler(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid category ID", http.StatusBadRequest)
		return
	}

	var category models.Category
	err = db.DB.Get(&category, `
		SELECT c.id, c.code, c.name, COUNT(i.id) as item_count
		FROM categories c
		LEFT JOIN items i ON c.id = i.category_id
		WHERE c.id = ?
		GROUP BY c.id, c.code, c.name
	`, id)
	if err != nil {
		http.Error(w, "Category not found", http.StatusNotFound)
		return
	}

	app.Render(w, "category_edit_row.html", category)
}

// UpdateCategoryHandler updates a category
func (app *App) UpdateCategoryHandler(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid category ID", http.StatusBadRequest)
		return
	}

	code := r.FormValue("code")
	name := r.FormValue("name")

	domCat, err := domain.NewCategory(id, code, name)
	if err != nil {
		setToastTrigger(w, "error", "Code and Name are required.")
		http.Error(w, "Code and Name are required", http.StatusBadRequest)
		return
	}

	_, err = db.DB.Exec("UPDATE categories SET code = ?, name = ? WHERE id = ?", domCat.Code, domCat.Name, id)
	if err != nil {
		setToastTrigger(w, "error", "Failed to update category. Code might already be in use.")
		if isUniqueViolationErr(err) {
			http.Error(w, "Category code already in use", http.StatusConflict)
		} else {
			http.Error(w, "Failed to update category", http.StatusInternalServerError)
		}
		return
	}

	var category models.Category
	err = db.DB.Get(&category, `
		SELECT c.id, c.code, c.name, COUNT(i.id) as item_count
		FROM categories c
		LEFT JOIN items i ON c.id = i.category_id
		WHERE c.id = ?
		GROUP BY c.id, c.code, c.name
	`, id)
	if err != nil {
		http.Error(w, "Failed to retrieve category", http.StatusInternalServerError)
		return
	}

	setToastTrigger(w, "success", "Category updated successfully!")
	app.Render(w, "category_row.html", category)
}

// CategoryRowHandler renders a single category row
func (app *App) CategoryRowHandler(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid category ID", http.StatusBadRequest)
		return
	}

	var category models.Category
	err = db.DB.Get(&category, `
		SELECT c.id, c.code, c.name, COUNT(i.id) as item_count
		FROM categories c
		LEFT JOIN items i ON c.id = i.category_id
		WHERE c.id = ?
		GROUP BY c.id, c.code, c.name
	`, id)
	if err != nil {
		http.Error(w, "Category not found", http.StatusNotFound)
		return
	}

	app.Render(w, "category_row.html", category)
}

// DeleteCategoryHandler deletes a category
func (app *App) DeleteCategoryHandler(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid category ID", http.StatusBadRequest)
		return
	}

	_, err = db.DB.Exec("DELETE FROM categories WHERE id = ?", id)
	if err != nil {
		w.Header().Set("HX-Trigger", `{"show-toast": {"type": "error", "message": "Cannot delete category. It is in use by one or more items."}}`)
		w.WriteHeader(http.StatusConflict)
		return
	}

	w.Header().Set("HX-Trigger", `{"show-toast": {"type": "success", "message": "Category deleted successfully!"}}`)
	w.WriteHeader(http.StatusOK)
}

// ItemsHandler lists all items with search, filter, and sort
func (app *App) ItemsHandler(w http.ResponseWriter, r *http.Request) {
	search := r.URL.Query().Get("search")
	brandIDFilterStr := r.URL.Query().Get("brand_id_filter")
	categoryIDFilterStr := r.URL.Query().Get("category_id_filter")
	sort := r.URL.Query().Get("sort") // code_asc, code_desc, description_asc, description_desc

	brandIDFilter, _ := strconv.Atoi(brandIDFilterStr)
	categoryIDFilter, _ := strconv.Atoi(categoryIDFilterStr)

	query := `
		SELECT i.id, i.code, i.description, i.default_uom, i.model, i.brand_id, i.category_id, i.variation, i.remarks,
		       COALESCE(i.edited_by, '') as edited_by, i.edited_at,
		       COALESCE(b.name, '') as brand_name, COALESCE(c.name, '') as category_name
		FROM items i
		LEFT JOIN brands b ON i.brand_id = b.id
		LEFT JOIN categories c ON i.category_id = c.id
	`
	var args []interface{}
	var whereClauses []string

	if search != "" {
		whereClauses = append(whereClauses, "(LOWER(i.code) LIKE LOWER(?) OR LOWER(i.description) LIKE LOWER(?) OR LOWER(i.model) LIKE LOWER(?))")
		args = append(args, "%"+search+"%", "%"+search+"%", "%"+search+"%")
	}

	if brandIDFilter > 0 {
		whereClauses = append(whereClauses, "i.brand_id = ?")
		args = append(args, brandIDFilter)
	}

	if categoryIDFilter > 0 {
		whereClauses = append(whereClauses, "i.category_id = ?")
		args = append(args, categoryIDFilter)
	}

	if len(whereClauses) > 0 {
		query += " WHERE " + strings.Join(whereClauses, " AND ")
	}

	limit := GetLimitParam(r)

	switch sort {
	case "code_desc":
		query += " ORDER BY i.code DESC"
	case "description_asc":
		query += " ORDER BY i.description ASC"
	case "description_desc":
		query += " ORDER BY i.description DESC"
	default: // code_asc or empty
		query += " ORDER BY i.code ASC"
	}

	query += " LIMIT ?"
	selectArgs := append(args, limit)

	var items []models.ItemWithRelations
	err := db.DB.Select(&items, query, selectArgs...)
	if err != nil {
		http.Error(w, "Failed to load items", http.StatusInternalServerError)
		return
	}

	if r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-Target") != "main-content" {
		data := struct {
			Items []models.ItemWithRelations
		}{
			Items: items,
		}
		app.Render(w, "items_results.html", data)
	} else {
		var brands []models.Brand
		_ = db.DB.Select(&brands, "SELECT * FROM brands ORDER BY name ASC")

		var categories []models.Category
		_ = db.DB.Select(&categories, "SELECT * FROM categories ORDER BY name ASC")

		var uoms []models.Uom
		_ = db.DB.Select(&uoms, "SELECT id, code FROM uoms ORDER BY code ASC")

		data := struct {
			Items      []models.ItemWithRelations
			Brands     []models.Brand
			Categories []models.Category
			Uoms       []models.Uom
		}{
			Items:      items,
			Brands:     brands,
			Categories: categories,
			Uoms:       uoms,
		}
		app.RenderPage(w, r, "items.html", data)
	}
}

// AddItemHandler adds a new item
func (app *App) AddItemHandler(w http.ResponseWriter, r *http.Request) {
	code := r.FormValue("code")
	description := r.FormValue("description")
	model := r.FormValue("model")
	defaultUom := r.FormValue("default_uom")
	brandIDStr := r.FormValue("brand_id")
	categoryIDStr := r.FormValue("category_id")
	variation := r.FormValue("variation")

	brandIDVal, _ := strconv.Atoi(brandIDStr)
	if brandIDVal < 0 {
		brandIDVal = 0
	}
	categoryIDVal, _ := strconv.Atoi(categoryIDStr)
	if categoryIDVal < 0 {
		categoryIDVal = 0
	}

	domItem, err := domain.NewItem(0, code, description, defaultUom, model, brandIDVal, categoryIDVal, variation, "")
	if err != nil {
		setToastTrigger(w, "error", "Code, Description and Default UOM are required.")
		http.Error(w, "Missing required fields", http.StatusBadRequest)
		return
	}

	var brandID interface{}
	if domItem.BrandID > 0 {
		brandID = domItem.BrandID
	}

	var categoryID interface{}
	if domItem.CategoryID > 0 {
		categoryID = domItem.CategoryID
	}

	editor := resolveEditorUsername(r)

	var newID int
	err = db.DB.QueryRow(`
		INSERT INTO items (code, description, model, brand_id, category_id, default_uom, variation, remarks, edited_by, edited_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, '', ?, CURRENT_TIMESTAMP)
		RETURNING id
	`, domItem.Code, domItem.Description, domItem.Model, brandID, categoryID, domItem.DefaultUOM, domItem.Variation, editor).Scan(&newID)
	if err != nil {
		setToastTrigger(w, "error", "Failed to add item. Code might already be in use.")
		if isUniqueViolationErr(err) {
			http.Error(w, "Item code already in use", http.StatusConflict)
		} else {
			http.Error(w, "Failed to insert item", http.StatusInternalServerError)
		}
		return
	}

	app.LogActivity(r, "CREATE_ITEM", "Item", strconv.Itoa(newID), fmt.Sprintf("Created item %s (%s)", domItem.Code, domItem.Description))

	setToastTrigger(w, "success", "Item added successfully!", "item-added")
	w.WriteHeader(http.StatusOK)
}

func resolveEditorUsername(r *http.Request) string {
	if r != nil {
		if ctxUser := GetCurrentUser(r); ctxUser != nil && strings.TrimSpace(ctxUser.User.Username) != "" {
			return ctxUser.User.Username
		}
	}
	return "System"
}

func derefStringPtr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func derefIntPtr(v *int) int {
	if v == nil {
		return 0
	}
	return *v
}

func fetchItemHistory(itemID int) []models.ItemHistoryEvent {
	var events []models.ItemHistoryEvent

	// 1. PL (Receiving Logs)
	var recRows []struct {
		Date      time.Time `db:"date"`
		PLNo      string    `db:"pl_no"`
		Supplier  string    `db:"supplier"`
		Qty       float64   `db:"qty"`
		UOM       string    `db:"uom"`
		Cost      float64   `db:"cost"`
		TotalCost float64   `db:"total_cost"`
		Remarks   string    `db:"remarks"`
	}
	_ = db.DB.Select(&recRows, `
		SELECT date, COALESCE(pl_no, '') as pl_no, COALESCE(supplier, '') as supplier,
		       qty, COALESCE(uom, '') as uom, cost, total_cost, COALESCE(remarks, '') as remarks
		FROM receiving_logs
		WHERE item_id = ?
		ORDER BY date DESC, id DESC
		LIMIT 50
	`, itemID)
	for _, r := range recRows {
		ref := "PL"
		if strings.TrimSpace(r.PLNo) != "" {
			ref = "PL #" + strings.TrimSpace(r.PLNo)
		}
		events = append(events, models.ItemHistoryEvent{
			EventType:     "PL",
			EventKey:      "pl",
			Timestamp:     r.Date,
			DateDisplay:   r.Date.Format("2006-01-02"),
			Reference:     ref,
			PartyOrUser:   r.Supplier,
			QtyDisplay:    fmt.Sprintf("+%.2f %s", r.Qty, r.UOM),
			AmountDisplay: fmt.Sprintf("Cost %.2f (Total %.2f)", r.Cost, r.TotalCost),
			Details:       r.Remarks,
		})
	}

	// 2. Sold in (Sales Details)
	var saleRows []struct {
		DocDate      time.Time `db:"doc_date"`
		DocType      string    `db:"doc_type"`
		DocNumber    string    `db:"doc_number"`
		DocStatus    string    `db:"doc_status"`
		CustomerName string    `db:"customer_name"`
		Qty          float64   `db:"qty"`
		UOM          string    `db:"uom"`
		Price        float64   `db:"price"`
		TotalSales   float64   `db:"total_sales"`
		RefPL        string    `db:"ref_pl"`
		Remarks      string    `db:"remarks"`
	}
	_ = db.DB.Select(&saleRows, `
		SELECT doc_date, COALESCE(doc_type, 'SI') as doc_type, COALESCE(doc_number, '') as doc_number,
		       COALESCE(doc_status, '') as doc_status, COALESCE(customer_name, '') as customer_name,
		       qty, COALESCE(uom, '') as uom, price, total_sales, COALESCE(ref_pl, '') as ref_pl, COALESCE(remarks, '') as remarks
		FROM sales_details
		WHERE item_id = ?
		ORDER BY doc_date DESC, id DESC
		LIMIT 50
	`, itemID)
	for _, s := range saleRows {
		ref := strings.TrimSpace(s.DocType + " #" + s.DocNumber)
		if s.DocNumber == "" {
			ref = s.DocType
		}
		var detailParts []string
		if s.DocStatus != "" {
			detailParts = append(detailParts, s.DocStatus)
		}
		if s.RefPL != "" {
			detailParts = append(detailParts, "Ref PL: "+s.RefPL)
		}
		if s.Remarks != "" {
			detailParts = append(detailParts, s.Remarks)
		}
		events = append(events, models.ItemHistoryEvent{
			EventType:     "Sold in",
			EventKey:      "sold",
			Timestamp:     s.DocDate,
			DateDisplay:   s.DocDate.Format("2006-01-02"),
			Reference:     ref,
			PartyOrUser:   s.CustomerName,
			QtyDisplay:    fmt.Sprintf("-%.2f %s", s.Qty, s.UOM),
			AmountDisplay: fmt.Sprintf("%.2f (Total %.2f)", s.Price, s.TotalSales),
			Details:       strings.Join(detailParts, " • "),
		})
	}

	// 3. Adjusted (Inventory Adjustments)
	var adjRows []struct {
		Date          time.Time `db:"date"`
		AdjustmentID  *int      `db:"adjustment_id"`
		UOM           string    `db:"uom"`
		AdjustmentQty float64   `db:"adjustment_qty"`
		Cost          float64   `db:"cost"`
		Remarks       string    `db:"remarks"`
	}
	_ = db.DB.Select(&adjRows, `
		SELECT date, adjustment_id, COALESCE(uom, '') as uom, adjustment_qty, cost, COALESCE(remarks, '') as remarks
		FROM inventory_adjustments
		WHERE item_id = ?
		ORDER BY date DESC, id DESC
		LIMIT 50
	`, itemID)
	for _, a := range adjRows {
		ref := "Stock Adj"
		if a.AdjustmentID != nil && *a.AdjustmentID > 0 {
			ref = fmt.Sprintf("Adj #%d", *a.AdjustmentID)
		}
		sign := ""
		if a.AdjustmentQty > 0 {
			sign = "+"
		}
		events = append(events, models.ItemHistoryEvent{
			EventType:     "Adjusted",
			EventKey:      "adjusted",
			Timestamp:     a.Date,
			DateDisplay:   a.Date.Format("2006-01-02"),
			Reference:     ref,
			PartyOrUser:   "Inventory",
			QtyDisplay:    fmt.Sprintf("%s%.2f %s", sign, a.AdjustmentQty, a.UOM),
			AmountDisplay: fmt.Sprintf("Cost %.2f", a.Cost),
			Details:       a.Remarks,
		})
	}

	// 4. Edited in (Activity Logs)
	var editRows []struct {
		CreatedAt time.Time `db:"created_at"`
		Username  string    `db:"username"`
		Action    string    `db:"action"`
		Details   string    `db:"details"`
	}
	_ = db.DB.Select(&editRows, `
		SELECT created_at, COALESCE(username, '') as username, COALESCE(action, '') as action, COALESCE(details, '') as details
		FROM activity_logs
		WHERE entity_type = 'Item' AND entity_id = ?
		ORDER BY created_at DESC, id DESC
		LIMIT 50
	`, strconv.Itoa(itemID))
	for _, e := range editRows {
		ref := "Item Edited"
		if e.Action == "CREATE_ITEM" {
			ref = "Item Created"
		}
		events = append(events, models.ItemHistoryEvent{
			EventType:     "Edited in",
			EventKey:      "edited",
			Timestamp:     e.CreatedAt,
			DateDisplay:   e.CreatedAt.Format("2006-01-02 15:04"),
			Reference:     ref,
			PartyOrUser:   e.Username,
			QtyDisplay:    "—",
			AmountDisplay: "—",
			Details:       e.Details,
		})
	}

	sort.SliceStable(events, func(i, j int) bool {
		return events[i].Timestamp.After(events[j].Timestamp)
	})

	return events
}

// EditItemFormHandler renders the edit modal content and unified history stream for an item
func (app *App) EditItemFormHandler(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid item ID", http.StatusBadRequest)
		return
	}

	var item models.Item
	err = db.DB.Get(&item, `
		SELECT id, code, description, default_uom, model, brand_id, category_id, variation, remarks,
		       COALESCE(edited_by, '') as edited_by, edited_at
		FROM items WHERE id = ?
	`, id)
	if err != nil {
		http.Error(w, "Item not found", http.StatusNotFound)
		return
	}

	var brands []models.Brand
	_ = db.DB.Select(&brands, "SELECT * FROM brands ORDER BY name ASC")

	var categories []models.Category
	_ = db.DB.Select(&categories, "SELECT * FROM categories ORDER BY name ASC")

	var uoms []models.Uom
	_ = db.DB.Select(&uoms, "SELECT id, code FROM uoms ORDER BY code ASC")

	editedAtDisplay := "—"
	if item.EditedAt != nil && !item.EditedAt.IsZero() {
		editedAtDisplay = item.EditedAt.Format("2006-01-02 15:04")
	}

	data := struct {
		Item            models.Item
		Brands          []models.Brand
		Categories      []models.Category
		Uoms            []models.Uom
		History         []models.ItemHistoryEvent
		EditedAtDisplay string
	}{
		Item:            item,
		Brands:          brands,
		Categories:      categories,
		Uoms:            uoms,
		History:         fetchItemHistory(id),
		EditedAtDisplay: editedAtDisplay,
	}

	app.Render(w, "item_edit_modal.html", data)
}

// UpdateItemHandler updates an item and records audit metadata
func (app *App) UpdateItemHandler(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid item ID", http.StatusBadRequest)
		return
	}

	var existing models.Item
	err = db.DB.Get(&existing, "SELECT id, code, description, default_uom, model, brand_id, category_id, variation, remarks FROM items WHERE id = ?", id)
	if err != nil {
		http.Error(w, "Item not found", http.StatusNotFound)
		return
	}

	code := r.FormValue("code")
	description := r.FormValue("description")
	model := r.FormValue("model")
	defaultUom := r.FormValue("default_uom")
	brandIDStr := r.FormValue("brand_id")
	categoryIDStr := r.FormValue("category_id")
	variation := r.FormValue("variation")
	remarks := r.FormValue("remarks")

	brandIDVal, _ := strconv.Atoi(brandIDStr)
	if brandIDVal < 0 {
		brandIDVal = 0
	}
	categoryIDVal, _ := strconv.Atoi(categoryIDStr)
	if categoryIDVal < 0 {
		categoryIDVal = 0
	}

	domItem, err := domain.NewItem(id, code, description, defaultUom, model, brandIDVal, categoryIDVal, variation, remarks)
	if err != nil {
		setToastTrigger(w, "error", "Code, Description and Default UOM are required.")
		http.Error(w, "Missing required fields", http.StatusBadRequest)
		return
	}

	var brandID interface{}
	if domItem.BrandID > 0 {
		brandID = domItem.BrandID
	}

	var categoryID interface{}
	if domItem.CategoryID > 0 {
		categoryID = domItem.CategoryID
	}

	editor := resolveEditorUsername(r)

	_, err = db.DB.Exec(`
		UPDATE items
		SET code = ?, description = ?, model = ?, brand_id = ?, category_id = ?, default_uom = ?, variation = ?, remarks = ?, edited_by = ?, edited_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, domItem.Code, domItem.Description, domItem.Model, brandID, categoryID, domItem.DefaultUOM, domItem.Variation, domItem.Remarks, editor, id)
	if err != nil {
		setToastTrigger(w, "error", "Failed to update item. Code might already be in use.")
		if isUniqueViolationErr(err) {
			http.Error(w, "Item code already in use", http.StatusConflict)
		} else {
			http.Error(w, "Failed to update item", http.StatusInternalServerError)
		}
		return
	}

	oldDomain := domain.Item{
		ID:          existing.ID,
		Code:        existing.Code,
		Description: existing.Description,
		DefaultUOM:  existing.DefaultUOM,
		Model:       derefStringPtr(existing.Model),
		BrandID:     derefIntPtr(existing.BrandID),
		CategoryID:  derefIntPtr(existing.CategoryID),
		Variation:   derefStringPtr(existing.Variation),
		Remarks:     derefStringPtr(existing.Remarks),
	}
	app.LogActivity(r, "UPDATE_ITEM", "Item", strconv.Itoa(id), domain.SummarizeItemChanges(oldDomain, domItem))

	var item models.ItemWithRelations
	err = db.DB.Get(&item, `
		SELECT i.id, i.code, i.description, i.default_uom, i.model, i.brand_id, i.category_id, i.variation, i.remarks,
		       COALESCE(i.edited_by, '') as edited_by, i.edited_at,
		       COALESCE(b.name, '') as brand_name, COALESCE(c.name, '') as category_name
		FROM items i
		LEFT JOIN brands b ON i.brand_id = b.id
		LEFT JOIN categories c ON i.category_id = c.id
		WHERE i.id = ?
	`, id)
	if err != nil {
		http.Error(w, "Failed to retrieve item", http.StatusInternalServerError)
		return
	}

	setToastTrigger(w, "success", "Item updated successfully!", "close-edit-item-modal")
	app.Render(w, "item_row.html", item)
}

// ItemRowHandler renders a single item row
func (app *App) ItemRowHandler(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid item ID", http.StatusBadRequest)
		return
	}

	var item models.ItemWithRelations
	err = db.DB.Get(&item, `
		SELECT i.id, i.code, i.description, i.default_uom, i.model, i.brand_id, i.category_id, i.variation, i.remarks,
		       COALESCE(i.edited_by, '') as edited_by, i.edited_at,
		       COALESCE(b.name, '') as brand_name, COALESCE(c.name, '') as category_name
		FROM items i
		LEFT JOIN brands b ON i.brand_id = b.id
		LEFT JOIN categories c ON i.category_id = c.id
		WHERE i.id = ?
	`, id)
	if err != nil {
		http.Error(w, "Item not found", http.StatusNotFound)
		return
	}

	app.Render(w, "item_row.html", item)
}

// DeleteItemHandler deletes an item
func (app *App) DeleteItemHandler(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid item ID", http.StatusBadRequest)
		return
	}

	_, err = db.DB.Exec("DELETE FROM items WHERE id = ?", id)
	if err != nil {
		w.Header().Set("HX-Trigger", `{"show-toast": {"type": "error", "message": "Cannot delete item. It is referenced by stock logs or sales details."}}`)
		w.WriteHeader(http.StatusConflict)
		return
	}

	app.LogActivity(r, "DELETE_ITEM", "Item", idStr, "Deleted item ID "+idStr)
	w.Header().Set("HX-Trigger", `{"show-toast": {"type": "success", "message": "Item deleted successfully!"}}`)
	w.WriteHeader(http.StatusOK)
}

// NewBrandPageHandler redirects to brands list page
func (app *App) NewBrandPageHandler(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/brands", http.StatusSeeOther)
}

// NewCategoryPageHandler redirects to categories list page
func (app *App) NewCategoryPageHandler(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/categories", http.StatusSeeOther)
}

// NewItemPageHandler redirects to items list page
func (app *App) NewItemPageHandler(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/items", http.StatusSeeOther)
}

// SelectBrandsHandler renders the updated brand select fragment
func (app *App) SelectBrandsHandler(w http.ResponseWriter, r *http.Request) {
	var brands []models.Brand
	err := db.DB.Select(&brands, "SELECT id, code, name FROM brands ORDER BY code ASC")
	if err != nil {
		http.Error(w, "Failed to load brands", http.StatusInternalServerError)
		return
	}
	app.Render(w, "brand_select.html", brands)
}

// SelectCategoriesHandler renders the updated category select fragment
func (app *App) SelectCategoriesHandler(w http.ResponseWriter, r *http.Request) {
	var categories []models.Category
	err := db.DB.Select(&categories, "SELECT id, code, name FROM categories ORDER BY code ASC")
	if err != nil {
		http.Error(w, "Failed to load categories", http.StatusInternalServerError)
		return
	}
	app.Render(w, "category_select.html", categories)
}

// SelectItemsHandler renders the updated item select fragment
func (app *App) SelectItemsHandler(w http.ResponseWriter, r *http.Request) {
	var items []models.Item
	err := db.DB.Select(&items, "SELECT id, code, description, default_uom FROM items ORDER BY description ASC LIMIT 50")
	if err != nil {
		http.Error(w, "Failed to load items", http.StatusInternalServerError)
		return
	}
	app.Render(w, "item_select.html", items)
}

// SearchItemsHandler handles debounced item searching with result limits and multi-keyword matching
func (app *App) SearchItemsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	limitStr := r.URL.Query().Get("limit")
	limit := 50
	if limitStr == "all" {
		limit = 50
	} else if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
		limit = l
	}
	if limit > 50 {
		limit = 50
	}

	var items []models.Item
	var err error

	if q != "" {
		words := strings.Fields(q)
		var clauses []string
		var args []interface{}
		for _, w := range words {
			term := "%" + w + "%"
			clauses = append(clauses, "(LOWER(i.code) LIKE LOWER(?) OR LOWER(i.description) LIKE LOWER(?) OR LOWER(i.model) LIKE LOWER(?) OR LOWER(i.variation) LIKE LOWER(?) OR i.brand_id IN (SELECT id FROM brands WHERE LOWER(name) LIKE LOWER(?)) OR i.category_id IN (SELECT id FROM categories WHERE LOWER(name) LIKE LOWER(?)))")
			args = append(args, term, term, term, term, term, term)
		}
		prefixTerm := q + "%"
		query := "SELECT i.id, i.code, i.description, i.default_uom, i.model FROM items i WHERE " + strings.Join(clauses, " AND ") + " ORDER BY (LOWER(i.code) = LOWER(?)) DESC, (LOWER(i.code) LIKE LOWER(?)) DESC, (LOWER(i.description) LIKE LOWER(?)) DESC, i.description ASC LIMIT ?"
		args = append(args, q, prefixTerm, prefixTerm, limit)
		err = db.DB.Select(&items, query, args...)
	} else {
		query := "SELECT i.id, i.code, i.description, i.default_uom, i.model FROM items i ORDER BY i.description ASC LIMIT ?"
		err = db.DB.Select(&items, query, limit)
	}

	if err != nil {
		http.Error(w, "Failed to search items", http.StatusInternalServerError)
		return
	}

	if strings.Contains(r.Header.Get("Accept"), "application/json") || r.URL.Query().Get("format") == "json" {
		type itemJSON struct {
			ID          int    `json:"id"`
			Code        string `json:"code"`
			Description string `json:"description"`
			DefaultUOM  string `json:"default_uom"`
		}
		out := make([]itemJSON, 0, len(items))
		for _, it := range items {
			out = append(out, itemJSON{it.ID, it.Code, it.Description, it.DefaultUOM})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	for _, item := range items {
		escCode := template.HTMLEscapeString(item.Code)
		escDesc := template.HTMLEscapeString(item.Description)
		escUOM := template.HTMLEscapeString(item.DefaultUOM)
		fmt.Fprintf(w, `<div class="dropdown-item" data-id="%d" data-code="%s" data-description="%s" data-uom="%s" onmousedown="selectDropdownItem(this)"><span class="dropdown-item-main">%s</span><span class="dropdown-item-meta"><span class="dd-item-code">%s</span><span class="dd-item-uom">%s</span></span></div>`,
			item.ID, escCode, escDesc, escUOM, escDesc, escCode, escUOM)
	}
}
