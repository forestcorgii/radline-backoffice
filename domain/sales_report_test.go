package domain_test

import (
	"testing"
	"time"

	"rav/domain"
)

func TestSalesReportFilter_ActiveFilterSummary(t *testing.T) {
	t.Run("defaults exclude Cancelled/Return", func(t *testing.T) {
		f := (domain.SalesReportFilter{}).Normalize()
		if f.DocStatus != domain.DocStatusFilterActivePosted {
			t.Fatalf("expected default DocStatus %q, got %q", domain.DocStatusFilterActivePosted, f.DocStatus)
		}
		summary := f.ActiveFilterSummary()
		if len(summary) < 3 {
			t.Fatalf("expected at least 3 summary entries, got %d", len(summary))
		}
		if summary[0].Label != "Date Range" || summary[0].Value != "All Dates" {
			t.Errorf("unexpected date summary: %+v", summary[0])
		}
		if summary[1].Label != "Status" || summary[1].Value != "Active & Posted (Excl. Cancelled/Return)" {
			t.Errorf("unexpected status summary: %+v", summary[1])
		}
	})

	t.Run("explicit filters appear in summary", func(t *testing.T) {
		f := (domain.SalesReportFilter{
			StartDate: "2026-01-01",
			EndDate:   "2026-01-31",
			DocStatus: "Posted",
			DocType:   "SI",
			Supplier:  "ASCD",
			Customer:  "Acme Corp",
			Search:    "SI-100",
		}).Normalize()

		summary := f.ActiveFilterSummary()
		got := make(map[string]string)
		for _, e := range summary {
			got[e.Label] = e.Value
		}

		if got["Date Range"] != "2026-01-01 to 2026-01-31" {
			t.Errorf("expected Date Range '2026-01-01 to 2026-01-31', got %q", got["Date Range"])
		}
		if got["Status"] != "Posted" {
			t.Errorf("expected Status 'Posted', got %q", got["Status"])
		}
		if got["Doc Type"] != "SI" {
			t.Errorf("expected Doc Type 'SI', got %q", got["Doc Type"])
		}
		if !f.HasDocType("SI") || f.HasDocType("DR") {
			t.Errorf("unexpected HasDocType results for SI-only filter")
		}

		fMulti := (domain.SalesReportFilter{
			DocTypes: []string{"SI", "DR", "SI"},
		}).Normalize()
		if len(fMulti.DocTypes) != 2 || fMulti.DocTypeLabel() != "SI, DR" {
			t.Errorf("expected deduplicated multi doc types 'SI, DR', got %v (%q)", fMulti.DocTypes, fMulti.DocTypeLabel())
		}
		if got["Supplier"] != "ASCD" {
			t.Errorf("expected Supplier 'ASCD', got %q", got["Supplier"])
		}
		if got["Customer"] != "Acme Corp" {
			t.Errorf("expected Customer 'Acme Corp', got %q", got["Customer"])
		}
		if got["Search"] != "SI-100" {
			t.Errorf("expected Search 'SI-100', got %q", got["Search"])
		}
	})
}

func TestBuildSalesOverviewReport(t *testing.T) {
	t.Run("empty input returns zeroed report", func(t *testing.T) {
		r := domain.BuildSalesOverviewReport(nil, "month")
		if r.Summary.ReceiptCount != 0 || r.Summary.LineCount != 0 || r.Summary.TotalSales != 0 {
			t.Fatalf("expected zeroed summary, got %+v", r.Summary)
		}
		if len(r.ByPeriod) != 0 || len(r.BySupplierDocType) != 0 || len(r.TopCustomers) != 0 || len(r.TopItems) != 0 {
			t.Fatalf("expected empty breakdowns")
		}
	})

	t.Run("aggregates receipts, breakdowns, and margins accurately", func(t *testing.T) {
		d1 := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
		d2 := time.Date(2026, 2, 15, 0, 0, 0, 0, time.UTC)

		lines := []domain.SalesReportLine{
			{
				ID:           1,
				DocType:      "SI",
				DocStatus:    "Posted",
				DocDate:      d1,
				DocNumber:    "1001",
				CustomerName: "Alpha Builders",
				Supplier:     "ASCD",
				ItemID:       10,
				ItemCode:     "ITM-10",
				Description:  "Bolt M8",
				Qty:          2,
				TotalSales:   1000,
				TotalCost:    600,
				Patong:       20,
				POSCharge:    10,
				WT2307:       10,
				TotalRemit:   960,
				Profit:       360,
			},
			{
				ID:           2,
				DocType:      "SI",
				DocStatus:    "Posted",
				DocDate:      d1,
				DocNumber:    "1001", // Same receipt as line 1
				CustomerName: "Alpha Builders",
				Supplier:     "ASCD",
				ItemID:       11,
				ItemCode:     "ITM-11",
				Description:  "Nut M8",
				Qty:          5,
				TotalSales:   500,
				TotalCost:    300,
				TotalRemit:   500,
				Profit:       200,
			},
			{
				ID:           3,
				DocType:      "DR",
				DocStatus:    "Active",
				DocDate:      d2,
				DocNumber:    "", // Blank doc number => distinct single receipt
				CustomerName: "Beta Hardware",
				Supplier:     "RENOWN",
				ItemID:       10,
				ItemCode:     "ITM-10",
				Description:  "Bolt M8",
				Qty:          10,
				TotalSales:   2000,
				TotalCost:    1200,
				TotalRemit:   2000,
				Profit:       800,
			},
		}

		r := domain.BuildSalesOverviewReport(lines, "month")

		if r.Summary.ReceiptCount != 2 {
			t.Errorf("expected 2 receipts, got %d", r.Summary.ReceiptCount)
		}
		if r.Summary.LineCount != 3 {
			t.Errorf("expected 3 lines, got %d", r.Summary.LineCount)
		}
		if r.Summary.TotalSales != 3500 || r.Summary.TotalCost != 2100 || r.Summary.TotalDeductions != 40 || r.Summary.TotalRemit != 3460 || r.Summary.TotalProfit != 1360 {
			t.Errorf("unexpected summary totals: %+v", r.Summary)
		}
		// 1360 / 3500 * 100 = 38.857... -> 38.86
		if r.Summary.ProfitMargin != 38.86 {
			t.Errorf("expected ProfitMargin 38.86, got %.2f", r.Summary.ProfitMargin)
		}

		if len(r.ByPeriod) != 2 || r.ByPeriod[0].Period != "2026-01" || r.ByPeriod[1].Period != "2026-02" {
			t.Errorf("unexpected ByPeriod: %+v", r.ByPeriod)
		}
		if len(r.BySupplierDocType) != 2 || r.BySupplierDocType[0].Supplier != "RENOWN" {
			t.Errorf("expected RENOWN first (highest sales), got %+v", r.BySupplierDocType)
		}
		if len(r.TopCustomers) != 2 || r.TopCustomers[0].CustomerName != "Beta Hardware" {
			t.Errorf("expected Beta Hardware first, got %+v", r.TopCustomers)
		}
		if len(r.TopItems) != 2 || r.TopItems[0].ItemCode != "ITM-10" || r.TopItems[0].TotalQty != 12 {
			t.Errorf("expected ITM-10 first with qty 12, got %+v", r.TopItems)
		}

		rDay := domain.BuildSalesOverviewReport(lines, "day")
		if len(rDay.ByPeriod) != 2 || rDay.ByPeriod[0].Period != "2026-01-10" {
			t.Errorf("expected daily period 2026-01-10, got %+v", rDay.ByPeriod)
		}
	})
}
