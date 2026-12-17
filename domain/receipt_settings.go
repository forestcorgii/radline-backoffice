package domain

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// OtherReceiptSetting holds the last issued document number for a non-SI/DR receipt type.
type OtherReceiptSetting struct {
	DocType    string
	LastNumber string
}

// ReceiptNumberSettings holds the last issued document numbers for SI, DR, and all other used receipt types.
type ReceiptNumberSettings struct {
	LastSI        string
	LastDR        string
	OtherReceipts []OtherReceiptSetting
}

// NewReceiptNumberSettings constructs a normalized ReceiptNumberSettings value object.
func NewReceiptNumberSettings(lastSI, lastDR string, others []OtherReceiptSetting) ReceiptNumberSettings {
	byType := make(map[string]string)
	for _, o := range others {
		dt := strings.ToUpper(strings.TrimSpace(o.DocType))
		if dt == "" || dt == "SI" || dt == "DR" {
			continue
		}
		byType[dt] = strings.TrimSpace(o.LastNumber)
	}

	keys := make([]string, 0, len(byType))
	for k := range byType {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	normalizedOthers := make([]OtherReceiptSetting, 0, len(keys))
	for _, k := range keys {
		normalizedOthers = append(normalizedOthers, OtherReceiptSetting{
			DocType:    k,
			LastNumber: byType[k],
		})
	}

	return ReceiptNumberSettings{
		LastSI:        strings.TrimSpace(lastSI),
		LastDR:        strings.TrimSpace(lastDR),
		OtherReceipts: normalizedOthers,
	}
}

// NextForDocType returns the next receipt number for the given doc type, or "" if unconfigured.
func (r ReceiptNumberSettings) NextForDocType(docType string) string {
	dt := strings.ToUpper(strings.TrimSpace(docType))
	switch dt {
	case "SI":
		return IncrementDocNumber(r.LastSI)
	case "DR":
		return IncrementDocNumber(r.LastDR)
	default:
		for _, o := range r.OtherReceipts {
			if o.DocType == dt {
				return IncrementDocNumber(o.LastNumber)
			}
		}
		return ""
	}
}

// WithUpdatedDocNumber returns a copy of ReceiptNumberSettings with the matching doc type updated.
func (r ReceiptNumberSettings) WithUpdatedDocNumber(docType, docNumber string) ReceiptNumberSettings {
	trimmed := strings.TrimSpace(docNumber)
	if trimmed == "" {
		return r
	}
	dt := strings.ToUpper(strings.TrimSpace(docType))
	switch dt {
	case "SI":
		r.LastSI = trimmed
	case "DR":
		r.LastDR = trimmed
	default:
		others := make([]OtherReceiptSetting, 0, len(r.OtherReceipts)+1)
		found := false
		for _, o := range r.OtherReceipts {
			if o.DocType == dt {
				others = append(others, OtherReceiptSetting{DocType: dt, LastNumber: trimmed})
				found = true
			} else {
				others = append(others, o)
			}
		}
		if !found {
			others = append(others, OtherReceiptSetting{DocType: dt, LastNumber: trimmed})
		}
		return NewReceiptNumberSettings(r.LastSI, r.LastDR, others)
	}
	return r
}

// IncrementDocNumber increments the trailing numeric portion of a document number while preserving prefix and zero padding.
func IncrementDocNumber(last string) string {
	trimmed := strings.TrimSpace(last)
	if trimmed == "" {
		return ""
	}

	splitIdx := len(trimmed)
	for splitIdx > 0 {
		ch := trimmed[splitIdx-1]
		if ch < '0' || ch > '9' {
			break
		}
		splitIdx--
	}

	if splitIdx == len(trimmed) {
		if strings.HasSuffix(trimmed, "-") || strings.HasSuffix(trimmed, "/") {
			return trimmed + "1"
		}
		return trimmed + "-1"
	}

	prefix := trimmed[:splitIdx]
	digits := trimmed[splitIdx:]
	num, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return trimmed + "-1"
	}

	return fmt.Sprintf("%s%0*d", prefix, len(digits), num+1)
}
