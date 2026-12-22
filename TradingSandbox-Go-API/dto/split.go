package dto

type SplitEntryDTO struct {
	Date  string  `json:"date"`
	Ratio float64 `json:"ratio"`
}

// BatchSplitResponseDTO maps symbol → list of splits.
// Example: {"AAPL": [{"date": "2024-08-01", "ratio": 4.0}]}
type BatchSplitResponseDTO map[string][]SplitEntryDTO
