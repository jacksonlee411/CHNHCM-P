package public

import "context"

type Payee struct {
	PayerName  string `json:"payerName,omitempty"`
	Assignment string `json:"assignmentId"`
	Payer      string `json:"payerId"`
	Cents      int64  `json:"cents"`
}
type Source struct {
	Current                bool
	Person, Period, Result string
	Payees                 []Payee
}
type Line struct {
	ID string `json:"id"`
	Payee
	Credited int64 `json:"creditedCents"`
}
type Observation struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Reference  string `json:"reference,omitempty"`
	Line       string `json:"lineId,omitempty"`
	Cents      int64  `json:"cents"`
	RecordedAt string `json:"recordedAt"`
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
type Service interface {
	Adopt(ctx context.Context, event string, src Source) (Source, error)
	History(context.Context, Source) ([]Attempt, error)
	Apply(context.Context, string, string, Source, Command) (Attempt, error)
}
