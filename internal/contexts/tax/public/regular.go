package public

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
)

// Plan and all its lines are resolved by the protected payroll adapter.
// No client-supplied amount is a valid substitute for this original.
type Plan struct {
	Personal                                                                          int64
	ID, Revision, Person, Period, Month, Assignment, Authority, Previous, PlannedDate string
	Order                                                                             int64
	Lines                                                                             []PlanLine
	Debits                                                                            []NetTransfer
	Assignments                                                                       []string
	ContributionRevision                                                              string
}
type PlanLine struct {
	ID, Revision, Assignment, Payer string
	Cents                           int64
}
type EvaluateRequest struct {
	Proposal        string `json:"proposalId"`
	Revision        string `json:"proposalRevision"`
	Ledger          string `json:"ledgerId"`
	ExpectedVersion int64  `json:"expectedVersion"`
	OpeningRevision string `json:"openingRevision"`
}
type AssessmentRef struct {
	ID               string `json:"revision"`
	Proposal         string `json:"proposalId"`
	ProposalRevision string `json:"proposalRevision"`
	Member           string `json:"memberId"`
	Assignment       string `json:"assignmentId"`
	Version          int64  `json:"ledgerVersion"`
	Tax              int64  `json:"taxCents"`
	MonthTax         int64  `json:"monthTaxCents"`
}
type NetTransfer struct {
	Assignment, Payer string
	Cents             int64
}
type CommitRequest struct {
	AssessmentRef
	Result, Previous, Person, Period string
	Gross, Personal, Net             int64
	Transfers                        []NetTransfer
}
type Commitment struct {
	// ReleaseResult is checked only by the wage domain for the matching reversal.
	ReleaseResult string `json:"-"`
	ID            string `json:"commitmentId"`
	Member        string `json:"memberId"`
	Result        string `json:"resultId"`
	Revision      string `json:"revision"`
	Status        string `json:"status"`
	PlannedDate   string `json:"plannedPaymentDate"`
	Recognition   string `json:"recognitionId,omitempty"`
	IncomeDate    string `json:"incomeDate,omitempty"`
}
type RecognitionRequest struct {
	Member   string `json:"memberId"`
	Expected string `json:"expectedRevision"`
}
type LedgerView struct {
	ID       string `json:"id"`
	Person   string `json:"personId"`
	Scope    string `json:"scopeId"`
	Year     string `json:"year"`
	Opening  string `json:"openingRevision"`
	Version  int64  `json:"throughSequence"`
	Status   string `json:"status"`
	LastDate string `json:"incomeDate,omitempty"`
	LedgerAmounts
	OpeningTotals LedgerAmounts `json:"openingTotals"`
	Entries       []LedgerEntry `json:"entries"`
}

type LedgerEntry struct {
	Sequence    int64         `json:"sequence"`
	Recognition string        `json:"recognitionId"`
	Commitment  string        `json:"commitmentId"`
	Assessment  string        `json:"assessmentRevision"`
	Date        string        `json:"incomeDate"`
	Order       int64         `json:"incomeOrder"`
	RecordedAt  string        `json:"recordedAt"`
	Current     LedgerAmounts `json:"current"`
	Cumulative  LedgerAmounts `json:"cumulative"`
}

type LedgerAmounts struct {
	Exempt     int64 `json:"exemptCents"`
	Other      int64 `json:"otherCents"`
	Relief     int64 `json:"reliefCents"`
	Income     int64 `json:"incomeCents"`
	Expenses   int64 `json:"expensesCents"`
	Special    int64 `json:"specialCents"`
	Additional int64 `json:"additionalCents"`
	Withheld   int64 `json:"withheldCents"`
}
type SourceSlice struct {
	f.Period
	Assignment, Employer, Source, PurposeVersion, Declaration string
	EntityVersion, EntityRevision, BU, Location               string
	Bindings                                                  []string
}

type RegularService interface {
	Assess(context.Context, string, string, string, EvaluateRequest) (AssessmentRef, error)
	OriginalAssessment(context.Context, string) (AssessmentRef, error)
	ProposalAssessments(context.Context, string, string, string) ([]AssessmentRef, error)
	PayrollAssessment(context.Context, string, bool) (Assessment, error)
	PayrollAssessmentEligible(context.Context, string) (bool, error)
	Commit(context.Context, CommitRequest) (Commitment, error)
	OriginalCommitment(context.Context, string) (Commitment, error)
	RecognizeIncome(context.Context, string, string, string, RecognitionRequest) (Commitment, error)
	LedgerAt(context.Context, string, int64) (LedgerView, error)
	CheckAdoption(context.Context, string) error
	Reverse(context.Context, string, string) error
}

// WagePeriod identifies the staffing publication adopted by a wage trial.
// It supplies no decision about withholding or expense months.
type WagePeriod struct {
	f.Period
	Assignment, Source string
}
