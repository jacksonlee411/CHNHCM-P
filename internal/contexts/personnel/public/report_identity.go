package public

import "context"

// ReportIdentity identifies an already-authorized report member, never directory candidates.
type ReportIdentity interface {
	ReportPersonIdentity(ctx context.Context, instance, person string) (name, number string, err error)
}
