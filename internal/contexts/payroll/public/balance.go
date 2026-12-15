package public

import f "chnhcm.local/chnhcm/internal/foundation"

type RegularPage[T any] struct {
	Items   []T  `json:"items"`
	Page    int  `json:"page"`
	HasMore bool `json:"hasMore"`
}
type BalanceMember struct {
	Member string `json:"member"`
	Sign   int64  `json:"sign"`
}
type BalanceValue struct {
	f.Period  `json:",inline"`
	Code      string          `json:"code"`
	Name      string          `json:"name"`
	Dimension string          `json:"dimension"`
	Currency  string          `json:"currency"`
	Stage     string          `json:"stage"`
	Members   []BalanceMember `json:"members"`
}
type BalanceDefinitionCommand struct {
	ID           string `json:"id,omitempty"`
	Expected     string `json:"expectedRevision,omitempty"`
	Action       string `json:"action"`
	BalanceValue `json:",inline"`
}
type BalanceDefinition struct {
	ID           string                `json:"id"`
	Revision     string                `json:"revision"`
	Previous     string                `json:"previous,omitempty"`
	Action       string                `json:"action"`
	RecordedAt   string                `json:"recordedAt"`
	Capabilities map[string]Capability `json:"capabilities"`
	BalanceValue
}
type OpeningBalanceLine struct {
	Revision   string `json:"definitionRevision"`
	Assignment string `json:"assignmentId,omitempty"`
	SourceLine string `json:"sourceLine"`
	Member     string `json:"member"`
	Amount     int64  `json:"amountCents"`
}
type OpeningBalanceCommand struct {
	Action   string               `json:"action"`
	Person   string               `json:"personId"`
	Payer    string               `json:"payerId"`
	Month    string               `json:"month"`
	Source   string               `json:"sourceId"`
	Previous string               `json:"previous,omitempty"`
	Lines    []OpeningBalanceLine `json:"lines"`
}
type OpeningBalance struct {
	ID           string                `json:"id"`
	RecordedAt   string                `json:"recordedAt"`
	Sequence     int64                 `json:"throughSequence"`
	Capabilities map[string]Capability `json:"capabilities,omitempty"`
	OpeningBalanceCommand
}
type BalanceQuery struct {
	Person, Payer, Assignment, From, To, Code string
	Sequence                                  int64
}
type PayrollBalanceLine struct {
	Month    string `json:"month"`
	Code     string `json:"code"`
	Batch    string `json:"batchId"`
	Kind     string `json:"sourceKind"`
	Source   string `json:"sourceId"`
	Sequence int64  `json:"throughSequence"`
	OpeningBalanceLine
}
type PayrollBalanceTotal struct {
	Assignment string `json:"assignmentId,omitempty"`
	Code       string `json:"code"`
	Amount     int64  `json:"amountCents"`
	Complete   bool   `json:"complete"`
}
type PayrollBalance struct {
	Person   string                `json:"personId"`
	Payer    string                `json:"payerId"`
	From     string                `json:"fromMonth"`
	To       string                `json:"toMonth"`
	Sequence int64                 `json:"throughSequence"`
	Complete bool                  `json:"complete"`
	Posted   bool                  `json:"posted"`
	Totals   []PayrollBalanceTotal `json:"totals"`
	Lines    []PayrollBalanceLine  `json:"lines"`
}

type RegularOriginal struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Revision string `json:"revision"`
}
type RegularReceipt struct {
	Request          string          `json:"requestId"`
	Action           string          `json:"action"`
	Original         RegularOriginal `json:"original"`
	Assignment       string          `json:"assignmentId,omitempty"`
	Person           string          `json:"personId,omitempty"`
	Period           string          `json:"periodId,omitempty"`
	Month            string          `json:"month,omitempty"`
	Payer            string          `json:"payerId,omitempty"`
	Proposal         string          `json:"proposalId,omitempty"`
	ProposalRevision string          `json:"proposalRevision,omitempty"`
	Result           string          `json:"resultId,omitempty"`
}
