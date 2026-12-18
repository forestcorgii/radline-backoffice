package models

import "time"

type Expense struct {
	ID                 int64      `db:"id"`
	ExpenseDate        time.Time  `db:"expense_date"`
	DueDate            *time.Time `db:"due_date"`
	Category           string     `db:"category"`
	Description        string     `db:"description"`
	VendorPayee        string     `db:"vendor_payee"`
	ReferenceNo        string     `db:"reference_no"`
	Amount             float64    `db:"amount"`
	PaymentMethod      string     `db:"payment_method"`
	Status             string     `db:"status"`
	IsRecurring        bool       `db:"is_recurring"`
	RecurrenceInterval string     `db:"recurrence_interval"`
	NextDueDate        *time.Time `db:"next_due_date"`
	IsPayroll          bool       `db:"is_payroll"`
	EmployeeName       string     `db:"employee_name"`
	PayPeriod          string     `db:"pay_period"`
	Notes              string     `db:"notes"`
	ReminderID         *int64     `db:"reminder_id"`
	CreatedAt          time.Time  `db:"created_at"`
}

type ExpenseSummary struct {
	TotalPaid      float64 `db:"total_paid"`
	TotalPending   float64 `db:"total_pending"`
	RecurringCount int     `db:"recurring_count"`
	TotalCount     int     `db:"total_count"`
}

type ExpenseFilter struct {
	Search    string
	Category  string
	Status    string
	Recurring string
	IsPayroll bool
	Limit     int
}
