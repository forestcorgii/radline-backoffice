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
