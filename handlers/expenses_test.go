package handlers

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"rav/db"
	"rav/domain"
	"rav/models"
)

func setupExpensesTestApp(t *testing.T) *App {
	t.Helper()
	if err := db.InitDB(":memory:"); err != nil {
		t.Fatalf("InitDB failed: %v", err)
	}
	tmpl := template.Must(template.New("expense_row.html").Funcs(TemplateFuncMap()).ParseFiles("../templates/expense_row.html"))
	return &App{
		Templates: map[string]*template.Template{
			"expense_row.html": tmpl,
		},
	}
}

func TestExpensesCRUDAndCalendarSync(t *testing.T) {
	app := setupExpensesTestApp(t)

	// 1. Add Paid operating expense (should NOT create reminder)
	form1 := url.Values{
		"expense_date":   {"2026-05-01"},
		"category":       {"Supplies"},
		"description":    {"Printer Ink"},
		"vendor_payee":   {"National Book Store"},
		"reference_no":   {"OR-1001"},
		"amount":         {"1200.50"},
		"payment_method": {"Cash"},
		"status":         {"Paid"},
		"is_payroll":     {"false"},
	}
	req := httptest.NewRequest(http.MethodPost, "/expenses/add", strings.NewReader(form1.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	app.AddExpenseHandler(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("AddExpenseHandler (Paid) status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var remCount int
	if err := db.DB.Get(&remCount, "SELECT COUNT(*) FROM reminders WHERE title LIKE 'Expense:%'"); err != nil {
		t.Fatalf("count reminders: %v", err)
	}
	if remCount != 0 {
		t.Fatalf("expected 0 Expense reminders for non-recurring Paid expense, got %d", remCount)
	}

	// 2. Add Pending future expense with due_date (should create Pending Payment reminder)
	form2 := url.Values{
		"expense_date":   {"2026-05-02"},
		"due_date":       {"2026-05-20"},
		"category":       {"Utilities"},
		"description":    {"Electric Bill"},
		"vendor_payee":   {"Meralco"},
		"reference_no":   {"INV-2026-05"},
		"amount":         {"8500"},
		"payment_method": {"Bank Transfer"},
		"status":         {"Pending"},
		"is_payroll":     {"false"},
	}
	req2 := httptest.NewRequest(http.MethodPost, "/expenses/add", strings.NewReader(form2.Encode()))
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec2 := httptest.NewRecorder()
	app.AddExpenseHandler(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("AddExpenseHandler (Pending) status = %d, body = %s", rec2.Code, rec2.Body.String())
	}

	var pendingExp models.Expense
	if err := db.DB.Get(&pendingExp, "SELECT * FROM expenses WHERE description = 'Electric Bill'"); err != nil {
		t.Fatalf("fetch pending expense: %v", err)
	}
	if pendingExp.ReminderID == nil || *pendingExp.ReminderID <= 0 {
		t.Fatalf("expected reminder_id to be set on Pending expense")
	}

	var remStatus string
	if err := db.DB.Get(&remStatus, "SELECT status FROM reminders WHERE id = ?", *pendingExp.ReminderID); err != nil {
		t.Fatalf("fetch reminder status: %v", err)
	}
	if remStatus != string(domain.StatusPending) {
		t.Fatalf("expected reminder status Pending, got %q", remStatus)
	}

	// 3. Delete Pending expense -> should clean up Pending reminder
	delReq := httptest.NewRequest(http.MethodDelete, "/expenses/delete/"+strconv.FormatInt(pendingExp.ID, 10), nil)
	delReq.SetPathValue("id", strconv.FormatInt(pendingExp.ID, 10))
	delRec := httptest.NewRecorder()
	app.DeleteExpenseHandler(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("DeleteExpenseHandler status = %d", delRec.Code)
	}
	var afterDelCount int
	_ = db.DB.Get(&afterDelCount, "SELECT COUNT(*) FROM reminders WHERE id = ?", *pendingExp.ReminderID)
	if afterDelCount != 0 {
		t.Fatalf("expected linked Pending reminder to be deleted, found %d", afterDelCount)
	}
}

func TestRecurringExpenseMarkPaidAdvancesCycle(t *testing.T) {
	app := setupExpensesTestApp(t)

	form := url.Values{
		"expense_date":        {"2026-05-01"},
		"due_date":            {"2026-05-15"},
		"category":            {"Rent"},
		"description":         {"Warehouse Rent"},
		"vendor_payee":        {"ABC Realty"},
		"amount":              {"25000"},
		"payment_method":      {"Check"},
		"status":              {"Pending"},
		"is_recurring":        {"true"},
		"recurrence_interval": {"Monthly"},
		"is_payroll":          {"false"},
	}
	req := httptest.NewRequest(http.MethodPost, "/expenses/add", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	app.AddExpenseHandler(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("AddExpenseHandler status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var exp models.Expense
	if err := db.DB.Get(&exp, "SELECT * FROM expenses WHERE description = 'Warehouse Rent'"); err != nil {
		t.Fatalf("fetch recurring expense: %v", err)
	}
	if exp.ReminderID == nil {
		t.Fatalf("expected initial reminder_id on recurring expense")
	}
	firstReminderID := *exp.ReminderID

	// Mark Paid -> completes first reminder, advances next_due_date to 2026-06-15, creates new Pending reminder
	payReq := httptest.NewRequest(http.MethodPost, "/expenses/mark-paid/"+strconv.FormatInt(exp.ID, 10), nil)
	payReq.SetPathValue("id", strconv.FormatInt(exp.ID, 10))
	payRec := httptest.NewRecorder()
	app.MarkExpensePaidHandler(payRec, payReq)
	if payRec.Code != http.StatusOK {
		t.Fatalf("MarkExpensePaidHandler status = %d, body = %s", payRec.Code, payRec.Body.String())
	}

	var updated models.Expense
	if err := db.DB.Get(&updated, "SELECT * FROM expenses WHERE id = ?", exp.ID); err != nil {
		t.Fatalf("reload expense: %v", err)
	}
	if updated.Status != "Paid" {
		t.Errorf("expected status Paid, got %q", updated.Status)
	}
	if updated.NextDueDate == nil || updated.NextDueDate.Format("2006-01-02") != "2026-06-15" {
		t.Errorf("expected next_due_date 2026-06-15, got %v", updated.NextDueDate)
	}
	if updated.ReminderID == nil || *updated.ReminderID == firstReminderID {
		t.Errorf("expected new reminder_id != %d, got %v", firstReminderID, updated.ReminderID)
	}

	var firstRemStatus string
	_ = db.DB.Get(&firstRemStatus, "SELECT status FROM reminders WHERE id = ?", firstReminderID)
	if firstRemStatus != string(domain.StatusCompleted) {
		t.Errorf("expected first reminder to be Completed, got %q", firstRemStatus)
	}

	var nextRemDue time.Time
	var nextRemStatus string
	if err := db.DB.QueryRow("SELECT due_date, status FROM reminders WHERE id = ?", *updated.ReminderID).Scan(&nextRemDue, &nextRemStatus); err != nil {
		t.Fatalf("query next reminder: %v", err)
	}
	if nextRemStatus != string(domain.StatusPending) || nextRemDue.Format("2006-01-02") != "2026-06-15" {
		t.Errorf("expected next reminder Pending on 2026-06-15, got %q on %s", nextRemStatus, nextRemDue.Format("2006-01-02"))
	}
}

func TestExpensesAndPayrollsSegregationAndDashboardKPI(t *testing.T) {
	app := setupExpensesTestApp(t)

	// Insert 1 operating expense (Paid) and 1 payroll (Paid) for today
	today := time.Now().Format("2006-01-02")
	for _, vals := range []url.Values{
		{
			"expense_date": {today},
			"category":     {"Utilities"},
			"description":  {"Internet"},
			"amount":       {"2000"},
			"status":       {"Paid"},
			"is_payroll":   {"false"},
		},
		{
			"expense_date":  {today},
			"category":      {"Payroll"},
			"employee_name": {"Maria Santos"},
			"pay_period":    {"May 1-15"},
			"amount":        {"15000"},
			"status":        {"Paid"},
			"is_payroll":    {"true"},
		},
	} {
		req := httptest.NewRequest(http.MethodPost, "/expenses/add", strings.NewReader(vals.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		app.AddExpenseHandler(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("AddExpenseHandler failed: %d %s", rec.Code, rec.Body.String())
		}
	}

	expData, err := app.loadExpensesPageData(httptest.NewRequest(http.MethodGet, "/expenses", nil), false)
	if err != nil {
		t.Fatalf("loadExpensesPageData(false): %v", err)
	}
	if len(expData.Expenses) != 1 || expData.Summary.TotalPaid != 2000 {
		t.Errorf("expected 1 operating expense totaling 2000, got len=%d total=%.2f", len(expData.Expenses), expData.Summary.TotalPaid)
	}

	payData, err := app.loadExpensesPageData(httptest.NewRequest(http.MethodGet, "/expenses/payrolls", nil), true)
	if err != nil {
		t.Fatalf("loadExpensesPageData(true): %v", err)
	}
	if len(payData.Expenses) != 1 || payData.Summary.TotalPaid != 15000 {
		t.Errorf("expected 1 payroll totaling 15000, got len=%d total=%.2f", len(payData.Expenses), payData.Summary.TotalPaid)
	}
}

func TestUpdateExpenseReminderSyncAndMarkPaidIdempotency(t *testing.T) {
	app := setupExpensesTestApp(t)

	// 1. Create a Paid recurring expense -> creates 1 Pending reminder for next cycle
	form := url.Values{
		"expense_date":        {"2026-05-01"},
		"category":            {"Utilities"},
		"description":         {"Fiber Internet"},
		"vendor_payee":        {"PLDT"},
		"amount":              {"2500"},
		"payment_method":      {"Bank Transfer"},
		"status":              {"Paid"},
		"is_recurring":        {"true"},
		"recurrence_interval": {"Monthly"},
		"is_payroll":          {"false"},
	}
	req := httptest.NewRequest(http.MethodPost, "/expenses/add", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	app.AddExpenseHandler(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("AddExpenseHandler failed: %d %s", rec.Code, rec.Body.String())
	}

	var exp models.Expense
	if err := db.DB.Get(&exp, "SELECT * FROM expenses WHERE description = 'Fiber Internet'"); err != nil {
		t.Fatalf("fetch expense: %v", err)
	}
	if exp.ReminderID == nil || *exp.ReminderID <= 0 {
		t.Fatalf("expected reminder_id for Paid recurring expense")
	}
	remID := *exp.ReminderID

	// 2. Calling MarkExpensePaidHandler on already-Paid recurring expense must be idempotent
	payReq := httptest.NewRequest(http.MethodPost, "/expenses/mark-paid/"+strconv.FormatInt(exp.ID, 10), nil)
	payReq.SetPathValue("id", strconv.FormatInt(exp.ID, 10))
	payRec := httptest.NewRecorder()
	app.MarkExpensePaidHandler(payRec, payReq)
	if payRec.Code != http.StatusOK {
		t.Fatalf("MarkExpensePaidHandler idempotent call failed: %d", payRec.Code)
	}
	var afterIdempotent models.Expense
	_ = db.DB.Get(&afterIdempotent, "SELECT * FROM expenses WHERE id = ?", exp.ID)
	if afterIdempotent.ReminderID == nil || *afterIdempotent.ReminderID != remID {
		t.Fatalf("expected reminder_id to remain %d on idempotent MarkPaid, got %v", remID, afterIdempotent.ReminderID)
	}

	// 3. Turn off is_recurring via UpdateExpenseHandler -> should delete future Pending reminder and clear reminder_id
	updForm := url.Values{
		"expense_date":   {"2026-05-01"},
		"category":       {"Utilities"},
		"description":    {"Fiber Internet"},
		"vendor_payee":   {"PLDT"},
		"amount":         {"2500"},
		"payment_method": {"Bank Transfer"},
		"status":         {"Paid"},
		"is_recurring":   {"false"},
		"is_payroll":     {"false"},
	}
	updReq := httptest.NewRequest(http.MethodPost, "/expenses/edit/"+strconv.FormatInt(exp.ID, 10), strings.NewReader(updForm.Encode()))
	updReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	updReq.SetPathValue("id", strconv.FormatInt(exp.ID, 10))
	updRec := httptest.NewRecorder()
	app.UpdateExpenseHandler(updRec, updReq)
	if updRec.Code != http.StatusOK {
		t.Fatalf("UpdateExpenseHandler failed: %d %s", updRec.Code, updRec.Body.String())
	}

	var remCount int
	_ = db.DB.Get(&remCount, "SELECT COUNT(*) FROM reminders WHERE id = ?", remID)
	if remCount != 0 {
		t.Errorf("expected future Pending reminder %d to be deleted when recurrence turned off, found %d", remID, remCount)
	}
	var reloaded models.Expense
	_ = db.DB.Get(&reloaded, "SELECT * FROM expenses WHERE id = ?", exp.ID)
	if reloaded.ReminderID != nil {
		t.Errorf("expected reminder_id to be nil after turning off recurrence, got %v", *reloaded.ReminderID)
	}
}

func TestExpenseVendorsSettingsAndDropdown(t *testing.T) {
	app := setupExpensesTestApp(t)
	defer db.DB.Close()

	funcMap := TemplateFuncMap()
	app.Templates["system_settings.html"] = template.Must(template.New("system_settings.html").Funcs(funcMap).ParseFiles("../templates/base.html", "../templates/system_settings.html"))
	app.Templates["expenses.html"] = template.Must(template.New("expenses.html").Funcs(funcMap).ParseFiles(
		"../templates/base.html",
		"../templates/expenses.html",
		"../templates/expenses_results.html",
		"../templates/expense_rows.html",
		"../templates/expense_row.html",
	))
	app.Templates["expense_edit_row.html"] = template.Must(template.New("expense_edit_row.html").Funcs(funcMap).ParseFiles("../templates/expense_edit_row.html"))

	// 1. Save custom vendors in global settings (including duplicates and blank lines)
	saveForm := url.Values{
		"expense_vendors": {"ACME Power\nGlobex Telecom\nACME Power\n  \nInitech Landlord\n"},
	}
	saveReq := httptest.NewRequest(http.MethodPost, "/settings/expense-vendors", strings.NewReader(saveForm.Encode()))
	saveReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	saveRec := httptest.NewRecorder()
	app.SaveExpenseVendorsHandler(saveRec, saveReq)
	if saveRec.Code != http.StatusOK {
		t.Fatalf("SaveExpenseVendorsHandler failed: %d %s", saveRec.Code, saveRec.Body.String())
	}

	// 2. SystemSettingsHandler renders the saved vendor list
	sysReq := httptest.NewRequest(http.MethodGet, "/settings/system", nil)
	sysRec := httptest.NewRecorder()
	app.SystemSettingsHandler(sysRec, sysReq)
	if sysRec.Code != http.StatusOK {
		t.Fatalf("SystemSettingsHandler failed: %d", sysRec.Code)
	}
	sysBody := sysRec.Body.String()
	if !strings.Contains(sysBody, "ACME Power") || !strings.Contains(sysBody, "Globex Telecom") || !strings.Contains(sysBody, "Initech Landlord") {
		t.Fatalf("expected custom vendors in system_settings.html")
	}

	// 3. ExpensesHandler renders Vendor / Payee as a <select> with custom vendors and collapsible filter group
	expReq := httptest.NewRequest(http.MethodGet, "/expenses", nil)
	expRec := httptest.NewRecorder()
	app.ExpensesHandler(expRec, expReq)
	if expRec.Code != http.StatusOK {
		t.Fatalf("ExpensesHandler failed: %d", expRec.Code)
	}
	expBody := expRec.Body.String()
	if !strings.Contains(expBody, `<select id="exp_vendor" name="vendor_payee"`) {
		t.Fatalf("expected vendor_payee to be a select dropdown in expenses.html")
	}
	if !strings.Contains(expBody, `<option value="ACME Power">ACME Power</option>`) || !strings.Contains(expBody, `<option value="Globex Telecom">Globex Telecom</option>`) {
		t.Fatalf("expected custom vendors inside expenses.html dropdown")
	}
	if !strings.Contains(expBody, `mobile-filter-toggle-btn`) || !strings.Contains(expBody, `filter-collapsible-group`) {
		t.Fatalf("expected responsive mobile-filter-toggle-btn and filter-collapsible-group in expenses.html")
	}

	// 4. EditExpenseFormHandler preserves legacy/custom vendor not in global list
	var legacyID int64
	err := db.DB.QueryRow(`
		INSERT INTO expenses (expense_date, category, description, vendor_payee, amount, payment_method, status, is_payroll)
		VALUES ('2026-05-01', 'Misc', 'Legacy Vendor Bill', 'Old One-Off Vendor', 500, 'Cash', 'Paid', 0)
		RETURNING id
	`).Scan(&legacyID)
	if err != nil {
		t.Fatalf("insert legacy expense: %v", err)
	}
	editReq := httptest.NewRequest(http.MethodGet, "/expenses/edit/"+strconv.FormatInt(legacyID, 10), nil)
	editReq.SetPathValue("id", strconv.FormatInt(legacyID, 10))
	editRec := httptest.NewRecorder()
	app.EditExpenseFormHandler(editRec, editReq)
	if editRec.Code != http.StatusOK {
		t.Fatalf("EditExpenseFormHandler failed: %d", editRec.Code)
	}
	editBody := editRec.Body.String()
	if !strings.Contains(editBody, `<select name="vendor_payee"`) {
		t.Fatalf("expected vendor_payee select in expense_edit_row.html")
	}
	if !strings.Contains(editBody, `<option value="Old One-Off Vendor" selected>Old One-Off Vendor</option>`) {
		t.Fatalf("expected legacy vendor to be preserved as selected option on edit")
	}
}
