package postgres

import (
	"context"
	"reflect"
	"slices"

	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type setupKey struct{}
type quoteKey struct{}
type payrollSetup struct {
	tx             pgx.Tx
	instance       string
	accounts       map[[2]string]record
	originals      map[[3]string]record
	verifiedProofs map[string]bool // non-nil only during a group seal
	currentProofs  map[sealProofKey]string
	policies       map[sealPolicyKey]sealPolicy
	uses           map[useKey][]org.LegalAdoption
}
type useKey struct {
	revision, role string
	span           f.Period
}
type payrollQuote struct {
	setup             *payrollSetup
	authority, person string
	tx                pgx.Tx
	retain            func(func())
	local             map[[2]string]record
}

func (s *Store) WithPayrollOriginals(ctx context.Context) context.Context {
	return s.originals(ctx, false)
}
func (s *Store) WithSealOriginals(ctx context.Context) context.Context {
	return s.originals(ctx, true)
}
func (s *Store) originals(ctx context.Context, seal bool) context.Context {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return ctx
	}
	setup := &payrollSetup{tx: tx, instance: s.Instance, originals: map[[3]string]record{}, accounts: map[[2]string]record{}, uses: map[useKey][]org.LegalAdoption{}}
	if seal {
		setup.verifiedProofs = make(map[string]bool)
		setup.currentProofs = make(map[sealProofKey]string)
		setup.policies = make(map[sealPolicyKey]sealPolicy)
	}
	return context.WithValue(ctx, setupKey{}, setup)
}

// Enter only after sourceLock. Writers acquire that same authority
// exclusively. The parent's lock persists only for released items.
func (s *Store) lockedQuote(ctx context.Context, authority, person string) context.Context {
	setup, _ := ctx.Value(setupKey{}).(*payrollSetup)
	if setup == nil || setup.instance != s.Instance {
		return ctx
	}
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return ctx
	}
	// A seal runs in its owning transaction, with no child rollback.
	// The same source lock is held until commit. Children can share only
	// what they publish on a successful release.
	if tx == setup.tx {
		return context.WithValue(ctx, quoteKey{}, &payrollQuote{setup: setup, tx: tx, authority: authority, person: person, retain: func(f func()) { f() }, local: map[[2]string]record{}})
	}
	save, ok := tx.(interface {
		IsSavepointOf(pgx.Tx) bool
		OnRelease(func())
	})
	if !ok || !save.IsSavepointOf(setup.tx) {
		return ctx
	}
	return context.WithValue(ctx, quoteKey{}, &payrollQuote{setup: setup, tx: tx, authority: authority, person: person, retain: save.OnRelease, local: map[[2]string]record{}})
}
func (s *Store) quoteSetup(ctx context.Context, tx pgx.Tx) *payrollQuote {
	q, _ := ctx.Value(quoteKey{}).(*payrollQuote)
	if q == nil || q.tx != tx || q.setup.instance != s.Instance {
		return nil
	}
	return q
}
func copyAccount(in record) record {
	a := *in.Account
	if a.Unit != nil {
		v := *a.Unit
		a.Unit = &v
	}
	in.Account = &a
	in.adopted = slices.Clone(in.adopted)
	in.employerUses = slices.Clone(in.employerUses)
	return in
}

// Each enrollment still verifies its required revision, dates, employer,
// region, purpose and scheme. Only raw shared setup is reused.
func (s *Store) quoteAccount(ctx context.Context, id string) (record, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return record{}, e
	}
	q := s.quoteSetup(ctx, tx)
	if q == nil {
		return s.record(ctx, "account", id, "")
	}
	key := [2]string{q.authority, id}
	if v, ok := q.local[key]; ok {
		return copyAccount(v), nil
	}
	if v, ok := q.setup.accounts[key]; ok {
		return copyAccount(v), nil
	}
	v, e := s.record(ctx, "account", id, "")
	if e == nil && v.Account != nil && v.ID == id && v.Authority == q.authority && v.Action != "delete" {
		snapshot := copyAccount(v)
		q.local[key] = snapshot
		q.retain(func() { q.setup.accounts[key] = snapshot })
	}
	return v, e
}

// A payroll seal checks the same original enrollment and evidence
// through the quote, assessment and deduction. Clone their mutable
// inputs. This copy alone cannot establish which revision is current.
func copyPayrollSource(in record) record {
	if in.Enrollment != nil {
		v := *in.Enrollment
		if v.Declared != nil {
			d := *v.Declared
			v.Declared = &d
		}
		in.Enrollment = &v
	}
	if in.Proof != nil {
		v := *in.Proof
		if v.Amount != nil {
			a := *v.Amount
			v.Amount = &a
		}
		in.Proof = &v
	}
	in.adopted = slices.Clone(in.adopted)
	in.employerUses = slices.Clone(in.employerUses)
	return in
}

// record kept a deep copy before returning the original. Matching that
// copy is necessary but insufficient until the first full SQL check.
// Historical evidence alone never establishes the current selection.
func (s *Store) matchQuotedProof(ctx context.Context, v record) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	q := s.quoteSetup(ctx, tx)
	if q == nil || q.setup.tx != tx || q.setup.verifiedProofs == nil || q.authority != v.Authority || q.person != v.person ||
		v.kind != "proof" || v.Action == "delete" || !ids(v.Revision, v.person, v.account, v.Authority) ||
		!reflect.DeepEqual(q.setup.originals[[3]string{"proof", "", v.Revision}], v) {
		return s.matchRecord(ctx, v)
	}
	if !q.setup.verifiedProofs[v.Revision] {
		if err := s.matchRecord(ctx, v); err != nil {
			return err
		}
		q.setup.verifiedProofs[v.Revision] = true
	}
	return nil
}
