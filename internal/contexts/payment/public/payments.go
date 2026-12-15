package public

import "context"

type Payee struct {
	PayerName  string `json:"payerName,omitempty"`
	Assignment string `json:"assignmentId"`
	Payer      string `json:"payerId"`
	Cents      int64  `json:"cents"`
}
type Source struct {
	Current                       bool
	BonusChanged                  bool
	Person, Period, Result, Month string
	Payees                        []Payee
}
type Line struct {
	ID string `json:"id"`
	Payee
	Returned int64 `json:"returnedCents,omitempty"`
	Credited int64 `json:"creditedCents"`
}
type RecoveryLine struct {
	Request    string `json:"requestId"`
	Result     string `json:"resultId"`
	Line       string `json:"lineId"`
	Assignment string `json:"assignmentId"`
	Payer      string `json:"payerId"`
	Cents      int64  `json:"cents"`
}
type Desk struct {
	Result      string         `json:"resultId"`
	Period      string         `json:"periodId"`
	Month       string         `json:"month"`
	Records     []Attempt      `json:"records"`
	Recoverable []RecoveryLine `json:"recoverable,omitempty"`
	Returns     []Observation  `json:"returns,omitempty"`
}
type Observation struct {
	PaymentEvent  string `json:"paymentEventId,omitempty"`
	PaidOn        string `json:"paidOn,omitempty"`
	ReversalEvent string `json:"reversalEventId,omitempty"`
	ReversedOn    string `json:"reversedOn,omitempty"`
	Result        string `json:"resultId,omitempty"`
	ID            string `json:"id"`
	Kind          string `json:"kind"`
	Reference     string `json:"reference,omitempty"`
	Line          string `json:"lineId,omitempty"`
	Cents         int64  `json:"cents"`
	RecordedAt    string `json:"recordedAt"`
}
type Attempt struct {
	ID      string        `json:"id"`
	Result  string        `json:"resultId"`
	Channel string        `json:"channel"`
	Status  string        `json:"status"`
	Lines   []Line        `json:"lines"`
	History []Observation `json:"history"`
}
type Command struct {
	Action    string `json:"action"`
	Request   string `json:"requestId,omitempty"`
	Line      string `json:"lineId,omitempty"`
	Reference string `json:"reference,omitempty"`
	Amount    string `json:"amount,omitempty"`
}

// CommandReceipt identifies the original only. It carries neither current
// payment state nor any assertion about a subsequent submission.
type CommandReceipt struct {
	Command string `json:"commandId"`
	Result  string `json:"resultId"`
	Request string `json:"requestId"`
	Line    string `json:"lineId,omitempty"`
}
type Service interface {
	ReadCommandReceipt(ctx context.Context, subject, key string, src Source) (CommandReceipt, error)
	SettlementPaymentStatus(context.Context, string, string, []string, bool) (string, error)
	Adopt(ctx context.Context, event string, src Source) (Source, error)
	Desk(context.Context, Source) (Desk, error)
	Apply(context.Context, string, string, Source, Command, func() error) (Attempt, error)
}
