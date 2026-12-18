package domain

import (
	"errors"
	"strings"
	"time"
)

type ExpenseStatus string

const (
	ExpenseStatusPaid    ExpenseStatus = "Paid"
	ExpenseStatusPending ExpenseStatus = "Pending"
)

type RecurrenceInterval string

const (
	RecurrenceNone      RecurrenceInterval = ""
	RecurrenceWeekly    RecurrenceInterval = "Weekly"
	RecurrenceMonthly   RecurrenceInterval = "Monthly"
	RecurrenceQuarterly RecurrenceInterval = "Quarterly"
	RecurrenceYearly    RecurrenceInterval = "Yearly"
)

var ExpenseCategories = []string{
	"Utilities",
	"Rent",
	"Supplies",
	"Payroll",
	"Transportation",
	"Marketing",
	"Maintenance",
	"Taxes & Permits",
	"Misc",
}

var PaymentMethods = []string{
	"Cash",
	"Bank Transfer",
	"GCash/E-Wallet",
	"Check",
	"Credit Card",
}

// Expense represents an operating expense or payroll disbursement.
type Expense struct {
	ID                 int64              `json:"id" db:"id"`
	ExpenseDate        time.Time          `json:"expense_date" db:"expense_date"`
	DueDate            *time.Time         `json:"due_date" db:"due_date"`
	Category           string             `json:"category" db:"category"`
	Description        string             `json:"description" db:"description"`
	VendorPayee        string             `json:"vendor_payee" db:"vendor_payee"`
	ReferenceNo        string             `json:"reference_no" db:"reference_no"`
	Amount             float64            `json:"amount" db:"amount"`
	PaymentMethod      string             `json:"payment_method" db:"payment_method"`
	Status             ExpenseStatus      `json:"status" db:"status"`
	IsRecurring        bool               `json:"is_recurring" db:"is_recurring"`
	RecurrenceInterval RecurrenceInterval `json:"recurrence_interval" db:"recurrence_interval"`
	NextDueDate        *time.Time         `json:"next_due_date" db:"next_due_date"`
	IsPayroll          bool               `json:"is_payroll" db:"is_payroll"`
	EmployeeName       string             `json:"employee_name" db:"employee_name"`
	PayPeriod          string             `json:"pay_period" db:"pay_period"`
	Notes              string             `json:"notes" db:"notes"`
	ReminderID         *int64             `json:"reminder_id" db:"reminder_id"`
	CreatedAt          time.Time          `json:"created_at" db:"created_at"`
}

func IsValidRecurrenceInterval(interval RecurrenceInterval) bool {
	switch interval {
	case RecurrenceWeekly, RecurrenceMonthly, RecurrenceQuarterly, RecurrenceYearly:
		return true
	default:
		return false
	}
}

func ValidateExpense(e *Expense) error {
	if e == nil {
		return errors.New("expense is required")
	}
	if e.Amount <= 0 {
		return errors.New("amount must be greater than zero")
	}
	if e.ExpenseDate.IsZero() {
		return errors.New("expense date is required")
	}
	if e.Status != ExpenseStatusPaid && e.Status != ExpenseStatusPending {
		return errors.New("status must be Paid or Pending")
	}
	if strings.TrimSpace(e.Category) == "" {
		return errors.New("category is required")
	}
	if e.IsPayroll {
		if strings.TrimSpace(e.EmployeeName) == "" {
			return errors.New("employee name is required for payroll")
		}
	} else {
		if strings.TrimSpace(e.Description) == "" {
			return errors.New("description is required")
		}
	}
	if e.IsRecurring && !IsValidRecurrenceInterval(e.RecurrenceInterval) {
		return errors.New("recurrence interval must be Weekly, Monthly, Quarterly, or Yearly")
	}
	return nil
}

// EffectiveDueDate returns DueDate if present, NextDueDate if present, otherwise ExpenseDate.
func (e *Expense) EffectiveDueDate() time.Time {
	if e == nil {
		return time.Time{}
	}
	if e.DueDate != nil && !e.DueDate.IsZero() {
		return *e.DueDate
	}
	if e.NextDueDate != nil && !e.NextDueDate.IsZero() {
		return *e.NextDueDate
	}
	return e.ExpenseDate
}

// ShouldSyncToCalendar returns true if the expense is recurring or is an unsettled Pending payment.
func (e *Expense) ShouldSyncToCalendar() bool {
	if e == nil {
		return false
	}
	if e.IsRecurring {
		return true
	}
	return e.Status == ExpenseStatusPending && !e.EffectiveDueDate().IsZero()
}

// ComputeNextDueDate calculates the next cycle due date for a recurring expense.
func ComputeNextDueDate(from time.Time, interval RecurrenceInterval) time.Time {
	if from.IsZero() {
		return time.Time{}
	}
	switch interval {
	case RecurrenceWeekly:
		return from.AddDate(0, 0, 7)
	case RecurrenceMonthly:
		return from.AddDate(0, 1, 0)
	case RecurrenceQuarterly:
		return from.AddDate(0, 3, 0)
	case RecurrenceYearly:
		return from.AddDate(1, 0, 0)
	default:
		return time.Time{}
	}
}
