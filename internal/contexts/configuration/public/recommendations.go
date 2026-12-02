package public

import "context"

type RankedPlan struct {
	Plan     string `json:"planId"`
	Priority int    `json:"priority"`
}
type PlanPreference struct {
	RankedPlan
	Name         string `json:"name"`
	PlanRevision string `json:"planRevision"`
	ScopeVersion string `json:"scopeVersion"`
}
type Recommendation struct {
	From       string           `json:"from"`
	Revision   string           `json:"revision"`
	Entries    []PlanPreference `json:"entries"`
	Deleted    bool             `json:"deleted,omitempty"`
	Operator   string           `json:"operator"`
	RecordedAt string           `json:"recordedAt"`
}
type Recommendations interface {
	RecommendationAt(context.Context, string, string) (Recommendation, error)
	RecommendationHistory(context.Context, string) ([]Recommendation, error)
	RecommendationReceipt(context.Context, string, string, string, []byte) (Recommendation, error)
	AppendRecommendation(context.Context, string, string, string, []byte, Recommendation) (Recommendation, error)
}
