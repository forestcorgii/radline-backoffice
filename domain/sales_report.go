package domain

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// DocStatusFilterActivePosted is the default status filter excluding Cancelled/Return.
const DocStatusFilterActivePosted = "active_posted"

// SalesReportFilter holds normalized filter criteria shared across all sales reports and exports.
type SalesReportFilter struct {
	StartDate  string
	EndDate    string
	DatePreset string
	DocType    string
	DocTypes   []string
	DocStatus  string
	Supplier   string
	Customer   string
	Search     string
	GroupBy    string
	Sort       string
	Limit      int
}

// Normalize applies canonical defaults to empty or unrecognized filter fields.
func (f SalesReportFilter) Normalize() SalesReportFilter {
	f.StartDate = strings.TrimSpace(f.StartDate)
	f.EndDate = strings.TrimSpace(f.EndDate)
	f.DatePreset = strings.TrimSpace(f.DatePreset)

	rawTypes := f.DocTypes
	if len(rawTypes) == 0 && strings.TrimSpace(f.DocType) != "" {
		rawTypes = strings.Split(f.DocType, ",")
	}
	seenTypes := make(map[string]struct{})
	cleanedTypes := make([]string, 0, len(rawTypes))
	for _, rt := range rawTypes {
		for _, part := range strings.Split(rt, ",") {
			t := strings.TrimSpace(part)
			if t == "" || strings.EqualFold(t, "all") {
				continue
			}
			if _, ok := seenTypes[t]; !ok {
				seenTypes[t] = struct{}{}
				cleanedTypes = append(cleanedTypes, t)
			}
		}
	}
	f.DocTypes = cleanedTypes
	if len(f.DocTypes) == 0 {
		f.DocType = "all"
	} else {
		f.DocType = strings.Join(f.DocTypes, ", ")
	}
	f.DocStatus = strings.TrimSpace(f.DocStatus)
	if f.DocStatus == "" {
		f.DocStatus = DocStatusFilterActivePosted
	}
	f.Supplier = strings.TrimSpace(f.Supplier)
	if f.Supplier == "" {
		f.Supplier = "all"
	}
	f.Customer = strings.TrimSpace(f.Customer)
	f.Search = strings.TrimSpace(f.Search)
	if strings.TrimSpace(f.GroupBy) != "day" {
		f.GroupBy = "month"
	} else {
		f.GroupBy = "day"
	}
	f.Sort = strings.TrimSpace(f.Sort)
	if f.Sort == "" {
		f.Sort = "date_desc"
	}
	if f.Limit <= 0 {
		f.Limit = 100
	}
	return f
}

// FilterSummaryEntry represents a single human-readable active filter label/value pair.
type FilterSummaryEntry struct {
	Label string
	Value string
}

// HasDocType reports whether the given doc type is selected in DocTypes.
func (f SalesReportFilter) HasDocType(dt string) bool {
	for _, t := range f.DocTypes {
		if strings.EqualFold(t, dt) {
			return true
		}
	}
	return false
}

// DocTypeLabel returns a concise label for the selected doc types.
func (f SalesReportFilter) DocTypeLabel() string {
	if len(f.DocTypes) == 0 {
		return "All Doc Types"
	}
	return strings.Join(f.DocTypes, ", ")
}

// StatusLabel returns the human-readable label for the configured DocStatus filter.
func (f SalesReportFilter) StatusLabel() string {
	switch f.DocStatus {
	case "", DocStatusFilterActivePosted:
		return "Active & Posted (Excl. Cancelled/Return)"
	case "all":
		return "All Statuses"
	default:
		return f.DocStatus
	}
}

// ActiveFilterSummary returns all applied report filters formatted for on-screen display and exports.
func (f SalesReportFilter) ActiveFilterSummary() []FilterSummaryEntry {
	nf := f.Normalize()
	entries := make([]FilterSummaryEntry, 0, 7)

	switch {
	case nf.StartDate != "" && nf.EndDate != "":
		entries = append(entries, FilterSummaryEntry{Label: "Date Range", Value: nf.StartDate + " to " + nf.EndDate})
	case nf.StartDate != "":
		entries = append(entries, FilterSummaryEntry{Label: "Date From", Value: nf.StartDate})
	case nf.EndDate != "":
		entries = append(entries, FilterSummaryEntry{Label: "Date To", Value: nf.EndDate})
	case nf.DatePreset != "" && nf.DatePreset != "custom" && nf.DatePreset != "all":
		entries = append(entries, FilterSummaryEntry{Label: "Period", Value: formatDatePresetLabel(nf.DatePreset)})
	default:
		entries = append(entries, FilterSummaryEntry{Label: "Date Range", Value: "All Dates"})
	}

	entries = append(entries, FilterSummaryEntry{Label: "Status", Value: nf.StatusLabel()})

	if len(nf.DocTypes) > 0 {
		entries = append(entries, FilterSummaryEntry{Label: "Doc Type", Value: strings.Join(nf.DocTypes, ", ")})
	} else {
		entries = append(entries, FilterSummaryEntry{Label: "Doc Type", Value: "All (SI & DR)"})
	}

	if nf.Supplier != "all" {
		entries = append(entries, FilterSummaryEntry{Label: "Supplier", Value: nf.Supplier})
	}
	if nf.Customer != "" && !strings.EqualFold(nf.Customer, "all") {
		entries = append(entries, FilterSummaryEntry{Label: "Customer", Value: nf.Customer})
	}
	if nf.Search != "" {
		entries = append(entries, FilterSummaryEntry{Label: "Search", Value: nf.Search})
	}
	return entries
}

func formatDatePresetLabel(preset string) string {
	switch preset {
	case "today":
		return "Today"
	case "this_week":
		return "This Week"
	case "this_month":
		return "This Month"
	case "last_month":
		return "Last Month"
	case "this_quarter":
		return "This Quarter"
	case "this_year":
		return "This Year"
	default:
		return preset
	}
}

// SalesReportLine is a pure domain representation of a sales line item used for report aggregation.
type SalesReportLine struct {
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
	Price        float64
	TotalSales   float64
	Cost         float64
	TotalCost    float64
	Patong       float64
	POSCharge    float64
	WT2307       float64
	TotalRemit   float64
	Profit       float64
}

// ReceiptKey returns the canonical grouping key for a sale line's parent receipt.
func (l SalesReportLine) ReceiptKey() string {
	if strings.TrimSpace(l.DocNumber) == "" {
		return fmt.Sprintf("single:%d", l.ID)
	}
	return fmt.Sprintf("doc:%s:%s", strings.TrimSpace(l.DocType), strings.TrimSpace(l.DocNumber))
}

// Deductions returns the sum of Patong, POSCharge, and WT2307 for this line.
func (l SalesReportLine) Deductions() float64 {
	return Round2(l.Patong + l.POSCharge + l.WT2307)
}

// SalesOverviewSummary holds aggregate KPIs across all matching sales lines.
type SalesOverviewSummary struct {
	ReceiptCount    int
	LineCount       int
	TotalQty        float64
	TotalSales      float64
	TotalCost       float64
	TotalPatong     float64
	TotalPOSCharge  float64
	TotalWT2307     float64
	TotalDeductions float64
	TotalRemit      float64
	TotalProfit     float64
	ProfitMargin    float64
}

// PeriodBreakdownRow aggregates sales metrics for a month (YYYY-MM) or day (YYYY-MM-DD).
type PeriodBreakdownRow struct {
	Period          string
	ReceiptCount    int
	LineCount       int
	TotalSales      float64
	TotalCost       float64
	TotalDeductions float64
	TotalRemit      float64
	TotalProfit     float64
	ProfitMargin    float64
}

// SupplierDocTypeBreakdownRow aggregates sales metrics by Supplier and DocType.
type SupplierDocTypeBreakdownRow struct {
	Supplier        string
	DocType         string
	ReceiptCount    int
	LineCount       int
	TotalSales      float64
	TotalCost       float64
	TotalDeductions float64
	TotalRemit      float64
	TotalProfit     float64
	ProfitMargin    float64
}

// CustomerBreakdownRow aggregates sales metrics per customer.
type CustomerBreakdownRow struct {
	CustomerName string
	ReceiptCount int
	LineCount    int
	TotalSales   float64
	TotalRemit   float64
	TotalProfit  float64
	ProfitMargin float64
}

// ItemBreakdownRow aggregates sales metrics per product item.
type ItemBreakdownRow struct {
	ItemCode     string
	Description  string
	LineCount    int
	TotalQty     float64
	TotalSales   float64
	TotalCost    float64
	TotalProfit  float64
	ProfitMargin float64
}

// SalesOverviewReport combines KPI summary and all overview breakdown tables.
type SalesOverviewReport struct {
	GroupBy           string
	Summary           SalesOverviewSummary
	ByPeriod          []PeriodBreakdownRow
	BySupplierDocType []SupplierDocTypeBreakdownRow
	TopCustomers      []CustomerBreakdownRow
	TopItems          []ItemBreakdownRow
}

// BuildSalesOverviewReport computes the Sales Overview Report from matching sales lines.
func BuildSalesOverviewReport(lines []SalesReportLine, groupBy string) SalesOverviewReport {
	if groupBy != "day" {
		groupBy = "month"
	}

	report := SalesOverviewReport{
		GroupBy: groupBy,
	}
	if len(lines) == 0 {
		return report
	}

	receiptSet := make(map[string]struct{})
	periodMap := make(map[string]*PeriodBreakdownRow)
	periodReceipts := make(map[string]map[string]struct{})

	supDocMap := make(map[string]*SupplierDocTypeBreakdownRow)
	supDocReceipts := make(map[string]map[string]struct{})

	custMap := make(map[string]*CustomerBreakdownRow)
	custReceipts := make(map[string]map[string]struct{})

	itemMap := make(map[string]*ItemBreakdownRow)

	for _, l := range lines {
		rKey := l.ReceiptKey()
		deductions := l.Patong + l.POSCharge + l.WT2307

		// Overall summary
		receiptSet[rKey] = struct{}{}
		report.Summary.LineCount++
		report.Summary.TotalQty += l.Qty
		report.Summary.TotalSales += l.TotalSales
		report.Summary.TotalCost += l.TotalCost
		report.Summary.TotalPatong += l.Patong
		report.Summary.TotalPOSCharge += l.POSCharge
		report.Summary.TotalWT2307 += l.WT2307
		report.Summary.TotalDeductions += deductions
		report.Summary.TotalRemit += l.TotalRemit
		report.Summary.TotalProfit += l.Profit

		// Period breakdown
		pKey := l.DocDate.Format("2006-01")
		if groupBy == "day" {
			pKey = l.DocDate.Format("2006-01-02")
		}
		pRow, ok := periodMap[pKey]
		if !ok {
			pRow = &PeriodBreakdownRow{Period: pKey}
			periodMap[pKey] = pRow
			periodReceipts[pKey] = make(map[string]struct{})
		}
		periodReceipts[pKey][rKey] = struct{}{}
		pRow.LineCount++
		pRow.TotalSales += l.TotalSales
		pRow.TotalCost += l.TotalCost
		pRow.TotalDeductions += deductions
		pRow.TotalRemit += l.TotalRemit
		pRow.TotalProfit += l.Profit

		// Supplier + DocType breakdown
		sup := strings.TrimSpace(l.Supplier)
		if sup == "" {
			sup = "Unspecified"
		}
		dt := strings.TrimSpace(l.DocType)
		if dt == "" {
			dt = "Unspecified"
		}
		sdKey := sup + "|" + dt
		sdRow, ok := supDocMap[sdKey]
		if !ok {
			sdRow = &SupplierDocTypeBreakdownRow{Supplier: sup, DocType: dt}
			supDocMap[sdKey] = sdRow
			supDocReceipts[sdKey] = make(map[string]struct{})
		}
		supDocReceipts[sdKey][rKey] = struct{}{}
		sdRow.LineCount++
		sdRow.TotalSales += l.TotalSales
		sdRow.TotalCost += l.TotalCost
		sdRow.TotalDeductions += deductions
		sdRow.TotalRemit += l.TotalRemit
		sdRow.TotalProfit += l.Profit

		// Customer breakdown
		cust := strings.TrimSpace(l.CustomerName)
		if cust == "" {
			cust = "Walk-in / Unspecified"
		}
		cKey := strings.ToLower(cust)
		cRow, ok := custMap[cKey]
		if !ok {
			cRow = &CustomerBreakdownRow{CustomerName: cust}
			custMap[cKey] = cRow
			custReceipts[cKey] = make(map[string]struct{})
		}
		custReceipts[cKey][rKey] = struct{}{}
		cRow.LineCount++
		cRow.TotalSales += l.TotalSales
		cRow.TotalRemit += l.TotalRemit
		cRow.TotalProfit += l.Profit

		// Item breakdown
		iKey := fmt.Sprintf("%d:%s", l.ItemID, strings.TrimSpace(l.ItemCode))
		iRow, ok := itemMap[iKey]
		if !ok {
			iRow = &ItemBreakdownRow{
				ItemCode:    strings.TrimSpace(l.ItemCode),
				Description: strings.TrimSpace(l.Description),
			}
			itemMap[iKey] = iRow
		}
		iRow.LineCount++
		iRow.TotalQty += l.Qty
		iRow.TotalSales += l.TotalSales
		iRow.TotalCost += l.TotalCost
		iRow.TotalProfit += l.Profit
	}

	report.Summary.ReceiptCount = len(receiptSet)
	report.Summary.TotalQty = Round2(report.Summary.TotalQty)
	report.Summary.TotalSales = Round2(report.Summary.TotalSales)
	report.Summary.TotalCost = Round2(report.Summary.TotalCost)
	report.Summary.TotalPatong = Round2(report.Summary.TotalPatong)
	report.Summary.TotalPOSCharge = Round2(report.Summary.TotalPOSCharge)
	report.Summary.TotalWT2307 = Round2(report.Summary.TotalWT2307)
	report.Summary.TotalDeductions = Round2(report.Summary.TotalDeductions)
	report.Summary.TotalRemit = Round2(report.Summary.TotalRemit)
	report.Summary.TotalProfit = Round2(report.Summary.TotalProfit)
	report.Summary.ProfitMargin = calcMargin(report.Summary.TotalProfit, report.Summary.TotalSales)

	report.ByPeriod = make([]PeriodBreakdownRow, 0, len(periodMap))
	for k, r := range periodMap {
		r.ReceiptCount = len(periodReceipts[k])
		r.TotalSales = Round2(r.TotalSales)
		r.TotalCost = Round2(r.TotalCost)
		r.TotalDeductions = Round2(r.TotalDeductions)
		r.TotalRemit = Round2(r.TotalRemit)
		r.TotalProfit = Round2(r.TotalProfit)
		r.ProfitMargin = calcMargin(r.TotalProfit, r.TotalSales)
		report.ByPeriod = append(report.ByPeriod, *r)
	}
	sort.Slice(report.ByPeriod, func(i, j int) bool {
		return report.ByPeriod[i].Period < report.ByPeriod[j].Period
	})

	report.BySupplierDocType = make([]SupplierDocTypeBreakdownRow, 0, len(supDocMap))
	for k, r := range supDocMap {
		r.ReceiptCount = len(supDocReceipts[k])
		r.TotalSales = Round2(r.TotalSales)
		r.TotalCost = Round2(r.TotalCost)
		r.TotalDeductions = Round2(r.TotalDeductions)
		r.TotalRemit = Round2(r.TotalRemit)
		r.TotalProfit = Round2(r.TotalProfit)
		r.ProfitMargin = calcMargin(r.TotalProfit, r.TotalSales)
		report.BySupplierDocType = append(report.BySupplierDocType, *r)
	}
	sort.Slice(report.BySupplierDocType, func(i, j int) bool {
		if report.BySupplierDocType[i].TotalSales != report.BySupplierDocType[j].TotalSales {
			return report.BySupplierDocType[i].TotalSales > report.BySupplierDocType[j].TotalSales
		}
		if report.BySupplierDocType[i].Supplier != report.BySupplierDocType[j].Supplier {
			return report.BySupplierDocType[i].Supplier < report.BySupplierDocType[j].Supplier
		}
		return report.BySupplierDocType[i].DocType < report.BySupplierDocType[j].DocType
	})

	report.TopCustomers = make([]CustomerBreakdownRow, 0, len(custMap))
	for k, r := range custMap {
		r.ReceiptCount = len(custReceipts[k])
		r.TotalSales = Round2(r.TotalSales)
		r.TotalRemit = Round2(r.TotalRemit)
		r.TotalProfit = Round2(r.TotalProfit)
		r.ProfitMargin = calcMargin(r.TotalProfit, r.TotalSales)
		report.TopCustomers = append(report.TopCustomers, *r)
	}
	sort.Slice(report.TopCustomers, func(i, j int) bool {
		if report.TopCustomers[i].TotalSales != report.TopCustomers[j].TotalSales {
			return report.TopCustomers[i].TotalSales > report.TopCustomers[j].TotalSales
		}
		return report.TopCustomers[i].CustomerName < report.TopCustomers[j].CustomerName
	})

	report.TopItems = make([]ItemBreakdownRow, 0, len(itemMap))
	for _, r := range itemMap {
		r.TotalQty = Round2(r.TotalQty)
		r.TotalSales = Round2(r.TotalSales)
		r.TotalCost = Round2(r.TotalCost)
		r.TotalProfit = Round2(r.TotalProfit)
		r.ProfitMargin = calcMargin(r.TotalProfit, r.TotalSales)
		report.TopItems = append(report.TopItems, *r)
	}
	sort.Slice(report.TopItems, func(i, j int) bool {
		if report.TopItems[i].TotalSales != report.TopItems[j].TotalSales {
			return report.TopItems[i].TotalSales > report.TopItems[j].TotalSales
		}
		return report.TopItems[i].ItemCode < report.TopItems[j].ItemCode
	})

	return report
}

func calcMargin(profit, sales float64) float64 {
	if sales <= 0 {
		return 0
	}
	return Round2((profit / sales) * 100)
}
