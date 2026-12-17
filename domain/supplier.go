package domain

import (
	"errors"
	"strings"
)

// Supplier represents a supplier domain entity.
type Supplier struct {
	ID            int
	Code          string
	Name          string
	TINNo         string
	Address       string
	ContactPerson string
	Phone         string
	Email         string
	PaymentTerms  string
	Notes         string
}

// NewSupplier creates a validated Supplier entity.
func NewSupplier(id int, code, name, tinNo, address, contactPerson, phone, email, paymentTerms, notes string) (Supplier, error) {
	trimmedCode := strings.TrimSpace(code)
	trimmedName := strings.TrimSpace(name)

	if trimmedCode == "" {
		return Supplier{}, errors.New("supplier code cannot be empty")
	}
	if trimmedName == "" {
		return Supplier{}, errors.New("supplier name cannot be empty")
	}

	terms := strings.TrimSpace(paymentTerms)
	if terms == "" {
		terms = "Net 30 Days"
	}

	return Supplier{
		ID:            id,
		Code:          trimmedCode,
		Name:          trimmedName,
		TINNo:         strings.TrimSpace(tinNo),
		Address:       strings.TrimSpace(address),
		ContactPerson: strings.TrimSpace(contactPerson),
		Phone:         strings.TrimSpace(phone),
		Email:         strings.TrimSpace(email),
		PaymentTerms:  terms,
		Notes:         strings.TrimSpace(notes),
	}, nil
}
