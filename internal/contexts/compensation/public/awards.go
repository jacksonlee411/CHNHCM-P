package public

import (
	"chnhcm.local/chnhcm/internal/foundation"
	"context"
)

type PayAllowance struct {
	Name   string `json:"name"`
	Amount string `json:"amount"`
}
type PayMeasure struct {
	Currency  string `json:"currency,omitempty"`
	Frequency string `json:"frequency,omitempty"`
	Unit      string `json:"unit,omitempty"`
}
type PayTarget struct {
	Name       string `json:"name"`
	Percentage string `json:"percentage"`
	Amount     string `json:"amount"`
}

// AwardOfferRef pins the conversion used for this assignment and the earlier
// acceptance that supplied its pay terms. Reservation changes can separate them.
type AwardOfferRef struct {
	OfferID          string `json:"offerId"`
	HandoffVersion   string `json:"handoffVersion"`
	HireAction       string `json:"hireAction"`
	HireRevision     string `json:"hireRevision"`
	AcceptedRevision string `json:"acceptedRevision"`
}

type AwardOfferQuote struct {
	Amount    string `json:"amount"`
	Currency  string `json:"currency"`
	Frequency string `json:"frequency"`
}

type AwardOfferConfirmation struct {
	Revision   string `json:"revision"`
	Operator   string `json:"operator"`
	Reason     string `json:"reason"`
	Difference string `json:"difference,omitempty"`
}

type AwardOffer struct {
	Source       AwardOfferRef           `json:"source"`
	Quote        *AwardOfferQuote        `json:"quote,omitempty"`
	Confirmation *AwardOfferConfirmation `json:"confirmation,omitempty"`
}

type AwardOfferComparison struct {
	Amount string `json:"amount"`
	PayMeasure
	Difference           string `json:"difference,omitempty"`
	RequiresConfirmation bool   `json:"requiresConfirmation"`
}

// AwardServiceOriginal records the service responsibility used in the salary decision.
type AwardServiceOriginal struct {
	foundation.Period `json:",inline"`
	Employment        string `json:"employmentId"`
	Assignment        string `json:"assignmentId,omitempty"`
	SourceKind        string `json:"sourceKind"` // employment, assignment, or unregistered
	Area              string `json:"areaId,omitempty"`
	Subarea           string `json:"subareaId,omitempty"`
	AreaName          string `json:"areaName,omitempty"`
	SubareaName       string `json:"subareaName,omitempty"`
	Record            string `json:"recordId,omitempty"`
	Revision          string `json:"revision,omitempty"`
	Publication       string `json:"sourceVersion,omitempty"`
	AreaSource        string `json:"areaSource,omitempty"`
	AreaRecord        string `json:"areaRecord,omitempty"`
	AreaRevision      string `json:"areaRevision,omitempty"`
	ChildSource       string `json:"subareaSource,omitempty"`
	ChildRecord       string `json:"subareaRecord,omitempty"`
	ChildRevision     string `json:"subareaRevision,omitempty"`
}

type PayBasis struct {
	HRService          *AwardServiceOriginal `json:"hrService,omitempty"`
	RecommendationRank int                   `json:"recommendationRank,omitempty"`
	PayMeasure
	Fixed         string         `json:"fixed,omitempty"`
	Targets       []PayTarget    `json:"targets,omitempty"`
	PlanID        string         `json:"planId,omitempty"`
	PlanName      string         `json:"planName,omitempty"`
	PlanCode      string         `json:"planCode,omitempty"`
	PlanSource    string         `json:"planSource,omitempty"`
	PlanRecord    string         `json:"planRecord,omitempty"`
	PlanRevision  string         `json:"planRevision,omitempty"`
	ScopeVersion  string         `json:"scopeVersion,omitempty"`
	ComponentID   string         `json:"componentId,omitempty"`
	ComponentName string         `json:"componentName,omitempty"`
	RateID        string         `json:"rateId,omitempty"`
	RateSource    string         `json:"rateSource,omitempty"`
	RateRecord    string         `json:"rateRecord,omitempty"`
	RateRevision  string         `json:"rateRevision,omitempty"`
	Grade         string         `json:"grade,omitempty"`
	Minimum       string         `json:"minimum,omitempty"`
	Guidance      string         `json:"guidance,omitempty"`
	Maximum       string         `json:"maximum,omitempty"`
	Allowances    []PayAllowance `json:"allowances,omitempty"`
	Token         string         `json:"token,omitempty"`
}
type PayAward struct {
	Offer            *AwardOffer `json:"offer,omitempty"`
	OfferSourceIssue string      `json:"offerSourceIssue,omitempty"`
	FullTimeAmount   string      `json:"fullTimeAmount,omitempty"`
	FullTimeFactor   string      `json:"fullTimeFactor,omitempty"`
	PayMeasure
	ID                 string            `json:"awardId"`
	Revision           string            `json:"revision"`
	Assignment         string            `json:"assignmentId"`
	Day                string            `json:"effectiveDate"`
	Action             string            `json:"action"`
	Amount             string            `json:"amount"`
	Reason             string            `json:"reason"`
	Note               string            `json:"note,omitempty"`
	RecordedAt         string            `json:"recordedAt"`
	Operator           string            `json:"operator,omitempty"`
	Basis              *PayBasis         `json:"basis,omitempty"`
	Previous           string            `json:"previous,omitempty"`
	Current            bool              `json:"current"`
	Comparison         *AwardComparison  `json:"comparison,omitempty"`
	OperatorIdentified bool              `json:"operatorIdentified,omitempty"`
	Restoration        *AwardRestoration `json:"restoration,omitempty"`
}
type AwardRevisionRef struct {
	ID       string `json:"awardId"`
	Revision string `json:"revision"`
}
type AwardComparison struct {
	BeforeOriginal *AwardRevisionRef `json:"beforeOriginal,omitempty"`
	AfterOriginal  *AwardRevisionRef `json:"afterOriginal,omitempty"`
	Before         string            `json:"before,omitempty"`
	After          string            `json:"after,omitempty"`
}
type AwardRestoration struct {
	PayMeasure
	NextDate string `json:"nextEffectiveDate,omitempty"`
	Amount   string `json:"amount,omitempty"`
}
type PayQuery struct {
	Action              string
	Award, Revision     string
	Day                 string
	Page                int
	Plan                string
	CompareTwelveMonths bool
}
type PayDetail struct {
	CanSetFullTimeFactor bool        `json:"canSetFullTimeFactor"`
	Offer                *AwardOffer `json:"offer,omitempty"`
	Target               *PayAward   `json:"target,omitempty"`
	MonthlyEquivalent    string      `json:"monthlyEquivalent,omitempty"`
	CandidateCount       int         `json:"candidateCount"`
	CandidatePage        int         `json:"candidatePage"`
	CandidatePageSize    int         `json:"candidatePageSize"`
	SelectedBasis        *PayBasis   `json:"selectedBasis,omitempty"`
	Assignment           string      `json:"assignmentId"`
	BusinessAt           string      `json:"businessAt"`
	Active               bool        `json:"active"`
	Version              string      `json:"version"`
	Actions              []string    `json:"actions"`
	Current              *PayAward   `json:"current,omitempty"`
	Policy               *PayBasis   `json:"policy,omitempty"`
	Message              string      `json:"message,omitempty"`
	Candidates           []PayBasis  `json:"candidates"`
}
type AwardSelection struct {
	ResolvedAwardID string      `json:"resolvedAwardId,omitempty"`
	Dates           []AwardDate `json:"dates"`
}
type AwardDate struct {
	ID  string `json:"awardId"`
	Day string `json:"effectiveDate"`
}
type PayPolicyPeriod struct {
	RateUnavailable bool      `json:"rateUnavailable,omitempty"`
	From            string    `json:"from"`
	EndInclusive    string    `json:"endInclusive,omitempty"`
	Basis           *PayBasis `json:"basis,omitempty"`
}
type PayTimeline struct {
	CanReadAllowances bool              `json:"canReadAllowances"`
	Future            bool              `json:"future,omitempty"`
	Assignment        string            `json:"assignmentId"`
	Version           string            `json:"version"`
	Dates             []AwardDate       `json:"dates"`
	Current           *PayAward         `json:"current,omitempty"`
	From              string            `json:"from,omitempty"`
	EndInclusive      string            `json:"endInclusive,omitempty"`
	PolicyPeriods     []PayPolicyPeriod `json:"policyPeriods"`
	Actions           []string          `json:"actions"`
	Message           string            `json:"message,omitempty"`
}
type ConfirmAward struct {
	FullTimeFactor   string         `json:"fullTimeFactor,omitempty"`
	Action           string         `json:"action"`
	EffectiveDate    string         `json:"effectiveDate"`
	ExpectedVersion  string         `json:"expectedVersion"`
	ID               string         `json:"awardId,omitempty"`
	Revision         string         `json:"expectedRevision,omitempty"`
	Plan             string         `json:"planId,omitempty"`
	Component        string         `json:"componentId,omitempty"`
	BasisToken       string         `json:"basisToken,omitempty"`
	Amount           *string        `json:"amount,omitempty"`
	Reason           *string        `json:"reason,omitempty"`
	Note             string         `json:"note,omitempty"`
	ExpectedOffer    *AwardOfferRef `json:"expectedOffer,omitempty"`
	DifferenceReason string         `json:"differenceReason,omitempty"`
}
type AwardReceipt struct {
	Submission string   `json:"submissionId"`
	Award      PayAward `json:"award"`
}
type RecoveryInput struct {
	Assignment string        `json:"assignmentId,omitempty"`
	Command    *ConfirmAward `json:"command,omitempty"`
}
type AwardResolution struct {
	Submission   string    `json:"submissionId"`
	Outcome      string    `json:"outcome"`
	Award        *PayAward `json:"award,omitempty"`
	Confirmation string    `json:"confirmation,omitempty"`
}
type AwardService interface {
	PreviewAwardOffer(context.Context, foundation.Credentials, string, ConfirmAward) (AwardOfferComparison, error)
	PayHistoryAccess(context.Context, foundation.Credentials, string) (bool, error)
	PayHistory(context.Context, foundation.Credentials, string) ([]foundation.HistoryEntry, error)
	PayAccess(context.Context, foundation.Credentials, string, string) (bool, error)
	AwardSelection(context.Context, foundation.Credentials, string, string) (AwardSelection, error)
	AwardTimeline(context.Context, foundation.Credentials, string, string) (PayTimeline, error)
	BasePay(context.Context, foundation.Credentials, string, PayQuery) (PayDetail, error)
	ConfirmAward(context.Context, foundation.Credentials, string, string, string, ConfirmAward) (AwardReceipt, error)
	AwardOriginal(context.Context, foundation.Credentials, string, string) (PayAward, error)
	AwardReceipt(context.Context, foundation.Credentials, string) (AwardReceipt, error)
	ResolveAward(context.Context, foundation.Credentials, string, RecoveryInput) (AwardResolution, error)
}
