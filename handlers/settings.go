package handlers

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"rav/db"
	"rav/domain"
	"rav/models"
)

// SettingsHandler redirects to /brands now that brands, categories, and UOMs have separate pages
func (app *App) SettingsHandler(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/brands", http.StatusSeeOther)
}

// getCompanyDetails retrieves global company details from system_settings, falling back to defaults if unconfigured.
func getCompanyDetails() domain.CompanyDetails {
	name := db.GetSystemSetting("company_name")
	if strings.TrimSpace(name) == "" {
		return domain.DefaultCompanyDetails()
	}
	return domain.CompanyDetails{
		Name:    name,
		Tagline: db.GetSystemSetting("company_tagline"),
		TIN:     db.GetSystemSetting("company_tin"),
		Address: db.GetSystemSetting("company_address"),
		Phone:   db.GetSystemSetting("company_phone"),
		Email:   db.GetSystemSetting("company_email"),
	}
}

// getLatestDocNumbersByType queries sales_details for the most recent doc_number used per doc_type.
func getLatestDocNumbersByType() map[string]string {
	result := make(map[string]string)
	if db.DB == nil {
		return result
	}

	var docTypes []string
	if err := db.DB.Select(&docTypes, `
		SELECT DISTINCT UPPER(TRIM(doc_type))
		FROM sales_details
		WHERE TRIM(COALESCE(doc_type, '')) <> ''
	`); err != nil {
		return result
	}

	for _, dt := range docTypes {
		var docNum string
		err := db.DB.Get(&docNum, `
			SELECT doc_number
			FROM sales_details
			WHERE UPPER(TRIM(doc_type)) = ? AND TRIM(COALESCE(doc_number, '')) <> ''
			ORDER BY doc_date DESC, id DESC
			LIMIT 1
		`, dt)
		if err == nil && strings.TrimSpace(docNum) != "" {
			result[dt] = strings.TrimSpace(docNum)
		}
	}
	return result
}

// getReceiptNumberSettings retrieves the last issued SI, DR, and all other used receipt numbers,
// auto-populating any unconfigured type from the latest matching record in sales_details.
func getReceiptNumberSettings() domain.ReceiptNumberSettings {
	latestByType := getLatestDocNumbersByType()

	lastSI := strings.TrimSpace(db.GetSystemSetting("last_si"))
	if lastSI == "" {
		lastSI = latestByType["SI"]
	}

	lastDR := strings.TrimSpace(db.GetSystemSetting("last_dr"))
	if lastDR == "" {
		lastDR = latestByType["DR"]
	}

	otherByType := make(map[string]string)
	for dt, num := range latestByType {
		if dt != "SI" && dt != "DR" {
			otherByType[dt] = num
		}
	}

	if db.DB != nil {
		var rows []struct {
			Key   string `db:"key"`
			Value string `db:"value"`
		}
		if err := db.DB.Select(&rows, "SELECT key, value FROM system_settings WHERE key LIKE 'last_receipt_%'"); err == nil {
			for _, row := range rows {
				dt := strings.ToUpper(strings.TrimSpace(strings.TrimPrefix(row.Key, "last_receipt_")))
				if dt == "" || dt == "SI" || dt == "DR" {
					continue
				}
				val := strings.TrimSpace(row.Value)
				if val != "" {
					otherByType[dt] = val
				} else if _, exists := otherByType[dt]; !exists {
					otherByType[dt] = ""
				}
			}
		}
	}

	others := make([]domain.OtherReceiptSetting, 0, len(otherByType))
	for dt, num := range otherByType {
		others = append(others, domain.OtherReceiptSetting{
			DocType:    dt,
			LastNumber: num,
		})
	}

	return domain.NewReceiptNumberSettings(lastSI, lastDR, others)
}

// saveLastReceiptNumber updates the last issued document number for the given doc type in system_settings.
func saveLastReceiptNumber(docType, docNumber string) {
	if db.DB == nil {
		return
	}
	trimmed := strings.TrimSpace(docNumber)
	if trimmed == "" {
		return
	}
	dt := strings.ToUpper(strings.TrimSpace(docType))
	if dt == "" {
		return
	}
	var key string
	switch dt {
	case "SI":
		key = "last_si"
	case "DR":
		key = "last_dr"
	default:
		key = "last_receipt_" + dt
	}
	if err := db.SetSystemSetting(key, trimmed); err != nil {
		log.Printf("saveLastReceiptNumber error (%s=%s): %v", key, trimmed, err)
	}
}

type systemSettingEntry struct {
	key string
	val string
}

func upsertSystemSettings(entries []systemSettingEntry) error {
	if db.DB == nil {
		return fmt.Errorf("database is not initialized")
	}
	tx, err := db.DB.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	upsertQuery := `
		INSERT INTO system_settings (key, value)
		VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = EXCLUDED.value
	`
	for _, e := range entries {
		if _, err := tx.Exec(upsertQuery, e.key, e.val); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SystemSettingsHandler renders system configurations
func (app *App) SystemSettingsHandler(w http.ResponseWriter, r *http.Request) {
	data := struct {
		Company            domain.CompanyDetails
		Receipts           domain.ReceiptNumberSettings
		ExpenseVendorsText string
	}{
		Company:            getCompanyDetails(),
		Receipts:           getReceiptNumberSettings(),
		ExpenseVendorsText: strings.Join(getExpenseVendors(), "\n"),
	}
	app.RenderPage(w, r, "system_settings.html", data)
}

// SaveCompanyDetailsHandler validates and persists global company details in system_settings
func (app *App) SaveCompanyDetailsHandler(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		setHXTriggerToast(w, "error", "Invalid form data.")
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	company, err := domain.NewCompanyDetails(
		r.FormValue("company_name"),
		r.FormValue("company_tagline"),
		r.FormValue("company_tin"),
		r.FormValue("company_address"),
		r.FormValue("company_phone"),
		r.FormValue("company_email"),
	)
	if err != nil {
		setHXTriggerToast(w, "error", err.Error())
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if db.DB == nil {
		setHXTriggerToast(w, "error", "Database is not initialized.")
		http.Error(w, "Database is not initialized", http.StatusInternalServerError)
		return
	}

	entries := []systemSettingEntry{
		{"company_name", company.Name},
		{"company_tagline", company.Tagline},
		{"company_tin", company.TIN},
		{"company_address", company.Address},
		{"company_phone", company.Phone},
		{"company_email", company.Email},
	}
	if err := upsertSystemSettings(entries); err != nil {
		log.Printf("SaveCompanyDetailsHandler save error: %v", err)
		setHXTriggerToast(w, "error", "Failed to save company details.")
		http.Error(w, "Failed to save company details", http.StatusInternalServerError)
		return
	}

	app.LogActivity(r, "UPDATE", "company_settings", "company", fmt.Sprintf("Updated global company details (%s)", company.Name))
	setHXTrigger(w, map[string]any{
		"show-toast": map[string]string{
			"type":    "success",
			"message": "Company details saved successfully!",
		},
		"company-updated": map[string]string{
			"name":    company.Name,
			"initial": company.Initial(),
		},
	})
	w.WriteHeader(http.StatusOK)
}

// SaveReceiptSettingsHandler persists the editable last SI, last DR, and all other used receipt numbers in system_settings.
func (app *App) SaveReceiptSettingsHandler(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		setHXTriggerToast(w, "error", "Invalid form data.")
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	if db.DB == nil {
		setHXTriggerToast(w, "error", "Database is not initialized.")
		http.Error(w, "Database is not initialized", http.StatusInternalServerError)
		return
	}

	var others []domain.OtherReceiptSetting
	for key, vals := range r.Form {
		if strings.HasPrefix(key, "other_receipt_") && len(vals) > 0 {
			dt := strings.ToUpper(strings.TrimSpace(strings.TrimPrefix(key, "other_receipt_")))
			if dt != "" && dt != "SI" && dt != "DR" {
				others = append(others, domain.OtherReceiptSetting{
					DocType:    dt,
					LastNumber: vals[0],
				})
			}
		}
	}

	receipts := domain.NewReceiptNumberSettings(
		r.FormValue("last_si"),
		r.FormValue("last_dr"),
		others,
	)

	entries := []systemSettingEntry{
		{"last_si", receipts.LastSI},
		{"last_dr", receipts.LastDR},
	}
	for _, o := range receipts.OtherReceipts {
		entries = append(entries, systemSettingEntry{
			key: "last_receipt_" + o.DocType,
			val: o.LastNumber,
		})
	}

	if err := upsertSystemSettings(entries); err != nil {
		log.Printf("SaveReceiptSettingsHandler save error: %v", err)
		setHXTriggerToast(w, "error", "Failed to save receipt settings.")
		http.Error(w, "Failed to save receipt settings", http.StatusInternalServerError)
		return
	}

	app.LogActivity(r, "UPDATE", "receipt_settings", "receipts", fmt.Sprintf("Updated last receipt numbers (SI: %s, DR: %s, Other types: %d)", receipts.LastSI, receipts.LastDR, len(receipts.OtherReceipts)))
	setHXTrigger(w, map[string]any{
		"show-toast": map[string]string{
			"type":    "success",
			"message": "Receipt numbers saved successfully!",
		},
		"receipt-settings-updated": true,
	})
	w.WriteHeader(http.StatusOK)
}

// NewUomSettingPageHandler redirects to uom-settings list page
func (app *App) NewUomSettingPageHandler(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/uom-settings", http.StatusSeeOther)
}

// AddUomSettingHandler inserts a new UOM setting into the database
func (app *App) AddUomSettingHandler(w http.ResponseWriter, r *http.Request) {
	itemIDStr := r.FormValue("item_id")
	muom := r.FormValue("muom")
	factorStr := r.FormValue("conversion_factor")

	itemID, err := strconv.Atoi(itemIDStr)
	if err != nil || itemID <= 0 {
		setHXTriggerToast(w, "error", "Invalid item selected.")
		http.Error(w, "Invalid item ID", http.StatusBadRequest)
		return
	}

	if muom == "" {
		setHXTriggerToast(w, "error", "MUOM is required.")
		http.Error(w, "MUOM is required", http.StatusBadRequest)
		return
	}

	factor, err := strconv.ParseFloat(factorStr, 64)
	if err != nil || factor <= 0 {
		setHXTriggerToast(w, "error", "Conversion rate must be greater than zero.")
		http.Error(w, "Invalid conversion factor", http.StatusBadRequest)
		return
	}

	_, err = db.DB.Exec(`
		INSERT INTO uom_settings (item_id, muom, conversion_factor)
		VALUES (?, ?, ?)
	`, itemID, muom, factor)
	if err != nil {
		log.Printf("AddUomSettingHandler insert error: %v", err)
		setHXTriggerToast(w, "error", "Failed to add UOM setting. The item might already have this MUOM.")
		http.Error(w, "Failed to add UOM setting", http.StatusInternalServerError)
		return
	}

	setHXTrigger(w, map[string]any{
		"show-toast": map[string]string{
			"type":    "success",
			"message": "UOM Setting added successfully!",
		},
		"uom-setting-added": "",
	})
	w.WriteHeader(http.StatusOK)
}

// EditUomSettingFormHandler renders the inline edit form for a UOM setting row
func (app *App) EditUomSettingFormHandler(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid UOM setting ID", http.StatusBadRequest)
		return
	}

	var uomSetting models.UomSettingWithItem
	err = db.DB.Get(&uomSetting, `
		SELECT u.id, u.item_id, u.muom, u.conversion_factor,
		       i.code as item_code, i.description as item_description, i.default_uom as uom
		FROM uom_settings u
		JOIN items i ON u.item_id = i.id
		WHERE u.id = ?
	`, id)
	if err != nil {
		http.Error(w, "UOM setting not found", http.StatusNotFound)
		return
	}

	var uoms []models.Uom
	_ = db.DB.Select(&uoms, "SELECT id, code FROM uoms ORDER BY code ASC")

	data := struct {
		Setting models.UomSettingWithItem
		Uoms    []models.Uom
	}{
		Setting: uomSetting,
		Uoms:    uoms,
	}

	app.Render(w, "uom_setting_edit_row.html", data)
}

// UpdateUomSettingHandler updates an existing UOM setting
func (app *App) UpdateUomSettingHandler(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid UOM setting ID", http.StatusBadRequest)
		return
	}

	muom := r.FormValue("muom")
	factorStr := r.FormValue("conversion_factor")

	if muom == "" {
		setHXTriggerToast(w, "error", "MUOM is required.")
		http.Error(w, "MUOM is required", http.StatusBadRequest)
		return
	}

	factor, err := strconv.ParseFloat(factorStr, 64)
	if err != nil || factor <= 0 {
		setHXTriggerToast(w, "error", "Conversion rate must be greater than zero.")
		http.Error(w, "Invalid conversion factor", http.StatusBadRequest)
		return
	}

	_, err = db.DB.Exec("UPDATE uom_settings SET muom = ?, conversion_factor = ? WHERE id = ?", muom, factor, id)
	if err != nil {
		log.Printf("UpdateUomSettingHandler update error: %v", err)
		setHXTriggerToast(w, "error", "Failed to update UOM setting.")
		http.Error(w, "Failed to update UOM setting", http.StatusInternalServerError)
		return
	}

	var uomSetting models.UomSettingWithItem
	err = db.DB.Get(&uomSetting, `
		SELECT u.id, u.item_id, u.muom, u.conversion_factor,
		       i.code as item_code, i.description as item_description, i.default_uom as uom
		FROM uom_settings u
		JOIN items i ON u.item_id = i.id
		WHERE u.id = ?
	`, id)
	if err != nil {
		http.Error(w, "Failed to retrieve UOM setting", http.StatusInternalServerError)
		return
	}

	setHXTriggerToast(w, "success", "UOM setting updated successfully!")
	app.Render(w, "uom_setting_row.html", uomSetting)
}

// UomSettingRowHandler renders a single UOM setting row
func (app *App) UomSettingRowHandler(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid UOM setting ID", http.StatusBadRequest)
		return
	}

	var uomSetting models.UomSettingWithItem
	err = db.DB.Get(&uomSetting, `
		SELECT u.id, u.item_id, u.muom, u.conversion_factor,
		       i.code as item_code, i.description as item_description, i.default_uom as uom
		FROM uom_settings u
		JOIN items i ON u.item_id = i.id
		WHERE u.id = ?
	`, id)
	if err != nil {
		http.Error(w, "UOM setting not found", http.StatusNotFound)
		return
	}

	app.Render(w, "uom_setting_row.html", uomSetting)
}

// DeleteUomSettingHandler deletes a UOM setting
func (app *App) DeleteUomSettingHandler(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid UOM setting ID", http.StatusBadRequest)
		return
	}

	_, err = db.DB.Exec("DELETE FROM uom_settings WHERE id = ?", id)
	if err != nil {
		log.Printf("DeleteUomSettingHandler delete error: %v", err)
		setHXTriggerToast(w, "error", "Failed to delete UOM setting.")
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	setHXTriggerToast(w, "success", "UOM setting deleted successfully!")
	w.WriteHeader(http.StatusOK)
}

const expenseVendorsSettingKey = "expense_vendors"

var defaultExpenseVendors = []string{
	"Meralco",
	"PLDT",
	"Maynilad / Water District",
	"Landlord / Rent",
	"BIR / Government",
	"SSS / PhilHealth / Pag-IBIG",
	"Fuel / Logistics",
	"Office Supplies",
}

func normalizeExpenseVendors(raw []string) []string {
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}

func getExpenseVendors() []string {
	raw := strings.TrimSpace(db.GetSystemSetting(expenseVendorsSettingKey))
	if raw == "" {
		out := make([]string, len(defaultExpenseVendors))
		copy(out, defaultExpenseVendors)
		return out
	}
	var parsed []string
	if err := json.Unmarshal([]byte(raw), &parsed); err == nil {
		return normalizeExpenseVendors(parsed)
	}
	return normalizeExpenseVendors(strings.Split(raw, "\n"))
}

// SaveExpenseVendorsHandler persists customizable Vendor / Payee dropdown options in system_settings.
func (app *App) SaveExpenseVendorsHandler(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		setHXTriggerToast(w, "error", "Invalid form data.")
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}

	rawText := strings.ReplaceAll(r.FormValue("expense_vendors"), "\r\n", "\n")
	vendors := normalizeExpenseVendors(strings.Split(rawText, "\n"))

	encoded, err := json.Marshal(vendors)
	if err != nil {
		log.Printf("SaveExpenseVendorsHandler marshal error: %v", err)
		setHXTriggerToast(w, "error", "Failed to save vendors.")
		http.Error(w, "Failed to save vendors", http.StatusInternalServerError)
		return
	}

	if err := db.SetSystemSetting(expenseVendorsSettingKey, string(encoded)); err != nil {
		log.Printf("SaveExpenseVendorsHandler save error: %v", err)
		setHXTriggerToast(w, "error", "Failed to save vendors.")
		http.Error(w, "Failed to save vendors", http.StatusInternalServerError)
		return
	}

	app.LogActivity(r, "UPDATE_SYSTEM_SETTINGS", "SystemSettings", "", fmt.Sprintf("Updated expense vendors/payees (%d items)", len(vendors)))
	setHXTriggerToast(w, "success", "Expense vendors / payees saved!")
	w.WriteHeader(http.StatusOK)
}
