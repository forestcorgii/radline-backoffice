//go:build e2e

package e2e

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestExpensesAndPayrollsE2E(t *testing.T) {
	ts := startServer(t, serverConfig{
		AppEnv:            "development",
		AdminSeedPassword: "SmokeAdmin!2026",
	})
	defer ts.Close()

	client := ts.NewClient()
	resp, body, err := client.Login("admin", "SmokeAdmin!2026")
	if err != nil {
		t.Fatalf("POST /login failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusSeeOther && resp.StatusCode != http.StatusFound {
		t.Fatalf("login failed: %d %s", resp.StatusCode, body)
	}

	// 1. GET /expenses full page + verify sidebar & quick-create menu
	resp, body, err = client.Get("/expenses", nil)
	if err != nil {
		t.Fatalf("GET /expenses failed: %v", err)
	}
	RequireStatus(t, resp, body, http.StatusOK)
	if !strings.Contains(body, `id="expenses-dropdown"`) {
		t.Errorf("expected #expenses-dropdown in sidebar")
	}
	if !strings.Contains(body, `href="/expenses/payrolls"`) {
		t.Errorf("expected /expenses/payrolls link in sidebar")
	}
	if !strings.Contains(body, `handleQuickAction('add-expense', '/expenses', event)`) {
		t.Errorf("expected New Expense in + New quick-create menu")
	}

	// Verify Expenses dropdown appears right after Sales in sidebar
	salesIdx := strings.Index(body, `href="/sales"`)
	expIdx := strings.Index(body, `id="expenses-dropdown"`)
	repIdx := strings.Index(body, `id="reports-dropdown"`)
	if salesIdx == -1 || expIdx == -1 || repIdx == -1 || !(salesIdx < expIdx && expIdx < repIdx) {
		t.Errorf("expected #expenses-dropdown between Sales and Reports (sales=%d, exp=%d, rep=%d)", salesIdx, expIdx, repIdx)
	}

	// 2. GET /expenses/payrolls full page
	resp, body, err = client.Get("/expenses/payrolls", nil)
	if err != nil {
		t.Fatalf("GET /expenses/payrolls failed: %v", err)
	}
	RequireStatus(t, resp, body, http.StatusOK)
	if !strings.Contains(body, "Payrolls") {
		t.Errorf("expected Payrolls heading on /expenses/payrolls")
	}

	today := time.Now().Format("2006-01-02")

	// 3. POST /expenses/add (Paid operating expense)
	resp, body, err = client.PostForm("/expenses/add", url.Values{
		"expense_date":   {today},
		"category":       {"Supplies"},
		"description":    {"E2E Printer Paper"},
		"vendor_payee":   {"PaperCo"},
		"reference_no":   {"OR-9001"},
		"amount":         {"1500.00"},
		"payment_method": {"Cash"},
		"status":         {"Paid"},
		"is_payroll":     {"false"},
	}, nil)
	if err != nil {
		t.Fatalf("POST /expenses/add (Paid) failed: %v", err)
	}
	RequireStatus(t, resp, body, http.StatusOK)

	// 4. POST /expenses/add (Pending recurring expense)
	dueThisMonth := time.Now().Format("2006-01-02")
	resp, body, err = client.PostForm("/expenses/add", url.Values{
		"expense_date":        {today},
		"due_date":            {dueThisMonth},
		"category":            {"Rent"},
		"description":         {"E2E Office Rent"},
		"vendor_payee":        {"Landlord Inc"},
		"reference_no":        {"RENT-01"},
		"amount":              {"20000.00"},
		"payment_method":      {"Check"},
		"status":              {"Pending"},
		"is_recurring":        {"true"},
		"recurrence_interval": {"Monthly"},
		"is_payroll":          {"false"},
	}, nil)
	if err != nil {
		t.Fatalf("POST /expenses/add (Pending recurring) failed: %v", err)
	}
	RequireStatus(t, resp, body, http.StatusOK)

	// 5. POST /expenses/add (Paid Payroll)
	resp, body, err = client.PostForm("/expenses/add", url.Values{
		"expense_date":   {today},
		"category":       {"Payroll"},
		"employee_name":  {"E2E Juan Cruz"},
		"pay_period":     {"May 1-15"},
		"amount":         {"12000.00"},
		"payment_method": {"Bank Transfer"},
		"status":         {"Paid"},
		"is_payroll":     {"true"},
	}, nil)
	if err != nil {
		t.Fatalf("POST /expenses/add (Payroll) failed: %v", err)
	}
	RequireStatus(t, resp, body, http.StatusOK)

	// 6. Verify segregation via HTMX fragment GET /expenses & GET /expenses/payrolls
	htmxHdrs := map[string]string{"HX-Request": "true", "HX-Target": "expenses-results"}
	resp, expBody, err := client.Get("/expenses", htmxHdrs)
	if err != nil {
		t.Fatalf("HTMX GET /expenses failed: %v", err)
	}
	RequireStatus(t, resp, expBody, http.StatusOK)
	if !strings.Contains(expBody, "E2E Printer Paper") || !strings.Contains(expBody, "E2E Office Rent") {
		t.Errorf("expected operating expenses in /expenses results")
	}
	if strings.Contains(expBody, "E2E Juan Cruz") {
		t.Errorf("did not expect payroll record in /expenses results")
	}

	resp, payBody, err := client.Get("/expenses/payrolls", htmxHdrs)
	if err != nil {
		t.Fatalf("HTMX GET /expenses/payrolls failed: %v", err)
	}
	RequireStatus(t, resp, payBody, http.StatusOK)
	if !strings.Contains(payBody, "E2E Juan Cruz") {
		t.Errorf("expected payroll record in /expenses/payrolls results")
	}
	if strings.Contains(payBody, "E2E Printer Paper") {
		t.Errorf("did not expect operating expense in /expenses/payrolls results")
	}

	// Extract ID of E2E Office Rent row
	reRow := regexp.MustCompile(`id="expense-row-(\d+)"`)
	matches := reRow.FindAllStringSubmatch(expBody, -1)
	if len(matches) < 2 {
		t.Fatalf("expected at least 2 expense rows, got %d", len(matches))
	}
	// First row is most recent (E2E Office Rent)
	rentID := matches[0][1]

	// 7. GET /expenses/edit/{id} & POST /expenses/edit/{id}
	resp, editBody, err := client.Get("/expenses/edit/"+rentID, htmxHdrs)
	if err != nil {
		t.Fatalf("GET /expenses/edit/%s failed: %v", rentID, err)
	}
	RequireStatus(t, resp, editBody, http.StatusOK)
	if !strings.Contains(editBody, `name="description"`) {
		t.Errorf("expected edit form inputs in expense_edit_row.html")
	}

	// Cancel edit via GET /expenses/row/{id}
	resp, rowBody, err := client.Get("/expenses/row/"+rentID, htmxHdrs)
	if err != nil {
		t.Fatalf("GET /expenses/row/%s failed: %v", rentID, err)
	}
	RequireStatus(t, resp, rowBody, http.StatusOK)
	if !strings.Contains(rowBody, "E2E Office Rent") {
		t.Errorf("expected expense_row.html to render E2E Office Rent")
	}

	// Update description & amount via POST /expenses/edit/{id}
	resp, updBody, err := client.PostForm("/expenses/edit/"+rentID, url.Values{
		"expense_date":        {today},
		"due_date":            {dueThisMonth},
		"category":            {"Rent"},
		"description":         {"E2E Office Rent Updated"},
		"vendor_payee":        {"Landlord Inc"},
		"reference_no":        {"RENT-01"},
		"amount":              {"21000.00"},
		"payment_method":      {"Check"},
		"status":              {"Pending"},
		"is_recurring":        {"true"},
		"recurrence_interval": {"Monthly"},
		"is_payroll":          {"false"},
	}, htmxHdrs)
	if err != nil {
		t.Fatalf("POST /expenses/edit/%s failed: %v", rentID, err)
	}
	RequireStatus(t, resp, updBody, http.StatusOK)
	if !strings.Contains(updBody, "E2E Office Rent Updated") {
		t.Errorf("expected updated description in response")
	}

	// 8. Verify /calendar shows the synced Pending recurring expense
	resp, calBody, err := client.Get("/calendar", nil)
	if err != nil {
		t.Fatalf("GET /calendar failed: %v", err)
	}
	RequireStatus(t, resp, calBody, http.StatusOK)
	if !strings.Contains(calBody, "E2E Office Rent Updated") {
		t.Errorf("expected synced expense reminder on /calendar")
	}

	// 9. Mark Paid -> advances cycle
	resp, paidBody, err := client.PostForm("/expenses/mark-paid/"+rentID, nil, htmxHdrs)
	if err != nil {
		t.Fatalf("POST /expenses/mark-paid/%s failed: %v", rentID, err)
	}
	RequireStatus(t, resp, paidBody, http.StatusOK)
	if !strings.Contains(paidBody, "Paid") {
		t.Errorf("expected Paid badge after mark-paid")
	}

	// 10. Dashboard KPI check (1500 + 21000 + 12000 = 34,500.00)
	resp, dashBody, err := client.Get("/", nil)
	if err != nil {
		t.Fatalf("GET / failed: %v", err)
	}
	RequireStatus(t, resp, dashBody, http.StatusOK)
	if !strings.Contains(dashBody, `id="card-kpi-expenses"`) {
		t.Errorf("expected card-kpi-expenses on Dashboard")
	}
	if !strings.Contains(dashBody, "34,500.00") {
		t.Errorf("expected TotalExpenses 34,500.00 on Dashboard")
	}

	// 11. Delete expense
	resp, delBody, err := client.Delete("/expenses/delete/"+rentID, htmxHdrs)
	if err != nil {
		t.Fatalf("DELETE /expenses/delete/%s failed: %v", rentID, err)
	}
	RequireStatus(t, resp, delBody, http.StatusOK)

	if strings.Contains(ts.StdoutString(), "panic:") || strings.Contains(ts.StderrString(), "panic:") {
		t.Fatalf("unexpected panic in server logs:\nstdout:\n%s\nstderr:\n%s",
			ts.StdoutString(), ts.StderrString())
	}
}
