package public

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
)

// PayrollRevisions returns immutable source references for possible changes
// to the given assignments. Internal only. Neither applicability nor access to
// an original follows from the reference. M10 must revalidate both.
type PayrollRevisions interface {
	BasePayThrough(context.Context, []string, f.Period) (map[string]int64, error)
	CompensationRevisions(context.Context, []string, f.Period) (map[string][]string, error)
}
