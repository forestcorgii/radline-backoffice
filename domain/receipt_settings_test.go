package domain_test

import (
	"testing"

	"rav/domain"
)

func TestNewReceiptNumberSettings(t *testing.T) {
	others := []domain.OtherReceiptSetting{
		{DocType: " sr ", LastNumber: " SR-0002 "},
		{DocType: "OR", LastNumber: " OR-0010 "},
		{DocType: "SI", LastNumber: "SI-9999"}, // should be ignored from others
		{DocType: "", LastNumber: "X-1"},        // empty type ignored
	}
	s := domain.NewReceiptNumberSettings("  SI-0010 ", " DR-0005  ", others)
	if s.LastSI != "SI-0010" {
		t.Errorf("expected LastSI 'SI-0010', got %q", s.LastSI)
	}
	if s.LastDR != "DR-0005" {
		t.Errorf("expected LastDR 'DR-0005', got %q", s.LastDR)
	}
	if len(s.OtherReceipts) != 2 {
		t.Fatalf("expected 2 other receipts, got %d: %+v", len(s.OtherReceipts), s.OtherReceipts)
	}
	// Sorted alphabetically: OR, SR
	if s.OtherReceipts[0].DocType != "OR" || s.OtherReceipts[0].LastNumber != "OR-0010" {
		t.Errorf("unexpected first other receipt: %+v", s.OtherReceipts[0])
	}
	if s.OtherReceipts[1].DocType != "SR" || s.OtherReceipts[1].LastNumber != "SR-0002" {
		t.Errorf("unexpected second other receipt: %+v", s.OtherReceipts[1])
	}
}

func TestIncrementDocNumber(t *testing.T) {
	tests := []struct {
		name string
		last string
		want string
	}{
		{name: "empty", last: "", want: ""},
		{name: "whitespace", last: "   ", want: ""},
		{name: "plain integer", last: "100", want: "101"},
		{name: "zero padded integer", last: "0009", want: "0010"},
		{name: "rollover zero padded", last: "0099", want: "0100"},
		{name: "prefixed SI", last: "SI-0001", want: "SI-0002"},
		{name: "prefixed DR with year", last: "DR-2026-0099", want: "DR-2026-0100"},
		{name: "no trailing digits", last: "SI-ABC", want: "SI-ABC-1"},
		{name: "trailing dash no digits", last: "SI-", want: "SI-1"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := domain.IncrementDocNumber(tc.last)
			if got != tc.want {
				t.Errorf("IncrementDocNumber(%q) = %q, want %q", tc.last, got, tc.want)
			}
		})
	}
}

func TestReceiptNumberSettingsNextAndUpdate(t *testing.T) {
	s := domain.NewReceiptNumberSettings("SI-0041", "DR-0009", []domain.OtherReceiptSetting{
		{DocType: "SR", LastNumber: "SR-0100"},
		{DocType: "OR", LastNumber: "OR-0200"},
	})

	if got := s.NextForDocType("SI"); got != "SI-0042" {
		t.Errorf("expected next SI 'SI-0042', got %q", got)
	}
	if got := s.NextForDocType("si"); got != "SI-0042" {
		t.Errorf("expected case-insensitive next SI 'SI-0042', got %q", got)
	}
	if got := s.NextForDocType("DR"); got != "DR-0010" {
		t.Errorf("expected next DR 'DR-0010', got %q", got)
	}
	if got := s.NextForDocType("SR"); got != "SR-0101" {
		t.Errorf("expected next SR 'SR-0101', got %q", got)
	}
	if got := s.NextForDocType("OR"); got != "OR-0201" {
		t.Errorf("expected next OR 'OR-0201', got %q", got)
	}
	if got := s.NextForDocType("CR"); got != "" {
		t.Errorf("expected empty next CR when unconfigured, got %q", got)
	}

	updated := s.WithUpdatedDocNumber("DR", "DR-0050")
	if updated.LastDR != "DR-0050" || updated.LastSI != "SI-0041" {
		t.Errorf("unexpected WithUpdatedDocNumber result for DR: %+v", updated)
	}

	updatedCR := updated.WithUpdatedDocNumber("CR", "CR-0005")
	if got := updatedCR.NextForDocType("CR"); got != "CR-0006" {
		t.Errorf("expected newly added CR 'CR-0006', got %q", got)
	}
}
