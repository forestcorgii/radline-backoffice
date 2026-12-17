package domain

import (
	"math"
	"sort"
	"strings"
	"time"
)

// AnomalyType constants for Item Cost Anomaly Audit Report.
const (
	AnomalyTypeMismatchOnly         = "cost_mismatch"
	AnomalyTypeMismatchAndMissingPL = "mismatch_and_missing_pl"
	AnomalyTypeInferredMismatch     = "inferred_mismatch"
	AnomalyTypePLNotFound           = "pl_not_found"
	AnomalyTypeAllAnomalies         = "all_anomalies"
)

// CostAnomalyFilter extends SalesReportFilter with audit-specific options.
type CostAnomalyFilter struct {
	SalesReportFilter
	AnomalyType string
}

// Normalize applies canonical defaults for the Item Cost Anomaly audit report.
func (f CostAnomalyFilter) Normalize() CostAnomalyFilter {
	f.SalesReportFilter = f.SalesReportFilter.Normalize()
	f.AnomalyType = strings.TrimSpace(f.AnomalyType)
	if f.AnomalyType == "" {
		f.AnomalyType = AnomalyTypeMismatchAndMissingPL
	}
	return f
}

// AnomalyTypeLabel returns a human-readable label for the selected AnomalyType filter.
func (f CostAnomalyFilter) AnomalyTypeLabel() string {
	switch f.AnomalyType {
	case AnomalyTypeMismatchOnly:
		return "Cost Mismatch Only"
	case AnomalyTypeInferredMismatch:
		return "Inferred PL Mismatches Only"
	case AnomalyTypePLNotFound:
		return "PL Not Found / No PL on Record"
	case AnomalyTypeAllAnomalies:
		return "All Anomalies"
	default:
		return "Cost Mismatch & Missing PL"
	}
}

// SortLabel returns a human-readable label for the audit sort option.
func (f CostAnomalyFilter) SortLabel() string {
	switch f.Sort {
	case "variance_unit_desc":
		return "Rank by Unit Variance (Highest)"
	case "variance_pct_desc":
		return "Rank by Variance % (Highest)"
	case "date_desc":
		return "Newest First"
	case "date_asc":
		return "Oldest First"
	default:
		return "Rank by Total Variance (Highest)"
	}
}

// ActiveFilterSummary returns filter entries including AnomalyType and Rank/Sort.
func (f CostAnomalyFilter) ActiveFilterSummary() []FilterSummaryEntry {
	nf := f.Normalize()
	entries := nf.SalesReportFilter.ActiveFilterSummary()
	entries = append(entries,
		FilterSummaryEntry{Label: "Anomaly Type", Value: nf.AnomalyTypeLabel()},
		FilterSummaryEntry{Label: "Ranking / Sort", Value: nf.SortLabel()},
	)
	return entries
}

// AuditSaleLine represents a sales line item input for cost-vs-PL auditing.
type AuditSaleLine struct {
	ID           int
	DocType      string
	DocStatus    string
	DocDate      time.Time
	DocNumber    string
	CustomerName string
	Supplier     string
	ItemID       int
	ItemCode     string
	Description  string
	Qty          float64
	UOM          string
	SaleFactor   float64
	SaleUnitCost float64
	SaleTotal    float64
	RefPL        string
}

// AuditReceivingPL represents a receiving log PL entry for cost lookup.
type AuditReceivingPL struct {
	ID       int
	ItemID   int
	Supplier string
	PLNo     string
	Date     time.Time
	UOM      string
	PLFactor float64
	UnitCost float64
}

// CostAnomalyRow represents a single mismatched/anomalous sale line item.
type CostAnomalyRow struct {
	Rank             int
	SaleID           int
	DocDate          time.Time
	DocStatus        string
	DocType          string
	DocNumber        string
	CustomerName     string
	Supplier         string
	ItemCode         string
	Description      string
	RefPL            string
	IsInferredPL     bool
	AnomalyReason    string // "Cost Mismatch", "Cost Mismatch (Inferred PL)", "PL Not Found", "No PL on Record"
	SaleUOM          string
	Qty              float64
	SaleUnitCost     float64
	SaleTotalCost    float64
	PLUOM            string
	PLRawUnitCost    float64
	ExpectedUnitCost float64
	ExpectedTotal    float64
	UnitVariance     float64 // SaleUnitCost - ExpectedUnitCost
	AbsUnitVariance  float64
	TotalVariance    float64 // SaleTotalCost - ExpectedTotal
	AbsTotalVariance float64
	VariancePct      float64
}

// DisplayRefPL returns the PL label including "(Inferred)" when matched via most probable PL.
func (r CostAnomalyRow) DisplayRefPL() string {
	if r.RefPL == "" {
		return ""
	}
	if r.IsInferredPL {
		return r.RefPL + " (Inferred)"
	}
	return r.RefPL
}

// CostAnomalySummary aggregates audit findings across all audited and mismatched lines.
type CostAnomalySummary struct {
	TotalAuditedLines   int
	MatchedOKCount      int
	InferredOKCount     int
	MismatchCount       int
	CostMismatchCount   int
	InferredMismatchCnt int
	PLNotFoundCount     int
	TotalSaleCost       float64
	TotalExpectedCost   float64
	NetVariance         float64
	AbsTotalVarianceSum float64
}

// BuildCostAnomalyReport matches each sale line's unit cost against its referenced PL in receivingLogs.
// When a sale line has no RefPL (e.g., newly imported sales), it infers the most probable PL from
// receivingLogs for that item (preferring matching supplier and closest receiving date on or before
// the sale date) and flags any cost mismatch.
func BuildCostAnomalyReport(sales []AuditSaleLine, receivingLogs []AuditReceivingPL, anomalyType string, sortMode string) CostAnomalyReport {
	if anomalyType == "" {
		anomalyType = AnomalyTypeMismatchAndMissingPL
	}
	if sortMode == "" {
		sortMode = "variance_total_desc"
	}

	// Index receiving logs by (itemID, lowercase trimmed pl_no) and by itemID
	type plKey struct {
		itemID int
		plNo   string
	}
	plIndex := make(map[plKey][]AuditReceivingPL)
	itemIndex := make(map[int][]AuditReceivingPL)
	for _, rl := range receivingLogs {
		if rl.ItemID <= 0 {
			continue
		}
		itemIndex[rl.ItemID] = append(itemIndex[rl.ItemID], rl)
		trimmedPL := strings.ToLower(strings.TrimSpace(rl.PLNo))
		if trimmedPL != "" {
			k := plKey{itemID: rl.ItemID, plNo: trimmedPL}
			plIndex[k] = append(plIndex[k], rl)
		}
	}

	var report CostAnomalyReport
	rows := make([]CostAnomalyRow, 0)

	for _, s := range sales {
		report.Summary.TotalAuditedLines++

		saleFactor := s.SaleFactor
		if saleFactor <= 0 {
			saleFactor = 1.0
		}
		saleUnitCost := Round2(s.SaleUnitCost)
		saleTotalCost := Round2(saleUnitCost * s.Qty)
		if s.SaleTotal > 0 {
			saleTotalCost = Round2(s.SaleTotal)
		}

		trimmedRefPL := strings.TrimSpace(s.RefPL)
		var matchedPL AuditReceivingPL
		var foundPL bool
		isInferred := false
		missingReason := "PL Not Found"

		if trimmedRefPL != "" {
			candidates := plIndex[plKey{itemID: s.ItemID, plNo: strings.ToLower(trimmedRefPL)}]
			if len(candidates) > 0 {
				matchedPL = pickBestPLCandidate(candidates, s.Supplier, saleUnitCost, saleFactor)
				foundPL = true
			}
		} else {
			isInferred = true
			missingReason = "No PL on Record"
			if itemCandidates := itemIndex[s.ItemID]; len(itemCandidates) > 0 {
				matchedPL = pickMostProbablePL(itemCandidates, s.Supplier, s.DocDate, saleUnitCost, saleFactor)
				foundPL = true
			}
		}

		if !foundPL {
			report.Summary.PLNotFoundCount++
			if anomalyType == AnomalyTypeMismatchAndMissingPL || anomalyType == AnomalyTypePLNotFound || anomalyType == AnomalyTypeAllAnomalies {
				rows = append(rows, CostAnomalyRow{
					SaleID:        s.ID,
					DocDate:       s.DocDate,
					DocStatus:     s.DocStatus,
					DocType:       s.DocType,
					DocNumber:     s.DocNumber,
					CustomerName:  s.CustomerName,
					Supplier:      s.Supplier,
					ItemCode:      s.ItemCode,
					Description:   s.Description,
					RefPL:         trimmedRefPL,
					IsInferredPL:  isInferred,
					AnomalyReason: missingReason,
					SaleUOM:       s.UOM,
					Qty:           s.Qty,
					SaleUnitCost:  saleUnitCost,
					SaleTotalCost: saleTotalCost,
				})
			}
			continue
		}

		plFactor := matchedPL.PLFactor
		if plFactor <= 0 {
			plFactor = 1.0
		}
		expectedUnitCost := Round2((matchedPL.UnitCost / plFactor) * saleFactor)
		expectedTotal := Round2(expectedUnitCost * s.Qty)

		unitVar := Round2(saleUnitCost - expectedUnitCost)
		absUnitVar := Round2(math.Abs(unitVar))
		if absUnitVar <= 0.005 {
			report.Summary.MatchedOKCount++
			if isInferred {
				report.Summary.InferredOKCount++
			}
			continue
		}

		totalVar := Round2(saleTotalCost - expectedTotal)
		absTotalVar := Round2(math.Abs(totalVar))
		varPct := 0.0
		if expectedUnitCost > 0 {
			varPct = Round2((unitVar / expectedUnitCost) * 100)
		} else if saleUnitCost > 0 {
			varPct = 100.0
		}

		report.Summary.CostMismatchCount++
		if isInferred {
			report.Summary.InferredMismatchCnt++
		}
		report.Summary.TotalSaleCost += saleTotalCost
		report.Summary.TotalExpectedCost += expectedTotal
		report.Summary.NetVariance += totalVar
		report.Summary.AbsTotalVarianceSum += absTotalVar

		include := false
		switch anomalyType {
		case AnomalyTypeInferredMismatch:
			include = isInferred
		case AnomalyTypeMismatchOnly, AnomalyTypeMismatchAndMissingPL, AnomalyTypeAllAnomalies:
			include = true
		}

		if include {
			reason := "Cost Mismatch"
			refPLLabel := trimmedRefPL
			if isInferred {
				reason = "Cost Mismatch (Inferred PL)"
				refPLLabel = strings.TrimSpace(matchedPL.PLNo)
				if refPLLabel == "" {
					refPLLabel = "PL#" + itoaSimple(matchedPL.ID)
				}
			}

			rows = append(rows, CostAnomalyRow{
				SaleID:           s.ID,
				DocDate:          s.DocDate,
				DocStatus:        s.DocStatus,
				DocType:          s.DocType,
				DocNumber:        s.DocNumber,
				CustomerName:     s.CustomerName,
				Supplier:         s.Supplier,
				ItemCode:         s.ItemCode,
				Description:      s.Description,
				RefPL:            refPLLabel,
				IsInferredPL:     isInferred,
				AnomalyReason:    reason,
				SaleUOM:          s.UOM,
				Qty:              s.Qty,
				SaleUnitCost:     saleUnitCost,
				SaleTotalCost:    saleTotalCost,
				PLUOM:            matchedPL.UOM,
				PLRawUnitCost:    Round2(matchedPL.UnitCost),
				ExpectedUnitCost: expectedUnitCost,
				ExpectedTotal:    expectedTotal,
				UnitVariance:     unitVar,
				AbsUnitVariance:  absUnitVar,
				TotalVariance:    totalVar,
				AbsTotalVariance: absTotalVar,
				VariancePct:      varPct,
			})
		}
	}

	sortCostAnomalyRows(rows, sortMode)
	for i := range rows {
		rows[i].Rank = i + 1
	}

	report.Summary.MismatchCount = len(rows)
	report.Summary.TotalSaleCost = Round2(report.Summary.TotalSaleCost)
	report.Summary.TotalExpectedCost = Round2(report.Summary.TotalExpectedCost)
	report.Summary.NetVariance = Round2(report.Summary.NetVariance)
	report.Summary.AbsTotalVarianceSum = Round2(report.Summary.AbsTotalVarianceSum)
	report.Rows = rows

	return report
}

// CostAnomalyReport holds the summary and ranked mismatch rows.
type CostAnomalyReport struct {
	Summary CostAnomalySummary
	Rows    []CostAnomalyRow
}

func itoaSimple(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var digits [20]byte
	i := len(digits)
	for n > 0 {
		i--
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		digits[i] = '-'
	}
	return string(digits[i:])
}

func pickBestPLCandidate(candidates []AuditReceivingPL, supplier string, saleUnitCost, saleFactor float64) AuditReceivingPL {
	pool := filterBySupplierOrAll(candidates, supplier)
	for _, c := range pool {
		if expectedCostMatches(c, saleUnitCost, saleFactor) {
			return c
		}
	}
	return pool[0]
}

// pickMostProbablePL selects the most probable PL for a sale line that has no RefPL.
// Priority:
//  1. Supplier-matched PLs for the item (fallback to all PLs for the item if none match supplier).
//  2. Prefer PLs received on or before the sale date (ordered most recent first); if all PLs are
//     after the sale date, use them ordered earliest first.
//  3. If any candidate in that time-relevant pool matches the sale unit cost (within 0.005), pick
//     the closest in date so valid FIFO/batch sales are not flagged as false anomalies.
//  4. Otherwise, return the closest-in-date PL (latest prior PL, or earliest future PL) as the
//     expected PL cost benchmark.
func pickMostProbablePL(candidates []AuditReceivingPL, supplier string, saleDate time.Time, saleUnitCost, saleFactor float64) AuditReceivingPL {
	pool := filterBySupplierOrAll(candidates, supplier)

	endOfSaleDay := time.Date(saleDate.Year(), saleDate.Month(), saleDate.Day(), 23, 59, 59, 999999999, saleDate.Location())
	var prior []AuditReceivingPL
	var future []AuditReceivingPL
	for _, c := range pool {
		if !c.Date.After(endOfSaleDay) {
			prior = append(prior, c)
		} else {
			future = append(future, c)
		}
	}

	var ordered []AuditReceivingPL
	if len(prior) > 0 {
		sort.SliceStable(prior, func(i, j int) bool {
			if !prior[i].Date.Equal(prior[j].Date) {
				return prior[i].Date.After(prior[j].Date) // most recent prior PL first
			}
			return prior[i].ID > prior[j].ID
		})
		ordered = prior
	} else {
		sort.SliceStable(future, func(i, j int) bool {
			if !future[i].Date.Equal(future[j].Date) {
				return future[i].Date.Before(future[j].Date) // earliest future PL first
			}
			return future[i].ID < future[j].ID
		})
		ordered = future
	}

	for _, c := range ordered {
		if expectedCostMatches(c, saleUnitCost, saleFactor) {
			return c
		}
	}
	return ordered[0]
}

func filterBySupplierOrAll(candidates []AuditReceivingPL, supplier string) []AuditReceivingPL {
	trimmedSup := strings.TrimSpace(supplier)
	if trimmedSup == "" {
		return candidates
	}
	supMatches := make([]AuditReceivingPL, 0, len(candidates))
	for _, c := range candidates {
		if strings.EqualFold(strings.TrimSpace(c.Supplier), trimmedSup) {
			supMatches = append(supMatches, c)
		}
	}
	if len(supMatches) > 0 {
		return supMatches
	}
	return candidates
}

func expectedCostMatches(pl AuditReceivingPL, saleUnitCost, saleFactor float64) bool {
	pf := pl.PLFactor
	if pf <= 0 {
		pf = 1.0
	}
	exp := Round2((pl.UnitCost / pf) * saleFactor)
	return math.Abs(saleUnitCost-exp) <= 0.005
}

func sortCostAnomalyRows(rows []CostAnomalyRow, sortMode string) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		switch sortMode {
		case "variance_unit_desc":
			if a.AbsUnitVariance != b.AbsUnitVariance {
				return a.AbsUnitVariance > b.AbsUnitVariance
			}
			if a.AbsTotalVariance != b.AbsTotalVariance {
				return a.AbsTotalVariance > b.AbsTotalVariance
			}
			return a.SaleTotalCost > b.SaleTotalCost
		case "variance_pct_desc":
			absPctA := math.Abs(a.VariancePct)
			absPctB := math.Abs(b.VariancePct)
			if absPctA != absPctB {
				return absPctA > absPctB
			}
			if a.AbsTotalVariance != b.AbsTotalVariance {
				return a.AbsTotalVariance > b.AbsTotalVariance
			}
			return a.SaleTotalCost > b.SaleTotalCost
		case "date_asc":
			if !a.DocDate.Equal(b.DocDate) {
				return a.DocDate.Before(b.DocDate)
			}
			return a.SaleID < b.SaleID
		case "date_desc":
			if !a.DocDate.Equal(b.DocDate) {
				return a.DocDate.After(b.DocDate)
			}
			return a.SaleID > b.SaleID
		default: // "variance_total_desc"
			if a.AbsTotalVariance != b.AbsTotalVariance {
				return a.AbsTotalVariance > b.AbsTotalVariance
			}
			if a.AbsUnitVariance != b.AbsUnitVariance {
				return a.AbsUnitVariance > b.AbsUnitVariance
			}
			return a.SaleTotalCost > b.SaleTotalCost
		}
	})
}
