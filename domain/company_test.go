package domain_test

import (
	"testing"

	"rav/domain"
)

func TestNewCompanyDetails_Validation(t *testing.T) {
	tests := []struct {
		name      string
		compName  string
		tagline   string
		tin       string
		address   string
		phone     string
		email     string
		wantErr   bool
		wantName  string
		wantEmail string
	}{
		{
			name:      "valid full company details",
			compName:  "  Acme Industrial Corp  ",
			tagline:   "  Hardware & Parts  ",
			tin:       " 999-888-777-000 ",
			address:   " 123 Main St, Makati ",
			phone:     " (02) 8555-1234 ",
			email:     " info@acme.ph ",
			wantErr:   false,
			wantName:  "Acme Industrial Corp",
			wantEmail: "info@acme.ph",
		},
		{
			name:     "valid minimal company details (name only)",
			compName: "Acme Corp",
			wantErr:  false,
			wantName: "Acme Corp",
		},
		{
			name:     "empty company name fails",
			compName: "",
			wantErr:  true,
		},
		{
			name:     "whitespace-only company name fails",
			compName: "   \t\n  ",
			wantErr:  true,
		},
		{
			name:     "invalid email format fails",
			compName: "Acme Corp",
			email:    "not-an-email",
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := domain.NewCompanyDetails(tt.compName, tt.tagline, tt.tin, tt.address, tt.phone, tt.email)
			if (err != nil) != tt.wantErr {
				t.Fatalf("NewCompanyDetails() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if got.Name != tt.wantName {
				t.Errorf("Name = %q, want %q", got.Name, tt.wantName)
			}
			if got.Email != tt.wantEmail {
				t.Errorf("Email = %q, want %q", got.Email, tt.wantEmail)
			}
		})
	}
}

func TestCompanyDetails_Initial(t *testing.T) {
	tests := []struct {
		name     string
		compName string
		want     string
	}{
		{name: "uppercase ascii", compName: "RAV ENTERPRISES", want: "R"},
		{name: "lowercase trimmed", compName: "  acme corp", want: "A"},
		{name: "empty fallback", compName: "", want: "R"},
		{name: "whitespace fallback", compName: "   ", want: "R"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := domain.CompanyDetails{Name: tt.compName}
			if got := c.Initial(); got != tt.want {
				t.Errorf("Initial() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDefaultCompanyDetails(t *testing.T) {
	def := domain.DefaultCompanyDetails()
	if def.Name == "" {
		t.Fatal("DefaultCompanyDetails().Name must not be empty")
	}
	if def.Initial() != "R" {
		t.Errorf("DefaultCompanyDetails().Initial() = %q, want R", def.Initial())
	}
}
