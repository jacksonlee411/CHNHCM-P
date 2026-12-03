package public

type PlanRankInput struct {
	Plan         string `json:"planId"`
	Priority     int    `json:"priority"`
	PlanRevision string `json:"planRevision"`
}
type PlanPreference struct {
	PlanRankInput
	Name         string `json:"name"`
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
type RecommendationInput struct {
	From     string          `json:"from"`
	Expected string          `json:"expectedVersion,omitempty"`
	Entries  []PlanRankInput `json:"entries"`
	Delete   bool            `json:"delete,omitempty"`
}
type RecommendationView struct {
	Day         string           `json:"businessAt"`
	DefaultDate string           `json:"defaultEffectiveDate"`
	Version     string           `json:"version,omitempty"`
	Current     *Recommendation  `json:"current,omitempty"`
	Candidates  []PlanPreference `json:"candidates"`
	History     []Recommendation `json:"history"`
	Actions     []string         `json:"actions"`
}
