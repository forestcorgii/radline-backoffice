package handlers

import (
	"bytes"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"rav/db"
)

func parseReportTemplatesForTest() map[string]*template.Template {
	templates := make(map[string]*template.Template)
	funcMap := TemplateFuncMap()

	pages := []string{
		"report_sales_overview.html",
		"report_sales_line_items.html",
		"report_sales_receipts.html",
		"report_cost_anomaly.html",
	}
	for _, page := range pages {
		results := strings.Replace(page, ".html", "_results.html", 1)
		t := template.New(page).Funcs(funcMap)
		files := []string{
			"../templates/base.html",
			"../templates/" + page,
			"../templates/report_filter_bar.html",
			"../templates/report_active_filters.html",
			"../templates/" + results,
		}
		templates[page] = template.Must(t.ParseFiles(files...))
	}

	fragments := []string{
		"report_sales_overview_results.html",
		"report_sales_line_items_results.html",
		"report_sales_receipts_results.html",
		"report_cost_anomaly_results.html",
	}
	for _, frag := range fragments {
		t := template.New(frag).Funcs(funcMap)
		files := []string{
			"../templates/" + frag,
			"../templates/report_active_filters.html",
		}
		templates[frag] = template.Must(t.ParseFiles(files...))
	}
	return templates
}

func seedReportTestData(t *testing.T) {
	t.Helper()

	_, err := db.DB.Exec(`INSERT INTO items (id, code, description, default_uom) VALUES (1, 'ITM-01', 'Brake Pad Set', 'SET')`)
	if err != nil {
		t.Fatalf("failed to seed item 1: %v", err)
	}
	_, err = db.DB.Exec(`INSERT INTO items (id, code, description, default_uom) VALUES (2, 'ITM-02', 'Oil Filter', 'PC')`)
	if err != nil {
		t.Fatalf("failed to seed item 2: %v", err)
	}

	d1 := time.Date(2026, 3, 10, 9, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 3, 15, 10, 0, 0, 0, time.UTC)

	_, err = db.DB.Exec(`
		INSERT INTO sales_details (doc_type, doc_status, doc_date, doc_number, customer_name, tin_no, address, supplier, item_id, qty, uom, price, total_sales, cost, total_cost, patong, pos_charge, wt_2307, total_remit, profit, profit_margin, remarks)
		VALUES
		('SI', 'Posted', ?, '1001', 'Alpha Motors', '111-222-333', 'Manila', 'ASCD', 1, 2, 'SET', 500, 1000, 300, 600, 20, 10, 10, 960, 360, 36, 'ok'),
		('SI', 'Posted', ?, '1001', 'Alpha Motors', '111-222-333', 'Manila', 'ASCD', 2, 4, 'PC', 250, 1000, 150, 600, 0, 0, 0, 1000, 400, 40, 'ok'),
		('DR', 'Active', ?, '2001', 'Beta Auto', '444-555-666', 'Cebu', 'RENOWN', 1, 1, 'SET', 500, 500, 300, 300, 0, 0, 0, 500, 200, 40, 'pending'),
		('SI', 'Cancelled/Return', ?, '1002', 'Gamma Shop', '', '', 'ASCD', 2, 2, 'PC', 250, 500, 150, 300, 0, 0, 0, 500, 200, 40, 'voided')
	`, d1, d1, d2, d2)
	if err != nil {
		t.Fatalf("failed to seed sales_details: %v", err)
	}
}

func TestReportHandlers_PagesAndFilters(t *testing.T) {
	setupIsolatedTestDB(t)
	seedReportTestData(t)

	app := &App{Templates: parseReportTemplatesForTest()}

	t.Run("SalesOverviewReportHandler renders overview and excludes Cancelled/Return by default", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/reports/sales-overview", nil)
		rec := httptest.NewRecorder()
		app.SalesOverviewReportHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if !strings.Contains(body, "Sales Overview Report") {
			t.Errorf("missing report title")
		}
		if !strings.Contains(body, "Applied Filters:") || !strings.Contains(body, "Active &amp; Posted (Excl. Cancelled/Return)") {
			t.Errorf("missing active filters banner")
		}
		// Total sales excluding Cancelled/Return (500) = 2500.00
		if !strings.Contains(body, "2,500.00") {
			t.Errorf("expected total sales 2,500.00 in body")
		}
		if strings.Contains(body, "Gamma Shop") {
			t.Errorf("Cancelled/Return customer Gamma Shop should be excluded by default")
		}
	})

	t.Run("SalesLineItemsReportHandler HTMX partial with doc_status=all includes cancelled", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/reports/sales-line-items?doc_status=all&supplier=ASCD", nil)
		req.Header.Set("HX-Request", "true")
		req.Header.Set("HX-Target", "report-results")
		rec := httptest.NewRecorder()
		app.SalesLineItemsReportHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "Gamma Shop") || !strings.Contains(body, "Alpha Motors") {
			t.Errorf("expected both ASCD customers when doc_status=all")
		}
		if strings.Contains(body, "Beta Auto") {
			t.Errorf("RENOWN customer Beta Auto should be filtered out by supplier=ASCD")
		}
	})

	t.Run("SalesReceiptsReportHandler groups lines into receipts", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/reports/sales-receipts", nil)
		rec := httptest.NewRecorder()
		app.SalesReceiptsReportHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		body := rec.Body.String()
		// 2 receipts (SI 1001 and DR 2001), 3 line items
		if !strings.Contains(body, "<strong>2</strong> of <strong>2</strong> receipts (3 line items") {
			t.Errorf("expected 2 receipts and 3 line items summary in body")
		}
	})

	t.Run("Multi-select doc_type filters multiple types and displays in banner", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/reports/sales-line-items?doc_type=SI&doc_type=DR", nil)
		req.Header.Set("HX-Request", "true")
		req.Header.Set("HX-Target", "report-results")
		rec := httptest.NewRecorder()
		app.SalesLineItemsReportHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "SI, DR") {
			t.Errorf("expected 'SI, DR' in active filter banner, got: %s", body)
		}
		if !strings.Contains(body, "Alpha Motors") || !strings.Contains(body, "Beta Auto") {
			t.Errorf("expected both SI (Alpha Motors) and DR (Beta Auto) records")
		}
	})
}

func TestReportExports_XLSX_CSV_PDF(t *testing.T) {
	setupIsolatedTestDB(t)
	seedReportTestData(t)

	app := &App{Templates: parseReportTemplatesForTest()}

	endpoints := []struct {
		name    string
		handler http.HandlerFunc
		path    string
	}{
		{"overview", app.ExportSalesOverviewHandler, "/reports/sales-overview/export"},
		{"line_items", app.ExportSalesLineItemsHandler, "/reports/sales-line-items/export"},
		{"receipts", app.ExportSalesReceiptsHandler, "/reports/sales-receipts/export"},
		{"cost_anomaly", app.ExportCostAnomalyReportHandler, "/reports/cost-anomaly/export"},
	}

	for _, ep := range endpoints {
		t.Run(ep.name+"_xlsx", func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, ep.path+"?format=xlsx&doc_type=SI&supplier=ASCD", nil)
			rec := httptest.NewRecorder()
			ep.handler(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d", rec.Code)
			}
			if !strings.Contains(rec.Header().Get("Content-Disposition"), ".xlsx") {
				t.Errorf("expected .xlsx Content-Disposition, got %q", rec.Header().Get("Content-Disposition"))
			}

			xf, err := excelize.OpenReader(bytes.NewReader(rec.Body.Bytes()))
			if err != nil {
				t.Fatalf("invalid xlsx output: %v", err)
			}
			sheet := xf.GetSheetName(0)
			rows, err := xf.GetRows(sheet)
			if err != nil || len(rows) < 5 {
				t.Fatalf("expected populated xlsx rows, err=%v len=%d", err, len(rows))
			}
			joined := ""
			for _, r := range rows {
				joined += strings.Join(r, "|") + "\n"
			}
			if !strings.Contains(joined, "Applied Report Filters") || !strings.Contains(joined, "ASCD") {
				t.Errorf("expected Applied Report Filters and ASCD in xlsx output")
			}
		})

		t.Run(ep.name+"_csv", func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, ep.path+"?format=csv&doc_type=SI&supplier=ASCD", nil)
			rec := httptest.NewRecorder()
			ep.handler(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d", rec.Code)
			}
			body := rec.Body.String()
			if !strings.Contains(body, "Applied Filters") || !strings.Contains(body, "Filter: Supplier,ASCD") {
				t.Errorf("expected Applied Filters and Filter: Supplier,ASCD in csv output")
			}
		})

		t.Run(ep.name+"_pdf", func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, ep.path+"?format=pdf&doc_type=SI&supplier=ASCD", nil)
			rec := httptest.NewRecorder()
			ep.handler(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d", rec.Code)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/pdf" {
				t.Errorf("expected application/pdf, got %q", ct)
			}
			if !bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF-")) {
				t.Errorf("expected PDF magic header, got %q", rec.Body.Bytes()[:min(10, rec.Body.Len())])
			}
		})

		t.Run(ep.name+"_bad_format", func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, ep.path+"?format=xml", nil)
			rec := httptest.NewRecorder()
			ep.handler(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("expected 400 for invalid format, got %d", rec.Code)
			}
		})
	}
}

func TestCostAnomalyReportHandler(t *testing.T) {
	setupIsolatedTestDB(t)

	_, err := db.DB.Exec(`INSERT INTO items (id, code, description, default_uom) VALUES (1, 'ITM-01', 'Brake Pad', 'PCS'), (2, 'ITM-02', 'Oil Filter', 'PCS')`)
	if err != nil {
		t.Fatalf("failed to seed items: %v", err)
	}
	_, err = db.DB.Exec(`INSERT INTO uom_settings (item_id, muom, conversion_factor) VALUES (2, 'BOX', 10)`)
	if err != nil {
		t.Fatalf("failed to seed uom_settings: %v", err)
	}

	d1 := time.Date(2026, 4, 1, 9, 0, 0, 0, time.UTC)
	_, err = db.DB.Exec(`
		INSERT INTO receiving_logs (supplier, date, pl_no, item_id, qty, uom, unit_price, less1, less2, cost, total_cost, markup, selling_price)
		VALUES
		('ASCD', ?, 'PL-100', 1, 100, 'PCS', 50, 0, 0, 50, 5000, 0, 80),
		('RENOWN', ?, 'PL-200', 2, 10, 'BOX', 1000, 0, 0, 1000, 10000, 0, 1500)
	`, d1, d1)
	if err != nil {
		t.Fatalf("failed to seed receiving_logs: %v", err)
	}

	_, err = db.DB.Exec(`
		INSERT INTO sales_details (doc_type, doc_status, doc_date, doc_number, customer_name, supplier, item_id, qty, uom, price, total_sales, cost, total_cost, total_remit, profit, profit_margin, ref_pl)
		VALUES
		('SI', 'Posted', ?, '1001', 'Match Customer', 'ASCD', 1, 5, 'PCS', 80, 400, 50, 250, 400, 150, 37.5, 'PL-100'),
		('SI', 'Posted', ?, '1002', 'Small Unit Variance', 'ASCD', 1, 20, 'PCS', 80, 1600, 55, 1100, 1600, 500, 31.25, 'PL-100'),
		('DR', 'Active', ?, '2001', 'Large Unit Variance', 'RENOWN', 2, 2, 'PCS', 150, 300, 80, 160, 300, 140, 46.67, 'PL-200'),
		('SI', 'Posted', ?, '1003', 'Missing PL Customer', 'ASCD', 1, 1, 'PCS', 80, 80, 60, 60, 80, 20, 25, 'PL-999'),
		('SI', 'Posted', ?, '1004', 'Imported Exact Match', 'ASCD', 1, 3, 'PCS', 80, 240, 50, 150, 240, 90, 37.5, ''),
		('SI', 'Posted', ?, '1005', 'Imported Inferred Mismatch', 'ASCD', 1, 5, 'PCS', 80, 400, 65, 325, 400, 75, 18.75, '')
	`, d1, d1, d1, d1, d1, d1)
	if err != nil {
		t.Fatalf("failed to seed sales_details: %v", err)
	}

	app := &App{Templates: parseReportTemplatesForTest()}

	t.Run("default sort ranks by total variance impact descending", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/reports/cost-anomaly", nil)
		rec := httptest.NewRecorder()
		app.CostAnomalyReportHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if strings.Contains(body, "Match Customer") {
			t.Errorf("exact match customer should not appear in anomaly rows")
		}
		if strings.Contains(body, "Imported Exact Match") {
			t.Errorf("imported sale matching most probable PL cost should not appear in anomaly rows")
		}
		if !strings.Contains(body, "Imported Inferred Mismatch") || !strings.Contains(body, "Inferred") {
			t.Errorf("expected Imported Inferred Mismatch with Inferred badge in body")
		}
		idxSmall := strings.Index(body, "Small Unit Variance")
		idxLarge := strings.Index(body, "Large Unit Variance")
		idxMissing := strings.Index(body, "Missing PL Customer")
		if idxSmall < 0 || idxLarge < 0 || idxMissing < 0 {
			t.Fatalf("expected all 3 anomaly rows in body")
		}
		// Total variance: Small Unit Variance = +100, Large Unit Variance = -40
		if !(idxSmall < idxLarge && idxLarge < idxMissing) {
			t.Errorf("expected Small Unit Variance (+100) before Large Unit Variance (-40) before Missing PL")
		}
	})

	t.Run("sort=variance_unit_desc ranks by unit variance descending", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/reports/cost-anomaly?sort=variance_unit_desc&anomaly_type=cost_mismatch", nil)
		req.Header.Set("HX-Request", "true")
		req.Header.Set("HX-Target", "report-results")
		rec := httptest.NewRecorder()
		app.CostAnomalyReportHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		body := rec.Body.String()
		idxSmall := strings.Index(body, "Small Unit Variance")
		idxLarge := strings.Index(body, "Large Unit Variance")
		if !(idxLarge >= 0 && idxSmall >= 0 && idxLarge < idxSmall) {
			t.Errorf("expected Large Unit Variance (-20/unit) before Small Unit Variance (+5/unit)")
		}
		if strings.Contains(body, "Missing PL Customer") {
			t.Errorf("PL Not Found should be excluded when anomaly_type=cost_mismatch")
		}
	})
}
