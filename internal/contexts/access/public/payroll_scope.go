package public

import "context"

// PayrollScope retains the actual IDs and the labels and revisions selected at issue.
type PayrollScope struct {
	Payer      ScopeValue   `json:"payer"`
	Definition ScopeValue   `json:"definition"`
	Groups     []ScopeValue `json:"groups"`
}

// PayrollAttribution identifies one payer, payroll definition and named group by
// stable ID. For payroll.seal and payroll.publish, the caller checks the action
// and amount field on every attribution from the original in the write transaction.
type PayrollAttribution struct{ Payer, Definition, Group string }
type PayrollChoice struct{ Payer, Definition, Group ScopeValue }
type PayrollDirectory func(ctx context.Context, day, payer string, protect bool) ([]PayrollChoice, error)
type PayerContext struct{ Entity, BU, Location string }
type PayrollPayerDirectory func(ctx context.Context, groups []PayerContext, day string, protect bool) (map[PayerContext]ScopeValue, error)
