package domain_test

import (
	"testing"

	"rav/domain"
)

func TestNewSupplier(t *testing.T) {
	tests := []struct {
		name          string
		id            int
		code          string
		supplierName  string
		tinNo         string
		address       string
		contactPerson string
		phone         string
		email         string
		paymentTerms  string
		notes         string
		wantErr       bool
		wantCode      string
		wantName      string
		wantTerms     string
	}{
		{
			name:          "valid full supplier",
			id:            1,
			code:          "  ASCD ",
			supplierName:  "  ASCD Trading Corp  ",
			tinNo:         " 123-456-789-000 ",
			address:       " Manila ",
			contactPerson: " Juan Dela Cruz ",
			phone:         " 09171234567 ",
			email:         " sales@ascd.ph ",
			paymentTerms:  " Net 15 Days ",
			notes:         " Primary supplier ",
			wantErr:       false,
			wantCode:      "ASCD",
			wantName:      "ASCD Trading Corp",
			wantTerms:     "Net 15 Days",
		},
		{
			name:         "default payment terms when blank",
			id:           2,
			code:         "RENOWN",
			supplierName: "Renown Enterprises",
			paymentTerms: "   ",
			wantErr:      false,
			wantCode:     "RENOWN",
			wantName:     "Renown Enterprises",
			wantTerms:    "Net 30 Days",
		},
		{
			name:         "empty code rejected",
			id:           0,
			code:         "   ",
			supplierName: "Acme Supplies",
			wantErr:      true,
		},
		{
			name:         "empty name rejected",
			id:           0,
			code:         "SUP-0001",
			supplierName: "   ",
			wantErr:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := domain.NewSupplier(
				tt.id, tt.code, tt.supplierName, tt.tinNo, tt.address,
				tt.contactPerson, tt.phone, tt.email, tt.paymentTerms, tt.notes,
			)
			if (err != nil) != tt.wantErr {
				t.Fatalf("NewSupplier() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if got.Code != tt.wantCode {
				t.Errorf("Code = %q, want %q", got.Code, tt.wantCode)
			}
			if got.Name != tt.wantName {
				t.Errorf("Name = %q, want %q", got.Name, tt.wantName)
			}
			if got.PaymentTerms != tt.wantTerms {
				t.Errorf("PaymentTerms = %q, want %q", got.PaymentTerms, tt.wantTerms)
			}
		})
	}
}
