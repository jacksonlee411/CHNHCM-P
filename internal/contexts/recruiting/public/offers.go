package public

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
)

type Terms struct {
	Number      string    `json:"number"`
	Person      string    `json:"person"`
	Employer    string    `json:"employer"`
	Department  string    `json:"department,omitempty"`
	Job         string    `json:"job,omitempty"`
	Position    string    `json:"position,omitempty"`
	Arrival     string    `json:"arrival"`
	ReserveFrom string    `json:"reserveFrom"`
	LastDay     string    `json:"lastDay,omitempty"`
	Quote       *PayQuote `json:"quote,omitempty"`
}

// PayQuote retains the agreed major-unit amount at its original currency and frequency.
type PayQuote struct {
	Amount    string `json:"amount"`
	Currency  string `json:"currency"`
	Frequency string `json:"frequency"`
}

type AcceptedOfferQuote struct {
	OfferID, AcceptedRevision string
	Quote                     *PayQuote
}

type AcceptedQuoteSources interface {
	AcceptedQuoteForHire(ctx context.Context, c f.Credentials, person, assignment, offerID, handoffVersion, hireAction, hireRevision string) (AcceptedOfferQuote, error)
}

// The offer owns the immutable arrangement and employer evidence it adopted.
type AssignmentSegment struct {
	Succession          string `json:"successionSource,omitempty"`
	Handover            string `json:"handoverSource,omitempty"`
	QuotaSource         string `json:"quotaSource,omitempty"`
	QuotaRevision       string `json:"quotaRevision,omitempty"`
	RecruitingCoverage  string `json:"recruitingCoverage,omitempty"`
	DepartmentID        string `json:"departmentId,omitempty"`
	JobID               string `json:"jobId,omitempty"`
	PositionName        string `json:"positionName,omitempty"`
	PositionSource      string `json:"positionSource,omitempty"`
	PositionRevision    string `json:"positionRevision,omitempty"`
	ReplenishmentSource string `json:"replenishmentSource,omitempty"`
	CoverageSource      string `json:"coverageSource,omitempty"`
	DepartmentName      string `json:"departmentName,omitempty"`
	JobName             string `json:"jobName,omitempty"`
	f.Period            `json:",inline"`
	PolicyVersion       string `json:"policyVersion"`
	Policy              string `json:"policy"`
	DepartmentSource    string `json:"departmentSource"`
	DepartmentRevision  string `json:"departmentRevision"`
	JobSource           string `json:"jobSource"`
	JobRevision         string `json:"jobRevision"`
	Position            string `json:"position"`
	Seats               int    `json:"seats"`
}
type LegalAdoption struct {
	f.Period       `json:",inline"`
	EntityName     string   `json:"entityName,omitempty"`
	EntityVersion  string   `json:"entityVersion"`
	EntityRevision string   `json:"entityRevision"`
	PurposeVersion string   `json:"purposeVersion"`
	Declaration    string   `json:"declaration"`
	Bindings       []string `json:"bindings"`
}
type PublishedTerms struct {
	Terms
	ReservationRequired bool            `json:"reservationRequired"`
	PersonName          string          `json:"personName"`
	EmployerName        string          `json:"employerName"`
	EmployerAdoption    []LegalAdoption `json:"employerAdoption"`
}

type RevisedDates struct {
	Arrival     string `json:"arrival"`
	ReserveFrom string `json:"reserveFrom"`
	LastDay     string `json:"lastDay,omitempty"`
}

type Change struct {
	Dates        *RevisedDates `json:"dates,omitempty"`
	Operation    string        `json:"operation"`
	Expected     string        `json:"expected,omitempty"`
	BusinessDate string        `json:"businessDate"`
	Basis        string        `json:"basis"`
	Terms        *Terms        `json:"terms,omitempty"`
}
type Revision struct {
	Version      string `json:"version"`
	Operation    string `json:"operation"`
	Status       string `json:"status"`
	BusinessDate string `json:"businessDate"`
	Basis        string `json:"basis,omitempty"`
	RecordedAt   string `json:"recordedAt"`
}
type Offer struct {
	CanReadQuote    bool   `json:"canReadQuote"`
	RevisedTerms    bool   `json:"-"`
	Current         bool   `json:"-"`
	AcceptedVersion string `json:"-"`
	ID              string `json:"id"`
	PublishedTerms
	Revision
	Segments  []AssignmentSegment `json:"segments"`
	Revisions []Revision          `json:"revisions"`
	Actions   []string            `json:"actions"`
}
type Receipt struct {
	SubmissionID string `json:"submissionId"`
	Outcome      string `json:"outcome"`
	ID           string `json:"id,omitempty"`
	Version      string `json:"version,omitempty"`
}
type OfferSearch struct {
	Person  string `json:"person,omitempty"`
	Keyword string `json:"keyword"`
}

type Directory struct {
	Keyword  string  `json:"keyword"`
	CanIssue bool    `json:"canIssue"`
	Offers   []Offer `json:"offers"`
}

// PositionReservations publishes recruiting's coverage and dated offer segments.
// Both methods participate in the transaction that owns the position guard.
type PositionReservations interface {
	PositionOpened(ctx context.Context, instance, position, source, day string) error
	Usage(ctx context.Context, instance, position string) (Usage, error)
}

type Usage struct {
	Coverage string
	From     string
	Segments []Reservation
}
type Reservation struct {
	f.Period
	Source, Policy, Effect, Department, Job string
}
type Entry struct {
	CanRead  bool `json:"canRead"`
	CanIssue bool `json:"canIssue"`
}
type Offers interface {
	Entry(context.Context, f.Credentials, string) (Entry, error)
	CreateQuery(context.Context, f.Credentials, OfferSearch) (string, error)
	List(context.Context, f.Credentials, string, string) (Directory, error)
	Get(context.Context, f.Credentials, string, string) (Offer, error)
	Submit(context.Context, f.Credentials, string, string, Change) (Receipt, error)
	Resolve(context.Context, f.Credentials, string) (Receipt, error)
}
