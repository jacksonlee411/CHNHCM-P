package public

import "context"

type Amount struct {
	Assignment string `json:"assignmentId"`
	Payer      string `json:"payerId"`
	Item       string `json:"item"`
	Cents      int64  `json:"cents"`
}
type Source struct {
	Current                       bool
	Person, Period, Month, Result string
	Amounts                       []Amount
}
type Entry struct {
	ID string `json:"id"`
	Amount
	Previous        string `json:"previousLine,omitempty"`
	PreviousJournal string `json:"previousJournal,omitempty"`
	Delta           int64  `json:"deltaCents"`
}
type Journal struct {
	ID            string  `json:"id"`
	Result        string  `json:"resultId"`
	Month         string  `json:"postingMonth"`
	BusinessMonth string  `json:"businessMonth"`
	Channel       string  `json:"channel"`
	Receipt       string  `json:"receipt,omitempty"`
	PostedAt      string  `json:"postedAt,omitempty"`
	Entries       []Entry `json:"entries"`
}
type Command struct {
	Action    string `json:"action"`
	Month     string `json:"postingMonth,omitempty"`
	Journal   string `json:"journalId,omitempty"`
	Reference string `json:"reference,omitempty"`
}
type SettlementInput struct {
	Source, Event, Result, Revision string
	Amounts                         []Amount
}

type Service interface {
	Adopt(context.Context, SettlementInput) ([]Amount, error)
	History(context.Context, Source) ([]Journal, error)
	Apply(context.Context, string, string, Source, Command, func() error) (Journal, error)
}
