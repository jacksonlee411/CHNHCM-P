package public

import (
	"chnhcm.local/chnhcm/internal/foundation"
	"context"
)

// RegularService participates in a caller-authorized, single physical
// transaction. A Quote is not itself an authorization or a reservation.
type RegularService interface {
	Quote(context.Context, QuoteRequest) (QuoteResult, error)
	OriginalQuote(ctx context.Context, person, month, revision string) (QuoteResult, error)
	ReserveAndApply(context.Context, ApplyRequest) (AllocationResult, error)
	Reverse(context.Context, ReverseRequest) (AllocationResult, error)
	Adoption(ctx context.Context, result string) (AllocationResult, error)
	CheckAdoption(ctx context.Context, result string) error
}

// IncomeEvidence checks the same current obligation for wage collection
// and for withholding in one transaction. The callback sees a copy of the
// wage lines and the previously applied personal amount. The returned
// evidence only contains the tax projection and prior allocations.
type IncomeEvidence interface {
	IncomeQuote(context.Context, QuoteRequest, string, func(QuoteResult, int64) error) (QuoteResult, []Allocation, error)
}

type QuoteRequest struct {
	Person, Month, Purpose, Expected string
	Assignments                      []string
}

type QuoteResult struct {
	Obligation Obligation
	Lines      []ObligationLine
}

type ObligationLine struct {
	Transferred                                                                            bool `json:"transferred,omitempty"`
	ID, Revision, Previous, Kind, Account, AccountVersion, Enrollment, EnrollmentVersion   string
	Policy, PolicyVersion, BaseVersion, Assignment, Status                                 string
	Period                                                                                 foundation.Period
	DeclaredCents, BaseCents, EmployeeCents, EmployerCents, DeltaCents, EmployerDeltaCents int64
	EmployeeBPS, EmployerBPS                                                               int
	PayrollCents, CollectedCents, ReservedCents, AvailableCents, ExcessCents               int64
	Proof                                                                                  Proof
}

type Proof struct {
	ID, Revision, Origin, Event, Line, SourceVersion, Status, BusinessDay, PaidOn string
	AmountCents                                                                   int64
}

type ApplyRequest struct {
	Quote                                                            QuoteResult
	Result, Previous, Proposal, ProposalVersion, Assignment, PayLine string
	MonthCents, DeltaCents                                           int64
	// Exact active allocation references carried forward from the predecessor.
	Prior []string
}
type ReverseRequest struct {
	Person, Month, Original, Result, Revision string
	Lines                                     []Allocation
	DeltaCents                                int64
}
type Allocation struct {
	ID, Obligation, Revision, Original string
	Cents                              int64
	Carried                            bool
}
type AllocationResult struct {
	Result, Previous, Proposal, ProposalVersion, Assignment, PayLine string
	MonthCents, DeltaCents                                           int64
	Quote                                                            QuoteResult
	Lines                                                            []Allocation
}

// PriorIDs returns the positive allocation references retained at this
// result. The consumer reads Adoption for the actual immediate predecessor.
// ReserveAndApply verifies the chain head, proofs and active lines again.
func (r AllocationResult) PriorIDs() []string {
	var ids []string
	for _, line := range r.Lines {
		if line.Original == "" && line.Cents > 0 {
			ids = append(ids, line.ID)
		}
	}
	return ids
}

type AssessmentQuery struct {
	Assignment, Month, Revision, Account, Person, ID string
	IncludePayrollCollections                        bool
}
type DetermineRequest struct {
	Assignment  string   `json:"assignmentId"`
	Month       string   `json:"month"`
	Expected    string   `json:"expectedRevision,omitempty"`
	Enrollments []string `json:"enrollmentRevisions"`
	RequestID   string   `json:"-"`
}

type Capability struct {
	Allowed    bool   `json:"allowed"`
	ReasonCode string `json:"reasonCode,omitempty"`
}
type ContributionView struct {
	PayrollCollections *[]PayrollCollection  `json:"payrollCollections,omitempty"`
	Account            string                `json:"accountId,omitempty"`
	Person             string                `json:"personId"`
	Month              string                `json:"month"`
	Revision           string                `json:"revision,omitempty"`
	Capabilities       map[string]Capability `json:"capabilities"`
	Items              []ContributionItem    `json:"items"`
}

// PayrollCollection describes an M12 event and the total immediately after it.
// The event ID is local to contributions. No payroll result keys are exposed.
type PayrollCollection struct {
	EventID            string                  `json:"eventId"`
	PreviousEventID    string                  `json:"previousEventId,omitempty"`
	AssessmentRevision string                  `json:"assessmentRevision"`
	Status             string                  `json:"status"`
	Reversal           bool                    `json:"reversal"`
	DeltaCents         int64                   `json:"deltaCents"`
	MonthCents         int64                   `json:"monthCents"`
	Lines              []PayrollCollectionLine `json:"lines"`
}
type PayrollCollectionLine struct {
	Kind                 string `json:"kind"`
	ObligationID         string `json:"obligationId"`
	Revision             string `json:"revision"`
	Assignment           string `json:"assignmentId"`
	AllocationID         string `json:"allocationId,omitempty"`
	OriginalAllocationID string `json:"originalAllocationId,omitempty"`
	Carried              bool   `json:"carried"`
	DeltaCents           int64  `json:"deltaCents"`
	MonthCents           int64  `json:"monthCents"`
}

type ContributionItem struct {
	Assignment        string `json:"assignmentId"`
	ReviewRequired    bool   `json:"reviewRequired"`
	AccountVersion    string `json:"accountVersion"`
	EnrollmentVersion string `json:"enrollmentVersion"`
	PolicyVersion     string `json:"policyVersion,omitempty"`
	BaseVersion       string `json:"baseVersion,omitempty"`
	BaseCents         *int64 `json:"baseCents,omitempty"`
	ID                string `json:"id"`
	Revision          string `json:"revision"`
	Previous          string `json:"previous,omitempty"`
	Account           string `json:"accountId"`
	Kind              string `json:"kind"`
	Status            string `json:"status"`
	foundation.Period
	EmployeeCents      int64       `json:"employeeCents"`
	PayrollCents       int64       `json:"payrollCents"`
	CollectedCents     int64       `json:"collectedCents"`
	ReservedCents      int64       `json:"reservedCents"`
	AvailableCents     int64       `json:"availableCents"`
	ExcessCents        int64       `json:"excessCents"`
	DeltaCents         int64       `json:"deltaCents"`
	EmployerCents      *int64      `json:"employerCents,omitempty"`
	EmployerDeltaCents *int64      `json:"employerDeltaCents,omitempty"`
	Proofs             []ProofView `json:"proofs,omitempty"`
}
type ProofView struct {
	ID          string `json:"id"`
	Revision    string `json:"revision"`
	Status      string `json:"status"`
	PaidOn      string `json:"paidOn,omitempty"`
	AmountCents int64  `json:"amountCents"`
}

// G is the transaction guard provided by the composition root.
type OperatorService[G any] interface {
	IsRegular(ctx context.Context, person, month, revision string) (bool, error)
	// AssignmentPerson resolves a missing assessment within the original read
	// projection. The caller must check historical originals separately.
	AssignmentPerson(ctx context.Context, guard G, assignment, day string) (string, error)
	Assessment(context.Context, G, AssessmentQuery) (ContributionView, error)
	Determine(context.Context, G, DetermineRequest) (ContributionView, error)
}

// Movement is a confirmed external receipt or a pre-existing reservation
// from an authorized consumer. A release must name the exact original.
// Payroll never records trial calculations through this port.
type Movement struct {
	Person, Month, Obligation, Revision string
	Kind, Event, Line, Original         string
	Cents                               int64
}
type Collections interface {
	RecordMovement(context.Context, Movement) (Allocation, error)
}

// PayrollQuoter returns ok=false for a missing obligation or a verified
// difference in its revision, inputs or assignment set. Checks happen at
// the ordinary quote lock position. Any verification error remains fatal.
type PayrollQuoter interface {
	// ForIncomeProposal binds one newly checked quotation and its single
	// immediate tax projection. Only in one payroll item before any collection,
	// reservation, contribution change, reversal or release of the item.
	ForIncomeProposal(context.Context) (context.Context, error)
	PayrollQuote(context.Context, QuoteRequest) (QuoteResult, bool, error)
}

// PayrollOriginals limits reuse of shared setup originals to one group
// transaction. It carries no entitlements or access decisions.
type PayrollOriginals interface {
	WithPayrollOriginals(context.Context) context.Context
	// Only when sealing the entire group without per-person savepoints.
	WithSealOriginals(context.Context) context.Context
}
