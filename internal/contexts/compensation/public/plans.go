package public

import (
	"context"
	"encoding/json"

	"chnhcm.local/chnhcm/internal/foundation"
)

// A changes map distinguishes an omitted protected value from an explicit null.
// Each supported field is decoded and authorized separately at the command boundary.
type PlanChanges map[string]json.RawMessage

type WritePlan struct {
	Action           string      `json:"action"`
	Code             string      `json:"code,omitempty"`
	EffectiveDate    string      `json:"effectiveDate,omitempty"`
	ValidThrough     *string     `json:"validThrough,omitempty"`
	Reason           string      `json:"reason,omitempty"`
	RecordID         string      `json:"recordId,omitempty"`
	ExpectedVersion  string      `json:"expectedVersion,omitempty"`
	ExpectedRevision string      `json:"expectedRevision,omitempty"`
	Changes          PlanChanges `json:"changes,omitempty"`
}
type ScopeMember struct {
	Group     string `json:"group,omitempty"`
	Dimension string `json:"dimension"`
	ID        string `json:"id"`
	Exclude   bool   `json:"exclude,omitempty"`
	Code      string `json:"code,omitempty"`
	Name      string `json:"name,omitempty"`
	Source    string `json:"sourceVersion,omitempty"`
	RecordID  string `json:"recordId,omitempty"`
	Revision  string `json:"revision,omitempty"`
}
type Eligibility struct {
	UsesHRService bool         `json:"usesHRService,omitempty"`
	Applicable    bool         `json:"applicable"`
	Status        string       `json:"status"`
	BusinessAt    string       `json:"businessAt"`
	ScopeVersion  string       `json:"scopeVersion,omitempty"`
	MatchedGroups []string     `json:"matchedGroups,omitempty"`
	Missing       []string     `json:"missing,omitempty"`
	Exclusion     *ScopeMember `json:"exclusion,omitempty"`
}
type PlanScope struct {
	Restricted bool          `json:"restricted,omitempty"`
	Mode       string        `json:"mode"`
	Version    string        `json:"version"`
	Members    []ScopeMember `json:"members,omitempty"`
}
type PlanRatePeriod struct {
	From         string      `json:"from"`
	EndInclusive string      `json:"endInclusive,omitempty"`
	Name         string      `json:"name,omitempty"`
	Code         string      `json:"code,omitempty"`
	Record       *RateRecord `json:"record,omitempty"`
}
type PlanRate struct {
	Periods     []PlanRatePeriod `json:"periods,omitempty"`
	GradeID     string           `json:"gradeId"`
	RateID      string           `json:"rateId"`
	Name        string           `json:"name,omitempty"`
	Code        string           `json:"code,omitempty"`
	BusinessAt  string           `json:"businessAt,omitempty"`
	Record      *RateRecord      `json:"record,omitempty"`
	Adopted     *Reference       `json:"adopted,omitempty"`
	AdoptedHead string           `json:"adoptedHead,omitempty"`
	Open        bool             `json:"open,omitempty"`
}
type Target struct {
	From         string `json:"from,omitempty"`
	EndInclusive string `json:"endInclusive,omitempty"`
	GradeID      string `json:"gradeId,omitempty"`
	Amount       string `json:"amount"`
}
type BasisGroup struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Members []string `json:"members"`
}
type PlanComponent struct {
	Entitlement string      `json:"entitlement,omitempty"`
	Basis       *BasisGroup `json:"basis,omitempty"`
	ID          string      `json:"id"`
	Code        string      `json:"code"`
	Name        string      `json:"name"`
	Nature      string      `json:"nature"`
	Currency    string      `json:"currency"`
	Frequency   string      `json:"frequency"`
	Unit        string      `json:"unit"`
	Precision   int         `json:"precision"`
	Method      string      `json:"method"`
	Amount      string      `json:"amount,omitempty"`
	Rates       []PlanRate  `json:"rates,omitempty"`
	BaseID      string      `json:"baseId,omitempty"`
	Percent     string      `json:"percent,omitempty"`
	Rounding    string      `json:"rounding,omitempty"`
	Targets     []Target    `json:"targets,omitempty"`
}
type PlanRecord struct {
	ID           string          `json:"recordId"`
	Revision     string          `json:"revision"`
	Start        string          `json:"effectiveDate,omitempty"`
	Until        string          `json:"endExclusive,omitempty"`
	EndInclusive string          `json:"endInclusive,omitempty"`
	ValidThrough string          `json:"validThrough,omitempty"`
	Status       string          `json:"status,omitempty"`
	Operation    string          `json:"operation,omitempty"`
	Reason       string          `json:"reason,omitempty"`
	Name         string          `json:"name,omitempty"`
	Description  string          `json:"description,omitempty"`
	Scope        *PlanScope      `json:"scope,omitempty"`
	Components   []PlanComponent `json:"components,omitempty"`
}
type Plan struct {
	ID      string     `json:"id"`
	Version string     `json:"sourceVersion"`
	Code    string     `json:"code,omitempty"`
	Record  PlanRecord `json:"record"`
}
type PlanOptions struct {
	ScopeDimensions []string          `json:"scopeDimensions"`
	Units           map[string]string `json:"units"`
}
type PlanContext struct {
	PlanOptions
	DefaultDate string   `json:"defaultEffectiveDate"`
	Writable    []string `json:"writable"`
}
type PlanDetail struct {
	SelectedRecordIsFuture bool   `json:"selectedRecordIsFuture,omitempty"`
	AfterDeleteRecordID    string `json:"afterDeleteRecordId,omitempty"`
	PlanOptions
	Plan
	Today string `json:"today"`

	Readable []string            `json:"readable"`
	Dates    []DateNode          `json:"dates"`
	History  bool                `json:"history"`
	Actions  map[string][]string `json:"actions"`
	Windows  map[string]Window   `json:"windows"`
}
type PlanNavigation struct {
	Target   *string `json:"targetId"`
	Previous *string `json:"previousId,omitempty"`
	Next     *string `json:"nextId,omitempty"`
	Position int     `json:"position,omitempty"`
	Count    int     `json:"count,omitempty"`
}
type PlanList struct {
	Readable []string `json:"readable"`
	Items    []Plan   `json:"items"`
	Total    int      `json:"total"`
	Today    string   `json:"today"`
	Create   bool     `json:"create"`
}
type PlanChange struct {
	Code       string      `json:"code,omitempty"`
	Version    string      `json:"sourceVersion"`
	Action     string      `json:"action"`
	RecordedAt string      `json:"recordedAt"`
	Operator   string      `json:"operator,omitempty"`
	Before     *PlanRecord `json:"before,omitempty"`
	After      *PlanRecord `json:"after,omitempty"`
}
type RateCandidate struct {
	From      string `json:"effectiveDate,omitempty"`
	Until     string `json:"endExclusive,omitempty"`
	RateID    string `json:"rateId"`
	GradeID   string `json:"gradeId"`
	Name      string `json:"name"`
	Code      string `json:"code,omitempty"`
	Currency  string `json:"currency"`
	Frequency string `json:"frequency"`
	Unit      string `json:"unit"`
	Precision int    `json:"precision"`
}
type PlanService interface {
	Recommendations(context.Context, foundation.Credentials, string) (RecommendationView, error)
	SaveRecommendation(context.Context, foundation.Credentials, string, RecommendationInput) (Recommendation, error)
	PlanContext(context.Context, foundation.Credentials) (PlanContext, error)
	NavigatePlan(context.Context, foundation.Credentials, string, string, RateQuery) (PlanNavigation, error)
	ListPlans(context.Context, foundation.Credentials, RateQuery) (PlanList, error)
	ReadPlan(context.Context, foundation.Credentials, string, string) (PlanDetail, error)
	PlanOnDate(context.Context, foundation.Credentials, string, string) (Plan, error)
	PlanHistory(context.Context, foundation.Credentials, string, string) ([]PlanChange, error)
	SavePlan(context.Context, foundation.Credentials, string, string, WritePlan) (Receipt, error)
	PlanReceipt(context.Context, foundation.Credentials, string) (Receipt, error)
	ResolvePlan(context.Context, foundation.Credentials, string) (Receipt, error)
	RateCandidates(context.Context, foundation.Credentials, string, string, string, string, int) ([]RateCandidate, error)
	PlanServiceChoices(context.Context, foundation.Credentials, string, string, string, int) ([]ScopeMember, bool, error)
	PlanApplicable(context.Context, foundation.Credentials, string, string, map[string]string) (Eligibility, error)
}
type ConfigurationService interface {
	BonusService
	RaiseService
	AllowanceService
	DeliveryService
	AwardService
	RateService
	PlanService
}
