package handlers

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"rav/db"
)

func TestGlobalCompanyDetailsSettingsAndForms(t *testing.T) {
	setupIsolatedTestDB(t)

	sysTmpl := template.Must(template.New("system_settings.html").Funcs(TemplateFuncMap()).ParseFiles("../templates/base.html", "../templates/system_settings.html"))
	templates := parseFormsTemplatesForTest()
	templates["system_settings.html"] = sysTmpl

	app := &App{
		Templates: templates,
	}

	// 1. Default values appear before any custom company details are saved
	reqDefault := httptest.NewRequest(http.MethodGet, "/settings/system", nil)
	recDefault := httptest.NewRecorder()
	app.SystemSettingsHandler(recDefault, reqDefault)
	if recDefault.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from SystemSettingsHandler, got %d", recDefault.Code)
	}
	if !strings.Contains(recDefault.Body.String(), "RAV ENTERPRISES") {
		t.Errorf("expected default company name RAV ENTERPRISES on /settings/system")
	}

	// 2. Validation failures return 400
	badForm := url.Values{}
	badForm.Set("company_name", "   ")
	reqBad := httptest.NewRequest(http.MethodPost, "/settings/company", strings.NewReader(badForm.Encode()))
	reqBad.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recBad := httptest.NewRecorder()
	app.SaveCompanyDetailsHandler(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for empty company_name, got %d", recBad.Code)
	}

	badEmailForm := url.Values{}
	badEmailForm.Set("company_name", "Acme Trading Corp")
	badEmailForm.Set("company_email", "invalid-email")
	reqBadEmail := httptest.NewRequest(http.MethodPost, "/settings/company", strings.NewReader(badEmailForm.Encode()))
	reqBadEmail.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recBadEmail := httptest.NewRecorder()
	app.SaveCompanyDetailsHandler(recBadEmail, reqBadEmail)
	if recBadEmail.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for invalid company_email, got %d", recBadEmail.Code)
	}

	// 3. Valid save persists to system_settings and updates settings page + printable forms
	goodForm := url.Values{}
	goodForm.Set("company_name", "Acme Industrial Corp")
	goodForm.Set("company_tagline", "Precision Tools & Supplies")
	goodForm.Set("company_tin", "999-888-777-000")
	goodForm.Set("company_address", "456 Ayala Ave, Makati")
	goodForm.Set("company_phone", "(02) 8999-1111")
	goodForm.Set("company_email", "billing@acme.ph")

	reqSave := httptest.NewRequest(http.MethodPost, "/settings/company", strings.NewReader(goodForm.Encode()))
	reqSave.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recSave := httptest.NewRecorder()
	app.SaveCompanyDetailsHandler(recSave, reqSave)
	if recSave.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from SaveCompanyDetailsHandler, got %d: %s", recSave.Code, recSave.Body.String())
	}
	if !strings.Contains(recSave.Header().Get("HX-Trigger"), "Company details saved successfully!") {
		t.Errorf("expected success toast in HX-Trigger, got %q", recSave.Header().Get("HX-Trigger"))
	}
	if got := db.GetSystemSetting("company_name"); got != "Acme Industrial Corp" {
		t.Fatalf("expected persisted company_name 'Acme Industrial Corp', got %q", got)
	}

	// Verify /settings/system renders saved values
	reqSys := httptest.NewRequest(http.MethodGet, "/settings/system", nil)
	recSys := httptest.NewRecorder()
	app.SystemSettingsHandler(recSys, reqSys)
	if recSys.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from SystemSettingsHandler, got %d", recSys.Code)
	}
	for _, want := range []string{"Acme Industrial Corp", "Precision Tools &amp; Supplies", "999-888-777-000", "456 Ayala Ave, Makati", "(02) 8999-1111", "billing@acme.ph"} {
		if !strings.Contains(recSys.Body.String(), want) {
			t.Errorf("expected /settings/system body to contain %q", want)
		}
	}
	if strings.Contains(recSys.Body.String(), "Enterprise Suite") {
		t.Errorf("expected navbar to replace 'Enterprise Suite' with company name")
	}
	if !strings.Contains(recSys.Body.String(), `<span class="brand-title" title="Acme Industrial Corp">Acme Industrial Corp</span>`) {
		t.Errorf("expected sidebar brand-title to display Acme Industrial Corp")
	}

	// Verify printable forms render saved company details
	formEndpoints := []struct {
		path    string
		handler http.HandlerFunc
	}{
		{"/forms/quotation", app.QuotationFormHandler},
		{"/forms/purchase-order", app.PurchaseOrderFormHandler},
		{"/forms/sales-receipt", app.SalesReceiptFormHandler},
	}
	for _, ep := range formEndpoints {
		req := httptest.NewRequest(http.MethodGet, ep.path, nil)
		rec := httptest.NewRecorder()
		ep.handler(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for %s, got %d", ep.path, rec.Code)
		}
		body := rec.Body.String()
		for _, want := range []string{"Acme Industrial Corp", "999-888-777-000", "456 Ayala Ave, Makati", "(02) 8999-1111", "billing@acme.ph"} {
			if !strings.Contains(body, want) {
				t.Errorf("%s body missing %q", ep.path, want)
			}
		}
		if strings.Contains(body, "RAV ENTERPRISES") {
			t.Errorf("%s still contains hardcoded RAV ENTERPRISES", ep.path)
		}
	}
}

func TestGlobalReceiptNumberSettingsAndSalesForm(t *testing.T) {
	setupIsolatedTestDB(t)

	sysTmpl := template.Must(template.New("system_settings.html").Funcs(TemplateFuncMap()).ParseFiles("../templates/base.html", "../templates/system_settings.html"))
	templates := parseFormsTemplatesForTest()
	templates["system_settings.html"] = sysTmpl

	app := &App{
		Templates: templates,
	}

	// 1. Seed sales_details with SI, DR, SR, and OR records to verify auto-generation of last used numbers
	if _, err := db.DB.Exec(`INSERT INTO items (code, description, default_uom) VALUES ('ITM-R1', 'Test Item', 'PCS')`); err != nil {
		t.Fatalf("failed to seed item: %v", err)
	}
	var itemID int
	if err := db.DB.Get(&itemID, "SELECT id FROM items WHERE code = 'ITM-R1'"); err != nil {
		t.Fatalf("failed to get item id: %v", err)
	}
	seedSales := []struct {
		docType string
		docNum  string
		date    string
	}{
		{"SI", "SI-0039", "2026-12-10"},
		{"SI", "SI-0040", "2026-12-15"},
		{"DR", "DR-0008", "2026-12-15"},
		{"SR", "SR-0099", "2026-12-14"},
		{"OR", "OR-0500", "2026-12-16"},
	}
	for _, s := range seedSales {
		if _, err := db.DB.Exec(`
			INSERT INTO sales_details (doc_type, doc_status, doc_date, doc_number, supplier, item_id, qty, uom, price, total_sales, cost, total_cost, profit)
			VALUES (?, 'Posted', ?, ?, 'ASCD', ?, 1, 'PCS', 100, 100, 50, 50, 50)
		`, s.docType, s.date, s.docNum, itemID); err != nil {
			t.Fatalf("failed to seed sales_details (%s): %v", s.docNum, err)
		}
	}

	// Verify /settings/system auto-populates last SI, last DR, and fields for all used other types (OR, SR)
	reqAuto := httptest.NewRequest(http.MethodGet, "/settings/system", nil)
	recAuto := httptest.NewRecorder()
	app.SystemSettingsHandler(recAuto, reqAuto)
	if recAuto.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from SystemSettingsHandler, got %d", recAuto.Code)
	}
	autoBody := recAuto.Body.String()
	for _, want := range []string{
		`name="last_si"`, `value="SI-0040"`,
		`name="last_dr"`, `value="DR-0008"`,
		`name="other_receipt_OR"`, `value="OR-0500"`,
		`name="other_receipt_SR"`, `value="SR-0099"`,
	} {
		if !strings.Contains(autoBody, want) {
			t.Errorf("expected auto-generated /settings/system body to contain %q", want)
		}
	}

	// 2. Save edited last SI, last DR, and other receipt types in global settings
	form := url.Values{}
	form.Set("last_si", "SI-0041")
	form.Set("last_dr", "DR-0009")
	form.Set("other_receipt_SR", "SR-0100")
	form.Set("other_receipt_OR", "OR-0505")

	reqSave := httptest.NewRequest(http.MethodPost, "/settings/receipts", strings.NewReader(form.Encode()))
	reqSave.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recSave := httptest.NewRecorder()
	app.SaveReceiptSettingsHandler(recSave, reqSave)

	if recSave.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from SaveReceiptSettingsHandler, got %d: %s", recSave.Code, recSave.Body.String())
	}
	if !strings.Contains(recSave.Header().Get("HX-Trigger"), "Receipt numbers saved successfully!") {
		t.Errorf("expected success toast in HX-Trigger, got %q", recSave.Header().Get("HX-Trigger"))
	}

	if got := db.GetSystemSetting("last_si"); got != "SI-0041" {
		t.Errorf("expected persisted last_si 'SI-0041', got %q", got)
	}
	if got := db.GetSystemSetting("last_dr"); got != "DR-0009" {
		t.Errorf("expected persisted last_dr 'DR-0009', got %q", got)
	}
	if got := db.GetSystemSetting("last_receipt_SR"); got != "SR-0100" {
		t.Errorf("expected persisted last_receipt_SR 'SR-0100', got %q", got)
	}
	if got := db.GetSystemSetting("last_receipt_OR"); got != "OR-0505" {
		t.Errorf("expected persisted last_receipt_OR 'OR-0505', got %q", got)
	}

	// 3. Verify /settings/system renders the saved receipt numbers
	reqSys := httptest.NewRequest(http.MethodGet, "/settings/system", nil)
	recSys := httptest.NewRecorder()
	app.SystemSettingsHandler(recSys, reqSys)
	if recSys.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from SystemSettingsHandler, got %d", recSys.Code)
	}
	sysBody := recSys.Body.String()
	for _, want := range []string{
		`name="last_si"`, `value="SI-0041"`,
		`name="last_dr"`, `value="DR-0009"`,
		`name="other_receipt_OR"`, `value="OR-0505"`,
		`name="other_receipt_SR"`, `value="SR-0100"`,
	} {
		if !strings.Contains(sysBody, want) {
			t.Errorf("expected /settings/system body to contain %q", want)
		}
	}

	// 4. Verify /forms/sales-receipt uses incremented next SI, DR, and SR numbers
	reqSR := httptest.NewRequest(http.MethodGet, "/forms/sales-receipt", nil)
	recSR := httptest.NewRecorder()
	app.SalesReceiptFormHandler(recSR, reqSR)
	if recSR.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from SalesReceiptFormHandler, got %d", recSR.Code)
	}
	srBody := recSR.Body.String()
	for _, want := range []string{`value="SI-0042"`, `data-next-si="SI-0042"`, `data-next-dr="DR-0010"`, `data-next-sr="SR-0101"`} {
		if !strings.Contains(srBody, want) {
			t.Errorf("expected /forms/sales-receipt body to contain %q", want)
		}
	}
}
