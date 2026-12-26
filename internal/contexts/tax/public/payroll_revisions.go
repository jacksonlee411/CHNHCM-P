package public

import (
	"context"
)

// PayrollRevisions returns immutable source references for possible changes
// to the given persons. Internal only. Neither applicability nor access to
// an original follows from the reference. M10 must revalidate both.
type PayrollRevisions interface {
	// Keys are people in the group. Values are their paying entities.
	WithholdingEmploymentRevisions(ctx context.Context, payers map[string][]string, payDate string) (map[string][]string, error)
	WithholdingRevisions(ctx context.Context, people []string, payDate, monthStart string) (map[string][]string, error)
}
