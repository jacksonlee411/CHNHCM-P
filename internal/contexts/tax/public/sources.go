package public

import f "chnhcm.local/chnhcm/internal/foundation"

type SourceCommand struct {
	Action   string `json:"action"`
	ID       string `json:"id,omitempty"`
	Expected string `json:"expectedRevision,omitempty"`
	SourceValue
}
type SourceValue struct {
	f.Period
	PurposeVersion string        `json:"purposeVersion,omitempty"`
	Authority      string        `json:"authorityId,omitempty"`
	Scope          string        `json:"scopeId,omitempty"`
	Person         string        `json:"personId,omitempty"`
	Registration   *Registration `json:"registration,omitempty"`
	Identity       *Identity     `json:"identity,omitempty"`
	Policy         *Policy       `json:"policy,omitempty"`
	Deduction      *Deduction    `json:"deduction,omitempty"`
	Opening        *Opening      `json:"opening,omitempty"`
}
type Registration struct {
	Region string `json:"region"`
	Number string `json:"registrationNo"`
}
type Identity struct {
	HousingAverage2024 *int64 `json:"housingAverage2024Cents,omitempty"`
	HousingProof2024   string `json:"housingProof2024,omitempty"`
	Assignment         string `json:"assignmentId"`
	Registration       string `json:"registrationRevision"`
	Residence          string `json:"residence"`
	Method             string `json:"expenseMethod"`
	Evidence           string `json:"evidence"`
}
type Policy struct {
	Region         string    `json:"region"`
	Reference      string    `json:"reference"`
	Published      string    `json:"published"`
	MonthlyExpense int64     `json:"monthlyExpenseCents"`
	Brackets       []Bracket `json:"brackets"`
}
type Bracket struct {
	Ceiling int64 `json:"upperCents"`
	Rate    int64 `json:"rateBps"`
	Quick   int64 `json:"quickCents"`
}
type Deduction struct {
	Category    string `json:"category"`
	Item        string `json:"item"`
	Beneficiary string `json:"beneficiary"`
	Proof       string `json:"proofId"`
	Revision    string `json:"proofRevision"`
	Share       int64  `json:"shareBps"`
	Amount      *int64 `json:"monthlyCents"`
}
type Opening struct {
	Origin  string         `json:"origin"`
	NoPrior bool           `json:"noPrior"`
	Through string         `json:"throughMonth,omitempty"`
	Months  []OpeningMonth `json:"months"`
}
type OpeningMonth struct {
	Month      string         `json:"month"`
	Line       string         `json:"sourceLine"`
	Employed   *bool          `json:"employed"`
	Income     *int64         `json:"incomeCents"`
	Exempt     *int64         `json:"exemptCents"`
	Expenses   *int64         `json:"expensesCents"`
	Special    *int64         `json:"specialCents"`
	Additional *int64         `json:"additionalCents"`
	Other      *int64         `json:"otherCents"`
	Relief     *int64         `json:"reliefCents"`
	Withheld   *int64         `json:"withheldCents"`
	Uses       []DeductionUse `json:"uses,omitempty"`
}
type DeductionUse struct {
	Revision string `json:"revision"`
	Amount   int64  `json:"amountCents"`
	Share    int64  `json:"shareBps"`
}
type Capability struct {
	Allowed    bool   `json:"allowed"`
	ReasonCode string `json:"reasonCode,omitempty"`
}
type Source struct {
	Subject      string                `json:"subjectId,omitempty"`
	Capabilities map[string]Capability `json:"capabilities"`
	ID           string                `json:"id"`
	Revision     string                `json:"revision"`
	Previous     string                `json:"previous,omitempty"`
	Kind         string                `json:"kind"`
	Action       string                `json:"action"`
	RecordedAt   string                `json:"recordedAt"`
	Ledger       string                `json:"ledgerId,omitempty"`
	SourceValue
}

type SourceAuthority struct {
	Assignments                                []SourceSlice
	Authority, Scope, Person, AssignmentSource string
	Purposes                                   []PrincipalUse
}
type PrincipalUse struct {
	f.Period
	EntityVersion, EntityRevision, PurposeVersion, Declaration string
}
