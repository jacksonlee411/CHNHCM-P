package public

import "context"

// Evidence belongs to the requested result. Occupied remains true even for a
// prepared, disputed or reversed instruction. Only complete events have lines.
type Evidence struct {
	Person, Period, Result, Request, Event, Revision, PaidOn string
	Occupied, Complete, Reversed                             bool
	Lines                                                    []CreditLine
}

type CreditLine struct {
	Line, Assignment, Payer, Reference string
	Cents                              int64
}

type EvidenceReader interface {
	PaymentEvidence(context.Context, string, string, string) (Evidence, error)
}
