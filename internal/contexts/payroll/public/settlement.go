package public

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
)

type ItemBalance struct {
	Assignment string `json:"assignmentId"`
	Payer      string `json:"payerId"`
	Item       string `json:"item"`
	Cents      int64  `json:"cents"`
	Delta      int64  `json:"deltaCents"`
}
type StatutoryBasis struct {
	CanReadOriginal bool   `json:"canReadOriginal,omitempty"`
	RecordedAt      string `json:"recordedAt,omitempty"`
	Revision        string `json:"revision,omitempty"`
	Authority       string `json:"authorityId,omitempty"`
	Assignment      string `json:"assignmentId,omitempty"`
	Amount          int64  `json:"amountCents"`
	Employer        int64  `json:"employerCents,omitempty"`
	Evidence        string `json:"evidence,omitempty"`
	Kind            string `json:"basisKind,omitempty"`
	Region          string `json:"region,omitempty"`
}
type RegularAmounts struct {
	Gross    int64 `json:"grossCents"`
	Personal int64 `json:"personalCents"`
	Tax      int64 `json:"taxCents"`
	Net      int64 `json:"netCents"`
}
type Capability struct {
	Allowed bool `json:"allowed"`
}
type RegularSettlement struct {
	Seals        []GroupSealLink       `json:"seals,omitempty"`
	Proposal     string                `json:"proposalId"`
	Revision     string                `json:"proposalRevision"`
	Assessment   string                `json:"assessmentRevision,omitempty"`
	Member       string                `json:"memberId,omitempty"`
	Commitment   string                `json:"commitmentId,omitempty"`
	Reverses     string                `json:"reverses,omitempty"`
	PlannedDate  string                `json:"plannedPaymentDate"`
	Current      RegularAmounts        `json:"current"`
	Month        RegularAmounts        `json:"month"`
	Capabilities map[string]Capability `json:"capabilities"`
}
type Settlement struct {
	Regular *RegularSettlement `json:"regular,omitempty"`

	// Current capabilities on the workbench projection. Originals omit them.
	CanConfirm         bool           `json:"canConfirm,omitempty"`
	CanCancel          bool           `json:"canCancel,omitempty"`
	CanPublish         bool           `json:"canPublish,omitempty"`
	NeedsRecalculation bool           `json:"needsRecalculation,omitempty"`
	BonusOnly          bool           `json:"bonusOnly,omitempty"`
	ID                 string         `json:"id"`
	Candidate          string         `json:"candidateId"`
	Previous           string         `json:"previous,omitempty"`
	Person             string         `json:"personId"`
	Period             string         `json:"periodId"`
	Month              string         `json:"month"`
	State              string         `json:"state"`
	Time               string         `json:"recordedAt"`
	Operator           string         `json:"operator"`
	Trials             []Trial        `json:"trials"`
	Tax                StatutoryBasis `json:"tax"`
	Contribution       StatutoryBasis `json:"contribution"`
	Earnings           []ItemBalance  `json:"earnings"`
	Net                []ItemBalance  `json:"net"`
	GrossCents         int64          `json:"grossCents"`
	NetCents           int64          `json:"netCents"`
	GrossDelta         int64          `json:"grossDeltaCents"`
	NetDelta           int64          `json:"netDeltaCents"`
}
type SettlementCommand struct {
	Proposal   string `json:"proposalId,omitempty"`
	Revision   string `json:"proposalRevision,omitempty"`
	Assessment string `json:"assessmentRevision,omitempty"`
	Member     string `json:"memberId,omitempty"`
	BonusOnly  bool   `json:"bonusOnly,omitempty"`
	Period     string `json:"periodId"`
	Candidate  string `json:"candidateId,omitempty"`
}
type Payslip struct {
	ID         string `json:"id"`
	Replaces   string `json:"replaces,omitempty"`
	Result     string `json:"resultId"`
	RecordedAt string `json:"recordedAt"`
	Operator   string `json:"operator"`
	Channel    string `json:"channel"`
}
type SettlementView struct {
	Month           string       `json:"month"`
	CanTax          bool         `json:"canTax"`
	CanContribute   bool         `json:"canContribute"`
	NeedsReview     bool         `json:"needsReview"`
	CanSeal         bool         `json:"canSeal"`
	CanCheckBonus   bool         `json:"canCheckBonus,omitempty"`
	CanPrepareBonus bool         `json:"canPrepareBonus"`
	CanPublish      bool         `json:"canPublish"`
	CanPay          bool         `json:"canPay"`
	CanPost         bool         `json:"canPost"`
	Candidates      []Settlement `json:"candidates"`
	Results         []Settlement `json:"results"`
	Slips           []Payslip    `json:"slips"`
}
type SettlementEvent struct {
	Reversal          bool
	ID                string
	Result            Settlement
	ContributionPayer string
}

type BonusConsumption struct {
	Person, Period, Original string
	Results                  []string
}

// ResultUse distinguishes passive receipt lookup from the original or
// latest result used for a payment or costing operation.
type ResultUse uint8

const (
	OriginalResult ResultUse = iota + 1
	CurrentResult
	ReceiptResult
)

type Settlements interface {
	PayableBonusCurrent(context.Context, Settlement) (bool, error)
	BonusConsumption(context.Context, string) (BonusConsumption, error)
	SettlementEvents(ctx context.Context, through string) ([]SettlementEvent, error)
	WithResult(context.Context, f.Credentials, string, string, ResultUse, func(context.Context, string, Settlement, bool, func() error) error) error
	SettlementView(context.Context, f.Credentials, string, string, bool) (SettlementView, error)
	SettlementAction(context.Context, f.Credentials, string, string, string, SettlementCommand) (Settlement, error)
	PublishPayslip(context.Context, f.Credentials, string, string) (Payslip, error)
}
