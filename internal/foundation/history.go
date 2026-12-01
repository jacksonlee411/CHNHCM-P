package foundation

import "time"

// HistoryDifference and HistoryOriginal are read projections. Source domains
// authorize every value and original before exposing them to a combined view.
type HistoryDifference struct {
	FieldKey  string `json:"fieldKey"`
	ItemID    string `json:"itemId,omitempty"`
	CanReveal bool   `json:"canReveal,omitempty"`
	Field     string `json:"field"`
	Before    string `json:"before,omitempty"`
	After     string `json:"after,omitempty"`
}

type HistoryOriginal struct {
	ID       string `json:"id"`
	Revision string `json:"revision"`
	Label    string `json:"label"`
}

type HistoryEntry struct {
	PublishedPrevious string              `json:"previousSourceVersion,omitempty"`
	Previous          string              `json:"-"`
	ID                string              `json:"id"`
	Source            string              `json:"source"`
	Action            string              `json:"action"`
	Day               string              `json:"effectiveDate,omitempty"`
	At                time.Time           `json:"recordedAt"`
	Operator          string              `json:"operator"`
	Diffs             []HistoryDifference `json:"diffs"`
	Originals         []HistoryOriginal   `json:"originals"`
}
