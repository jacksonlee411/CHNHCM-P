package public

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
)

const AllowancePurpose = "RECURRING_ALLOWANCE"

type AllowanceChoice struct {
	RecommendationRank int           `json:"recommendationRank,omitempty"`
	Payers             []BenefitPost `json:"payers"`
	Plan               string        `json:"planId"`
	PlanName           string        `json:"planName"`
	PlanRevision       string        `json:"planRevision"`
	ScopeVersion       string        `json:"scopeVersion"`
	Component          string        `json:"componentId"`
	Name               string        `json:"name"`
	Entitlement        string        `json:"entitlement"`
	PayMeasure
	Standard string `json:"standard"`
}
type AllowanceCommand struct {
	Source        string `json:"allowanceId,omitempty"`
	Expected      string `json:"expectedVersion,omitempty"`
	Plan          string `json:"planId"`
	Component     string `json:"componentId"`
	PlanRevision  string `json:"planRevision"`
	PayAssignment string `json:"payAssignment"`
	From          string `json:"from"`
	Through       string `json:"validThrough,omitempty"`
	Mode          string `json:"mode"`
	Amount        string `json:"amount,omitempty"`
	Withdraw      bool   `json:"withdraw,omitempty"`
}
type AllowanceDecision struct {
	EffectiveOnDate bool                  `json:"effectiveOnDate,omitempty"`
	EditVersion     string                `json:"editVersion,omitempty"`
	HRService       *AwardServiceOriginal `json:"hrService,omitempty"`
	f.Period
	Source        string            `json:"allowanceId"`
	Revision      string            `json:"revision"`
	Entitlement   string            `json:"entitlement"`
	Mode          string            `json:"mode"`
	PayAssignment string            `json:"payAssignment"`
	TermSource    string            `json:"assignmentSource"`
	ScopeVersion  string            `json:"scopeVersion"`
	PlanSource    string            `json:"planSource"`
	Subjects      map[string]string `json:"subjects"`
	Quote         Quote             `json:"quote"`
	Withdraw      bool              `json:"withdraw,omitempty"`
	Operator      string            `json:"operator"`
	RecordedAt    string            `json:"recordedAt"`
}
type AllowancePart struct {
	f.Period
	Assignment   string `json:"assignmentId"`
	TermSource   string `json:"assignmentSource"`
	Entitlement  string `json:"entitlement"`
	Mode         string `json:"mode"`
	ScopeVersion string `json:"scopeVersion"`
	PlanSource   string `json:"planSource"`
	Quote        Quote  `json:"quote"`
	Issue        string `json:"issue,omitempty"`
}
type BenefitPost struct {
	ID           string `json:"id"`
	RecordNumber int    `json:"recordNumber"`
}
type AllowanceView struct {
	Choices  []AllowanceChoice   `json:"choices"`
	Records  []AllowanceDecision `json:"records"`
	Payers   []BenefitPost       `json:"payers"`
	CanWrite bool                `json:"canWrite"`
}
type AllowanceService interface {
	Allowances(context.Context, f.Credentials, string, string) (AllowanceView, error)
	SaveAllowance(context.Context, f.Credentials, string, string, AllowanceCommand) (AllowanceDecision, error)
	AllowanceOriginal(context.Context, f.Credentials, string, string) (AllowanceDecision, error)
}
