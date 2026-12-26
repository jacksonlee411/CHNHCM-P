package postgres

import (
	"context"
	"slices"

	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type setupKey struct{}
type quoteKey struct{}
type payrollSetup struct {
	tx       pgx.Tx
	instance string
	accounts map[[2]string]record
	uses     map[useKey][]org.LegalAdoption
}
type useKey struct {
	revision, role string
	span           f.Period
}
type payrollQuote struct {
	setup     *payrollSetup
	authority string
	tx        pgx.Tx
	retain    func(func())
	local     map[[2]string]record
}

func (s *Store) WithPayrollOriginals(ctx context.Context) context.Context {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return ctx
	}
	return context.WithValue(ctx, setupKey{}, &payrollSetup{tx: tx, instance: s.Instance, accounts: map[[2]string]record{}, uses: map[useKey][]org.LegalAdoption{}})
}

// Enter only after sourceLock. Writers acquire that same authority
// exclusively. The parent's lock persists only for released items.
func (s *Store) lockedQuote(ctx context.Context, authority string) context.Context {
	setup, _ := ctx.Value(setupKey{}).(*payrollSetup)
	if setup == nil || setup.instance != s.Instance {
		return ctx
	}
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return ctx
	}
	save, ok := tx.(interface {
		IsSavepointOf(pgx.Tx) bool
		OnRelease(func())
	})
	if !ok || !save.IsSavepointOf(setup.tx) {
		return ctx
	}
	return context.WithValue(ctx, quoteKey{}, &payrollQuote{setup: setup, tx: tx, authority: authority, retain: save.OnRelease, local: map[[2]string]record{}})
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
