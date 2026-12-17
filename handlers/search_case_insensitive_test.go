package handlers

import (
	"encoding/json"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"rav/db"
)

func parseSearchTestTemplates() map[string]*template.Template {
	templates := make(map[string]*template.Template)
	funcMap := TemplateFuncMap()

	parseFrag := func(name string, extras ...string) {
		files := append([]string{"../templates/" + name}, extras...)
		templates[name] = template.Must(template.New(name).Funcs(funcMap).ParseFiles(files...))
	}

	parseFrag("brands_results.html", "../templates/brand_rows.html", "../templates/brand_row.html")
	parseFrag("categories_results.html", "../templates/category_rows.html", "../templates/category_row.html")
	parseFrag("items_results.html", "../templates/item_rows.html", "../templates/item_row.html")
	parseFrag("customers_results.html", "../templates/customer_rows.html", "../templates/customer_row.html")
	parseFrag("inventory_stock_results.html", "../templates/inventory_stock_rows.html")
	parseFrag("uom_settings_results.html", "../templates/uom_setting_rows.html", "../templates/uom_setting_row.html")
	parseFrag("activity_logs_results.html")

	return templates
}

func TestSearchableDropdowns_CaseInsensitive(t *testing.T) {
	setupIsolatedTestDB(t)

	if _, err := db.DB.Exec("INSERT INTO uoms (code) VALUES ('PCS') ON CONFLICT DO NOTHING"); err != nil {
		t.Fatalf("seed uom: %v", err)
	}
	if _, err := db.DB.Exec("INSERT INTO brands (code, name) VALUES ('BRD-ACME', 'Acme Industrial') ON CONFLICT DO NOTHING"); err != nil {
		t.Fatalf("seed brand: %v", err)
	}
	if _, err := db.DB.Exec("INSERT INTO categories (code, name) VALUES ('CAT-FLT', 'Heavy Filters') ON CONFLICT DO NOTHING"); err != nil {
		t.Fatalf("seed category: %v", err)
	}
	var brandID, catID int
	_ = db.DB.Get(&brandID, "SELECT id FROM brands WHERE code = 'BRD-ACME'")
	_ = db.DB.Get(&catID, "SELECT id FROM categories WHERE code = 'CAT-FLT'")

	if _, err := db.DB.Exec(
		`INSERT INTO items (code, description, default_uom, brand_id, category_id, model, variation)
		 VALUES ('ITM-MIX-01', 'Oil Filter Heavy Duty', 'PCS', ?, ?, 'ModX-99', 'Blue-XL')`,
		brandID, catID,
	); err != nil {
		t.Fatalf("seed item: %v", err)
	}

	if _, err := db.DB.Exec(
		`INSERT INTO customers (code, name, tin_no, address, contact_person)
		 VALUES ('CUST-01', 'Alpha Builders Corp', '123-456-789', 'Manila', 'Juan Dela Cruz')`,
	); err != nil {
		t.Fatalf("seed customer: %v", err)
	}

	app := &App{}

	// Item searchable dropdown: test lowercase, uppercase, brand, category, model, variation
	for _, q := range []string{"itm-mix-01", "OIL FILTER", "modx-99", "blue-xl", "acme", "heavy filters"} {
		req := httptest.NewRequest(http.MethodGet, "/items/search?format=json&q="+strings.ReplaceAll(q, " ", "%20"), nil)
		rec := httptest.NewRecorder()
		app.SearchItemsHandler(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("SearchItemsHandler(%q) status = %d, want 200", q, rec.Code)
		}
		var out []struct {
			Code string `json:"code"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("SearchItemsHandler(%q) invalid json: %v", q, err)
		}
		if len(out) != 1 || out[0].Code != "ITM-MIX-01" {
			t.Fatalf("SearchItemsHandler(%q) = %+v, want ITM-MIX-01", q, out)
		}
	}

	// Customer searchable dropdown: test lowercase & uppercase
	for _, q := range []string{"cust-01", "alpha builders", "JUAN DELA CRUZ"} {
		req := httptest.NewRequest(http.MethodGet, "/customers/search?format=json&q="+strings.ReplaceAll(q, " ", "%20"), nil)
		rec := httptest.NewRecorder()
		app.SearchCustomersHandler(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("SearchCustomersHandler(%q) status = %d, want 200", q, rec.Code)
		}
		var out []struct {
			Code string `json:"code"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("SearchCustomersHandler(%q) invalid json: %v", q, err)
		}
		if len(out) != 1 || out[0].Code != "CUST-01" {
			t.Fatalf("SearchCustomersHandler(%q) = %+v, want CUST-01", q, out)
		}
	}
}

func TestListFilters_CaseInsensitive(t *testing.T) {
	setupIsolatedTestDB(t)

	if _, err := db.DB.Exec("INSERT INTO uoms (code) VALUES ('PCS'), ('BOX') ON CONFLICT DO NOTHING"); err != nil {
		t.Fatalf("seed uoms: %v", err)
	}
	if _, err := db.DB.Exec("INSERT INTO brands (code, name) VALUES ('BRD-1', 'Makita Tools') ON CONFLICT DO NOTHING"); err != nil {
		t.Fatalf("seed brand: %v", err)
	}
	if _, err := db.DB.Exec("INSERT INTO categories (code, name) VALUES ('CAT-1', 'Power Drills') ON CONFLICT DO NOTHING"); err != nil {
		t.Fatalf("seed category: %v", err)
	}
	if _, err := db.DB.Exec("INSERT INTO items (code, description, default_uom, model) VALUES ('ITM-FLT-1', 'Cordless Drill Pro', 'PCS', 'DHP482') ON CONFLICT DO NOTHING"); err != nil {
		t.Fatalf("seed item: %v", err)
	}
	var itemID int
	_ = db.DB.Get(&itemID, "SELECT id FROM items WHERE code = 'ITM-FLT-1'")
	if _, err := db.DB.Exec("INSERT INTO uom_settings (item_id, muom, conversion_factor) VALUES (?, 'BOX', 12)", itemID); err != nil {
		t.Fatalf("seed uom_settings: %v", err)
	}
	if _, err := db.DB.Exec("INSERT INTO customers (code, name) VALUES ('C-100', 'Metro Hardware') ON CONFLICT DO NOTHING"); err != nil {
		t.Fatalf("seed customer: %v", err)
	}
	if _, err := db.DB.Exec("INSERT INTO activity_logs (username, action, entity_type, entity_id, details) VALUES ('AdminUser', 'CREATE', 'item', 'ITM-FLT-1', 'Created Cordless Drill')"); err != nil {
		t.Fatalf("seed activity_log: %v", err)
	}

	app := &App{Templates: parseSearchTestTemplates()}

	cases := []struct {
		name    string
		url     string
		target  string
		handler http.HandlerFunc
		want    string
	}{
		{"brands", "/brands?search=makita", "brands-table-body", app.BrandsHandler, "Makita Tools"},
		{"categories", "/categories?search=POWER+DRILLS", "categories-table-body", app.CategoriesHandler, "Power Drills"},
		{"items", "/items?search=dhp482", "items-table-body", app.ItemsHandler, "Cordless Drill Pro"},
		{"customers", "/customers?search=metro+hardware", "customers-table-body", app.CustomersHandler, "Metro Hardware"},
		{"inventory", "/inventory?search=cordless", "inventory-table-body", app.InventoryHandler, "Cordless Drill Pro"},
		{"uoms", "/uoms?search=box", "uoms-table-body", app.UomSettingsHandler, "Cordless Drill Pro"},
		{"activity_logs", "/activity-logs?search=adminuser&fragment=true", "activity-logs-results", app.ActivityLogsHandler, "Created Cordless Drill"},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, tc.url, nil)
		req.Header.Set("HX-Request", "true")
		req.Header.Set("HX-Target", tc.target)
		rec := httptest.NewRecorder()
		tc.handler(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status = %d, want 200. body=%s", tc.name, rec.Code, rec.Body.String())
			continue
		}
		if !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("%s: response did not contain %q. body=%s", tc.name, tc.want, rec.Body.String())
		}
	}
}
