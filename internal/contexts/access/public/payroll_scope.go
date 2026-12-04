package public

import "context"

// PayrollScope retains the actual IDs and the labels and revisions selected at issue.
type PayrollScope struct {
	Payer      ScopeValue   `json:"payer"`
	Definition ScopeValue   `json:"definition"`
	Groups     []ScopeValue `json:"groups"`
}

type PayrollAttribution struct{ Payer, Definition, Group string }
type PayrollChoice struct{ Payer, Definition, Group ScopeValue }
type PayrollDirectory func(ctx context.Context, day, payer string, protect bool) ([]PayrollChoice, error)
type PayrollPayerDirectory func(ctx context.Context, ids []string, day string, protect bool) (map[string]ScopeValue, error)
