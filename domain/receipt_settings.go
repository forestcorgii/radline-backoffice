package domain

import (
	"fmt"
	"strconv"
	"strings"
)

// ReceiptNumberSettings holds the last issued document numbers for SI, DR, and other receipts.
type ReceiptNumberSettings struct {
	LastSI           string
	LastDR           string
	LastOtherReceipt string
}

// NewReceiptNumberSettings constructs a trimmed ReceiptNumberSettings value object.
func NewReceiptNumberSettings(lastSI, lastDR, lastOther string) ReceiptNumberSettings {
	return ReceiptNumberSettings{
		LastSI:           strings.TrimSpace(lastSI),
		LastDR:           strings.TrimSpace(lastDR),
		LastOtherReceipt: strings.TrimSpace(lastOther),
	}
}

// NextForDocType returns the next receipt number for the given doc type, or "" if unconfigured.
func (r ReceiptNumberSettings) NextForDocType(docType string) string {
	switch strings.ToUpper(strings.TrimSpace(docType)) {
	case "SI":
		return IncrementDocNumber(r.LastSI)
	case "DR":
		return IncrementDocNumber(r.LastDR)
	default:
		return IncrementDocNumber(r.LastOtherReceipt)
	}
}

// WithUpdatedDocNumber returns a copy of ReceiptNumberSettings with the matching doc type updated.
func (r ReceiptNumberSettings) WithUpdatedDocNumber(docType, docNumber string) ReceiptNumberSettings {
	trimmed := strings.TrimSpace(docNumber)
	if trimmed == "" {
		return r
	}
	switch strings.ToUpper(strings.TrimSpace(docType)) {
	case "SI":
		r.LastSI = trimmed
	case "DR":
		r.LastDR = trimmed
	default:
		r.LastOtherReceipt = trimmed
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
