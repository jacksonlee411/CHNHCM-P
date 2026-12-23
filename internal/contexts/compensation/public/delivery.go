package public

import (
	"chnhcm.local/chnhcm/internal/foundation"
	"context"
)

const BasePayPurpose = "BASE_PAY"

// Quote retains the original measured amount. Policy references identify the adopted originals.
type Quote struct {
	AwardRevisionRef
	PayMeasure
	Amount        string   `json:"amount"`
	Plan          string   `json:"planId"`
	PlanRevision  string   `json:"planRevision"`
	RateRevision  string   `json:"rateRevision"`
	Component     string   `json:"componentId"`
	ComponentName string   `json:"componentName"`
	Applied       []string `json:"appliedSteps"`
}
type Delivery struct {
	Source string          `json:"sourceId,omitempty"`
	Parts  []AllowancePart `json:"parts,omitempty"`
	foundation.Period
	ID         string `json:"deliveryId"`
	Instance   string `json:"instanceId"`
	Assignment string `json:"assignmentId"`
	Person     string `json:"personId"`
	Employer   string `json:"employerId"`
	TermSource string `json:"assignmentSource"`
	Purpose    string `json:"purpose"`
	Version    int64  `json:"version"`
	Previous   string `json:"predecessor,omitempty"`
	Action     string `json:"action"`
	Reason     string `json:"reason"`
	DecidedAt  string `json:"decisionDate"`
	RecordedAt string `json:"recordedAt"`
	Original   Quote  `json:"original"`
	Effective  *Quote `json:"effective,omitempty"`
}
type DeliveryReceipt struct {
	AwardRevisionRef
	ID         string `json:"deliveryId"`
	Version    int64  `json:"version"`
	Purpose    string `json:"purpose"`
	Submission string `json:"submissionId,omitempty"`
	From       string `json:"from"`
	Until      string `json:"until,omitempty"`
}
type DeliveryService interface {
	DeliveryReceipt(context.Context, foundation.Credentials, string) (DeliveryReceipt, error)
}

type PeriodDelivery struct {
	Bonus    *BonusGrant
	Issue    string
	Period   foundation.Period
	Delivery Delivery
}

// DeliveryFeed is the trusted payroll consumer's transaction-bound source port.
type PayComponent struct {
	PlanCode  string `json:"planCode"`
	ID        string `json:"id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	Frequency string `json:"frequency"`
	Purpose   string `json:"purpose"`
}

// AllowanceComponentPeriod identifies a recurring item offered by an active
// plan during its business dates. It contains no employee or award data.
type AllowanceComponentPeriod struct {
	foundation.Period
	ID, PlanCode, Code, Name string
}

// DeliverySelection selects exactly one population. Only a roster
// request may opt into the whole period. Missing identity is never a roster.
type DeliverySelection struct {
	Assignment, Person string
	WholePeriod        bool
}

func (s DeliverySelection) Valid() bool {
	switch {
	case s.WholePeriod:
		return s.Person == "" && s.Assignment == ""
	case s.Person != "":
		return s.Assignment == "" && foundation.ValidID(s.Person)
	default:
		return foundation.ValidID(s.Assignment)
	}
}

type DeliveryFeed interface {
	BonusGrants(context.Context, string, foundation.Period) ([]BonusGrant, error)
	AssignmentBonusDeliveries(ctx context.Context, assignment string, history bool) ([]PeriodDelivery, error)
	AllowanceOverlap(ctx context.Context, source, assignment string, span foundation.Period) (bool, error)
	AllowanceStreams(context.Context, string) ([]string, error)
	AllowanceHead(context.Context, string) (int64, error)
	AllowanceEvent(context.Context, string, int64) (Delivery, error)
	PayComponents(context.Context, string, string) ([]PayComponent, error)
	// RuleSources limits new references to unambiguous recurring items
	// actually offered in the proposed period. ComponentPlan includes
	// retained revisions, even after the item has left the catalog.
	RuleSources(ctx context.Context, enterprise string, span foundation.Period) ([]PayComponent, error)
	ComponentPlan(ctx context.Context, enterprise, component string) (string, error)
	RecurringPayFrequencies(ctx context.Context, enterprise, component string, span foundation.Period) ([]string, error)
	AllowanceComponentPeriods(ctx context.Context, enterprise, component string, span foundation.Period) ([]AllowanceComponentPeriod, error)
	DeliveryHead(context.Context, string) (int64, error)
	DeliveryAt(context.Context, string, int64) (Delivery, error)
	PeriodDeliveries(context.Context, foundation.Period, DeliverySelection) ([]PeriodDelivery, error)
}
