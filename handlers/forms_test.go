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

func parseFormsTemplatesForTest() map[string]*template.Template {
	templates := make(map[string]*template.Template)
	funcMap := TemplateFuncMap()

	pages := []string{"form_purchase_order.html", "form_quotation.html", "form_sales_receipt.html"}
	for _, page := range pages {
		t := template.New(page).Funcs(funcMap)
		files := []string{"../templates/base.html", "../templates/" + page}
		t = template.Must(t.ParseFiles(files...))
		templates[page] = t
	}

	return templates
}

func TestForms_PurchaseOrderAndSearch(t *testing.T) {
	setupIsolatedTestDB(t)

	if _, err := db.DB.Exec("INSERT INTO uoms (code) VALUES ('PCS'), ('BOX') ON CONFLICT DO NOTHING"); err != nil {
		t.Fatalf("Failed to seed uoms: %v", err)
	}
	if _, err := db.DB.Exec("INSERT INTO items (code, description, default_uom) VALUES ('ITM-PO-1', 'Heavy Duty Steel Bracket', 'PCS') ON CONFLICT DO NOTHING"); err != nil {
		t.Fatalf("Failed to seed item: %v", err)
	}

	app := &App{
		Templates: parseFormsTemplatesForTest(),
	}

	// 1. Test GET /forms/purchase-order
	t.Run("GET purchase order form renders", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/forms/purchase-order", nil)
		w := httptest.NewRecorder()
		app.PurchaseOrderFormHandler(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", w.Code)
		}
		body := w.Body.String()
		if !strings.Contains(body, "Purchase Order Form") {
			t.Errorf("expected page title in body")
		}
		if !strings.Contains(body, "Save Purchase Order") {
			t.Errorf("expected Save button in body")
		}
		if strings.Contains(body, "Print / Save PDF") {
			t.Errorf("Print / Save PDF button should have been removed")
		}
		if !strings.Contains(body, "<th>Item Description</th>") {
			t.Errorf("expected Item Description header in PO form")
		}
		if !strings.Contains(body, ">Total</th>") {
			t.Errorf("expected Total header in PO form")
		}
		if strings.Contains(body, "Description / Specifications") {
			t.Errorf("Description / Specifications header should be replaced")
		}
		if strings.Contains(body, "Total Amount") {
			t.Errorf("Total Amount header should be replaced")
		}
	})

	// 2. Test GET /forms/quotation
	t.Run("GET quotation form renders", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/forms/quotation", nil)
		w := httptest.NewRecorder()
		app.QuotationFormHandler(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", w.Code)
		}
		body := w.Body.String()
		if !strings.Contains(body, "<th>Item Description</th>") {
			t.Errorf("expected Item Description header in Quotation form")
		}
		if !strings.Contains(body, ">Total</th>") {
			t.Errorf("expected Total header in Quotation form")
		}
		if strings.Contains(body, "Description / Specification") {
			t.Errorf("Description / Specification header should be replaced")
		}
		if strings.Contains(body, "Line Total") {
			t.Errorf("Line Total header should be replaced")
		}
	})

	// 3. Test SearchItemsHandler
	t.Run("GET /items/search with json format and limit", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/items/search?limit=5&format=json", nil)
		req.Header.Set("Accept", "application/json")
		w := httptest.NewRecorder()
		app.SearchItemsHandler(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", w.Code)
		}

		var items []models.Item
		if err := json.NewDecoder(w.Body).Decode(&items); err != nil {
			t.Fatalf("failed to decode JSON response: %v", err)
		}
		if len(items) > 5 {
			t.Errorf("expected at most 5 items, got %d", len(items))
		}
	})

	t.Run("GET /items/search html dropdown fragment", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/items/search?limit=10", nil)
		w := httptest.NewRecorder()
		app.SearchItemsHandler(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", w.Code)
		}
		body := w.Body.String()
		if len(body) > 0 && !strings.Contains(body, "dropdown-item") {
			t.Errorf("expected dropdown-item in response, got %s", body)
		}
	})

	// 4. Test SavePurchaseOrderHandler
	t.Run("POST /forms/purchase-order/save valid submission", func(t *testing.T) {
		testPONo := fmt.Sprintf("TEST-PO-%d", time.Now().UnixNano())
		form := url.Values{}
		form.Set("po_no", testPONo)
		form.Set("date", "2026-10-09")
		form.Set("due_date", "2026-10-20")
		form.Set("vendor_name", "Test Supplier Supplies Co.")
		form.Set("vendor_tin", "987-654-321")
		form.Set("vendor_address", "123 Industrial Rd, Manila")
		form.Set("vendor_contact", "Jane Doe")
		form.Set("ship_to", "RAV Main Warehouse")
		form.Set("payment_terms", "Net 30 Days")
		form.Set("shipping_method", "Delivery Truck")
		form.Set("prepared_by", "Purchasing Test Officer")
		form.Set("freight", "150.00")
		form.Set("apply_vat", "true")
		form.Set("notes", "Handle with extreme care")

		form.Add("item_code", "ITM-PO-1")
		form.Add("description", "Heavy Duty Steel Bracket")
		form.Add("uom", "PCS")
		form.Add("qty", "10")
		form.Add("unit_cost", "250.00")

		form.Add("item_code", "ITM-PO-2")
		form.Add("description", "Industrial Bolt M10")
		form.Add("uom", "BOX")
		form.Add("qty", "5")
		form.Add("unit_cost", "120.00")

		req := httptest.NewRequest("POST", "/forms/purchase-order/save", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()

		app.SavePurchaseOrderHandler(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d: %s", w.Code, w.Body.String())
		}

		triggerHdr := w.Header().Get("HX-Trigger")
		if !strings.Contains(triggerHdr, "show-toast") || !strings.Contains(triggerHdr, "success") {
			t.Errorf("expected success show-toast in HX-Trigger, got %s", triggerHdr)
		}

		// Verify database persistence
		var po models.PurchaseOrder
		err := db.DB.Get(&po, "SELECT * FROM purchase_orders WHERE po_no = ?", testPONo)
		if err != nil {
			t.Fatalf("failed to query saved purchase order: %v", err)
		}

		if po.VendorName != "Test Supplier Supplies Co." {
			t.Errorf("expected vendor name %s, got %s", "Test Supplier Supplies Co.", po.VendorName)
		}
		// Subtotal: (10*250) + (5*120) = 2500 + 600 = 3100
		// Freight: 150
		// VAT: (3100 + 150) * 0.12 = 390
		// Grand total: 3100 + 150 + 390 = 3640
		if po.Subtotal != 3100 {
			t.Errorf("expected subtotal 3100, got %f", po.Subtotal)
		}
		if po.GrandTotal != 3640 {
			t.Errorf("expected grand total 3640, got %f", po.GrandTotal)
		}

		var items []models.PurchaseOrderItem
		err = db.DB.Select(&items, "SELECT * FROM purchase_order_items WHERE po_id = ? ORDER BY id ASC", po.ID)
		if err != nil {
			t.Fatalf("failed to query purchase order items: %v", err)
		}
		if len(items) != 2 {
			t.Fatalf("expected 2 items, got %d", len(items))
		}
		if items[0].Description != "Heavy Duty Steel Bracket" || items[0].Qty != 10 || items[0].UnitCost != 250 {
			t.Errorf("item 0 details mismatch: %+v", items[0])
		}
	})

	t.Run("POST /forms/purchase-order/save empty vendor fails", func(t *testing.T) {
		form := url.Values{}
		form.Set("po_no", "PO-INVALID-1")
		form.Set("date", "2026-10-09")
		form.Set("vendor_name", "")
		form.Add("description", "Some Item")
		form.Add("qty", "1")

		req := httptest.NewRequest("POST", "/forms/purchase-order/save", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()

		app.SavePurchaseOrderHandler(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for empty vendor, got %d", w.Code)
		}
	})
}

func TestForms_SalesReceiptSaveAndReflectsInSales(t *testing.T) {
	setupIsolatedTestDB(t)

	if _, err := db.DB.Exec("INSERT INTO uoms (code) VALUES ('PCS'), ('BOX') ON CONFLICT DO NOTHING"); err != nil {
		t.Fatalf("Failed to seed uoms: %v", err)
	}
	if _, err := db.DB.Exec("INSERT INTO items (code, description, default_uom) VALUES ('ITM-SR-1', 'Brake Pad Front', 'PCS'), ('ITM-SR-2', 'Oil Filter Heavy', 'PCS') ON CONFLICT DO NOTHING"); err != nil {
		t.Fatalf("Failed to seed items: %v", err)
	}

	var item1ID, item2ID int
	if err := db.DB.Get(&item1ID, "SELECT id FROM items WHERE code = 'ITM-SR-1'"); err != nil {
		t.Fatalf("Failed to get item1 id: %v", err)
	}
	if err := db.DB.Get(&item2ID, "SELECT id FROM items WHERE code = 'ITM-SR-2'"); err != nil {
		t.Fatalf("Failed to get item2 id: %v", err)
	}

	// Seed receiving logs so FIFO defaults and stock checks work
	if _, err := db.DB.Exec(
		"INSERT INTO receiving_logs (date, supplier, pl_no, item_id, qty, uom, cost, total_cost, selling_price) VALUES (?, 'ASCD', 'PL-100', ?, 20, 'PCS', 100.0, 2000.0, 150.0), (?, 'ASCD', 'PL-101', ?, 15, 'PCS', 80.0, 1200.0, 130.0)",
		time.Now(), item1ID, time.Now(), item2ID,
	); err != nil {
		t.Fatalf("Failed to seed receiving_logs: %v", err)
	}

	templates := parseFormsTemplatesForTest()
	salesTmpl := template.New("sales.html").Funcs(TemplateFuncMap())
	salesTmpl = template.Must(salesTmpl.ParseFiles(
		"../templates/base.html",
		"../templates/sales.html",
		"../templates/sales_rows.html",
		"../templates/sales_receipt_rows.html",
		"../templates/sale_item_row.html",
		"../templates/sales_results.html",
		"../templates/item_select.html",
		"../templates/uom_select.html",
		"../templates/sale_row.html",
		"../templates/sale_edit_row.html",
	))
	templates["sales.html"] = salesTmpl

	app := &App{
		Templates: templates,
	}

	t.Run("GET /forms/sales-receipt renders", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/forms/sales-receipt", nil)
		w := httptest.NewRecorder()
		app.SalesReceiptFormHandler(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", w.Code)
		}
		body := w.Body.String()
		if !strings.Contains(body, "Sales Receipt Form") {
			t.Errorf("expected Sales Receipt Form in body")
		}
		if !strings.Contains(body, "Save Sales Receipt") {
			t.Errorf("expected Save Sales Receipt button in body")
		}
	})

	t.Run("GET /sales/item-defaults returns FIFO defaults", func(t *testing.T) {
		req := httptest.NewRequest("GET", fmt.Sprintf("/sales/item-defaults?item_id=%d&supplier=ASCD", item1ID), nil)
		w := httptest.NewRecorder()
		app.SaleItemDefaultsJSONHandler(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", w.Code)
		}
		var resp map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("failed to decode JSON: %v", err)
		}
		if resp["default_uom"] != "PCS" || resp["ref_pl"] != "PL-100" {
			t.Errorf("unexpected defaults: %+v", resp)
		}
		if resp["cost"] != 100.0 || resp["price"] != 150.0 {
			t.Errorf("unexpected FIFO cost/price: %+v", resp)
		}
	})

	t.Run("POST /forms/sales-receipt/save persists all items and reflects in /sales", func(t *testing.T) {
		receiptNo := fmt.Sprintf("SR-TEST-%d", time.Now().UnixNano())
		form := url.Values{}
		form.Set("doc_number", receiptNo)
		form.Set("doc_date", "2026-12-17")
		form.Set("doc_type", "SI")
		form.Set("doc_status", "Active")
		form.Set("supplier", "ASCD")
		form.Set("customer_name", "Acme Fleet Corp")
		form.Set("tin_no", "123-456-789-000")
		form.Set("address", "Manila")

		form.Add("item_id", fmt.Sprintf("%d", item1ID))
		form.Add("uom", "PCS")
		form.Add("qty", "3")
		form.Add("price", "150.00")
		form.Add("cost", "100.00")
		form.Add("ref_pl", "PL-100")
		form.Add("remarks", "From Sales Receipt")

		form.Add("item_id", fmt.Sprintf("%d", item2ID))
		form.Add("uom", "PCS")
		form.Add("qty", "2")
		form.Add("price", "130.00")
		form.Add("cost", "80.00")
		form.Add("ref_pl", "PL-101")
		form.Add("remarks", "From Sales Receipt")

		req := httptest.NewRequest("POST", "/forms/sales-receipt/save", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		app.SaveSalesReceiptHandler(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d: %s", w.Code, w.Body.String())
		}
		triggerHdr := w.Header().Get("HX-Trigger")
		if !strings.Contains(triggerHdr, "show-toast") || !strings.Contains(triggerHdr, "sales-added") {
			t.Errorf("expected show-toast and sales-added in HX-Trigger, got %s", triggerHdr)
		}

		// Verify rows in sales_details
		var count int
		if err := db.DB.Get(&count, "SELECT COUNT(*) FROM sales_details WHERE doc_number = ?", receiptNo); err != nil {
			t.Fatalf("failed to query sales_details: %v", err)
		}
		if count != 2 {
			t.Fatalf("expected 2 sales_details rows, got %d", count)
		}

		// Verify /sales page reflects both items
		salesReq := httptest.NewRequest("GET", "/sales?search="+url.QueryEscape(receiptNo), nil)
		salesW := httptest.NewRecorder()
		app.SalesHandler(salesW, salesReq)

		if salesW.Code != http.StatusOK {
			t.Fatalf("expected /sales 200, got %d", salesW.Code)
		}
		salesBody := salesW.Body.String()
		if !strings.Contains(salesBody, receiptNo) {
			t.Errorf("expected receiptNo %s in /sales output", receiptNo)
		}
		if !strings.Contains(salesBody, "Brake Pad Front") || !strings.Contains(salesBody, "Oil Filter Heavy") {
			t.Errorf("expected both items to reflect in /sales output")
		}
	})

	t.Run("POST /forms/sales-receipt/save rejects missing receipt number", func(t *testing.T) {
		form := url.Values{}
		form.Set("doc_number", "")
		form.Add("item_id", fmt.Sprintf("%d", item1ID))
		form.Add("uom", "PCS")
		form.Add("qty", "1")
		form.Add("price", "100")

		req := httptest.NewRequest("POST", "/forms/sales-receipt/save", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		app.SaveSalesReceiptHandler(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for empty doc_number, got %d", w.Code)
		}
	})
}
