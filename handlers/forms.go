package handlers

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"rav/db"
	"rav/domain"
	"rav/models"
)

func isDuplicateKeyError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique") || strings.Contains(msg, "duplicate") || strings.Contains(msg, "23505")
}

// QuotationFormHandler renders the printable Quotation Form page
func (app *App) QuotationFormHandler(w http.ResponseWriter, r *http.Request) {
	var items []models.Item
	_ = db.DB.Select(&items, "SELECT id, code, description, default_uom FROM items ORDER BY description ASC LIMIT 50")

	var uoms []models.Uom
	_ = db.DB.Select(&uoms, "SELECT id, code FROM uoms ORDER BY code ASC")

	now := time.Now()
	defaultQuoteNo := fmt.Sprintf("QT-%s-%03d", now.Format("060102"), now.Minute()*60+now.Second())

	user := GetCurrentUser(r)
	preparedBy := ""
	if user != nil {
		preparedBy = user.User.FullName
	}

	app.RenderPage(w, r, "form_quotation.html", map[string]interface{}{
		"Items":          items,
		"Uoms":           uoms,
		"DefaultQuoteNo": defaultQuoteNo,
		"CurrentDate":    now.Format("2006-01-02"),
		"PreparedBy":     preparedBy,
		"Company":        getCompanyDetails(),
	})
}

// PurchaseOrderFormHandler renders the Purchase Order Form page
func (app *App) PurchaseOrderFormHandler(w http.ResponseWriter, r *http.Request) {
	var items []models.Item
	_ = db.DB.Select(&items, "SELECT id, code, description, default_uom FROM items ORDER BY description ASC LIMIT 50")

	var uoms []models.Uom
	_ = db.DB.Select(&uoms, "SELECT id, code FROM uoms ORDER BY code ASC")

	now := time.Now()
	defaultPONo := fmt.Sprintf("PO-%s-%03d", now.Format("060102"), now.Minute()*60+now.Second())

	user := GetCurrentUser(r)
	preparedBy := ""
	if user != nil {
		preparedBy = user.User.FullName
	}

	app.RenderPage(w, r, "form_purchase_order.html", map[string]interface{}{
		"Items":       items,
		"Uoms":        uoms,
		"DefaultPONo": defaultPONo,
		"CurrentDate": now.Format("2006-01-02"),
		"PreparedBy":  preparedBy,
		"Company":     getCompanyDetails(),
	})
}

// SavePurchaseOrderHandler validates and saves a Purchase Order to the database
func (app *App) SavePurchaseOrderHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if err := r.ParseForm(); err != nil {
		setHXTriggerToast(w, "error", "Failed to parse form data.")
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	poNo := strings.TrimSpace(r.FormValue("po_no"))
	if poNo == "" {
		setHXTriggerToast(w, "error", "Purchase order number is required.")
		http.Error(w, "Purchase order number is required", http.StatusBadRequest)
		return
	}

	dateStr := strings.TrimSpace(r.FormValue("date"))
	poDate, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		poDate = time.Now()
	}

	var dueDate *time.Time
	dueDateStr := strings.TrimSpace(r.FormValue("due_date"))
	if dueDateStr != "" {
		if parsedDue, err := time.Parse("2006-01-02", dueDateStr); err == nil {
			dueDate = &parsedDue
		}
	}

	vendorName := strings.TrimSpace(r.FormValue("vendor_name"))
	if vendorName == "" {
		setHXTriggerToast(w, "error", "Vendor / Supplier name is required.")
		http.Error(w, "Vendor name is required", http.StatusBadRequest)
		return
	}

	freight, _ := strconv.ParseFloat(r.FormValue("freight"), 64)
	applyVAT := r.FormValue("apply_vat") == "true" || r.FormValue("apply_vat") == "on" || r.FormValue("apply_vat") == "1"

	itemCodes := r.Form["item_code"]
	itemDescs := r.Form["description"]
	itemUoms := r.Form["uom"]
	itemQtys := r.Form["qty"]
	itemCosts := r.Form["unit_cost"]

	var poItems []domain.PurchaseOrderItem
	for i := 0; i < len(itemDescs); i++ {
		desc := strings.TrimSpace(itemDescs[i])
		code := ""
		if i < len(itemCodes) {
			code = strings.TrimSpace(itemCodes[i])
		}
		if desc == "" && code == "" {
			continue
		}

		uom := "PCS"
		if i < len(itemUoms) && strings.TrimSpace(itemUoms[i]) != "" {
			uom = strings.TrimSpace(itemUoms[i])
		}

		qty := 0.0
		if i < len(itemQtys) {
			qty, _ = strconv.ParseFloat(itemQtys[i], 64)
		}

		cost := 0.0
		if i < len(itemCosts) {
			cost, _ = strconv.ParseFloat(itemCosts[i], 64)
		}

		poItems = append(poItems, domain.PurchaseOrderItem{
			ItemCode:    code,
			Description: desc,
			UOM:         uom,
			Qty:         qty,
			UnitCost:    cost,
		})
	}

	domainPO := domain.PurchaseOrder{
		PONo:           poNo,
		Date:           poDate,
		DueDate:        dueDate,
		VendorName:     vendorName,
		VendorTIN:      strings.TrimSpace(r.FormValue("vendor_tin")),
		VendorAddress:  strings.TrimSpace(r.FormValue("vendor_address")),
		VendorContact:  strings.TrimSpace(r.FormValue("vendor_contact")),
		ShipTo:         strings.TrimSpace(r.FormValue("ship_to")),
		PaymentTerms:   strings.TrimSpace(r.FormValue("payment_terms")),
		ShippingMethod: strings.TrimSpace(r.FormValue("shipping_method")),
		PreparedBy:     strings.TrimSpace(r.FormValue("prepared_by")),
		Freight:        freight,
		ApplyVAT:       applyVAT,
		Notes:          strings.TrimSpace(r.FormValue("notes")),
		Items:          poItems,
	}

	domainPO.CalculateTotals()

	if err := domainPO.Validate(); err != nil {
		setHXTriggerToast(w, "error", err.Error())
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	tx, err := db.DB.Beginx()
	if err != nil {
		log.Printf("SavePurchaseOrderHandler begin tx error: %v", err)
		setHXTriggerToast(w, "error", "Failed to start database transaction.")
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	insertPOQuery := `
		INSERT INTO purchase_orders (
			po_no, date, due_date, vendor_name, vendor_tin, vendor_address, vendor_contact,
			ship_to, payment_terms, shipping_method, prepared_by, freight, apply_vat,
			vat_amt, subtotal, grand_total, notes
		) VALUES (
			?, ?, ?, ?, ?, ?, ?,
			?, ?, ?, ?, ?, ?,
			?, ?, ?, ?
		) RETURNING id
	`
	var poID int
	err = tx.QueryRow(
		insertPOQuery,
		domainPO.PONo,
		domainPO.Date,
		domainPO.DueDate,
		domainPO.VendorName,
		domainPO.VendorTIN,
		domainPO.VendorAddress,
		domainPO.VendorContact,
		domainPO.ShipTo,
		domainPO.PaymentTerms,
		domainPO.ShippingMethod,
		domainPO.PreparedBy,
		domainPO.Freight,
		domainPO.ApplyVAT,
		domainPO.VATAmt,
		domainPO.Subtotal,
		domainPO.GrandTotal,
		domainPO.Notes,
	).Scan(&poID)

	if err != nil {
		if isDuplicateKeyError(err) {
			setHXTriggerToast(w, "error", "Purchase order number already exists.")
			http.Error(w, "Purchase order number already exists", http.StatusConflict)
			return
		}
		log.Printf("SavePurchaseOrderHandler insert header error: %v", err)
		setHXTriggerToast(w, "error", "Failed to save purchase order header.")
		http.Error(w, "Failed to save purchase order", http.StatusInternalServerError)
		return
	}

	insertItemQuery := `
		INSERT INTO purchase_order_items (
			po_id, item_code, description, uom, qty, unit_cost, total_amount
		) VALUES (?, ?, ?, ?, ?, ?, ?)
	`
	for _, item := range domainPO.Items {
		_, err := tx.Exec(
			insertItemQuery,
			poID,
			item.ItemCode,
			item.Description,
			item.UOM,
			item.Qty,
			item.UnitCost,
			item.TotalAmount,
		)
		if err != nil {
			log.Printf("SavePurchaseOrderHandler insert item error: %v", err)
			setHXTriggerToast(w, "error", "Failed to save purchase order item.")
			http.Error(w, "Failed to save purchase order item", http.StatusInternalServerError)
			return
		}
	}

	if err := tx.Commit(); err != nil {
		log.Printf("SavePurchaseOrderHandler commit error: %v", err)
		setHXTriggerToast(w, "error", "Failed to commit purchase order transaction.")
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	now := time.Now()
	nextPONo := fmt.Sprintf("PO-%s-%03d", now.Format("060102"), now.Minute()*60+now.Second())

	successMsg := fmt.Sprintf("Purchase Order %s saved to system successfully!", domainPO.PONo)
	setHXTrigger(w, map[string]any{
		"show-toast": map[string]string{
			"type":    "success",
			"message": successMsg,
		},
		"po-saved": map[string]string{
			"next_po_no": nextPONo,
		},
	})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success":    true,
		"po_id":      poID,
		"po_no":      domainPO.PONo,
		"next_po_no": nextPONo,
		"message":    successMsg,
	})
}

func nextSalesReceiptNumber(now time.Time) string {
	return fmt.Sprintf("SR-%s-%03d", now.Format("060102"), now.Minute()*60+now.Second())
}

func nextReceiptNoForDocType(docType string, now time.Time) string {
	if next := getReceiptNumberSettings().NextForDocType(docType); next != "" {
		return next
	}
	return nextSalesReceiptNumber(now)
}

// SalesReceiptFormHandler renders the printable Sales Receipt Form page.
func (app *App) SalesReceiptFormHandler(w http.ResponseWriter, r *http.Request) {
	var items []models.Item
	_ = db.DB.Select(&items, "SELECT id, code, description, default_uom FROM items ORDER BY description ASC LIMIT 50")

	var uoms []models.Uom
	_ = db.DB.Select(&uoms, "SELECT id, code FROM uoms ORDER BY code ASC")

	now := time.Now()
	user := GetCurrentUser(r)
	preparedBy := ""
	if user != nil {
		preparedBy = user.User.FullName
	}

	nextSI := nextReceiptNoForDocType("SI", now)
	nextDR := nextReceiptNoForDocType("DR", now)
	nextSR := nextReceiptNoForDocType("SR", now)

	app.RenderPage(w, r, "form_sales_receipt.html", map[string]interface{}{
		"Items":            items,
		"Uoms":             uoms,
		"Suppliers":        GetActiveSupplierCodes(),
		"DefaultReceiptNo": nextSI,
		"NextSI":           nextSI,
		"NextDR":           nextDR,
		"NextSR":           nextSR,
		"CurrentDate":      now.Format("2006-01-02"),
		"PreparedBy":       preparedBy,
		"Company":          getCompanyDetails(),
	})
}

// SaveSalesReceiptHandler validates and saves a Sales Receipt directly into sales_details so all items appear on /sales.
func (app *App) SaveSalesReceiptHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if err := r.ParseForm(); err != nil {
		setHXTriggerToast(w, "error", "Failed to parse form data.")
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	docNumber := strings.TrimSpace(r.FormValue("doc_number"))
	if docNumber == "" {
		setHXTriggerToast(w, "error", "Receipt / document number is required.")
		http.Error(w, "Receipt number is required", http.StatusBadRequest)
		return
	}

	docDateStr := strings.TrimSpace(r.FormValue("doc_date"))
	var docDate time.Time
	if docDateStr == "" {
		docDate = time.Now()
	} else {
		parsed, err := time.Parse("2006-01-02", docDateStr)
		if err != nil {
			setHXTriggerToast(w, "error", "Invalid date format. Expected YYYY-MM-DD.")
			http.Error(w, "Invalid date format", http.StatusBadRequest)
			return
		}
		docDate = parsed
	}

	docType := strings.TrimSpace(r.FormValue("doc_type"))
	if docType == "" {
		docType = "SI"
	}
	docStatus := strings.TrimSpace(r.FormValue("doc_status"))
	if docStatus == "" {
		docStatus = "Active"
	}
	supplier := strings.TrimSpace(r.FormValue("supplier"))
	if supplier == "" {
		supplier = "ASCD"
	}
	customerName := strings.TrimSpace(r.FormValue("customer_name"))
	tinNo := strings.TrimSpace(r.FormValue("tin_no"))
	address := strings.TrimSpace(r.FormValue("address"))

	itemIDs := r.Form["item_id"]
	qtys := r.Form["qty"]
	uoms := r.Form["uom"]
	prices := r.Form["price"]
	costs := r.Form["cost"]
	patongs := r.Form["patong"]
	posCharges := r.Form["pos_charge"]
	wt2307s := r.Form["wt_2307"]
	remarkss := r.Form["remarks"]
	refPLs := r.Form["ref_pl"]

	if len(itemIDs) == 0 {
		setHXTriggerToast(w, "error", "Please select at least one catalog item.")
		http.Error(w, "At least one item is required", http.StatusBadRequest)
		return
	}
	if len(itemIDs) != len(qtys) || len(itemIDs) != len(uoms) || len(itemIDs) != len(prices) {
		setHXTriggerToast(w, "error", "Mismatch in item fields lengths.")
		http.Error(w, "Mismatch in item fields lengths", http.StatusBadRequest)
		return
	}

	var saleItems []domain.SaleItem
	for i := range itemIDs {
		itemID, err1 := strconv.Atoi(strings.TrimSpace(itemIDs[i]))
		qty, err2 := strconv.ParseFloat(strings.TrimSpace(qtys[i]), 64)
		price, err3 := strconv.ParseFloat(strings.TrimSpace(prices[i]), 64)
		uom := strings.TrimSpace(uoms[i])

		var cost float64
		var err4 error
		if i < len(costs) && strings.TrimSpace(costs[i]) != "" {
			cost, err4 = strconv.ParseFloat(strings.TrimSpace(costs[i]), 64)
		}

		var patong, posCharge, wt2307 float64
		var errP, errPOS, errWT error
		if i < len(patongs) && strings.TrimSpace(patongs[i]) != "" {
			patong, errP = strconv.ParseFloat(strings.TrimSpace(patongs[i]), 64)
		}
		if i < len(posCharges) && strings.TrimSpace(posCharges[i]) != "" {
			posCharge, errPOS = strconv.ParseFloat(strings.TrimSpace(posCharges[i]), 64)
		}
		if i < len(wt2307s) && strings.TrimSpace(wt2307s[i]) != "" {
			wt2307, errWT = strconv.ParseFloat(strings.TrimSpace(wt2307s[i]), 64)
		}

		if err1 != nil || err2 != nil || err3 != nil || err4 != nil || errP != nil || errPOS != nil || errWT != nil {
			setHXTriggerToast(w, "error", "Invalid item or numeric input in receipt lines.")
			http.Error(w, "Invalid item or numeric input", http.StatusBadRequest)
			return
		}

		var refPL, remarks string
		if i < len(refPLs) {
			refPL = strings.TrimSpace(refPLs[i])
		}
		if i < len(remarkss) {
			remarks = strings.TrimSpace(remarkss[i])
		}

		saleItems = append(saleItems, domain.SaleItem{
			ItemID:    itemID,
			Qty:       qty,
			UOM:       uom,
			Price:     price,
			Cost:      cost,
			Patong:    patong,
			POSCharge: posCharge,
			WT2307:    wt2307,
			Remarks:   remarks,
			RefPL:     refPL,
		})
	}

	sale, err := domain.NewSale(docType, docStatus, docDate, docNumber, customerName, supplier, saleItems)
	if err != nil {
		setHXTriggerToast(w, "error", err.Error())
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	sale.SetCustomerDetails(tinNo, address)

	if statusCode, err := app.persistSale(r, sale); err != nil {
		setHXTriggerToast(w, "error", err.Error())
		http.Error(w, err.Error(), statusCode)
		return
	}

	nextReceiptNo := nextReceiptNoForDocType(docType, time.Now())
	successMsg := fmt.Sprintf("Sales Receipt %s saved! %d item(s) reflected in Sales Encoding.", sale.DocNumber, len(saleItems))
	setHXTrigger(w, map[string]any{
		"show-toast": map[string]string{
			"type":    "success",
			"message": successMsg,
		},
		"sales-added": true,
	})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success":         true,
		"doc_number":      sale.DocNumber,
		"next_receipt_no": nextReceiptNo,
		"items_count":     len(saleItems),
		"message":         successMsg,
	})
}
