package handlers

import (
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"rav/db"
	"rav/domain"
	"rav/models"
)

// parseSalesReportFilter extracts and normalizes shared report filter parameters from the HTTP request.
func parseSalesReportFilter(r *http.Request) domain.SalesReportFilter {
	q := r.URL.Query()
	limit := 100
	limitStr := strings.TrimSpace(q.Get("limit"))
	if strings.EqualFold(limitStr, "all") || limitStr == "0" {
		limit = 0
	} else if limitStr != "" {
		if parsed, err := strconv.Atoi(limitStr); err == nil && parsed > 0 {
			if parsed > 2000 {
				parsed = 2000
			}
			limit = parsed
		}
	}

	f := domain.SalesReportFilter{
		StartDate:  q.Get("start_date"),
		EndDate:    q.Get("end_date"),
		DatePreset: q.Get("date_preset"),
		DocType:    q.Get("doc_type"),
		DocTypes:   q["doc_type"],
		DocStatus:  q.Get("doc_status"),
		Supplier:   q.Get("supplier"),
		Customer:   q.Get("customer"),
		Search:     q.Get("search"),
		GroupBy:    q.Get("group_by"),
		Sort:       q.Get("sort"),
		Limit:      limit,
	}.Normalize()

	// Preserve limit=0 ("all") when explicitly requested
	if strings.EqualFold(limitStr, "all") || limitStr == "0" {
		f.Limit = 0
	}

	// Resolve date_preset if explicit dates were not provided
	if f.StartDate == "" && f.EndDate == "" && f.DatePreset != "" && f.DatePreset != "custom" && f.DatePreset != "all" {
		s, e := resolveDatePreset(f.DatePreset, time.Now())
		f.StartDate = s
		f.EndDate = e
	}

	return f
}

func resolveDatePreset(preset string, now time.Time) (string, string) {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch preset {
	case "today":
		d := today.Format("2006-01-02")
		return d, d
	case "this_week":
		offset := int(today.Weekday())
		if offset == 0 {
			offset = 7
		}
		start := today.AddDate(0, 0, -(offset - 1))
		return start.Format("2006-01-02"), today.Format("2006-01-02")
	case "this_month":
		start := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
		return start.Format("2006-01-02"), today.Format("2006-01-02")
	case "last_month":
		firstThis := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
		lastPrev := firstThis.AddDate(0, 0, -1)
		firstPrev := time.Date(lastPrev.Year(), lastPrev.Month(), 1, 0, 0, 0, 0, today.Location())
		return firstPrev.Format("2006-01-02"), lastPrev.Format("2006-01-02")
	case "this_quarter":
		qMonth := ((int(today.Month())-1)/3)*3 + 1
		start := time.Date(today.Year(), time.Month(qMonth), 1, 0, 0, 0, 0, today.Location())
		return start.Format("2006-01-02"), today.Format("2006-01-02")
	case "this_year":
		start := time.Date(today.Year(), 1, 1, 0, 0, 0, 0, today.Location())
		return start.Format("2006-01-02"), today.Format("2006-01-02")
	default:
		return "", ""
	}
}

func buildSalesReportWhere(f domain.SalesReportFilter) ([]string, []interface{}) {
	var clauses []string
	var args []interface{}

	if f.Search != "" {
		like := "%" + f.Search + "%"
		clauses = append(clauses, "(LOWER(s.doc_number) LIKE LOWER(?) OR LOWER(COALESCE(s.customer_name, '')) LIKE LOWER(?) OR LOWER(COALESCE(s.tin_no, '')) LIKE LOWER(?) OR LOWER(i.code) LIKE LOWER(?) OR LOWER(i.description) LIKE LOWER(?))")
		args = append(args, like, like, like, like, like)
	}

	switch f.DocStatus {
	case "", domain.DocStatusFilterActivePosted:
		clauses = append(clauses, "s.doc_status != ?")
		args = append(args, "Cancelled/Return")
	case "all":
		// no status filter
	default:
		clauses = append(clauses, "s.doc_status = ?")
		args = append(args, f.DocStatus)
	}

	if len(f.DocTypes) > 0 {
		placeholders := make([]string, len(f.DocTypes))
		for i, dt := range f.DocTypes {
			placeholders[i] = "?"
			args = append(args, dt)
		}
		clauses = append(clauses, "s.doc_type IN ("+strings.Join(placeholders, ", ")+")")
	}

	if f.Supplier != "" && f.Supplier != "all" {
		clauses = append(clauses, "s.supplier = ?")
		args = append(args, f.Supplier)
	}

	if f.Customer != "" && !strings.EqualFold(f.Customer, "all") {
		clauses = append(clauses, "LOWER(COALESCE(s.customer_name, '')) LIKE LOWER(?)")
		args = append(args, "%"+f.Customer+"%")
	}

	if f.StartDate != "" {
		if parsedStart, err := time.Parse("2006-01-02", f.StartDate); err == nil {
			clauses = append(clauses, "s.doc_date >= ?")
			args = append(args, parsedStart)
		}
	}

	if f.EndDate != "" {
		if parsedEnd, err := time.Parse("2006-01-02", f.EndDate); err == nil {
			endOfDay := parsedEnd.Add(24 * time.Hour).Add(-time.Second)
			clauses = append(clauses, "s.doc_date <= ?")
			args = append(args, endOfDay)
		}
	}

	return clauses, args
}

func querySalesReportLines(f domain.SalesReportFilter, applyLimit bool) ([]models.SalesDetailWithItem, error) {
	clauses, args := buildSalesReportWhere(f)

	query := `
		SELECT s.id, s.doc_type, s.doc_status, s.doc_date, s.doc_number,
		       COALESCE(s.customer_name, '') as customer_name,
		       COALESCE(s.tin_no, '') as tin_no,
		       COALESCE(s.address, '') as address,
		       s.supplier, s.item_id, s.qty,
		       COALESCE(s.uom, '') as uom,
		       s.price, s.total_sales, s.cost, s.total_cost,
		       COALESCE(s.patong, 0.0) as patong,
		       COALESCE(s.pos_charge, 0.0) as pos_charge,
		       COALESCE(s.wt_2307, 0.0) as wt_2307,
		       COALESCE(s.total_remit, 0.0) as total_remit,
		       COALESCE(s.profit, 0.0) as profit,
		       COALESCE(s.profit_margin, 0.0) as profit_margin,
		       COALESCE(s.remarks, '') as remarks,
		       COALESCE(s.ref_pl, '') as ref_pl,
		       i.code as item_code, i.description as item_description
		FROM sales_details s
		JOIN items i ON s.item_id = i.id
	`
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}

	switch f.Sort {
	case "date_asc":
		query += " ORDER BY s.doc_date ASC, s.id ASC"
	case "sales_desc":
		query += " ORDER BY s.total_sales DESC, s.id DESC"
	case "profit_desc":
		query += " ORDER BY s.profit DESC, s.id DESC"
	default:
		query += " ORDER BY s.doc_date DESC, s.id DESC"
	}

	if applyLimit && f.Limit > 0 {
		query += " LIMIT ?"
		args = append(args, f.Limit)
	}

	var rows []models.SalesDetailWithItem
	if err := db.DB.Select(&rows, query, args...); err != nil {
		return nil, err
	}
	return rows, nil
}

func toDomainReportLines(rows []models.SalesDetailWithItem) []domain.SalesReportLine {
	lines := make([]domain.SalesReportLine, 0, len(rows))
	for _, r := range rows {
		cust := ""
		if r.CustomerName != nil {
			cust = *r.CustomerName
		}
		lines = append(lines, domain.SalesReportLine{
			ID:           r.ID,
			DocType:      r.DocType,
			DocStatus:    r.DocStatus,
			DocDate:      r.DocDate,
			DocNumber:    r.DocNumber,
			CustomerName: cust,
			Supplier:     r.Supplier,
			ItemID:       r.ItemID,
			ItemCode:     r.ItemCode,
			Description:  r.Description,
			Qty:          r.Qty,
			UOM:          r.UOM,
			Price:        r.Price,
			TotalSales:   r.TotalSales,
			Cost:         r.Cost,
			TotalCost:    r.TotalCost,
			Patong:       r.Patong,
			POSCharge:    r.POSCharge,
			WT2307:       r.WT2307,
			TotalRemit:   r.TotalRemit,
			Profit:       r.Profit,
		})
	}
	return lines
}

type salesLineTotals struct {
	Count           int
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

func computeLineTotals(rows []models.SalesDetailWithItem) salesLineTotals {
	var t salesLineTotals
	t.Count = len(rows)
	for _, r := range rows {
		t.TotalQty += r.Qty
		t.TotalSales += r.TotalSales
		t.TotalCost += r.TotalCost
		t.TotalPatong += r.Patong
		t.TotalPOSCharge += r.POSCharge
		t.TotalWT2307 += r.WT2307
		t.TotalDeductions += r.Patong + r.POSCharge + r.WT2307
		t.TotalRemit += r.TotalRemit
		t.TotalProfit += r.Profit
	}
	t.TotalQty = domain.Round2(t.TotalQty)
	t.TotalSales = domain.Round2(t.TotalSales)
	t.TotalCost = domain.Round2(t.TotalCost)
	t.TotalPatong = domain.Round2(t.TotalPatong)
	t.TotalPOSCharge = domain.Round2(t.TotalPOSCharge)
	t.TotalWT2307 = domain.Round2(t.TotalWT2307)
	t.TotalDeductions = domain.Round2(t.TotalDeductions)
	t.TotalRemit = domain.Round2(t.TotalRemit)
	t.TotalProfit = domain.Round2(t.TotalProfit)
	if t.TotalSales > 0 {
		t.ProfitMargin = domain.Round2((t.TotalProfit / t.TotalSales) * 100)
	}
	return t
}

func groupLinesIntoReceipts(rows []models.SalesDetailWithItem, sortMode string) ([]models.SaleReceiptGroup, salesLineTotals) {
	grouped := make(map[string][]models.SalesDetailWithItem)
	orderKeys := make([]string, 0)

	for _, line := range rows {
		var key string
		if strings.TrimSpace(line.DocNumber) == "" {
			key = fmt.Sprintf("single:%d", line.ID)
		} else {
			key = fmt.Sprintf("doc:%s:%s", line.DocType, line.DocNumber)
		}
		if _, exists := grouped[key]; !exists {
			orderKeys = append(orderKeys, key)
		}
		grouped[key] = append(grouped[key], line)
	}

	receipts := make([]models.SaleReceiptGroup, 0, len(orderKeys))
	var totals salesLineTotals

	for idx, key := range orderKeys {
		lines := grouped[key]
		first := lines[0]
		grp := models.SaleReceiptGroup{
			GroupKey:    fmt.Sprintf("rr%d", idx),
			FirstSaleID: first.ID,
			DocType:     first.DocType,
			DocNumber:   first.DocNumber,
			DocStatus:   first.DocStatus,
			DocDate:     first.DocDate,
			Supplier:    first.Supplier,
			ItemCount:   len(lines),
			Lines:       lines,
		}

		for _, l := range lines {
			if l.DocDate.After(grp.DocDate) {
				grp.DocDate = l.DocDate
			}
			if grp.CustomerName == "" && l.CustomerName != nil && strings.TrimSpace(*l.CustomerName) != "" {
				grp.CustomerName = strings.TrimSpace(*l.CustomerName)
			}
			if grp.TINNo == "" && l.TINNo != nil && strings.TrimSpace(*l.TINNo) != "" {
				grp.TINNo = strings.TrimSpace(*l.TINNo)
			}
			if grp.Address == "" && l.Address != nil && strings.TrimSpace(*l.Address) != "" {
				grp.Address = strings.TrimSpace(*l.Address)
			}
			if l.DocStatus != grp.DocStatus {
				grp.HasMixedStatus = true
			}
			grp.TotalSales += l.TotalSales
			grp.TotalCost += l.TotalCost
			grp.TotalPatong += l.Patong
			grp.TotalPOSCharge += l.POSCharge
			grp.TotalWT2307 += l.WT2307
			grp.TotalRemit += l.TotalRemit
			grp.TotalProfit += l.Profit
		}

		grp.TotalSales = domain.Round2(grp.TotalSales)
		grp.TotalCost = domain.Round2(grp.TotalCost)
		grp.TotalPatong = domain.Round2(grp.TotalPatong)
		grp.TotalPOSCharge = domain.Round2(grp.TotalPOSCharge)
		grp.TotalWT2307 = domain.Round2(grp.TotalWT2307)
		grp.TotalRemit = domain.Round2(grp.TotalRemit)
		grp.TotalProfit = domain.Round2(grp.TotalProfit)
		if grp.TotalSales > 0 {
			grp.ProfitMargin = domain.Round2((grp.TotalProfit / grp.TotalSales) * 100)
		}

		totals.Count += grp.ItemCount
		totals.TotalSales += grp.TotalSales
		totals.TotalCost += grp.TotalCost
		totals.TotalPatong += grp.TotalPatong
		totals.TotalPOSCharge += grp.TotalPOSCharge
		totals.TotalWT2307 += grp.TotalWT2307
		totals.TotalDeductions += grp.TotalPatong + grp.TotalPOSCharge + grp.TotalWT2307
		totals.TotalRemit += grp.TotalRemit
		totals.TotalProfit += grp.TotalProfit

		receipts = append(receipts, grp)
	}

	sort.SliceStable(receipts, func(i, j int) bool {
		switch sortMode {
		case "date_asc":
			if !receipts[i].DocDate.Equal(receipts[j].DocDate) {
				return receipts[i].DocDate.Before(receipts[j].DocDate)
			}
			return receipts[i].FirstSaleID < receipts[j].FirstSaleID
		case "sales_desc":
			if receipts[i].TotalSales != receipts[j].TotalSales {
				return receipts[i].TotalSales > receipts[j].TotalSales
			}
			return receipts[i].FirstSaleID > receipts[j].FirstSaleID
		case "profit_desc":
			if receipts[i].TotalProfit != receipts[j].TotalProfit {
				return receipts[i].TotalProfit > receipts[j].TotalProfit
			}
			return receipts[i].FirstSaleID > receipts[j].FirstSaleID
		default:
			if !receipts[i].DocDate.Equal(receipts[j].DocDate) {
				return receipts[i].DocDate.After(receipts[j].DocDate)
			}
			return receipts[i].FirstSaleID > receipts[j].FirstSaleID
		}
	})

	totals.TotalSales = domain.Round2(totals.TotalSales)
	totals.TotalCost = domain.Round2(totals.TotalCost)
	totals.TotalPatong = domain.Round2(totals.TotalPatong)
	totals.TotalPOSCharge = domain.Round2(totals.TotalPOSCharge)
	totals.TotalWT2307 = domain.Round2(totals.TotalWT2307)
	totals.TotalDeductions = domain.Round2(totals.TotalDeductions)
	totals.TotalRemit = domain.Round2(totals.TotalRemit)
	totals.TotalProfit = domain.Round2(totals.TotalProfit)
	if totals.TotalSales > 0 {
		totals.ProfitMargin = domain.Round2((totals.TotalProfit / totals.TotalSales) * 100)
	}

	return receipts, totals
}

func isReportPartialRequest(r *http.Request) bool {
	target := r.Header.Get("HX-Target")
	return r.Header.Get("HX-Request") == "true" && target != "main-content" && target != "#main-content" && target != ""
}

// SalesOverviewReportHandler renders the Sales Overview Report.
func (app *App) SalesOverviewReportHandler(w http.ResponseWriter, r *http.Request) {
	filter := parseSalesReportFilter(r)
	rows, err := querySalesReportLines(filter, false)
	if err != nil {
		log.Printf("ERROR: SalesOverviewReportHandler query failed: %v", err)
		http.Error(w, "Failed to load sales overview report", http.StatusInternalServerError)
		return
	}

	report := domain.BuildSalesOverviewReport(toDomainReportLines(rows), filter.GroupBy)
	data := map[string]interface{}{
		"Title":         "Sales Overview Report",
		"ReportTitle":   "Sales Overview Report",
		"ReportPath":    "/reports/sales-overview",
		"ExportBaseURL": "/reports/sales-overview/export",
		"ReportMode":    "overview",
		"Filter":        filter,
		"ActiveFilters": filter.ActiveFilterSummary(),
		"Suppliers":     GetActiveSupplierCodes(),
		"Report":        report,
	}

	if isReportPartialRequest(r) {
		app.Render(w, "report_sales_overview_results.html", data)
		return
	}
	app.RenderPage(w, r, "report_sales_overview.html", data)
}

// SalesLineItemsReportHandler renders the Sales Detailed Report by Line Item.
func (app *App) SalesLineItemsReportHandler(w http.ResponseWriter, r *http.Request) {
	filter := parseSalesReportFilter(r)
	allRows, err := querySalesReportLines(filter, false)
	if err != nil {
		log.Printf("ERROR: SalesLineItemsReportHandler query failed: %v", err)
		http.Error(w, "Failed to load sales line items report", http.StatusInternalServerError)
		return
	}

	totals := computeLineTotals(allRows)
	displayRows := allRows
	if filter.Limit > 0 && len(allRows) > filter.Limit {
		displayRows = allRows[:filter.Limit]
	}

	data := map[string]interface{}{
		"Title":         "Sales Detailed Report by Line Item",
		"ReportTitle":   "Sales Detailed Report by Line Item",
		"ReportPath":    "/reports/sales-line-items",
		"ExportBaseURL": "/reports/sales-line-items/export",
		"ReportMode":    "line_items",
		"Filter":        filter,
		"ActiveFilters": filter.ActiveFilterSummary(),
		"Suppliers":     GetActiveSupplierCodes(),
		"Lines":         displayRows,
		"TotalCount":    len(allRows),
		"Totals":        totals,
	}

	if isReportPartialRequest(r) {
		app.Render(w, "report_sales_line_items_results.html", data)
		return
	}
	app.RenderPage(w, r, "report_sales_line_items.html", data)
}

// SalesReceiptsReportHandler renders the Sales Detailed Report by Receipt.
func (app *App) SalesReceiptsReportHandler(w http.ResponseWriter, r *http.Request) {
	filter := parseSalesReportFilter(r)
	allRows, err := querySalesReportLines(filter, false)
	if err != nil {
		log.Printf("ERROR: SalesReceiptsReportHandler query failed: %v", err)
		http.Error(w, "Failed to load sales receipts report", http.StatusInternalServerError)
		return
	}

	allReceipts, totals := groupLinesIntoReceipts(allRows, filter.Sort)
	displayReceipts := allReceipts
	if filter.Limit > 0 && len(allReceipts) > filter.Limit {
		displayReceipts = allReceipts[:filter.Limit]
	}

	data := map[string]interface{}{
		"Title":             "Sales Detailed Report by Receipt",
		"ReportTitle":       "Sales Detailed Report by Receipt",
		"ReportPath":        "/reports/sales-receipts",
		"ExportBaseURL":     "/reports/sales-receipts/export",
		"ReportMode":        "receipts",
		"Filter":            filter,
		"ActiveFilters":     filter.ActiveFilterSummary(),
		"Suppliers":         GetActiveSupplierCodes(),
		"Receipts":          displayReceipts,
		"TotalReceiptCount": len(allReceipts),
		"TotalLineCount":    totals.Count,
		"Totals":            totals,
	}

	if isReportPartialRequest(r) {
		app.Render(w, "report_sales_receipts_results.html", data)
		return
	}
	app.RenderPage(w, r, "report_sales_receipts.html", data)
}

func parseCostAnomalyFilter(r *http.Request) domain.CostAnomalyFilter {
	base := parseSalesReportFilter(r)
	if strings.TrimSpace(r.URL.Query().Get("sort")) == "" {
		base.Sort = "variance_total_desc"
	}
	return domain.CostAnomalyFilter{
		SalesReportFilter: base,
		AnomalyType:       r.URL.Query().Get("anomaly_type"),
	}.Normalize()
}

func queryCostAnomalyData(f domain.CostAnomalyFilter) (domain.CostAnomalyReport, error) {
	clauses, args := buildSalesReportWhere(f.SalesReportFilter)

	salesQuery := `
		SELECT s.id, s.doc_type, s.doc_status, s.doc_date, s.doc_number,
		       COALESCE(s.customer_name, '') as customer_name,
		       s.supplier, s.item_id, i.code as item_code, i.description as item_description,
		       COALESCE(i.default_uom, '') as default_uom,
		       s.qty, COALESCE(s.uom, '') as uom, s.cost, s.total_cost,
		       COALESCE(s.ref_pl, '') as ref_pl
		FROM sales_details s
		JOIN items i ON s.item_id = i.id
	`
	if len(clauses) > 0 {
		salesQuery += " WHERE " + strings.Join(clauses, " AND ")
	}
	salesQuery += " ORDER BY s.doc_date DESC, s.id DESC"

	type auditSaleDBRow struct {
		ID           int       `db:"id"`
		DocType      string    `db:"doc_type"`
		DocStatus    string    `db:"doc_status"`
		DocDate      time.Time `db:"doc_date"`
		DocNumber    string    `db:"doc_number"`
		CustomerName string    `db:"customer_name"`
		Supplier     string    `db:"supplier"`
		ItemID       int       `db:"item_id"`
		ItemCode     string    `db:"item_code"`
		Description  string    `db:"item_description"`
		DefaultUOM   string    `db:"default_uom"`
		Qty          float64   `db:"qty"`
		UOM          string    `db:"uom"`
		Cost         float64   `db:"cost"`
		TotalCost    float64   `db:"total_cost"`
		RefPL        string    `db:"ref_pl"`
	}
	var saleRows []auditSaleDBRow
	if err := db.DB.Select(&saleRows, salesQuery, args...); err != nil {
		return domain.CostAnomalyReport{}, err
	}

	type uomSettingDBRow struct {
		ItemID           int     `db:"item_id"`
		MUOM             string  `db:"muom"`
		ConversionFactor float64 `db:"conversion_factor"`
	}
	var uomRows []uomSettingDBRow
	if err := db.DB.Select(&uomRows, `SELECT item_id, COALESCE(muom, '') as muom, COALESCE(conversion_factor, 1.0) as conversion_factor FROM uom_settings`); err != nil {
		return domain.CostAnomalyReport{}, err
	}
	uomMap := make(map[string]float64, len(uomRows))
	for _, u := range uomRows {
		if u.ConversionFactor > 0 {
			key := fmt.Sprintf("%d|%s", u.ItemID, strings.ToLower(strings.TrimSpace(u.MUOM)))
			uomMap[key] = u.ConversionFactor
		}
	}
	resolveFactor := func(itemID int, defaultUOM, uom string) float64 {
		tu := strings.TrimSpace(uom)
		if tu == "" || strings.EqualFold(tu, strings.TrimSpace(defaultUOM)) {
			return 1.0
		}
		if factor, ok := uomMap[fmt.Sprintf("%d|%s", itemID, strings.ToLower(tu))]; ok && factor > 0 {
			return factor
		}
		return 1.0
	}

	type auditPLDBRow struct {
		ID         int       `db:"id"`
		ItemID     int       `db:"item_id"`
		Supplier   string    `db:"supplier"`
		PLNo       string    `db:"pl_no"`
		Date       time.Time `db:"date"`
		UOM        string    `db:"uom"`
		Cost       float64   `db:"cost"`
		DefaultUOM string    `db:"default_uom"`
	}
	var plRows []auditPLDBRow
	if err := db.DB.Select(&plRows, `
		SELECT r.id, r.item_id, COALESCE(r.supplier, '') as supplier,
		       COALESCE(r.pl_no, '') as pl_no, r.date,
		       COALESCE(r.uom, '') as uom, COALESCE(r.cost, 0.0) as cost,
		       COALESCE(i.default_uom, '') as default_uom
		FROM receiving_logs r
		JOIN items i ON r.item_id = i.id
		ORDER BY r.date ASC, r.id ASC
	`); err != nil {
		return domain.CostAnomalyReport{}, err
	}

	auditSales := make([]domain.AuditSaleLine, 0, len(saleRows))
	for _, s := range saleRows {
		auditSales = append(auditSales, domain.AuditSaleLine{
			ID:           s.ID,
			DocType:      s.DocType,
			DocStatus:    s.DocStatus,
			DocDate:      s.DocDate,
			DocNumber:    s.DocNumber,
			CustomerName: s.CustomerName,
			Supplier:     s.Supplier,
			ItemID:       s.ItemID,
			ItemCode:     s.ItemCode,
			Description:  s.Description,
			Qty:          s.Qty,
			UOM:          s.UOM,
			SaleFactor:   resolveFactor(s.ItemID, s.DefaultUOM, s.UOM),
			SaleUnitCost: s.Cost,
			SaleTotal:    s.TotalCost,
			RefPL:        s.RefPL,
		})
	}

	auditPLs := make([]domain.AuditReceivingPL, 0, len(plRows))
	for _, p := range plRows {
		auditPLs = append(auditPLs, domain.AuditReceivingPL{
			ID:       p.ID,
			ItemID:   p.ItemID,
			Supplier: p.Supplier,
			PLNo:     p.PLNo,
			Date:     p.Date,
			UOM:      p.UOM,
			PLFactor: resolveFactor(p.ItemID, p.DefaultUOM, p.UOM),
			UnitCost: p.Cost,
		})
	}

	return domain.BuildCostAnomalyReport(auditSales, auditPLs, f.AnomalyType, f.Sort), nil
}

// CostAnomalyReportHandler renders the Audit Report: Item Cost Anomaly.
func (app *App) CostAnomalyReportHandler(w http.ResponseWriter, r *http.Request) {
	filter := parseCostAnomalyFilter(r)
	report, err := queryCostAnomalyData(filter)
	if err != nil {
		log.Printf("ERROR: CostAnomalyReportHandler query failed: %v", err)
		http.Error(w, "Failed to load item cost anomaly audit report", http.StatusInternalServerError)
		return
	}

	displayRows := report.Rows
	if filter.Limit > 0 && len(displayRows) > filter.Limit {
		displayRows = displayRows[:filter.Limit]
	}

	data := map[string]interface{}{
		"Title":              "Audit Report: Item Cost Anomaly",
		"ReportTitle":        "Audit Report: Item Cost Anomaly",
		"ReportPath":         "/reports/cost-anomaly",
		"ExportBaseURL":      "/reports/cost-anomaly/export",
		"ReportMode":         "cost_anomaly",
		"Filter":             filter,
		"ActiveFilters":      filter.ActiveFilterSummary(),
		"Suppliers":          GetActiveSupplierCodes(),
		"Report":             report,
		"Rows":               displayRows,
		"TotalMismatchCount": len(report.Rows),
	}

	if isReportPartialRequest(r) {
		app.Render(w, "report_cost_anomaly_results.html", data)
		return
	}
	app.RenderPage(w, r, "report_cost_anomaly.html", data)
}
