package postgres

import (
	"context"
	"slices"

	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

// The person/month and authority locks precede lockedQuote. Maintain
// excludes every change of policy, enrollment and proof under that same
// authority. The seal itself writes allocations, never these sources.
// A savepoint could lose its locks: never inherit its current selections.
func (s *Store) sealQuote(ctx context.Context, tx pgx.Tx) *payrollQuote {
	q := s.quoteSetup(ctx, tx)
	if q == nil || q.setup.tx != tx || q.setup.verifiedProofs == nil {
		return nil
	}
	return q
}

type sealProofKey struct {
	authority, person, account, enrollment, version, kind string
	period                                                f.Period
}

func (q *payrollQuote) proofKey(l p.ObligationLine) sealProofKey {
	return sealProofKey{q.authority, q.person, l.Account, l.Enrollment, l.EnrollmentVersion, l.Kind, l.Period}
}

// A source lock does not stop the publication day changing. Use the same
// statement clock as the full policy query, at the point of each use.
const sealPolicyDaySQL = `SELECT (statement_timestamp() AT TIME ZONE 'Asia/Shanghai')::date::text`

type sealPolicyKey struct {
	authority, region, kind string
	period                  f.Period
}
type sealPolicy struct {
	day      string
	original record
}

// Only fully validated policies have a snapshot. All four inputs exist.
func copySealPolicy(r record) record {
	v := *r.Policy
	v.Lower, v.Upper = new(*v.Lower), new(*v.Upper)
	v.Employee, v.Employer = new(*v.Employee), new(*v.Employer)
	r.Policy = &v
	r.adopted = slices.Clone(r.adopted)
	return r
}
