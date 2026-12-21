package dto

import (
	"github.com/shopspring/decimal"
)

func init() {
	// MarshalJSONWithoutQuotes makes decimal.Decimal serialize as JSON numbers
	// instead of JSON strings. This matches the Spring Boot BigDecimal behavior
	// that the React frontend expects.
	decimal.MarshalJSONWithoutQuotes = true
}
