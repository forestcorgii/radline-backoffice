package handlers

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"rav/db"
	"rav/models"
)

func parseSupplierTemplatesForTest() map[string]*template.Template {
	templates := make(map[string]*template.Template)
	funcMap := TemplateFuncMap()

	pages := []string{"suppliers.html"}
	for _, page := range pages {
		t := template.New(page).Funcs(funcMap)
		files := []string{
			"../templates/base.html", "../templates/" + page,
			"../templates/suppliers_results.html", "../templates/supplier_rows.html",
			"../templates/supplier_row.html", "../templates/supplier_edit_row.html",
		}
		t = template.Must(t.ParseFiles(files...))
		templates[page] = t
	}

	fragments := []string{"suppliers_results.html", "supplier_rows.html", "supplier_row.html", "supplier_edit_row.html", "supplier_select.html"}
	for _, frag := range fragments {
		t := template.New(frag).Funcs(funcMap)
		files := []string{"../templates/" + frag}
		if frag == "suppliers_results.html" {
			files = append(files, "../templates/supplier_rows.html", "../templates/supplier_row.html")
		} else if frag == "supplier_rows.html" {
			files = append(files, "../templates/supplier_row.html")
		}
		t = template.Must(t.ParseFiles(files...))
		templates[frag] = t
	}

	return templates
}

func setupTestSupplierDB(t *testing.T) *App {
	t.Helper()
	testDB := fmt.Sprintf("file:test_suppliers_%d?mode=memory&cache=shared", time.Now().UnixNano())
	if err := db.InitDB(testDB); err != nil {
		t.Fatalf("failed to init in-memory db: %v", err)
	}
	_ = db.EnsureSuppliersTable()
	tmpl := parseSupplierTemplatesForTest()
	return &App{Templates: tmpl}
}

func TestSupplierHandlers(t *testing.T) {
	app := setupTestSupplierDB(t)

	// 1. Seeded defaults present
	t.Run("seeded default suppliers exist", func(t *testing.T) {
		codes := GetActiveSupplierCodes()
		if len(codes) < 3 || codes[0] != "ASCD" || codes[1] != "RENOWN" || codes[2] != "OTHER" {
			t.Fatalf("expected seeded defaults [ASCD RENOWN OTHER], got %v", codes)
		}
	})

	// 2. AddSupplierHandler (explicit & auto-generated code + duplicate check)
	t.Run("POST /suppliers/add creates a supplier", func(t *testing.T) {
		form := url.Values{}
		form.Set("code", "TESTSUP")
		form.Set("name", "Test Supplier Corp")
		form.Set("tin_no", "111-222-333-000")
		form.Set("address", "456 Hardware Ave, Cebu")
		form.Set("contact_person", "Pedro Reyes")
		form.Set("phone", "0917-555-6666")
		form.Set("email", "pedro@testsup.ph")
		form.Set("payment_terms", "Net 15 Days")
		form.Set("notes", "Fast delivery")

		req := httptest.NewRequest("POST", "/suppliers/add", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()

		app.AddSupplierHandler(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d: %s", w.Code, w.Body.String())
		}

		var sup models.Supplier
		if err := db.DB.Get(&sup, "SELECT * FROM suppliers WHERE code = 'TESTSUP'"); err != nil {
			t.Fatalf("expected supplier in db: %v", err)
		}
		if sup.Name != "Test Supplier Corp" || sup.PaymentTerms != "Net 15 Days" {
			t.Errorf("unexpected supplier data: %+v", sup)
		}
	})

	t.Run("POST /suppliers/add rejects duplicate code", func(t *testing.T) {
		form := url.Values{}
		form.Set("code", "TESTSUP")
		form.Set("name", "Duplicate Code Supplier")

		req := httptest.NewRequest("POST", "/suppliers/add", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()

		app.AddSupplierHandler(w, req)
		if w.Code != http.StatusConflict {
			t.Fatalf("expected 409 Conflict, got %d", w.Code)
		}
	})

	// 3. List & Search
	t.Run("GET /suppliers renders list and supports search", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/suppliers?search=Test+Supplier", nil)
		req.Header.Set("HX-Request", "true")
		req.Header.Set("HX-Target", "suppliers-results")
		w := httptest.NewRecorder()

		app.SuppliersHandler(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d", w.Code)
		}
		body := w.Body.String()
		if !strings.Contains(body, "TESTSUP") || !strings.Contains(body, "Test Supplier Corp") {
			t.Errorf("expected TESTSUP in response body, got: %s", body)
		}
	})

	// 4. SelectSuppliersHandler
	t.Run("GET /suppliers/select returns option tags", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/suppliers/select", nil)
		w := httptest.NewRecorder()

		app.SelectSuppliersHandler(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d", w.Code)
		}
		if !strings.Contains(w.Body.String(), `<option value="TESTSUP">TESTSUP</option>`) {
			t.Errorf("expected TESTSUP option, got: %s", w.Body.String())
		}
	})

	// 5. UpdateSupplierHandler cascades code rename to receiving_logs & sales_details
	t.Run("POST /suppliers/edit/{id} updates supplier and cascades code rename", func(t *testing.T) {
		var supID int
		if err := db.DB.Get(&supID, "SELECT id FROM suppliers WHERE code = 'TESTSUP'"); err != nil {
			t.Fatalf("failed to fetch TESTSUP id: %v", err)
		}

		// Seed an item + receiving log + sales detail referencing TESTSUP
		var itemID int
		if err := db.DB.QueryRow("INSERT INTO items (code, description, default_uom) VALUES ('SUP-ITM-1', 'Test Bolt', 'PCS') RETURNING id").Scan(&itemID); err != nil {
			t.Fatalf("failed to insert item: %v", err)
		}
		if _, err := db.DB.Exec("INSERT INTO receiving_logs (supplier, date, item_id, qty, uom, cost, total_cost) VALUES ('TESTSUP', '2026-01-01', ?, 10, 'PCS', 50, 500)", itemID); err != nil {
			t.Fatalf("failed to insert receiving_log: %v", err)
		}
		if _, err := db.DB.Exec("INSERT INTO sales_details (doc_type, doc_status, doc_date, doc_number, supplier, item_id, qty, uom, price, total_sales, cost, total_cost, profit) VALUES ('SI', 'Posted', '2026-01-02', 'SI-SUP-1', 'TESTSUP', ?, 2, 'PCS', 80, 160, 50, 100, 60)", itemID); err != nil {
			t.Fatalf("failed to insert sales_detail: %v", err)
		}

		form := url.Values{}
		form.Set("code", "TESTSUP2")
		form.Set("name", "Test Supplier Corp Renamed")
		form.Set("payment_terms", "Net 30 Days")

		req := httptest.NewRequest("POST", fmt.Sprintf("/suppliers/edit/%d", supID), strings.NewReader(form.Encode()))
		req.SetPathValue("id", fmt.Sprintf("%d", supID))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()

		app.UpdateSupplierHandler(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d: %s", w.Code, w.Body.String())
		}

		var recSupplier, saleSupplier string
		_ = db.DB.Get(&recSupplier, "SELECT supplier FROM receiving_logs WHERE item_id = ?", itemID)
		_ = db.DB.Get(&saleSupplier, "SELECT supplier FROM sales_details WHERE item_id = ?", itemID)
		if recSupplier != "TESTSUP2" || saleSupplier != "TESTSUP2" {
			t.Errorf("expected cascaded supplier TESTSUP2, got receiving=%q sales=%q", recSupplier, saleSupplier)
		}
	})

	// 6. DeleteSupplierHandler blocks when in use, allows when unused
	t.Run("DELETE /suppliers/delete/{id} blocks in-use supplier and deletes unused supplier", func(t *testing.T) {
		var inUseID int
		if err := db.DB.Get(&inUseID, "SELECT id FROM suppliers WHERE code = 'TESTSUP2'"); err != nil {
			t.Fatalf("failed to get TESTSUP2 id: %v", err)
		}

		req := httptest.NewRequest("DELETE", fmt.Sprintf("/suppliers/delete/%d", inUseID), nil)
		req.SetPathValue("id", fmt.Sprintf("%d", inUseID))
		w := httptest.NewRecorder()

		app.DeleteSupplierHandler(w, req)
		if w.Code != http.StatusConflict {
			t.Fatalf("expected 409 Conflict for in-use supplier, got %d", w.Code)
		}

		// Create an unused supplier and delete it
		var unusedID int
		if err := db.DB.QueryRow("INSERT INTO suppliers (code, name) VALUES ('UNUSED1', 'Unused Supplier') RETURNING id").Scan(&unusedID); err != nil {
			t.Fatalf("failed to insert unused supplier: %v", err)
		}
		reqDel := httptest.NewRequest("DELETE", fmt.Sprintf("/suppliers/delete/%d", unusedID), nil)
		reqDel.SetPathValue("id", fmt.Sprintf("%d", unusedID))
		wDel := httptest.NewRecorder()

		app.DeleteSupplierHandler(wDel, reqDel)
		if wDel.Code != http.StatusOK {
			t.Fatalf("expected 200 OK deleting unused supplier, got %d: %s", wDel.Code, wDel.Body.String())
		}
	})

	// 7. SearchSuppliersHandler (JSON, empty query + limit, HTML)
	t.Run("GET /suppliers/search supports JSON, empty query, and HTML", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/suppliers/search?q=test+corp&format=json", nil)
		w := httptest.NewRecorder()
		app.SearchSuppliersHandler(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d: %s", w.Code, w.Body.String())
		}
		var results []models.Supplier
		if err := json.Unmarshal(w.Body.Bytes(), &results); err != nil {
			t.Fatalf("failed to decode JSON: %v", err)
		}
		if len(results) != 1 || results[0].Code != "TESTSUP2" {
			t.Fatalf("expected TESTSUP2 in search results, got %+v", results)
		}

		reqEmpty := httptest.NewRequest("GET", "/suppliers/search?limit=2&format=json", nil)
		wEmpty := httptest.NewRecorder()
		app.SearchSuppliersHandler(wEmpty, reqEmpty)
		if wEmpty.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for empty q, got %d", wEmpty.Code)
		}
		var emptyResults []models.Supplier
		if err := json.Unmarshal(wEmpty.Body.Bytes(), &emptyResults); err != nil {
			t.Fatalf("failed to decode JSON for empty q: %v", err)
		}
		if len(emptyResults) != 2 {
			t.Fatalf("expected 2 suppliers with limit=2, got %d", len(emptyResults))
		}

		reqHTML := httptest.NewRequest("GET", "/suppliers/search?q=TESTSUP2", nil)
		wHTML := httptest.NewRecorder()
		app.SearchSuppliersHandler(wHTML, reqHTML)
		if wHTML.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for HTML, got %d", wHTML.Code)
		}
		if !strings.Contains(wHTML.Body.String(), "selectSupplierItem(this)") {
			t.Errorf("expected HTML dropdown item, got %s", wHTML.Body.String())
		}
	})
}
