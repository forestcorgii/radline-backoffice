package domain

import (
	"errors"
	"net/mail"
	"strings"
	"unicode"
)

// CompanyDetails holds the global business identity used across system settings and printable forms.
type CompanyDetails struct {
	Name    string
	Tagline string
	TIN     string
	Address string
	Phone   string
	Email   string
}

// DefaultCompanyDetails returns the fallback company details when none have been configured yet.
func DefaultCompanyDetails() CompanyDetails {
	return CompanyDetails{
		Name:    "RAV ENTERPRISES",
		Tagline: "Auto Parts, Hardware & Industrial Solutions",
		TIN:     "123-456-789-000 · VAT Registered",
		Address: "RAV Main Warehouse, Gate 2",
		Phone:   "(02) 8123-4567",
		Email:   "sales@rav.ph",
	}
}

// NewCompanyDetails validates and constructs a CompanyDetails value object.
func NewCompanyDetails(name, tagline, tin, address, phone, email string) (CompanyDetails, error) {
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" {
		return CompanyDetails{}, errors.New("company name is required")
	}

	trimmedEmail := strings.TrimSpace(email)
	if trimmedEmail != "" {
		if _, err := mail.ParseAddress(trimmedEmail); err != nil {
			return CompanyDetails{}, errors.New("invalid company email address")
		}
	}

	return CompanyDetails{
		Name:    trimmedName,
		Tagline: strings.TrimSpace(tagline),
		TIN:     strings.TrimSpace(tin),
		Address: strings.TrimSpace(address),
		Phone:   strings.TrimSpace(phone),
		Email:   trimmedEmail,
	}, nil
}

// Initial returns the uppercase first letter of the company name for logo badges, defaulting to "R".
func (c CompanyDetails) Initial() string {
	for _, r := range strings.TrimSpace(c.Name) {
		return string(unicode.ToUpper(r))
	}
	return "R"
}
