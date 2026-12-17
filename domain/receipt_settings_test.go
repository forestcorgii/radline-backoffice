package domain_test

import (
	"testing"

	"rav/domain"
)

func TestNewReceiptNumberSettings(t *testing.T) {
	s := domain.NewReceiptNumberSettings("  SI-0010 ", " DR-0005  ", "  SR-0002 ")
	if s.LastSI != "SI-0010" {
		t.Errorf("expected LastSI 'SI-0010', got %q", s.LastSI)
	}
	if s.LastDR != "DR-0005" {
		t.Errorf("expected LastDR 'DR-0005', got %q", s.LastDR)
	}
	if s.LastOtherReceipt != "SR-0002" {
		t.Errorf("expected LastOtherReceipt 'SR-0002', got %q", s.LastOtherReceipt)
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
	s := domain.NewReceiptNumberSettings("SI-0041", "DR-0009", "SR-0100")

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
	if got := s.NextForDocType("OR"); got != "SR-0101" {
		t.Errorf("expected other doc type 'OR' to use LastOtherReceipt, got %q", got)
	}

	empty := domain.ReceiptNumberSettings{}
	if got := empty.NextForDocType("SI"); got != "" {
		t.Errorf("expected empty next SI when unconfigured, got %q", got)
	}

	updated := s.WithUpdatedDocNumber("DR", "DR-0050")
	if updated.LastDR != "DR-0050" || updated.LastSI != "SI-0041" || updated.LastOtherReceipt != "SR-0100" {
		t.Errorf("unexpected WithUpdatedDocNumber result for DR: %+v", updated)
	}

	updatedOther := updated.WithUpdatedDocNumber("SR", "SR-0200")
	if updatedOther.LastOtherReceipt != "SR-0200" {
		t.Errorf("unexpected WithUpdatedDocNumber result for SR: %+v", updatedOther)
	}
}
