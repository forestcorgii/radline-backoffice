package handlers

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/xuri/excelize/v2"

	"rav/domain"
	"rav/models"
)

// ExportSalesOverviewHandler exports the Sales Overview Report as xlsx, csv, or pdf.
func (app *App) ExportSalesOverviewHandler(w http.ResponseWriter, r *http.Request) {
	format := normalizeExportFormat(r.URL.Query().Get("format"))
	if format == "" {
		http.Error(w, "Unsupported export format. Use xlsx, csv, or pdf.", http.StatusBadRequest)
		return
	}

	filter := parseSalesReportFilter(r)
	rows, err := querySalesReportLines(filter, false)
	if err != nil {
		log.Printf("ERROR: ExportSalesOverviewHandler query failed: %v", err)
		http.Error(w, "Failed to export sales overview report", http.StatusInternalServerError)
		return
	}

	report := domain.BuildSalesOverviewReport(toDomainReportLines(rows), filter.GroupBy)
	filters := filter.ActiveFilterSummary()
	company := getCompanyDetails()
	title := "Sales Overview Report"
	filenameBase := "sales_overview_report_" + time.Now().Format("20060102_150405")

	switch format {
	case "xlsx":
		writeOverviewXLSX(w, filenameBase+".xlsx", company, title, filters, report)
	case "csv":
		writeOverviewCSV(w, filenameBase+".csv", company, title, filters, report)
	case "pdf":
		writeOverviewPDF(w, filenameBase+".pdf", company, title, filters, report)
	}
}

// ExportSalesLineItemsHandler exports the Sales Detailed Report by Line Item as xlsx, csv, or pdf.
func (app *App) ExportSalesLineItemsHandler(w http.ResponseWriter, r *http.Request) {
	format := normalizeExportFormat(r.URL.Query().Get("format"))
	if format == "" {
		http.Error(w, "Unsupported export format. Use xlsx, csv, or pdf.", http.StatusBadRequest)
		return
	}

	filter := parseSalesReportFilter(r)
	rows, err := querySalesReportLines(filter, false)
	if err != nil {
		log.Printf("ERROR: ExportSalesLineItemsHandler query failed: %v", err)
		http.Error(w, "Failed to export sales line items report", http.StatusInternalServerError)
		return
	}

	totals := computeLineTotals(rows)
	filters := filter.ActiveFilterSummary()
	company := getCompanyDetails()
	title := "Sales Detailed Report by Line Item"
	filenameBase := "sales_line_items_report_" + time.Now().Format("20060102_150405")

	switch format {
	case "xlsx":
		writeLineItemsXLSX(w, filenameBase+".xlsx", company, title, filters, rows, totals)
	case "csv":
		writeLineItemsCSV(w, filenameBase+".csv", company, title, filters, rows, totals)
	case "pdf":
		writeLineItemsPDF(w, filenameBase+".pdf", company, title, filters, rows, totals)
	}
}

// ExportSalesReceiptsHandler exports the Sales Detailed Report by Receipt as xlsx, csv, or pdf.
func (app *App) ExportSalesReceiptsHandler(w http.ResponseWriter, r *http.Request) {
	format := normalizeExportFormat(r.URL.Query().Get("format"))
	if format == "" {
		http.Error(w, "Unsupported export format. Use xlsx, csv, or pdf.", http.StatusBadRequest)
		return
	}

	filter := parseSalesReportFilter(r)
	rows, err := querySalesReportLines(filter, false)
	if err != nil {
		log.Printf("ERROR: ExportSalesReceiptsHandler query failed: %v", err)
		http.Error(w, "Failed to export sales receipts report", http.StatusInternalServerError)
		return
	}

	receipts, totals := groupLinesIntoReceipts(rows, filter.Sort)
	filters := filter.ActiveFilterSummary()
	company := getCompanyDetails()
	title := "Sales Detailed Report by Receipt"
	filenameBase := "sales_receipts_report_" + time.Now().Format("20060102_150405")

	switch format {
	case "xlsx":
		writeReceiptsXLSX(w, filenameBase+".xlsx", company, title, filters, receipts, totals)
	case "csv":
		writeReceiptsCSV(w, filenameBase+".csv", company, title, filters, receipts, totals)
	case "pdf":
		writeReceiptsPDF(w, filenameBase+".pdf", company, title, filters, receipts, totals)
	}
}

// ExportCostAnomalyReportHandler exports the Item Cost Anomaly Audit Report as xlsx, csv, or pdf.
func (app *App) ExportCostAnomalyReportHandler(w http.ResponseWriter, r *http.Request) {
	format := normalizeExportFormat(r.URL.Query().Get("format"))
	if format == "" {
		http.Error(w, "Unsupported export format. Use xlsx, csv, or pdf.", http.StatusBadRequest)
		return
	}

	filter := parseCostAnomalyFilter(r)
	report, err := queryCostAnomalyData(filter)
	if err != nil {
		log.Printf("ERROR: ExportCostAnomalyReportHandler query failed: %v", err)
		http.Error(w, "Failed to export item cost anomaly audit report", http.StatusInternalServerError)
		return
	}

	filters := filter.ActiveFilterSummary()
	company := getCompanyDetails()
	title := "Audit Report: Item Cost Anomaly"
	filenameBase := "item_cost_anomaly_audit_" + time.Now().Format("20060102_150405")

	switch format {
	case "xlsx":
		writeCostAnomalyXLSX(w, filenameBase+".xlsx", company, title, filters, report)
	case "csv":
		writeCostAnomalyCSV(w, filenameBase+".csv", company, title, filters, report)
	case "pdf":
		writeCostAnomalyPDF(w, filenameBase+".pdf", company, title, filters, report)
	}
}

func normalizeExportFormat(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "xlsx":
		return "xlsx"
	case "csv":
		return "csv"
	case "pdf":
		return "pdf"
	default:
		return ""
	}
}

func writeDownloadHeaders(w http.ResponseWriter, contentType, filename string) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Cache-Control", "no-store")
}

// ---------- XLSX Helpers ----------

type xlsxStyles struct {
	title     int
	subtitle  int
	filterLbl int
	filterVal int
	secHdr    int
	tblHdr    int
	tblHdrNum int
	text      int
	num       int
	pct       int
	totalLbl  int
	totalNum  int
	totalPct  int
}

func createXLSXStyles(f *excelize.File) xlsxStyles {
	title, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Size: 14, Color: "1E293B"},
	})
	subtitle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Size: 9, Color: "64748B"},
	})
	filterLbl, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Size: 9, Color: "334155"},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"F1F5F9"}, Pattern: 1},
		Border: []excelize.Border{
			{Type: "left", Color: "CBD5E1", Style: 1},
			{Type: "top", Color: "CBD5E1", Style: 1},
			{Type: "bottom", Color: "CBD5E1", Style: 1},
		},
	})
	filterVal, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Size: 9, Color: "0F172A"},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"F8FAFC"}, Pattern: 1},
		Border: []excelize.Border{
			{Type: "right", Color: "CBD5E1", Style: 1},
			{Type: "top", Color: "CBD5E1", Style: 1},
			{Type: "bottom", Color: "CBD5E1", Style: 1},
		},
	})
	secHdr, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Size: 11, Color: "4F46E5"},
	})
	tblHdr, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 9, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"4F46E5"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
	})
	tblHdrNum, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 9, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"4F46E5"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})
	text, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Size: 9, Color: "0F172A"},
		Border: []excelize.Border{
			{Type: "bottom", Color: "E2E8F0", Style: 1},
		},
	})
	num, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 9, Color: "0F172A"},
		NumFmt:    4, // #,##0.00
		Alignment: &excelize.Alignment{Horizontal: "right"},
		Border: []excelize.Border{
			{Type: "bottom", Color: "E2E8F0", Style: 1},
		},
	})
	pct, _ := f.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Size: 9, Color: "0F172A"},
		CustomNumFmt: strPtr("0.00\"%\""),
		Alignment:    &excelize.Alignment{Horizontal: "right"},
		Border: []excelize.Border{
			{Type: "bottom", Color: "E2E8F0", Style: 1},
		},
	})
	totalLbl, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Size: 9, Color: "0F172A"},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"EEF2FF"}, Pattern: 1},
		Border: []excelize.Border{
			{Type: "top", Color: "6366F1", Style: 1},
			{Type: "bottom", Color: "6366F1", Style: 2},
		},
	})
	totalNum, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 9, Color: "0F172A"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"EEF2FF"}, Pattern: 1},
		NumFmt:    4,
		Alignment: &excelize.Alignment{Horizontal: "right"},
		Border: []excelize.Border{
			{Type: "top", Color: "6366F1", Style: 1},
			{Type: "bottom", Color: "6366F1", Style: 2},
		},
	})
	totalPct, _ := f.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Bold: true, Size: 9, Color: "0F172A"},
		Fill:         excelize.Fill{Type: "pattern", Color: []string{"EEF2FF"}, Pattern: 1},
		CustomNumFmt: strPtr("0.00\"%\""),
		Alignment:    &excelize.Alignment{Horizontal: "right"},
		Border: []excelize.Border{
			{Type: "top", Color: "6366F1", Style: 1},
			{Type: "bottom", Color: "6366F1", Style: 2},
		},
	})

	return xlsxStyles{
		title: title, subtitle: subtitle, filterLbl: filterLbl, filterVal: filterVal,
		secHdr: secHdr, tblHdr: tblHdr, tblHdrNum: tblHdrNum,
		text: text, num: num, pct: pct,
		totalLbl: totalLbl, totalNum: totalNum, totalPct: totalPct,
	}
}

func strPtr(s string) *string { return &s }

func writeXLSXHeaderAndFilters(f *excelize.File, sheet string, st xlsxStyles, company domain.CompanyDetails, title string, filters []domain.FilterSummaryEntry) int {
	_ = f.SetCellValue(sheet, "A1", company.Name+" — "+title)
	_ = f.SetCellStyle(sheet, "A1", "A1", st.title)
	_ = f.SetCellValue(sheet, "A2", fmt.Sprintf("Generated: %s | %s", time.Now().Format("2006-01-02 15:04:05"), company.Address))
	_ = f.SetCellStyle(sheet, "A2", "A2", st.subtitle)

	row := 4
	_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", row), "Applied Report Filters")
	_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("A%d", row), st.secHdr)
	row++

	for _, flt := range filters {
		cA := fmt.Sprintf("A%d", row)
		cB := fmt.Sprintf("B%d", row)
		_ = f.SetCellValue(sheet, cA, flt.Label)
		_ = f.SetCellValue(sheet, cB, flt.Value)
		_ = f.SetCellStyle(sheet, cA, cA, st.filterLbl)
		_ = f.SetCellStyle(sheet, cB, cB, st.filterVal)
		row++
	}
	return row + 1
}

func setXLSXRow(f *excelize.File, sheet string, row int, vals []interface{}, styles []int) {
	for idx, v := range vals {
		cell, _ := excelize.CoordinatesToCellName(idx+1, row)
		_ = f.SetCellValue(sheet, cell, v)
		if idx < len(styles) && styles[idx] > 0 {
			_ = f.SetCellStyle(sheet, cell, cell, styles[idx])
		}
	}
}

func writeOverviewXLSX(w http.ResponseWriter, filename string, company domain.CompanyDetails, title string, filters []domain.FilterSummaryEntry, r domain.SalesOverviewReport) {
	f := excelize.NewFile()
	sheet := "Sales Overview"
	f.SetSheetName("Sheet1", sheet)
	st := createXLSXStyles(f)

	row := writeXLSXHeaderAndFilters(f, sheet, st, company, title, filters)

	// KPI Summary
	_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", row), "Executive Summary")
	_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("A%d", row), st.secHdr)
	row++
	setXLSXRow(f, sheet, row, []interface{}{"Receipts", "Line Items", "Total Qty", "Total Sales (₱)", "Total Cost (₱)", "Deductions (₱)", "Total Remit (₱)", "Net Profit (₱)", "Margin %"},
		[]int{st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum})
	row++
	setXLSXRow(f, sheet, row, []interface{}{r.Summary.ReceiptCount, r.Summary.LineCount, r.Summary.TotalQty, r.Summary.TotalSales, r.Summary.TotalCost, r.Summary.TotalDeductions, r.Summary.TotalRemit, r.Summary.TotalProfit, r.Summary.ProfitMargin},
		[]int{st.totalNum, st.totalNum, st.totalNum, st.totalNum, st.totalNum, st.totalNum, st.totalNum, st.totalNum, st.totalPct})
	row += 2

	// By Period
	_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", row), "Breakdown by Period ("+strings.Title(r.GroupBy)+")")
	_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("A%d", row), st.secHdr)
	row++
	setXLSXRow(f, sheet, row, []interface{}{"Period", "Receipts", "Lines", "Total Sales (₱)", "Total Cost (₱)", "Deductions (₱)", "Total Remit (₱)", "Net Profit (₱)", "Margin %"},
		[]int{st.tblHdr, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum})
	row++
	for _, p := range r.ByPeriod {
		setXLSXRow(f, sheet, row, []interface{}{p.Period, p.ReceiptCount, p.LineCount, p.TotalSales, p.TotalCost, p.TotalDeductions, p.TotalRemit, p.TotalProfit, p.ProfitMargin},
			[]int{st.text, st.num, st.num, st.num, st.num, st.num, st.num, st.num, st.pct})
		row++
	}
	row++

	// By Supplier & Doc Type
	_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", row), "Breakdown by Supplier & Doc Type")
	_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("A%d", row), st.secHdr)
	row++
	setXLSXRow(f, sheet, row, []interface{}{"Supplier", "Doc Type", "Receipts", "Lines", "Total Sales (₱)", "Total Cost (₱)", "Deductions (₱)", "Total Remit (₱)", "Net Profit (₱)", "Margin %"},
		[]int{st.tblHdr, st.tblHdr, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum})
	row++
	for _, sd := range r.BySupplierDocType {
		setXLSXRow(f, sheet, row, []interface{}{sd.Supplier, sd.DocType, sd.ReceiptCount, sd.LineCount, sd.TotalSales, sd.TotalCost, sd.TotalDeductions, sd.TotalRemit, sd.TotalProfit, sd.ProfitMargin},
			[]int{st.text, st.text, st.num, st.num, st.num, st.num, st.num, st.num, st.num, st.pct})
		row++
	}
	row++

	// Top Customers
	_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", row), "Customer Breakdown")
	_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("A%d", row), st.secHdr)
	row++
	setXLSXRow(f, sheet, row, []interface{}{"Customer Name", "Receipts", "Lines", "Total Sales (₱)", "Total Remit (₱)", "Net Profit (₱)", "Margin %"},
		[]int{st.tblHdr, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum})
	row++
	for _, c := range r.TopCustomers {
		setXLSXRow(f, sheet, row, []interface{}{c.CustomerName, c.ReceiptCount, c.LineCount, c.TotalSales, c.TotalRemit, c.TotalProfit, c.ProfitMargin},
			[]int{st.text, st.num, st.num, st.num, st.num, st.num, st.pct})
		row++
	}
	row++

	// Top Items
	_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", row), "Item Breakdown")
	_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("A%d", row), st.secHdr)
	row++
	setXLSXRow(f, sheet, row, []interface{}{"Item Code", "Description", "Lines", "Total Qty", "Total Sales (₱)", "Total Cost (₱)", "Net Profit (₱)", "Margin %"},
		[]int{st.tblHdr, st.tblHdr, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum})
	row++
	for _, it := range r.TopItems {
		setXLSXRow(f, sheet, row, []interface{}{it.ItemCode, it.Description, it.LineCount, it.TotalQty, it.TotalSales, it.TotalCost, it.TotalProfit, it.ProfitMargin},
			[]int{st.text, st.text, st.num, st.num, st.num, st.num, st.num, st.pct})
		row++
	}

	widths := map[string]float64{"A": 24, "B": 32, "C": 14, "D": 16, "E": 16, "F": 16, "G": 16, "H": 16, "I": 14, "J": 12}
	for col, w := range widths {
		_ = f.SetColWidth(sheet, col, col, w)
	}

	writeDownloadHeaders(w, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", filename)
	_ = f.Write(w)
}

func writeLineItemsXLSX(w http.ResponseWriter, filename string, company domain.CompanyDetails, title string, filters []domain.FilterSummaryEntry, rows []models.SalesDetailWithItem, totals salesLineTotals) {
	f := excelize.NewFile()
	sheet := "Sales Line Items"
	f.SetSheetName("Sheet1", sheet)
	st := createXLSXStyles(f)

	row := writeXLSXHeaderAndFilters(f, sheet, st, company, title, filters)

	headers := []interface{}{"Date", "Status", "Doc Type", "Doc No.", "Customer", "Supplier", "Item Code", "Item Description", "UOM", "Qty", "Price", "Total Sales", "Cost", "Total Cost", "Patong", "POS Charge", "WT 2307", "Total Remit", "Profit", "Margin %", "Remarks"}
	hStyles := []int{st.tblHdr, st.tblHdr, st.tblHdr, st.tblHdr, st.tblHdr, st.tblHdr, st.tblHdr, st.tblHdr, st.tblHdr, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdr}
	setXLSXRow(f, sheet, row, headers, hStyles)
	row++

	rStyles := []int{st.text, st.text, st.text, st.text, st.text, st.text, st.text, st.text, st.text, st.num, st.num, st.num, st.num, st.num, st.num, st.num, st.num, st.num, st.num, st.pct, st.text}
	for _, r := range rows {
		cust := ""
		if r.CustomerName != nil {
			cust = *r.CustomerName
		}
		setXLSXRow(f, sheet, row, []interface{}{
			r.DocDate.Format("2006-01-02"), r.DocStatus, r.DocType, r.DocNumber, cust, r.Supplier,
			r.ItemCode, r.Description, r.UOM, r.Qty, r.Price, r.TotalSales, r.Cost, r.TotalCost,
			r.Patong, r.POSCharge, r.WT2307, r.TotalRemit, r.Profit, r.ProfitMargin, r.Remarks,
		}, rStyles)
		row++
	}

	tStyles := []int{st.totalLbl, st.totalLbl, st.totalLbl, st.totalLbl, st.totalLbl, st.totalLbl, st.totalLbl, st.totalLbl, st.totalLbl, st.totalNum, st.totalNum, st.totalNum, st.totalNum, st.totalNum, st.totalNum, st.totalNum, st.totalNum, st.totalNum, st.totalNum, st.totalPct, st.totalLbl}
	setXLSXRow(f, sheet, row, []interface{}{
		"TOTAL", fmt.Sprintf("%d lines", totals.Count), "", "", "", "", "", "", "",
		totals.TotalQty, "", totals.TotalSales, "", totals.TotalCost,
		totals.TotalPatong, totals.TotalPOSCharge, totals.TotalWT2307, totals.TotalRemit, totals.TotalProfit, totals.ProfitMargin, "",
	}, tStyles)

	widths := map[string]float64{"A": 12, "B": 15, "C": 10, "D": 14, "E": 26, "F": 14, "G": 14, "H": 34, "I": 10, "J": 10, "K": 13, "L": 14, "M": 13, "N": 14, "O": 12, "P": 12, "Q": 12, "R": 14, "S": 14, "T": 11, "U": 24}
	for col, w := range widths {
		_ = f.SetColWidth(sheet, col, col, w)
	}

	writeDownloadHeaders(w, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", filename)
	_ = f.Write(w)
}

func writeReceiptsXLSX(w http.ResponseWriter, filename string, company domain.CompanyDetails, title string, filters []domain.FilterSummaryEntry, receipts []models.SaleReceiptGroup, totals salesLineTotals) {
	f := excelize.NewFile()
	sheet := "Sales by Receipt"
	f.SetSheetName("Sheet1", sheet)
	st := createXLSXStyles(f)

	row := writeXLSXHeaderAndFilters(f, sheet, st, company, title, filters)

	headers := []interface{}{"Date", "Status", "Doc Type", "Doc No.", "Customer", "TIN No.", "Supplier", "Items", "Total Sales", "Total Cost", "Patong", "POS Charge", "WT 2307", "Total Remit", "Profit", "Margin %"}
	hStyles := []int{st.tblHdr, st.tblHdr, st.tblHdr, st.tblHdr, st.tblHdr, st.tblHdr, st.tblHdr, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum}
	setXLSXRow(f, sheet, row, headers, hStyles)
	row++

	rStyles := []int{st.text, st.text, st.text, st.text, st.text, st.text, st.text, st.num, st.num, st.num, st.num, st.num, st.num, st.num, st.num, st.pct}
	for _, grp := range receipts {
		docNo := grp.DocNumber
		if strings.TrimSpace(docNo) == "" {
			docNo = fmt.Sprintf("#%d", grp.FirstSaleID)
		}
		setXLSXRow(f, sheet, row, []interface{}{
			grp.DocDate.Format("2006-01-02"), grp.DocStatus, grp.DocType, docNo, grp.CustomerName, grp.TINNo, grp.Supplier,
			grp.ItemCount, grp.TotalSales, grp.TotalCost, grp.TotalPatong, grp.TotalPOSCharge, grp.TotalWT2307,
			grp.TotalRemit, grp.TotalProfit, grp.ProfitMargin,
		}, rStyles)
		row++
	}

	tStyles := []int{st.totalLbl, st.totalLbl, st.totalLbl, st.totalLbl, st.totalLbl, st.totalLbl, st.totalLbl, st.totalNum, st.totalNum, st.totalNum, st.totalNum, st.totalNum, st.totalNum, st.totalNum, st.totalNum, st.totalPct}
	setXLSXRow(f, sheet, row, []interface{}{
		"TOTAL", fmt.Sprintf("%d receipts", len(receipts)), "", "", "", "", "",
		totals.Count, totals.TotalSales, totals.TotalCost, totals.TotalPatong, totals.TotalPOSCharge, totals.TotalWT2307,
		totals.TotalRemit, totals.TotalProfit, totals.ProfitMargin,
	}, tStyles)

	widths := map[string]float64{"A": 12, "B": 15, "C": 10, "D": 14, "E": 28, "F": 16, "G": 14, "H": 10, "I": 14, "J": 14, "K": 12, "L": 12, "M": 12, "N": 14, "O": 14, "P": 11}
	for col, w := range widths {
		_ = f.SetColWidth(sheet, col, col, w)
	}

	writeDownloadHeaders(w, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", filename)
	_ = f.Write(w)
}

// ---------- CSV Helpers ----------

func isFiniteNegativeNumber(s string) bool {
	if len(s) < 2 || s[0] != '-' {
		return false
	}
	hasDigit := false
	hasDot := false
	for i := 1; i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' {
			hasDigit = true
		} else if c == '.' && !hasDot {
			hasDot = true
		} else {
			return false
		}
	}
	if !hasDigit {
		return false
	}
	v, err := strconv.ParseFloat(s, 64)
	return err == nil && !math.IsNaN(v) && !math.IsInf(v, 0)
}

// sanitizeCSVCell neutralizes spreadsheet formula injection (CWE-1236) while
// preserving legitimate finite negative numbers such as "-123.45".
func sanitizeCSVCell(s string) string {
	if s == "" {
		return ""
	}
	if s[0] == '\t' || s[0] == '\r' {
		return "'" + s
	}
	trimmed := strings.TrimLeft(s, " \t\r\n")
	if trimmed == "" {
		return s
	}
	switch trimmed[0] {
	case '=', '+', '@':
		return "'" + s
	case '-':
		if isFiniteNegativeNumber(s) {
			return s
		}
		return "'" + s
	}
	return s
}

func writeCSVRow(cw *csv.Writer, cols []string) {
	if len(cols) == 0 {
		_ = cw.Write(cols)
		return
	}
	sanitized := make([]string, len(cols))
	for i, col := range cols {
		sanitized[i] = sanitizeCSVCell(col)
	}
	_ = cw.Write(sanitized)
}

func writeCSVMetadata(cw *csv.Writer, company domain.CompanyDetails, title string, filters []domain.FilterSummaryEntry) {
	writeCSVRow(cw, []string{company.Name + " - " + title})
	writeCSVRow(cw, []string{"Generated", time.Now().Format("2006-01-02 15:04:05")})
	writeCSVRow(cw, []string{"Applied Filters"})
	for _, flt := range filters {
		writeCSVRow(cw, []string{"Filter: " + flt.Label, flt.Value})
	}
	writeCSVRow(cw, []string{})
}

func startCSVWriter(w http.ResponseWriter, filename string) *csv.Writer {
	writeDownloadHeaders(w, "text/csv; charset=utf-8", filename)
	// UTF-8 BOM for clean Excel rendering of ₱ and Unicode
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})
	return csv.NewWriter(w)
}

func fmtDec(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
}

func writeOverviewCSV(w http.ResponseWriter, filename string, company domain.CompanyDetails, title string, filters []domain.FilterSummaryEntry, r domain.SalesOverviewReport) {
	cw := startCSVWriter(w, filename)
	writeCSVMetadata(cw, company, title, filters)

	writeCSVRow(cw, []string{"Executive Summary"})
	writeCSVRow(cw, []string{"Receipts", "Line Items", "Total Qty", "Total Sales", "Total Cost", "Deductions", "Total Remit", "Net Profit", "Margin %"})
	writeCSVRow(cw, []string{
		strconv.Itoa(r.Summary.ReceiptCount), strconv.Itoa(r.Summary.LineCount), fmtDec(r.Summary.TotalQty),
		fmtDec(r.Summary.TotalSales), fmtDec(r.Summary.TotalCost), fmtDec(r.Summary.TotalDeductions),
		fmtDec(r.Summary.TotalRemit), fmtDec(r.Summary.TotalProfit), fmtDec(r.Summary.ProfitMargin),
	})
	writeCSVRow(cw, []string{})

	writeCSVRow(cw, []string{"Breakdown by Period (" + r.GroupBy + ")"})
	writeCSVRow(cw, []string{"Period", "Receipts", "Lines", "Total Sales", "Total Cost", "Deductions", "Total Remit", "Net Profit", "Margin %"})
	for _, p := range r.ByPeriod {
		writeCSVRow(cw, []string{p.Period, strconv.Itoa(p.ReceiptCount), strconv.Itoa(p.LineCount), fmtDec(p.TotalSales), fmtDec(p.TotalCost), fmtDec(p.TotalDeductions), fmtDec(p.TotalRemit), fmtDec(p.TotalProfit), fmtDec(p.ProfitMargin)})
	}
	writeCSVRow(cw, []string{})

	writeCSVRow(cw, []string{"Breakdown by Supplier & Doc Type"})
	writeCSVRow(cw, []string{"Supplier", "Doc Type", "Receipts", "Lines", "Total Sales", "Total Cost", "Deductions", "Total Remit", "Net Profit", "Margin %"})
	for _, sd := range r.BySupplierDocType {
		writeCSVRow(cw, []string{sd.Supplier, sd.DocType, strconv.Itoa(sd.ReceiptCount), strconv.Itoa(sd.LineCount), fmtDec(sd.TotalSales), fmtDec(sd.TotalCost), fmtDec(sd.TotalDeductions), fmtDec(sd.TotalRemit), fmtDec(sd.TotalProfit), fmtDec(sd.ProfitMargin)})
	}
	writeCSVRow(cw, []string{})

	writeCSVRow(cw, []string{"Customer Breakdown"})
	writeCSVRow(cw, []string{"Customer Name", "Receipts", "Lines", "Total Sales", "Total Remit", "Net Profit", "Margin %"})
	for _, c := range r.TopCustomers {
		writeCSVRow(cw, []string{c.CustomerName, strconv.Itoa(c.ReceiptCount), strconv.Itoa(c.LineCount), fmtDec(c.TotalSales), fmtDec(c.TotalRemit), fmtDec(c.TotalProfit), fmtDec(c.ProfitMargin)})
	}
	writeCSVRow(cw, []string{})

	writeCSVRow(cw, []string{"Item Breakdown"})
	writeCSVRow(cw, []string{"Item Code", "Description", "Lines", "Total Qty", "Total Sales", "Total Cost", "Net Profit", "Margin %"})
	for _, it := range r.TopItems {
		writeCSVRow(cw, []string{it.ItemCode, it.Description, strconv.Itoa(it.LineCount), fmtDec(it.TotalQty), fmtDec(it.TotalSales), fmtDec(it.TotalCost), fmtDec(it.TotalProfit), fmtDec(it.ProfitMargin)})
	}
	cw.Flush()
}

func writeLineItemsCSV(w http.ResponseWriter, filename string, company domain.CompanyDetails, title string, filters []domain.FilterSummaryEntry, rows []models.SalesDetailWithItem, totals salesLineTotals) {
	cw := startCSVWriter(w, filename)
	writeCSVMetadata(cw, company, title, filters)

	writeCSVRow(cw, []string{"Date", "Status", "Doc Type", "Doc No.", "Customer", "Supplier", "Item Code", "Item Description", "UOM", "Qty", "Price", "Total Sales", "Cost", "Total Cost", "Patong", "POS Charge", "WT 2307", "Total Remit", "Profit", "Margin %", "Remarks"})
	for _, r := range rows {
		cust := ""
		if r.CustomerName != nil {
			cust = *r.CustomerName
		}
		writeCSVRow(cw, []string{
			r.DocDate.Format("2006-01-02"), r.DocStatus, r.DocType, r.DocNumber, cust, r.Supplier,
			r.ItemCode, r.Description, r.UOM, fmtDec(r.Qty), fmtDec(r.Price), fmtDec(r.TotalSales),
			fmtDec(r.Cost), fmtDec(r.TotalCost), fmtDec(r.Patong), fmtDec(r.POSCharge), fmtDec(r.WT2307),
			fmtDec(r.TotalRemit), fmtDec(r.Profit), fmtDec(r.ProfitMargin), r.Remarks,
		})
	}
	writeCSVRow(cw, []string{
		"TOTAL", fmt.Sprintf("%d lines", totals.Count), "", "", "", "", "", "", "",
		fmtDec(totals.TotalQty), "", fmtDec(totals.TotalSales), "", fmtDec(totals.TotalCost),
		fmtDec(totals.TotalPatong), fmtDec(totals.TotalPOSCharge), fmtDec(totals.TotalWT2307),
		fmtDec(totals.TotalRemit), fmtDec(totals.TotalProfit), fmtDec(totals.ProfitMargin), "",
	})
	cw.Flush()
}

func writeReceiptsCSV(w http.ResponseWriter, filename string, company domain.CompanyDetails, title string, filters []domain.FilterSummaryEntry, receipts []models.SaleReceiptGroup, totals salesLineTotals) {
	cw := startCSVWriter(w, filename)
	writeCSVMetadata(cw, company, title, filters)

	writeCSVRow(cw, []string{"Date", "Status", "Doc Type", "Doc No.", "Customer", "TIN No.", "Supplier", "Items", "Total Sales", "Total Cost", "Patong", "POS Charge", "WT 2307", "Total Remit", "Profit", "Margin %"})
	for _, grp := range receipts {
		docNo := grp.DocNumber
		if strings.TrimSpace(docNo) == "" {
			docNo = fmt.Sprintf("#%d", grp.FirstSaleID)
		}
		writeCSVRow(cw, []string{
			grp.DocDate.Format("2006-01-02"), grp.DocStatus, grp.DocType, docNo, grp.CustomerName, grp.TINNo, grp.Supplier,
			strconv.Itoa(grp.ItemCount), fmtDec(grp.TotalSales), fmtDec(grp.TotalCost), fmtDec(grp.TotalPatong),
			fmtDec(grp.TotalPOSCharge), fmtDec(grp.TotalWT2307), fmtDec(grp.TotalRemit), fmtDec(grp.TotalProfit), fmtDec(grp.ProfitMargin),
		})
	}
	writeCSVRow(cw, []string{
		"TOTAL", fmt.Sprintf("%d receipts", len(receipts)), "", "", "", "", "",
		strconv.Itoa(totals.Count), fmtDec(totals.TotalSales), fmtDec(totals.TotalCost), fmtDec(totals.TotalPatong),
		fmtDec(totals.TotalPOSCharge), fmtDec(totals.TotalWT2307), fmtDec(totals.TotalRemit), fmtDec(totals.TotalProfit), fmtDec(totals.ProfitMargin),
	})
	cw.Flush()
}

// ---------- PDF Helpers ----------

func newReportPDF(company domain.CompanyDetails, title string, filters []domain.FilterSummaryEntry) *fpdf.Fpdf {
	pdf := fpdf.New("L", "mm", "A4", "")
	pdf.SetMargins(10, 10, 10)
	pdf.SetAutoPageBreak(true, 14)
	pdf.AliasNbPages("")
	pdf.SetFooterFunc(func() {
		pdf.SetY(-10)
		pdf.SetFont("Helvetica", "I", 8)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(0, 6, fmt.Sprintf("%s  |  Page %d of {nb}", title, pdf.PageNo()), "", 0, "R", false, 0, "")
	})
	pdf.AddPage()

	// Title Header
	pdf.SetFont("Helvetica", "B", 14)
	pdf.SetTextColor(30, 41, 59)
	pdf.CellFormat(180, 7, sanitizePDFText(company.Name+" - "+title), "", 0, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 8)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(0, 7, "Generated: "+time.Now().Format("2006-01-02 15:04"), "", 1, "R", false, 0, "")

	// Applied Filters Box
	pdf.Ln(1)
	pdf.SetFillColor(241, 245, 249)
	pdf.SetDrawColor(203, 213, 225)
	parts := make([]string, 0, len(filters))
	for _, flt := range filters {
		parts = append(parts, fmt.Sprintf("%s: %s", flt.Label, flt.Value))
	}
	filterText := "Applied Filters:  " + strings.Join(parts, "   |   ")
	pdf.SetFont("Helvetica", "", 8)
	pdf.SetTextColor(51, 65, 85)
	pdf.MultiCell(0, 5, sanitizePDFText(filterText), "1", "L", true)
	pdf.Ln(3)

	return pdf
}

func sanitizePDFText(s string) string {
	// Replace common Unicode chars unsupported by built-in Latin-1 Helvetica
	r := strings.NewReplacer("₱", "PHP ", "—", "-", "–", "-", "•", "*")
	return r.Replace(s)
}

func truncatePDF(s string, max int) string {
	s = sanitizePDFText(strings.TrimSpace(s))
	if len(s) <= max {
		return s
	}
	if max <= 3 {
		return s[:max]
	}
	return s[:max-3] + "..."
}

func drawPDFTableHeader(pdf *fpdf.Fpdf, cols []string, widths []float64, aligns []string) {
	pdf.SetFont("Helvetica", "B", 7.5)
	pdf.SetFillColor(79, 70, 229)
	pdf.SetTextColor(255, 255, 255)
	pdf.SetDrawColor(79, 70, 229)
	for i, c := range cols {
		pdf.CellFormat(widths[i], 6.5, c, "1", 0, aligns[i], true, 0, "")
	}
	pdf.Ln(-1)
}

func drawPDFTableRow(pdf *fpdf.Fpdf, vals []string, widths []float64, aligns []string, shaded bool, bold bool) {
	if bold {
		pdf.SetFont("Helvetica", "B", 7.5)
		pdf.SetFillColor(238, 242, 255)
		pdf.SetTextColor(15, 23, 42)
	} else {
		pdf.SetFont("Helvetica", "", 7.5)
		if shaded {
			pdf.SetFillColor(248, 250, 252)
		} else {
			pdf.SetFillColor(255, 255, 255)
		}
		pdf.SetTextColor(30, 41, 59)
	}
	pdf.SetDrawColor(226, 232, 240)
	for i, v := range vals {
		pdf.CellFormat(widths[i], 5.8, sanitizePDFText(v), "B", 0, aligns[i], shaded || bold, 0, "")
	}
	pdf.Ln(-1)
}

func ensurePDFSpace(pdf *fpdf.Fpdf, needed float64, cols []string, widths []float64, aligns []string) {
	_, pageH := pdf.GetPageSize()
	_, _, _, bottom := pdf.GetMargins()
	if pdf.GetY()+needed > pageH-bottom {
		pdf.AddPage()
		if len(cols) > 0 {
			drawPDFTableHeader(pdf, cols, widths, aligns)
		}
	}
}

func sendPDF(w http.ResponseWriter, filename string, pdf *fpdf.Fpdf) {
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		log.Printf("ERROR: PDF generation failed: %v", err)
		http.Error(w, "Failed to generate PDF", http.StatusInternalServerError)
		return
	}
	writeDownloadHeaders(w, "application/pdf", filename)
	_, _ = w.Write(buf.Bytes())
}

func writeOverviewPDF(w http.ResponseWriter, filename string, company domain.CompanyDetails, title string, filters []domain.FilterSummaryEntry, r domain.SalesOverviewReport) {
	pdf := newReportPDF(company, title, filters)

	drawSecTitle := func(t string) {
		pdf.SetFont("Helvetica", "B", 9.5)
		pdf.SetTextColor(79, 70, 229)
		pdf.CellFormat(0, 6, t, "", 1, "L", false, 0, "")
	}

	// Executive Summary
	drawSecTitle("Executive Summary (Amounts in PHP)")
	sumCols := []string{"Receipts", "Line Items", "Total Qty", "Total Sales", "Total Cost", "Deductions", "Total Remit", "Net Profit", "Margin %"}
	sumW := []float64{22, 22, 24, 36, 36, 34, 36, 36, 31}
	sumA := []string{"R", "R", "R", "R", "R", "R", "R", "R", "R"}
	drawPDFTableHeader(pdf, sumCols, sumW, sumA)
	drawPDFTableRow(pdf, []string{
		strconv.Itoa(r.Summary.ReceiptCount), strconv.Itoa(r.Summary.LineCount), FormatMoney(r.Summary.TotalQty),
		FormatMoney(r.Summary.TotalSales), FormatMoney(r.Summary.TotalCost), FormatMoney(r.Summary.TotalDeductions),
		FormatMoney(r.Summary.TotalRemit), FormatMoney(r.Summary.TotalProfit), fmtDec(r.Summary.ProfitMargin) + "%",
	}, sumW, sumA, false, true)
	pdf.Ln(4)

	// Period Breakdown
	drawSecTitle("Breakdown by Period (" + r.GroupBy + ")")
	pCols := []string{"Period", "Receipts", "Lines", "Total Sales", "Total Cost", "Deductions", "Total Remit", "Net Profit", "Margin %"}
	pW := []float64{32, 20, 20, 35, 35, 33, 35, 35, 32}
	pA := []string{"L", "R", "R", "R", "R", "R", "R", "R", "R"}
	drawPDFTableHeader(pdf, pCols, pW, pA)
	for i, p := range r.ByPeriod {
		ensurePDFSpace(pdf, 6, pCols, pW, pA)
		drawPDFTableRow(pdf, []string{
			p.Period, strconv.Itoa(p.ReceiptCount), strconv.Itoa(p.LineCount),
			FormatMoney(p.TotalSales), FormatMoney(p.TotalCost), FormatMoney(p.TotalDeductions),
			FormatMoney(p.TotalRemit), FormatMoney(p.TotalProfit), fmtDec(p.ProfitMargin) + "%",
		}, pW, pA, i%2 == 1, false)
	}
	pdf.Ln(4)

	// Supplier & DocType
	ensurePDFSpace(pdf, 18, nil, nil, nil)
	drawSecTitle("Breakdown by Supplier & Doc Type")
	sdCols := []string{"Supplier", "Doc Type", "Receipts", "Lines", "Total Sales", "Total Cost", "Deductions", "Total Remit", "Net Profit", "Margin %"}
	sdW := []float64{34, 20, 18, 18, 32, 32, 30, 32, 32, 29}
	sdA := []string{"L", "L", "R", "R", "R", "R", "R", "R", "R", "R"}
	drawPDFTableHeader(pdf, sdCols, sdW, sdA)
	for i, sd := range r.BySupplierDocType {
		ensurePDFSpace(pdf, 6, sdCols, sdW, sdA)
		drawPDFTableRow(pdf, []string{
			truncatePDF(sd.Supplier, 18), sd.DocType, strconv.Itoa(sd.ReceiptCount), strconv.Itoa(sd.LineCount),
			FormatMoney(sd.TotalSales), FormatMoney(sd.TotalCost), FormatMoney(sd.TotalDeductions),
			FormatMoney(sd.TotalRemit), FormatMoney(sd.TotalProfit), fmtDec(sd.ProfitMargin) + "%",
		}, sdW, sdA, i%2 == 1, false)
	}
	pdf.Ln(4)

	// Top Customers
	ensurePDFSpace(pdf, 18, nil, nil, nil)
	drawSecTitle("Customer Breakdown")
	cCols := []string{"Customer Name", "Receipts", "Lines", "Total Sales", "Total Remit", "Net Profit", "Margin %"}
	cW := []float64{95, 22, 22, 36, 36, 36, 30}
	cA := []string{"L", "R", "R", "R", "R", "R", "R"}
	drawPDFTableHeader(pdf, cCols, cW, cA)
	for i, c := range r.TopCustomers {
		ensurePDFSpace(pdf, 6, cCols, cW, cA)
		drawPDFTableRow(pdf, []string{
			truncatePDF(c.CustomerName, 50), strconv.Itoa(c.ReceiptCount), strconv.Itoa(c.LineCount),
			FormatMoney(c.TotalSales), FormatMoney(c.TotalRemit), FormatMoney(c.TotalProfit), fmtDec(c.ProfitMargin) + "%",
		}, cW, cA, i%2 == 1, false)
	}
	pdf.Ln(4)

	// Top Items
	ensurePDFSpace(pdf, 18, nil, nil, nil)
	drawSecTitle("Item Breakdown")
	iCols := []string{"Item Code", "Description", "Lines", "Total Qty", "Total Sales", "Total Cost", "Net Profit", "Margin %"}
	iW := []float64{30, 82, 18, 25, 32, 32, 32, 26}
	iA := []string{"L", "L", "R", "R", "R", "R", "R", "R"}
	drawPDFTableHeader(pdf, iCols, iW, iA)
	for i, it := range r.TopItems {
		ensurePDFSpace(pdf, 6, iCols, iW, iA)
		drawPDFTableRow(pdf, []string{
			truncatePDF(it.ItemCode, 16), truncatePDF(it.Description, 44), strconv.Itoa(it.LineCount),
			FormatMoney(it.TotalQty), FormatMoney(it.TotalSales), FormatMoney(it.TotalCost), FormatMoney(it.TotalProfit), fmtDec(it.ProfitMargin) + "%",
		}, iW, iA, i%2 == 1, false)
	}

	sendPDF(w, filename, pdf)
}

func writeLineItemsPDF(w http.ResponseWriter, filename string, company domain.CompanyDetails, title string, filters []domain.FilterSummaryEntry, rows []models.SalesDetailWithItem, totals salesLineTotals) {
	pdf := newReportPDF(company, title, filters)

	cols := []string{"Date", "Status", "Doc", "Customer", "Supplier", "Item", "Qty", "UOM", "Price", "Total Sales", "Total Cost", "Deduct.", "Remit", "Profit", "Margin"}
	widths := []float64{18, 18, 18, 30, 18, 38, 12, 11, 18, 21, 21, 17, 21, 21, 15}
	aligns := []string{"L", "L", "L", "L", "L", "L", "R", "L", "R", "R", "R", "R", "R", "R", "R"}

	drawPDFTableHeader(pdf, cols, widths, aligns)
	for i, r := range rows {
		ensurePDFSpace(pdf, 6, cols, widths, aligns)
		cust := ""
		if r.CustomerName != nil {
			cust = *r.CustomerName
		}
		ded := r.Patong + r.POSCharge + r.WT2307
		drawPDFTableRow(pdf, []string{
			r.DocDate.Format("2006-01-02"),
			truncatePDF(r.DocStatus, 10),
			truncatePDF(r.DocType+" "+r.DocNumber, 11),
			truncatePDF(cust, 18),
			truncatePDF(r.Supplier, 10),
			truncatePDF(r.Description, 22),
			fmtDec(r.Qty),
			truncatePDF(r.UOM, 6),
			FormatMoney(r.Price),
			FormatMoney(r.TotalSales),
			FormatMoney(r.TotalCost),
			FormatMoney(ded),
			FormatMoney(r.TotalRemit),
			FormatMoney(r.Profit),
			fmtDec(r.ProfitMargin) + "%",
		}, widths, aligns, i%2 == 1, false)
	}

	ensurePDFSpace(pdf, 7, cols, widths, aligns)
	drawPDFTableRow(pdf, []string{
		"TOTAL", fmt.Sprintf("%d lines", totals.Count), "", "", "", "",
		FormatMoney(totals.TotalQty), "", "",
		FormatMoney(totals.TotalSales), FormatMoney(totals.TotalCost), FormatMoney(totals.TotalDeductions),
		FormatMoney(totals.TotalRemit), FormatMoney(totals.TotalProfit), fmtDec(totals.ProfitMargin) + "%",
	}, widths, aligns, false, true)

	sendPDF(w, filename, pdf)
}

func writeReceiptsPDF(w http.ResponseWriter, filename string, company domain.CompanyDetails, title string, filters []domain.FilterSummaryEntry, receipts []models.SaleReceiptGroup, totals salesLineTotals) {
	pdf := newReportPDF(company, title, filters)

	cols := []string{"Date", "Status", "Doc Type", "Doc No.", "Customer", "Supplier", "Items", "Total Sales", "Total Cost", "Deductions", "Total Remit", "Profit", "Margin %"}
	widths := []float64{20, 22, 16, 22, 46, 22, 13, 24, 24, 22, 24, 24, 18}
	aligns := []string{"L", "L", "L", "L", "L", "L", "R", "R", "R", "R", "R", "R", "R"}

	drawPDFTableHeader(pdf, cols, widths, aligns)
	for i, grp := range receipts {
		ensurePDFSpace(pdf, 6, cols, widths, aligns)
		docNo := grp.DocNumber
		if strings.TrimSpace(docNo) == "" {
			docNo = fmt.Sprintf("#%d", grp.FirstSaleID)
		}
		ded := grp.TotalPatong + grp.TotalPOSCharge + grp.TotalWT2307
		drawPDFTableRow(pdf, []string{
			grp.DocDate.Format("2006-01-02"),
			truncatePDF(grp.DocStatus, 13),
			grp.DocType,
			truncatePDF(docNo, 13),
			truncatePDF(grp.CustomerName, 26),
			truncatePDF(grp.Supplier, 13),
			strconv.Itoa(grp.ItemCount),
			FormatMoney(grp.TotalSales),
			FormatMoney(grp.TotalCost),
			FormatMoney(ded),
			FormatMoney(grp.TotalRemit),
			FormatMoney(grp.TotalProfit),
			fmtDec(grp.ProfitMargin) + "%",
		}, widths, aligns, i%2 == 1, false)
	}

	ensurePDFSpace(pdf, 7, cols, widths, aligns)
	drawPDFTableRow(pdf, []string{
		"TOTAL", fmt.Sprintf("%d rcpts", len(receipts)), "", "", "", "",
		strconv.Itoa(totals.Count),
		FormatMoney(totals.TotalSales), FormatMoney(totals.TotalCost), FormatMoney(totals.TotalDeductions),
		FormatMoney(totals.TotalRemit), FormatMoney(totals.TotalProfit), fmtDec(totals.ProfitMargin) + "%",
	}, widths, aligns, false, true)

	sendPDF(w, filename, pdf)
}

func writeCostAnomalyXLSX(w http.ResponseWriter, filename string, company domain.CompanyDetails, title string, filters []domain.FilterSummaryEntry, report domain.CostAnomalyReport) {
	f := excelize.NewFile()
	sheet := "Cost Anomaly Audit"
	f.SetSheetName("Sheet1", sheet)
	st := createXLSXStyles(f)

	row := writeXLSXHeaderAndFilters(f, sheet, st, company, title, filters)

	headers := []interface{}{"Rank", "Date", "Status", "Doc Type", "Doc No.", "Customer", "Supplier", "Item Code", "Description", "Ref PL", "Anomaly Reason", "Qty", "Sale UOM", "Sale Unit Cost", "PL UOM", "PL Unit Cost", "Expected Unit Cost", "Unit Variance", "Total Variance", "Abs. Variance", "Variance %"}
	hStyles := []int{st.tblHdrNum, st.tblHdr, st.tblHdr, st.tblHdr, st.tblHdr, st.tblHdr, st.tblHdr, st.tblHdr, st.tblHdr, st.tblHdr, st.tblHdr, st.tblHdrNum, st.tblHdr, st.tblHdrNum, st.tblHdr, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum, st.tblHdrNum}
	setXLSXRow(f, sheet, row, headers, hStyles)
	row++

	rStyles := []int{st.num, st.text, st.text, st.text, st.text, st.text, st.text, st.text, st.text, st.text, st.text, st.num, st.text, st.num, st.text, st.num, st.num, st.num, st.num, st.num, st.pct}
	for _, r := range report.Rows {
		setXLSXRow(f, sheet, row, []interface{}{
			r.Rank, r.DocDate.Format("2006-01-02"), r.DocStatus, r.DocType, r.DocNumber, r.CustomerName, r.Supplier,
			r.ItemCode, r.Description, r.DisplayRefPL(), r.AnomalyReason, r.Qty, r.SaleUOM, r.SaleUnitCost,
			r.PLUOM, r.PLRawUnitCost, r.ExpectedUnitCost, r.UnitVariance, r.TotalVariance, r.AbsTotalVariance, r.VariancePct,
		}, rStyles)
		row++
	}

	tStyles := []int{st.totalLbl, st.totalLbl, st.totalLbl, st.totalLbl, st.totalLbl, st.totalLbl, st.totalLbl, st.totalLbl, st.totalLbl, st.totalLbl, st.totalLbl, st.totalLbl, st.totalLbl, st.totalNum, st.totalLbl, st.totalLbl, st.totalNum, st.totalLbl, st.totalNum, st.totalNum, st.totalLbl}
	setXLSXRow(f, sheet, row, []interface{}{
		"TOTAL", fmt.Sprintf("%d anomalies", report.Summary.MismatchCount), "", "", "", "", "", "", "", "", "",
		"", "", report.Summary.TotalSaleCost, "", "", report.Summary.TotalExpectedCost, "", report.Summary.NetVariance, report.Summary.AbsTotalVarianceSum, "",
	}, tStyles)

	widths := map[string]float64{"A": 8, "B": 12, "C": 14, "D": 10, "E": 12, "F": 24, "G": 13, "H": 14, "I": 30, "J": 13, "K": 16, "L": 10, "M": 10, "N": 14, "O": 10, "P": 14, "Q": 16, "R": 14, "S": 14, "T": 14, "U": 11}
	for col, width := range widths {
		_ = f.SetColWidth(sheet, col, col, width)
	}

	writeDownloadHeaders(w, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", filename)
	_ = f.Write(w)
}

func writeCostAnomalyCSV(w http.ResponseWriter, filename string, company domain.CompanyDetails, title string, filters []domain.FilterSummaryEntry, report domain.CostAnomalyReport) {
	cw := startCSVWriter(w, filename)
	writeCSVMetadata(cw, company, title, filters)

	writeCSVRow(cw, []string{"Rank", "Date", "Status", "Doc Type", "Doc No.", "Customer", "Supplier", "Item Code", "Description", "Ref PL", "Anomaly Reason", "Qty", "Sale UOM", "Sale Unit Cost", "PL UOM", "PL Unit Cost", "Expected Unit Cost", "Unit Variance", "Total Variance", "Abs. Variance", "Variance %"})
	for _, r := range report.Rows {
		writeCSVRow(cw, []string{
			strconv.Itoa(r.Rank), r.DocDate.Format("2006-01-02"), r.DocStatus, r.DocType, r.DocNumber, r.CustomerName, r.Supplier,
			r.ItemCode, r.Description, r.DisplayRefPL(), r.AnomalyReason, fmtDec(r.Qty), r.SaleUOM, fmtDec(r.SaleUnitCost),
			r.PLUOM, fmtDec(r.PLRawUnitCost), fmtDec(r.ExpectedUnitCost), fmtDec(r.UnitVariance), fmtDec(r.TotalVariance), fmtDec(r.AbsTotalVariance), fmtDec(r.VariancePct),
		})
	}
	writeCSVRow(cw, []string{
		"TOTAL", fmt.Sprintf("%d anomalies", report.Summary.MismatchCount), "", "", "", "", "", "", "", "", "",
		"", "", fmtDec(report.Summary.TotalSaleCost), "", "", fmtDec(report.Summary.TotalExpectedCost), "",
		fmtDec(report.Summary.NetVariance), fmtDec(report.Summary.AbsTotalVarianceSum), "",
	})
	cw.Flush()
}

func writeCostAnomalyPDF(w http.ResponseWriter, filename string, company domain.CompanyDetails, title string, filters []domain.FilterSummaryEntry, report domain.CostAnomalyReport) {
	pdf := newReportPDF(company, title, filters)

	cols := []string{"#", "Date", "Doc", "Supplier", "Item", "Ref PL", "Reason", "Qty", "UOM", "Sale Cost", "Exp. Cost", "Unit Var.", "Total Var.", "Var %"}
	widths := []float64{9, 18, 19, 18, 44, 19, 25, 13, 12, 20, 20, 20, 22, 18}
	aligns := []string{"R", "L", "L", "L", "L", "L", "L", "R", "L", "R", "R", "R", "R", "R"}

	drawPDFTableHeader(pdf, cols, widths, aligns)
	for i, r := range report.Rows {
		ensurePDFSpace(pdf, 6, cols, widths, aligns)
		drawPDFTableRow(pdf, []string{
			strconv.Itoa(r.Rank),
			r.DocDate.Format("2006-01-02"),
			truncatePDF(r.DocType+" "+r.DocNumber, 11),
			truncatePDF(r.Supplier, 10),
			truncatePDF(r.ItemCode+" "+r.Description, 26),
			truncatePDF(r.DisplayRefPL(), 13),
			truncatePDF(r.AnomalyReason, 15),
			fmtDec(r.Qty),
			truncatePDF(r.SaleUOM, 6),
			FormatMoney(r.SaleUnitCost),
			FormatMoney(r.ExpectedUnitCost),
			FormatMoney(r.UnitVariance),
			FormatMoney(r.TotalVariance),
			fmtDec(r.VariancePct) + "%",
		}, widths, aligns, i%2 == 1, false)
	}

	ensurePDFSpace(pdf, 7, cols, widths, aligns)
	drawPDFTableRow(pdf, []string{
		"", "TOTAL", fmt.Sprintf("%d rows", report.Summary.MismatchCount), "", "", "", "",
		"", "", FormatMoney(report.Summary.TotalSaleCost), FormatMoney(report.Summary.TotalExpectedCost),
		"", FormatMoney(report.Summary.NetVariance), "",
	}, widths, aligns, false, true)

	sendPDF(w, filename, pdf)
}
