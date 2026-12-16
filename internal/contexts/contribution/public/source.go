package public

import (
	"chnhcm.local/chnhcm/internal/foundation"
	"context"
)

// SourceCommand carries a full proposed value. Exactly one category is
// present on creation and correction. Deletion takes only the original key.
type SourceCommand struct {
	RequestID string `json:"-"`
	Action    string `json:"action"`
	ID        string `json:"id,omitempty"`
	Expected  string `json:"expectedRevision,omitempty"`
	SourceValue
}

type SourceValue struct {
	PurposeVersion string `json:"purposeVersion,omitempty"`
	foundation.Period
	Authority  string           `json:"authorityId,omitempty"`
	Policy     *PolicyInput     `json:"policy,omitempty"`
	Account    *AccountInput    `json:"account,omitempty"`
	Enrollment *EnrollmentInput `json:"enrollment,omitempty"`
	Proof      *ProofInput      `json:"proof,omitempty"`
}
type PolicyInput struct {
	Region    string `json:"region"`
	Kind      string `json:"kind"`
	Published string `json:"published"`
	Reference string `json:"reference"`
	Lower     *int64 `json:"lowerCents"`
	Upper     *int64 `json:"upperCents"`
	Employee  *int   `json:"employeeBps"`
	Employer  *int   `json:"employerBps"`
}
type AccountInput struct {
	EmployerPurposeVersion string `json:"employerPurposeVersion"`
	Employer               string `json:"employerId"`
	Region                 string `json:"region"`
	Scheme                 string `json:"scheme"`
	Code                   string `json:"code"`
	Name                   string `json:"name"`
	Unit                   *int   `json:"unitBps"`
}
type EnrollmentInput struct {
	Account          string `json:"accountId"`
	AccountVersion   string `json:"accountVersion"`
	Person           string `json:"personId"`
	Assignment       string `json:"assignmentId"`
	AssignmentSource string `json:"assignmentSource"`
	Kind             string `json:"kind"`
	Eligibility      string `json:"eligibility"`
	IncomeSource     string `json:"incomeSource,omitempty"`
	IncomeYear       int    `json:"incomeYear"`
	Declared         *int64 `json:"declaredCents"`
}
type ProofInput struct {
	Enrollment        string `json:"enrollmentId"`
	EnrollmentVersion string `json:"enrollmentVersion"`
	Origin            string `json:"origin"`
	Event             string `json:"eventId"`
	Line              string `json:"lineId"`
	Version           string `json:"sourceVersion"`
	Status            string `json:"status"`
	BusinessDay       string `json:"businessDay"`
	Amount            *int64 `json:"amountCents"`
}
type Source struct {
	Subject      string                `json:"subjectId"`
	ID           string                `json:"id"`
	Revision     string                `json:"revision"`
	Previous     string                `json:"previous,omitempty"`
	Action       string                `json:"action"`
	RecordedAt   string                `json:"recordedAt"`
	Capabilities map[string]Capability `json:"capabilities"`
	SourceValue
}
type OriginalRef struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Revision string `json:"revision"`
}
type Receipt struct {
	Month     string      `json:"month,omitempty"`
	RequestID string      `json:"requestId"`
	Action    string      `json:"action"`
	Original  OriginalRef `json:"original"`
}
type Choice struct {
	Capabilities  map[string]Capability `json:"capabilities,omitempty"`
	Authority     string                `json:"authorityId,omitempty"`
	ID            string                `json:"id"`
	Kind          string                `json:"kind"`
	Label         string                `json:"label,omitempty"`
	Code          string                `json:"code,omitempty"`
	Revision      string                `json:"revision,omitempty"`
	SourceVersion string                `json:"sourceVersion,omitempty"`
	Person        string                `json:"personId,omitempty"`
	Account       string                `json:"accountId,omitempty"`
	Assignment    string                `json:"assignmentId,omitempty"`
}
type Browse struct {
	History                                                  bool
	Purpose, BusinessAt, Account, Person, Assignment, Search string
	Page                                                     int
}
type Page[T any] struct {
	Items   []T  `json:"items"`
	Page    int  `json:"page"`
	HasMore bool `json:"hasMore"`
}
type SourceService[G any] interface {
	Workspace(context.Context, G) (map[string]Capability, error)
	Choices(context.Context, G, Browse) (Page[Choice], error)
	Sources(context.Context, G, string, Browse) (Page[Source], error)
	Source(context.Context, G, string, string, string) (Source, error)
	Maintain(context.Context, G, string, SourceCommand) (Source, error)
	CommandReceipt(context.Context, G, string) (Receipt, error)
}
