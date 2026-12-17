package handlers

import (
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

// SystemSettingsHandler renders system configurations
func (app *App) SystemSettingsHandler(w http.ResponseWriter, r *http.Request) {
	data := struct {
		Company domain.CompanyDetails
	}{
		Company: getCompanyDetails(),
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

	tx, err := db.DB.Beginx()
	if err != nil {
		log.Printf("SaveCompanyDetailsHandler begin tx error: %v", err)
		setHXTriggerToast(w, "error", "Failed to save company details.")
		http.Error(w, "Failed to save company details", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	upsertQuery := `
		INSERT INTO system_settings (key, value)
		VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = EXCLUDED.value
	`
	entries := []struct {
		key string
		val string
	}{
		{"company_name", company.Name},
		{"company_tagline", company.Tagline},
		{"company_tin", company.TIN},
		{"company_address", company.Address},
		{"company_phone", company.Phone},
		{"company_email", company.Email},
	}
	for _, e := range entries {
		if _, err := tx.Exec(upsertQuery, e.key, e.val); err != nil {
			log.Printf("SaveCompanyDetailsHandler save %s error: %v", e.key, err)
			setHXTriggerToast(w, "error", "Failed to save company details.")
			http.Error(w, "Failed to save company details", http.StatusInternalServerError)
			return
		}
	}

	if err := tx.Commit(); err != nil {
		log.Printf("SaveCompanyDetailsHandler commit error: %v", err)
		setHXTriggerToast(w, "error", "Failed to commit company details.")
		http.Error(w, "Failed to commit company details", http.StatusInternalServerError)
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
