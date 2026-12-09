package public

import "context"

// ReportBusinessUnit identifies the BU adopted by an already-authorized assignment.
type ReportBusinessUnit interface {
	ReportBUCode(ctx context.Context, id string) (string, error)
}
