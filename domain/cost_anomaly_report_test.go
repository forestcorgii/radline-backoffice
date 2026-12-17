package domain_test

import (
	"testing"
	"time"

	"rav/domain"
)

func TestBuildCostAnomalyReport(t *testing.T) {
	d0 := time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC)
	d1 := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 4, 2, 0, 0, 0, 0, time.UTC)

	pls := []domain.AuditReceivingPL{
		{
			ID:       1,
			ItemID:   10,
			Supplier: "ASCD",
			PLNo:     "PL-100",
			Date:     d0,
			UOM:      "PCS",
			PLFactor: 1,
			UnitCost: 50.00,
		},
		{
			ID:       2,
			ItemID:   20,
			Supplier: "RENOWN",
			PLNo:     "PL-200",
			Date:     d0,
			UOM:      "BOX",
			PLFactor: 10, // 1 BOX = 10 PCS -> 1000 / 10 = 100.00 per PCS
			UnitCost: 1000.00,
		},
		{
			ID:       3,
			ItemID:   10,
			Supplier: "ASCD",
			PLNo:     "PL-105",
			Date:     d1,
			UOM:      "PCS",
			PLFactor: 1,
			UnitCost: 52.00,
		},
	}

	sales := []domain.AuditSaleLine{
		{
			ID:           1,
			DocType:      "SI",
			DocStatus:    "Posted",
			DocDate:      d1,
			DocNumber:    "1001",
			Supplier:     "ASCD",
			ItemID:       10,
			ItemCode:     "ITM-10",
			Description:  "Exact Match",
			Qty:          5,
			UOM:          "PCS",
			SaleFactor:   1,
			SaleUnitCost: 50.00,
			SaleTotal:    250.00,
			RefPL:        "PL-100",
		},
		{
			ID:           2,
			DocType:      "SI",
			DocStatus:    "Posted",
			DocDate:      d2,
			DocNumber:    "1002",
			Supplier:     "ASCD",
			ItemID:       10,
			ItemCode:     "ITM-10",
			Description:  "Small Unit High Qty",
			Qty:          20,
			UOM:          "PCS",
			SaleFactor:   1,
			SaleUnitCost: 55.00, // +5/unit * 20 = +100 total variance vs PL-100
			SaleTotal:    1100.00,
			RefPL:        "pl-100", // case-insensitive PL match
		},
		{
			ID:           3,
			DocType:      "DR",
			DocStatus:    "Active",
			DocDate:      d1,
			DocNumber:    "2001",
			Supplier:     "RENOWN",
			ItemID:       20,
			ItemCode:     "ITM-20",
			Description:  "UOM Converted Mismatch",
			Qty:          2,
			UOM:          "PCS",
			SaleFactor:   1,
			SaleUnitCost: 80.00, // Expected 100.00 -> -20/unit * 2 = -40 total variance
			SaleTotal:    160.00,
			RefPL:        "PL-200",
		},
		{
			ID:           4,
			DocType:      "SI",
			DocStatus:    "Posted",
			DocDate:      d2,
			DocNumber:    "1003",
			Supplier:     "ASCD",
			ItemID:       10,
			ItemCode:     "ITM-10",
			Description:  "Missing PL Record",
			Qty:          1,
			UOM:          "PCS",
			SaleFactor:   1,
			SaleUnitCost: 60.00,
			SaleTotal:    60.00,
			RefPL:        "PL-999",
		},
		{
			ID:           5,
			DocType:      "SI",
			DocStatus:    "Posted",
			DocDate:      d2,
			DocNumber:    "1004",
			Supplier:     "ASCD",
			ItemID:       10,
			ItemCode:     "ITM-10",
			Description:  "Imported Sale Exact Inferred PL",
			Qty:          2,
			UOM:          "PCS",
			SaleFactor:   1,
			SaleUnitCost: 50.00, // Matches prior PL-100 -> no false anomaly!
			SaleTotal:    100.00,
			RefPL:        "",
		},
		{
			ID:           6,
			DocType:      "SI",
			DocStatus:    "Posted",
			DocDate:      d2,
			DocNumber:    "1005",
			Supplier:     "ASCD",
			ItemID:       10,
			ItemCode:     "ITM-10",
			Description:  "Imported Sale Inferred PL Mismatch",
			Qty:          10,
			UOM:          "PCS",
			SaleFactor:   1,
			SaleUnitCost: 72.00, // Does not match PL-100 or PL-105; compares vs latest prior PL-105 (52.00) -> +20 * 10 = +200
			SaleTotal:    720.00,
			RefPL:        "",
		},
		{
			ID:           7,
			DocType:      "SI",
			DocStatus:    "Posted",
			DocDate:      d2,
			DocNumber:    "1006",
			Supplier:     "ASCD",
			ItemID:       99, // No PL on record at all
			ItemCode:     "ITM-99",
			Description:  "Imported Sale No PL At All",
			Qty:          1,
			UOM:          "PCS",
			SaleFactor:   1,
			SaleUnitCost: 30.00,
			SaleTotal:    30.00,
			RefPL:        "",
		},
	}

	t.Run("default anomaly type infers most probable PL for blank RefPL and ranks by total variance desc", func(t *testing.T) {
		r := domain.BuildCostAnomalyReport(sales, pls, domain.AnomalyTypeMismatchAndMissingPL, "variance_total_desc")
		if r.Summary.TotalAuditedLines != 7 {
			t.Fatalf("expected 7 audited lines, got %d", r.Summary.TotalAuditedLines)
		}
		if r.Summary.MatchedOKCount != 2 || r.Summary.InferredOKCount != 1 {
			t.Errorf("expected 2 matched OK (1 inferred), got matched=%d inferred=%d", r.Summary.MatchedOKCount, r.Summary.InferredOKCount)
		}
		if r.Summary.CostMismatchCount != 3 || r.Summary.InferredMismatchCnt != 1 || r.Summary.PLNotFoundCount != 2 {
			t.Errorf("unexpected summary counts: %+v", r.Summary)
		}
		if len(r.Rows) != 5 {
			t.Fatalf("expected 5 anomaly rows, got %d", len(r.Rows))
		}
		// #1: SaleID 6 (Inferred PL-105 cost 52 vs 72, qty 10 -> +200)
		if r.Rows[0].SaleID != 6 || !r.Rows[0].IsInferredPL || r.Rows[0].RefPL != "PL-105" || r.Rows[0].AbsTotalVariance != 200.00 {
			t.Errorf("expected SaleID 6 ranked #1 with inferred PL-105 and variance 200, got %+v", r.Rows[0])
		}
		// #2: SaleID 2 (+100)
		if r.Rows[1].SaleID != 2 || r.Rows[1].AbsTotalVariance != 100.00 {
			t.Errorf("expected SaleID 2 ranked #2 with abs total variance 100, got %+v", r.Rows[1])
		}
		// #3: SaleID 3 (-40)
		if r.Rows[2].SaleID != 3 || r.Rows[2].ExpectedUnitCost != 100.00 || r.Rows[2].UnitVariance != -20.00 {
			t.Errorf("expected SaleID 3 ranked #3 with expected 100 and unit variance -20, got %+v", r.Rows[2])
		}
		// Missing PLs at bottom (#4 and #5)
		if r.Rows[3].AnomalyReason != "PL Not Found" && r.Rows[4].AnomalyReason != "No PL on Record" {
			t.Errorf("expected PL Not Found / No PL on Record at #4-#5, got %q and %q", r.Rows[3].AnomalyReason, r.Rows[4].AnomalyReason)
		}
	})

	t.Run("inferred_mismatch filter shows only inferred PL mismatches", func(t *testing.T) {
		r := domain.BuildCostAnomalyReport(sales, pls, domain.AnomalyTypeInferredMismatch, "variance_total_desc")
		if len(r.Rows) != 1 || r.Rows[0].SaleID != 6 {
			t.Fatalf("expected only SaleID 6 for inferred_mismatch, got %+v", r.Rows)
		}
	})

	t.Run("rank by unit variance puts SaleID 6 (+20/unit) and SaleID 3 (-20/unit) before SaleID 2 (+5/unit)", func(t *testing.T) {
		r := domain.BuildCostAnomalyReport(sales, pls, domain.AnomalyTypeMismatchOnly, "variance_unit_desc")
		if len(r.Rows) != 3 {
			t.Fatalf("expected 3 cost mismatch rows, got %d", len(r.Rows))
		}
		if r.Rows[2].SaleID != 2 {
			t.Errorf("expected SaleID 2 (+5/unit) last by unit variance, got %d", r.Rows[2].SaleID)
		}
	})

	t.Run("rank by variance pct orders highest percentage first", func(t *testing.T) {
		r := domain.BuildCostAnomalyReport(sales, pls, domain.AnomalyTypeMismatchOnly, "variance_pct_desc")
		if len(r.Rows) != 3 {
			t.Fatalf("expected 3 cost mismatch rows, got %d", len(r.Rows))
		}
		// SaleID 6: +20 / 52 = +38.46%, SaleID 3: -20%, SaleID 2: +10%
		if r.Rows[0].SaleID != 6 || r.Rows[1].SaleID != 3 || r.Rows[2].SaleID != 2 {
			t.Errorf("unexpected variance pct order: %d, %d, %d", r.Rows[0].SaleID, r.Rows[1].SaleID, r.Rows[2].SaleID)
		}
	})
}
