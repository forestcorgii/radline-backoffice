package domain_test

import (
	"testing"
	"time"

	"rav/domain"
)

func TestValidateExpense(t *testing.T) {
	now := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		expense *domain.Expense
		wantErr bool
	}{
		{
			name:    "nil expense",
			expense: nil,
			wantErr: true,
		},
		{
			name: "valid operating expense",
			expense: &domain.Expense{
				ExpenseDate:   now,
				Category:      "Utilities",
				Description:   "Electricity Bill",
				Amount:        4500.50,
				PaymentMethod: "Bank Transfer",
				Status:        domain.ExpenseStatusPaid,
			},
			wantErr: false,
		},
		{
			name: "valid recurring expense",
			expense: &domain.Expense{
				ExpenseDate:        now,
				Category:           "Rent",
				Description:        "Warehouse Lease",
				Amount:             25000,
				PaymentMethod:      "Check",
				Status:             domain.ExpenseStatusPending,
				IsRecurring:        true,
				RecurrenceInterval: domain.RecurrenceMonthly,
			},
			wantErr: false,
		},
		{
			name: "valid payroll expense",
			expense: &domain.Expense{
				ExpenseDate:  now,
				Category:     "Payroll",
				Amount:       18000,
				Status:       domain.ExpenseStatusPaid,
				IsPayroll:    true,
				EmployeeName: "Juan Dela Cruz",
				PayPeriod:    "May 1-15, 2026",
			},
			wantErr: false,
		},
		{
			name: "zero amount fails",
			expense: &domain.Expense{
				ExpenseDate: now,
				Category:    "Supplies",
				Description: "Office Paper",
				Amount:      0,
				Status:      domain.ExpenseStatusPaid,
			},
			wantErr: true,
		},
		{
			name: "negative amount fails",
			expense: &domain.Expense{
				ExpenseDate: now,
				Category:    "Supplies",
				Description: "Office Paper",
				Amount:      -100,
				Status:      domain.ExpenseStatusPaid,
			},
			wantErr: true,
		},
		{
			name: "missing expense date fails",
			expense: &domain.Expense{
				Category:    "Supplies",
				Description: "Office Paper",
				Amount:      500,
				Status:      domain.ExpenseStatusPaid,
			},
			wantErr: true,
		},
		{
			name: "invalid status fails",
			expense: &domain.Expense{
				ExpenseDate: now,
				Category:    "Supplies",
				Description: "Office Paper",
				Amount:      500,
				Status:      "Cancelled",
			},
			wantErr: true,
		},
		{
			name: "missing description on non-payroll fails",
			expense: &domain.Expense{
				ExpenseDate: now,
				Category:    "Supplies",
				Description: "   ",
				Amount:      500,
				Status:      domain.ExpenseStatusPaid,
			},
			wantErr: true,
		},
		{
			name: "missing employee name on payroll fails",
			expense: &domain.Expense{
				ExpenseDate:  now,
				Category:     "Payroll",
				Amount:       15000,
				Status:       domain.ExpenseStatusPaid,
				IsPayroll:    true,
				EmployeeName: "",
			},
			wantErr: true,
		},
		{
			name: "recurring without valid interval fails",
			expense: &domain.Expense{
				ExpenseDate: now,
				Category:    "Rent",
				Description: "Office Rent",
				Amount:      15000,
				Status:      domain.ExpenseStatusPending,
				IsRecurring: true,
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := domain.ValidateExpense(tc.expense)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateExpense() error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestComputeNextDueDate(t *testing.T) {
	base := time.Date(2026, 5, 10, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		interval domain.RecurrenceInterval
		want     time.Time
	}{
		{domain.RecurrenceWeekly, time.Date(2026, 5, 17, 0, 0, 0, 0, time.UTC)},
		{domain.RecurrenceMonthly, time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC)},
		{domain.RecurrenceQuarterly, time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)},
		{domain.RecurrenceYearly, time.Date(2027, 5, 10, 0, 0, 0, 0, time.UTC)},
		{domain.RecurrenceNone, time.Time{}},
	}

	for _, tc := range tests {
		got := domain.ComputeNextDueDate(base, tc.interval)
		if !got.Equal(tc.want) {
			t.Errorf("ComputeNextDueDate(%v, %q) = %v, want %v", base, tc.interval, got, tc.want)
		}
	}
}

func TestShouldSyncToCalendar(t *testing.T) {
	now := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	future := now.AddDate(0, 0, 14)

	if (&domain.Expense{
		ExpenseDate: now,
		Status:      domain.ExpenseStatusPaid,
		IsRecurring: false,
	}).ShouldSyncToCalendar() {
		t.Error("non-recurring Paid expense should not sync to calendar")
	}

	if !(&domain.Expense{
		ExpenseDate: now,
		DueDate:     &future,
		Status:      domain.ExpenseStatusPending,
		IsRecurring: false,
	}).ShouldSyncToCalendar() {
		t.Error("Pending expense with due date should sync to calendar")
	}

	if !(&domain.Expense{
		ExpenseDate:        now,
		Status:             domain.ExpenseStatusPaid,
		IsRecurring:        true,
		RecurrenceInterval: domain.RecurrenceMonthly,
	}).ShouldSyncToCalendar() {
		t.Error("Recurring expense should sync to calendar")
	}

	var nilExp *domain.Expense
	if nilExp.ShouldSyncToCalendar() {
		t.Error("nil expense should not sync to calendar")
	}
}
