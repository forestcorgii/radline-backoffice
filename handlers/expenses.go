package handlers

import (
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"rav/db"
	"rav/domain"
	"rav/models"
)

type expensesPageData struct {
	Expenses       []models.Expense
	Summary        models.ExpenseSummary
	Filter         models.ExpenseFilter
	Categories     []string
	PaymentMethods []string
	Vendors        []string
	TodayStr       string
	IsPayrollPage  bool
}

func parseExpenseDateInput(val string, fallback time.Time) time.Time {
	val = strings.TrimSpace(val)
	if val == "" {
		return fallback
	}
	if t, err := time.Parse("2006-01-02", val); err == nil {
		return t
	}
	if t, err := time.Parse(time.RFC3339, val); err == nil {
		return t
	}
	return fallback
}

func parseOptionalExpenseDate(val string) *time.Time {
	val = strings.TrimSpace(val)
	if val == "" {
		return nil
	}
	if t, err := time.Parse("2006-01-02", val); err == nil {
		return &t
	}
	if t, err := time.Parse(time.RFC3339, val); err == nil {
		return &t
	}
	return nil
}

func (app *App) loadExpensesPageData(r *http.Request, isPayroll bool) (expensesPageData, error) {
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	category := strings.TrimSpace(r.URL.Query().Get("category"))
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	recurring := strings.TrimSpace(r.URL.Query().Get("recurring"))
	limit := GetLimitParam(r)

	where := []string{"is_payroll = ?"}
	args := []interface{}{isPayroll}

	if search != "" {
		where = append(where, "(LOWER(description) LIKE LOWER(?) OR LOWER(vendor_payee) LIKE LOWER(?) OR LOWER(reference_no) LIKE LOWER(?) OR LOWER(employee_name) LIKE LOWER(?) OR LOWER(pay_period) LIKE LOWER(?))")
		term := "%" + search + "%"
		args = append(args, term, term, term, term, term)
	}
	if category != "" && category != "All" {
		where = append(where, "category = ?")
		args = append(args, category)
	}
	if status != "" && status != "All" {
		where = append(where, "status = ?")
		args = append(args, status)
	}
	if recurring == "yes" {
		where = append(where, "is_recurring = ?")
		args = append(args, true)
	} else if recurring == "no" {
		where = append(where, "is_recurring = ?")
		args = append(args, false)
	}

	whereSQL := " WHERE " + strings.Join(where, " AND ")

	var expenses []models.Expense
	listSQL := `
		SELECT id, expense_date, due_date, category, description, vendor_payee, reference_no,
		       amount, payment_method, status, is_recurring, recurrence_interval, next_due_date,
		       is_payroll, employee_name, pay_period, notes, reminder_id, created_at
		FROM expenses
	` + whereSQL + " ORDER BY expense_date DESC, id DESC LIMIT ?"
	listArgs := append(append([]interface{}{}, args...), limit)
	if err := db.DB.Select(&expenses, listSQL, listArgs...); err != nil {
		return expensesPageData{}, err
	}

	var summary models.ExpenseSummary
	summarySQL := `
		SELECT
			COALESCE(SUM(CASE WHEN status = 'Paid' THEN amount ELSE 0 END), 0.0) AS total_paid,
			COALESCE(SUM(CASE WHEN status = 'Pending' THEN amount ELSE 0 END), 0.0) AS total_pending,
			COALESCE(SUM(CASE WHEN is_recurring THEN 1 ELSE 0 END), 0) AS recurring_count,
			COUNT(*) AS total_count
		FROM expenses
		WHERE is_payroll = ?
	`
	if err := db.DB.Get(&summary, summarySQL, isPayroll); err != nil {
		return expensesPageData{}, err
	}

	return expensesPageData{
		Expenses: expenses,
		Summary:  summary,
		Filter: models.ExpenseFilter{
			Search:    search,
			Category:  category,
			Status:    status,
			Recurring: recurring,
			IsPayroll: isPayroll,
			Limit:     limit,
		},
		Categories:     domain.ExpenseCategories,
		PaymentMethods: domain.PaymentMethods,
		Vendors:        getExpenseVendors(),
		TodayStr:       time.Now().Format("2006-01-02"),
		IsPayrollPage:  isPayroll,
	}, nil
}

// ExpensesHandler renders the operating expenses page or HTMX results fragment.
func (app *App) ExpensesHandler(w http.ResponseWriter, r *http.Request) {
	data, err := app.loadExpensesPageData(r, false)
	if err != nil {
		http.Error(w, "Failed to load expenses", http.StatusInternalServerError)
		return
	}

	if r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-Target") != "main-content" {
		app.Render(w, "expenses_results.html", data)
		return
	}
	app.RenderPage(w, r, "expenses.html", data)
}

// PayrollsHandler renders the payrolls sub-menu page or HTMX results fragment.
func (app *App) PayrollsHandler(w http.ResponseWriter, r *http.Request) {
	data, err := app.loadExpensesPageData(r, true)
	if err != nil {
		http.Error(w, "Failed to load payrolls", http.StatusInternalServerError)
		return
	}

	if r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-Target") != "main-content" {
		app.Render(w, "expenses_results.html", data)
		return
	}
	app.RenderPage(w, r, "payrolls.html", data)
}

func buildExpenseReminderPayload(exp *domain.Expense) (title string, details string, priority domain.ReminderPriority, dueDate time.Time) {
	if exp.IsPayroll {
		title = fmt.Sprintf("Payroll: %s (₱%.2f)", exp.EmployeeName, exp.Amount)
		priority = domain.PriorityHigh
	} else {
		title = fmt.Sprintf("Expense: %s (₱%.2f)", exp.Description, exp.Amount)
		priority = domain.PriorityMedium
	}

	var parts []string
	parts = append(parts, "Category: "+exp.Category)
	if strings.TrimSpace(exp.VendorPayee) != "" {
		parts = append(parts, "Payee: "+exp.VendorPayee)
	}
	if strings.TrimSpace(exp.PayPeriod) != "" {
		parts = append(parts, "Pay Period: "+exp.PayPeriod)
	}
	if strings.TrimSpace(exp.ReferenceNo) != "" {
		parts = append(parts, "Ref #: "+exp.ReferenceNo)
	}
	if exp.IsRecurring && exp.RecurrenceInterval != "" {
		parts = append(parts, "Recurring: "+string(exp.RecurrenceInterval))
	}
	details = strings.Join(parts, " | ")

	if exp.Status == domain.ExpenseStatusPaid && exp.IsRecurring && exp.NextDueDate != nil && !exp.NextDueDate.IsZero() {
		dueDate = *exp.NextDueDate
	} else {
		dueDate = exp.EffectiveDueDate()
	}
	return title, details, priority, dueDate
}

func syncExpenseReminder(tx *db.TxConn, exp *domain.Expense) error {
	if !exp.ShouldSyncToCalendar() {
		if exp.ReminderID != nil && *exp.ReminderID > 0 && exp.Status == domain.ExpenseStatusPaid {
			_, _ = tx.Exec("UPDATE reminders SET status = ? WHERE id = ?", string(domain.StatusCompleted), *exp.ReminderID)
		}
		return nil
	}

	title, details, priority, dueDate := buildExpenseReminderPayload(exp)
	if dueDate.IsZero() {
		return nil
	}

	if exp.ReminderID != nil && *exp.ReminderID > 0 {
		var existingStatus string
		err := tx.Get(&existingStatus, "SELECT status FROM reminders WHERE id = ?", *exp.ReminderID)
		if err == nil && existingStatus == string(domain.StatusPending) {
			_, err = tx.Exec(
				"UPDATE reminders SET title = ?, details = ?, due_date = ?, priority = ?, category = ? WHERE id = ?",
				title, details, dueDate, string(priority), "Payment", *exp.ReminderID,
			)
			return err
		}
	}

	var remID int64
	err := tx.QueryRow(
		"INSERT INTO reminders (title, details, due_date, priority, category, status) VALUES (?, ?, ?, ?, ?, ?) RETURNING id",
		title, details, dueDate, string(priority), "Payment", string(domain.StatusPending),
	).Scan(&remID)
	if err != nil {
		return err
	}
	exp.ReminderID = &remID
	_, err = tx.Exec("UPDATE expenses SET reminder_id = ? WHERE id = ?", remID, exp.ID)
	return err
}

func parseExpenseFromRequest(r *http.Request) (domain.Expense, error) {
	amount, err := strconv.ParseFloat(strings.TrimSpace(r.FormValue("amount")), 64)
	if err != nil {
		amount = 0
	}

	isPayroll := r.FormValue("is_payroll") == "true" || r.FormValue("is_payroll") == "1" || r.FormValue("is_payroll") == "on"
	isRecurring := r.FormValue("is_recurring") == "true" || r.FormValue("is_recurring") == "1" || r.FormValue("is_recurring") == "on"
	interval := domain.RecurrenceInterval(strings.TrimSpace(r.FormValue("recurrence_interval")))
	if !isRecurring {
		interval = domain.RecurrenceNone
	}

	category := strings.TrimSpace(r.FormValue("category"))
	if category == "" {
		if isPayroll {
			category = "Payroll"
		} else {
			category = "Misc"
		}
	}

	paymentMethod := strings.TrimSpace(r.FormValue("payment_method"))
	if paymentMethod == "" {
		paymentMethod = "Cash"
	}

	status := domain.ExpenseStatus(strings.TrimSpace(r.FormValue("status")))
	if status == "" {
		status = domain.ExpenseStatusPaid
	}

	expDate := parseExpenseDateInput(r.FormValue("expense_date"), time.Now())
	dueDate := parseOptionalExpenseDate(r.FormValue("due_date"))

	description := strings.TrimSpace(r.FormValue("description"))
	employeeName := strings.TrimSpace(r.FormValue("employee_name"))
	payPeriod := strings.TrimSpace(r.FormValue("pay_period"))
	vendorPayee := strings.TrimSpace(r.FormValue("vendor_payee"))
	if isPayroll && vendorPayee == "" {
		vendorPayee = employeeName
	}
	if isPayroll && description == "" && employeeName != "" {
		if payPeriod != "" {
			description = fmt.Sprintf("Payroll - %s (%s)", employeeName, payPeriod)
		} else {
			description = fmt.Sprintf("Payroll - %s", employeeName)
		}
	}

	var nextDue *time.Time
	if isRecurring && domain.IsValidRecurrenceInterval(interval) {
		base := expDate
		if dueDate != nil && !dueDate.IsZero() {
			base = *dueDate
		}
		if status == domain.ExpenseStatusPending {
			b := base
			nextDue = &b
		} else {
			n := domain.ComputeNextDueDate(base, interval)
			nextDue = &n
		}
	}

	exp := domain.Expense{
		ExpenseDate:        expDate,
		DueDate:            dueDate,
		Category:           category,
		Description:        description,
		VendorPayee:        vendorPayee,
		ReferenceNo:        strings.TrimSpace(r.FormValue("reference_no")),
		Amount:             amount,
		PaymentMethod:      paymentMethod,
		Status:             status,
		IsRecurring:        isRecurring,
		RecurrenceInterval: interval,
		NextDueDate:        nextDue,
		IsPayroll:          isPayroll,
		EmployeeName:       employeeName,
		PayPeriod:          payPeriod,
		Notes:              strings.TrimSpace(r.FormValue("notes")),
	}
	return exp, domain.ValidateExpense(&exp)
}

// AddExpenseHandler creates a new operating expense or payroll record and syncs calendar reminders.
func (app *App) AddExpenseHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	exp, err := parseExpenseFromRequest(r)
	if err != nil {
		setToastTrigger(w, "error", err.Error())
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	tx, err := db.DB.Beginx()
	if err != nil {
		setToastTrigger(w, "error", "Failed to start database transaction.")
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	var id int64
	err = tx.QueryRow(`
		INSERT INTO expenses (
			expense_date, due_date, category, description, vendor_payee, reference_no,
			amount, payment_method, status, is_recurring, recurrence_interval, next_due_date,
			is_payroll, employee_name, pay_period, notes
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id
	`,
		exp.ExpenseDate, exp.DueDate, exp.Category, exp.Description, exp.VendorPayee, exp.ReferenceNo,
		exp.Amount, exp.PaymentMethod, string(exp.Status), exp.IsRecurring, string(exp.RecurrenceInterval), exp.NextDueDate,
		exp.IsPayroll, exp.EmployeeName, exp.PayPeriod, exp.Notes,
	).Scan(&id)
	if err != nil {
		log.Printf("AddExpenseHandler insert error: %v", err)
		setToastTrigger(w, "error", "Failed to save expense.")
		http.Error(w, "Failed to save expense", http.StatusInternalServerError)
		return
	}
	exp.ID = id

	if err := syncExpenseReminder(tx, &exp); err != nil {
		setToastTrigger(w, "error", "Saved expense, but failed to sync calendar reminder.")
		http.Error(w, "Failed to sync reminder", http.StatusInternalServerError)
		return
	}

	if err := tx.Commit(); err != nil {
		setToastTrigger(w, "error", "Failed to commit expense.")
		http.Error(w, "Commit failed", http.StatusInternalServerError)
		return
	}

	entityLabel := "Expense"
	if exp.IsPayroll {
		entityLabel = "Payroll"
	}
	app.LogActivity(r, "CREATE", entityLabel, strconv.FormatInt(id, 10), fmt.Sprintf("%s: ₱%.2f (%s)", exp.Description, exp.Amount, exp.Status))

	msg := "Expense recorded."
	if exp.IsPayroll {
		msg = "Payroll recorded."
	}
	if exp.ReminderID != nil {
		msg += " Synced to Calendar."
	}
	setToastTrigger(w, "success", msg, "refreshExpenses")
	w.WriteHeader(http.StatusOK)
}

func getExpenseModelByID(id int64) (models.Expense, error) {
	var exp models.Expense
	err := db.DB.Get(&exp, `
		SELECT id, expense_date, due_date, category, description, vendor_payee, reference_no,
		       amount, payment_method, status, is_recurring, recurrence_interval, next_due_date,
		       is_payroll, employee_name, pay_period, notes, reminder_id, created_at
		FROM expenses WHERE id = ?
	`, id)
	return exp, err
}

// ExpenseRowHandler renders a single expense row.
func (app *App) ExpenseRowHandler(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Invalid ID", http.StatusBadRequest)
		return
	}
	exp, err := getExpenseModelByID(id)
	if err != nil {
		http.Error(w, "Expense not found", http.StatusNotFound)
		return
	}
	app.Render(w, "expense_row.html", exp)
}

// EditExpenseFormHandler renders the inline edit row for an expense.
func (app *App) EditExpenseFormHandler(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Invalid ID", http.StatusBadRequest)
		return
	}
	exp, err := getExpenseModelByID(id)
	if err != nil {
		http.Error(w, "Expense not found", http.StatusNotFound)
		return
	}
	vendors := getExpenseVendors()
	hasCustomVendor := false
	if trimmedVendor := strings.TrimSpace(exp.VendorPayee); trimmedVendor != "" {
		found := false
		for _, v := range vendors {
			if v == trimmedVendor {
				found = true
				break
			}
		}
		hasCustomVendor = !found
	}
	data := struct {
		Expense         models.Expense
		Categories      []string
		PaymentMethods  []string
		Vendors         []string
		HasCustomVendor bool
	}{
		Expense:         exp,
		Categories:      domain.ExpenseCategories,
		PaymentMethods:  domain.PaymentMethods,
		Vendors:         vendors,
		HasCustomVendor: hasCustomVendor,
	}
	app.Render(w, "expense_edit_row.html", data)
}

// UpdateExpenseHandler updates an existing expense or payroll record and syncs calendar reminders.
func (app *App) UpdateExpenseHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Invalid ID", http.StatusBadRequest)
		return
	}

	existing, err := getExpenseModelByID(id)
	if err != nil {
		http.Error(w, "Expense not found", http.StatusNotFound)
		return
	}

	exp, err := parseExpenseFromRequest(r)
	if err != nil {
		setToastTrigger(w, "error", err.Error())
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	exp.ID = id
	exp.ReminderID = existing.ReminderID

	tx, err := db.DB.Beginx()
	if err != nil {
		setToastTrigger(w, "error", "Failed to start database transaction.")
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	_, err = tx.Exec(`
		UPDATE expenses SET
			expense_date = ?, due_date = ?, category = ?, description = ?, vendor_payee = ?,
			reference_no = ?, amount = ?, payment_method = ?, status = ?, is_recurring = ?,
			recurrence_interval = ?, next_due_date = ?, is_payroll = ?, employee_name = ?,
			pay_period = ?, notes = ?
		WHERE id = ?
	`,
		exp.ExpenseDate, exp.DueDate, exp.Category, exp.Description, exp.VendorPayee,
		exp.ReferenceNo, exp.Amount, exp.PaymentMethod, string(exp.Status), exp.IsRecurring,
		string(exp.RecurrenceInterval), exp.NextDueDate, exp.IsPayroll, exp.EmployeeName,
		exp.PayPeriod, exp.Notes, id,
	)
	if err != nil {
		setToastTrigger(w, "error", "Failed to update expense.")
		http.Error(w, "Update failed", http.StatusInternalServerError)
		return
	}

	if existing.Status == string(domain.ExpenseStatusPaid) && existing.IsRecurring && !exp.IsRecurring && existing.ReminderID != nil && *existing.ReminderID > 0 {
		_, _ = tx.Exec("DELETE FROM reminders WHERE id = ? AND status = ?", *existing.ReminderID, string(domain.StatusPending))
		_, _ = tx.Exec("UPDATE expenses SET reminder_id = NULL WHERE id = ?", id)
		exp.ReminderID = nil
	}

	if err := syncExpenseReminder(tx, &exp); err != nil {
		setToastTrigger(w, "error", "Failed to sync calendar reminder.")
		http.Error(w, "Reminder sync failed", http.StatusInternalServerError)
		return
	}

	if err := tx.Commit(); err != nil {
		setToastTrigger(w, "error", "Failed to commit update.")
		http.Error(w, "Commit failed", http.StatusInternalServerError)
		return
	}

	app.LogActivity(r, "UPDATE", "Expense", strconv.FormatInt(id, 10), fmt.Sprintf("%s: ₱%.2f (%s)", exp.Description, exp.Amount, exp.Status))
	setToastTrigger(w, "success", "Expense updated.", "refreshExpenses")

	updated, err := getExpenseModelByID(id)
	if err != nil {
		http.Error(w, "Failed to reload expense", http.StatusInternalServerError)
		return
	}
	app.Render(w, "expense_row.html", updated)
}

// MarkExpensePaidHandler marks a Pending expense as Paid, completes its linked reminder,
// and if recurring, advances next_due_date and creates a new Pending reminder for the next cycle.
func (app *App) MarkExpensePaidHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Invalid ID", http.StatusBadRequest)
		return
	}

	existing, err := getExpenseModelByID(id)
	if err != nil {
		http.Error(w, "Expense not found", http.StatusNotFound)
		return
	}
	if existing.Status == string(domain.ExpenseStatusPaid) {
		setToastTrigger(w, "info", "Expense is already marked as Paid.")
		app.Render(w, "expense_row.html", existing)
		return
	}

	tx, err := db.DB.Beginx()
	if err != nil {
		setToastTrigger(w, "error", "Failed to start database transaction.")
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	if existing.ReminderID != nil && *existing.ReminderID > 0 {
		_, _ = tx.Exec("UPDATE reminders SET status = ? WHERE id = ?", string(domain.StatusCompleted), *existing.ReminderID)
	}

	var nextDue *time.Time
	var newReminderID *int64 = existing.ReminderID

	if existing.IsRecurring && domain.IsValidRecurrenceInterval(domain.RecurrenceInterval(existing.RecurrenceInterval)) {
		base := existing.ExpenseDate
		if existing.NextDueDate != nil && !existing.NextDueDate.IsZero() {
			base = *existing.NextDueDate
		} else if existing.DueDate != nil && !existing.DueDate.IsZero() {
			base = *existing.DueDate
		}
		computed := domain.ComputeNextDueDate(base, domain.RecurrenceInterval(existing.RecurrenceInterval))
		nextDue = &computed

		domExp := domain.Expense{
			ID:                 existing.ID,
			ExpenseDate:        existing.ExpenseDate,
			DueDate:            existing.DueDate,
			Category:           existing.Category,
			Description:        existing.Description,
			VendorPayee:        existing.VendorPayee,
			ReferenceNo:        existing.ReferenceNo,
			Amount:             existing.Amount,
			PaymentMethod:      existing.PaymentMethod,
			Status:             domain.ExpenseStatusPaid,
			IsRecurring:        true,
			RecurrenceInterval: domain.RecurrenceInterval(existing.RecurrenceInterval),
			NextDueDate:        nextDue,
			IsPayroll:          existing.IsPayroll,
			EmployeeName:       existing.EmployeeName,
			PayPeriod:          existing.PayPeriod,
		}
		title, details, priority, remDue := buildExpenseReminderPayload(&domExp)
		var remID int64
		err = tx.QueryRow(
			"INSERT INTO reminders (title, details, due_date, priority, category, status) VALUES (?, ?, ?, ?, ?, ?) RETURNING id",
			title, details, remDue, string(priority), "Payment", string(domain.StatusPending),
		).Scan(&remID)
		if err != nil {
			setToastTrigger(w, "error", "Failed to schedule next recurring reminder.")
			http.Error(w, "Failed to schedule reminder", http.StatusInternalServerError)
			return
		}
		newReminderID = &remID
	}

	_, err = tx.Exec(
		"UPDATE expenses SET status = ?, next_due_date = ?, reminder_id = ? WHERE id = ?",
		string(domain.ExpenseStatusPaid), nextDue, newReminderID, id,
	)
	if err != nil {
		setToastTrigger(w, "error", "Failed to mark expense as paid.")
		http.Error(w, "Update failed", http.StatusInternalServerError)
		return
	}

	if err := tx.Commit(); err != nil {
		setToastTrigger(w, "error", "Failed to commit payment.")
		http.Error(w, "Commit failed", http.StatusInternalServerError)
		return
	}

	app.LogActivity(r, "MARK_PAID", "Expense", strconv.FormatInt(id, 10), fmt.Sprintf("Marked paid: %s (₱%.2f)", existing.Description, existing.Amount))

	msg := "Marked as Paid."
	if existing.IsRecurring && nextDue != nil {
		msg = fmt.Sprintf("Marked as Paid. Next cycle scheduled for %s.", nextDue.Format("Jan 02, 2006"))
	}
	setToastTrigger(w, "success", msg, "refreshExpenses")

	updated, err := getExpenseModelByID(id)
	if err != nil {
		http.Error(w, "Failed to reload expense", http.StatusInternalServerError)
		return
	}
	app.Render(w, "expense_row.html", updated)
}

// DeleteExpenseHandler deletes an expense and cleans up any linked Pending calendar reminder.
func (app *App) DeleteExpenseHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Invalid ID", http.StatusBadRequest)
		return
	}

	existing, err := getExpenseModelByID(id)
	if err != nil {
		http.Error(w, "Expense not found", http.StatusNotFound)
		return
	}

	tx, err := db.DB.Beginx()
	if err != nil {
		setToastTrigger(w, "error", "Failed to start database transaction.")
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	if _, err := tx.Exec("DELETE FROM expenses WHERE id = ?", id); err != nil {
		setToastTrigger(w, "error", "Failed to delete expense.")
		http.Error(w, "Delete failed", http.StatusInternalServerError)
		return
	}

	if existing.ReminderID != nil && *existing.ReminderID > 0 {
		_, _ = tx.Exec("DELETE FROM reminders WHERE id = ? AND status = ?", *existing.ReminderID, string(domain.StatusPending))
	}

	if err := tx.Commit(); err != nil {
		setToastTrigger(w, "error", "Failed to commit deletion.")
		http.Error(w, "Commit failed", http.StatusInternalServerError)
		return
	}

	app.LogActivity(r, "DELETE", "Expense", strconv.FormatInt(id, 10), fmt.Sprintf("Deleted: %s (₱%.2f)", existing.Description, existing.Amount))
	setToastTrigger(w, "success", "Expense deleted.", "refreshExpenses")
	w.WriteHeader(http.StatusOK)
}
