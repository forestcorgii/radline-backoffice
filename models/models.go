package models

import "time"

type Brand struct {
	ID        int    `db:"id"`
	Code      string `db:"code"`
	Name      string `db:"name"`
	ItemCount int    `db:"item_count"`
}

type Category struct {
	ID        int    `db:"id"`
	Code      string `db:"code"`
	Name      string `db:"name"`
	ItemCount int    `db:"item_count"`
}

type Item struct {
	ID          int        `db:"id"`
	Code        string     `db:"code"`
	Description string     `db:"description"`
	DefaultUOM  string     `db:"default_uom"`
	Model       *string    `db:"model"`
	BrandID     *int       `db:"brand_id"`
	CategoryID  *int       `db:"category_id"`
	Variation   *string    `db:"variation"`
	Remarks     *string    `db:"remarks"`
	EditedBy    *string    `db:"edited_by"`
	EditedAt    *time.Time `db:"edited_at"`
}

type ItemWithRelations struct {
	Item
	BrandName    string `db:"brand_name"`
	CategoryName string `db:"category_name"`
}

// ItemHistoryEvent represents a unified historical log entry for an item (PL, Sold in, Adjusted, Edited in).
type ItemHistoryEvent struct {
	EventType     string
	EventKey      string // "pl", "sold", "adjusted", "edited"
	Timestamp     time.Time
	DateDisplay   string
	Reference     string
	PartyOrUser   string
	QtyDisplay    string
	AmountDisplay string
	Details       string
}

type UomSetting struct {
	ID               int     `db:"id"`
	ItemID           int     `db:"item_id"`
	MUOM             string  `db:"muom"`
	ConversionFactor float64 `db:"conversion_factor"`
}

type ReceivingLog struct {
	ID           int       `db:"id"`
	Supplier     string    `db:"supplier"`
	Date         time.Time `db:"date"`
	PLNo         *string   `db:"pl_no"`
	ItemID       int       `db:"item_id"`
	Qty          float64   `db:"qty"`
	UOM          string    `db:"uom"`
	UnitPrice    *float64  `db:"unit_price"`
	Less1        float64   `db:"less1"`
	Less2        float64   `db:"less2"`
	Cost         float64   `db:"cost"`
	TotalCost    float64   `db:"total_cost"`
	Markup       float64   `db:"markup"`
	SellingPrice *float64  `db:"selling_price"`
	Remarks      string    `db:"remarks"`
}

type ReceivingLogWithItem struct {
	ReceivingLog
	ItemCode    string `db:"item_code"`
	Description string `db:"item_description"`
}

type SalesDetail struct {
	ID           int       `db:"id"`
	DocType      string    `db:"doc_type"`
	DocStatus    string    `db:"doc_status"`
	DocDate      time.Time `db:"doc_date"`
	DocNumber    string    `db:"doc_number"`
	CustomerName *string   `db:"customer_name"`
	TINNo        *string   `db:"tin_no"`
	Address      *string   `db:"address"`
	Supplier     string    `db:"supplier"`
	ItemID       int       `db:"item_id"`
	Qty          float64   `db:"qty"`
	UOM          string    `db:"uom"`
	Price        float64   `db:"price"`
	TotalSales   float64   `db:"total_sales"`
	Cost         float64   `db:"cost"`
	TotalCost    float64   `db:"total_cost"`
	Patong       float64   `db:"patong"`
	POSCharge    float64   `db:"pos_charge"`
	WT2307       float64   `db:"wt_2307"`
	TotalRemit   float64   `db:"total_remit"`
	Profit       float64   `db:"profit"`
	ProfitMargin float64   `db:"profit_margin"`
	Remarks      string    `db:"remarks"`
	RefPL        *string   `db:"ref_pl"`
}

type SalesDetailWithItem struct {
	SalesDetail
	ItemCode    string `db:"item_code"`
	Description string `db:"item_description"`
}

// SaleReceiptGroup represents a sales document grouped by DocType + DocNumber
// (or a single SalesDetailWithItem when DocNumber is blank) for Receipt View.
type SaleReceiptGroup struct {
	GroupKey       string
	FirstSaleID    int
	DocType        string
	DocNumber      string
	DocStatus      string
	HasMixedStatus bool
	DocDate        time.Time
	CustomerName   string
	TINNo          string
	Address        string
	Supplier       string
	ItemCount      int
	TotalSales     float64
	TotalCost      float64
	TotalPatong    float64
	TotalPOSCharge float64
	TotalWT2307    float64
	TotalRemit     float64
	TotalProfit    float64
	ProfitMargin   float64
	Lines          []SalesDetailWithItem
}

type InventoryAdjustment struct {
	ID            int       `db:"id"`
	AdjustmentID  *int      `db:"adjustment_id"`
	Date          time.Time `db:"date"`
	ItemID        int       `db:"item_id"`
	UOM           string    `db:"uom"`
	AdjustmentQty float64   `db:"adjustment_qty"`
	Cost          float64   `db:"cost"`
	Remarks       *string   `db:"remarks"`
}

type InventoryAdjustmentWithItem struct {
	InventoryAdjustment
	ItemCode    string `db:"item_code"`
	Description string `db:"item_description"`
}

// ItemStockView is a read model for the inventory stock list view
type ItemStockView struct {
	ItemID        int     `db:"item_id"`
	ItemCode      string  `db:"item_code"`
	Description   string  `db:"description"`
	DefaultUOM    string  `db:"default_uom"`
	TotalReceived float64 `db:"total_received"`
	TotalSold     float64 `db:"total_sold"`
	TotalAdjusted float64 `db:"total_adjusted"`
	OnHand        float64 `db:"on_hand"`
	CurrentCost   float64 `db:"current_cost"`
	CurrentPrice  float64 `db:"current_price"`
}

type UomSettingWithItem struct {
	ID               int     `db:"id"`
	ItemID           int     `db:"item_id"`
	ItemCode         string  `db:"item_code"`
	ItemDescription  string  `db:"item_description"`
	UOM              string  `db:"uom"`
	MUOM             string  `db:"muom"`
	ConversionFactor float64 `db:"conversion_factor"`
}

type Uom struct {
	ID   int    `db:"id"`
	Code string `db:"code"`
}

type PurchaseOrder struct {
	ID             int        `db:"id"`
	PONo           string     `db:"po_no"`
	Date           time.Time  `db:"date"`
	DueDate        *time.Time `db:"due_date"`
	VendorName     string     `db:"vendor_name"`
	VendorTIN      string     `db:"vendor_tin"`
	VendorAddress  string     `db:"vendor_address"`
	VendorContact  string     `db:"vendor_contact"`
	ShipTo         string     `db:"ship_to"`
	PaymentTerms   string     `db:"payment_terms"`
	ShippingMethod string     `db:"shipping_method"`
	PreparedBy     string     `db:"prepared_by"`
	Freight        float64    `db:"freight"`
	ApplyVAT       bool       `db:"apply_vat"`
	VATAmt         float64    `db:"vat_amt"`
	Subtotal       float64    `db:"subtotal"`
	GrandTotal     float64    `db:"grand_total"`
	Notes          string     `db:"notes"`
	CreatedAt      time.Time  `db:"created_at"`
}

type PurchaseOrderItem struct {
	ID          int     `db:"id"`
	POID        int     `db:"po_id"`
	ItemCode    string  `db:"item_code"`
	Description string  `db:"description"`
	UOM         string  `db:"uom"`
	Qty         float64 `db:"qty"`
	UnitCost    float64 `db:"unit_cost"`
	TotalAmount float64 `db:"total_amount"`
}

type Customer struct {
	ID            int       `db:"id" json:"id"`
	Code          string    `db:"code" json:"code"`
	Name          string    `db:"name" json:"name"`
	TINNo         string    `db:"tin_no" json:"tin_no"`
	Address       string    `db:"address" json:"address"`
	ContactPerson string    `db:"contact_person" json:"contact_person"`
	Phone         string    `db:"phone" json:"phone"`
	Email         string    `db:"email" json:"email"`
	PaymentTerms  string    `db:"payment_terms" json:"payment_terms"`
	Notes         string    `db:"notes" json:"notes"`
	CreatedAt     time.Time `db:"created_at" json:"created_at"`
}

type CustomerWithStats struct {
	Customer
	TotalSales float64 `db:"total_sales" json:"total_sales"`
	SalesCount int     `db:"sales_count" json:"sales_count"`
}

type Supplier struct {
	ID            int       `db:"id" json:"id"`
	Code          string    `db:"code" json:"code"`
	Name          string    `db:"name" json:"name"`
	TINNo         string    `db:"tin_no" json:"tin_no"`
	Address       string    `db:"address" json:"address"`
	ContactPerson string    `db:"contact_person" json:"contact_person"`
	Phone         string    `db:"phone" json:"phone"`
	Email         string    `db:"email" json:"email"`
	PaymentTerms  string    `db:"payment_terms" json:"payment_terms"`
	Notes         string    `db:"notes" json:"notes"`
	CreatedAt     time.Time `db:"created_at" json:"created_at"`
}

type SupplierWithStats struct {
	Supplier
	ReceivingCount int     `db:"receiving_count" json:"receiving_count"`
	TotalPurchased float64 `db:"total_purchased" json:"total_purchased"`
	SalesCount     int     `db:"sales_count" json:"sales_count"`
}

type DashboardCardConfig struct {
	ID     string `json:"id"`
	Width  string `json:"width"`  // "quarter", "half", "full"
	Height string `json:"height"` // "small", "medium", "large"
}

type RolePermission struct {
	RoleID        int64  `db:"role_id"`
	PermissionKey string `db:"permission_key"`
}








