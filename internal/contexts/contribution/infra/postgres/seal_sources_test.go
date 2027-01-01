package postgres

import (
	"context"
	"errors"
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

var errSourceRead = errors.New("read original source")

type sealSourceTx struct {
	pgx.Tx
	day        string
	clockReads int
	failed     error
}

func (tx *sealSourceTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errSourceRead
}
func (tx *sealSourceTx) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	if sql != sealPolicyDaySQL {
		panic("unexpected query")
	}
	tx.clockReads++
	return tx
}
func (tx *sealSourceTx) Scan(out ...any) error {
	*out[0].(*string) = tx.day
	return tx.failed
}

func TestSealPolicyPublicationDay(t *testing.T) {
	s := &Store{Instance: "one"}
	tx := &sealSourceTx{day: "2025-07-31"}
	ctx := s.WithSealOriginals(dbtx.With(t.Context(), tx))
	first := s.lockedQuote(ctx, "unit", "one")
	q := s.sealQuote(first, tx)
	month := f.Period{From: "2025-07-01", Until: "2025-08-01"}
	var r record
	r.Policy = &p.PolicyInput{Lower: new(int64(11)), Upper: new(int64(53)), Employee: new(14), Employer: new(22)}
	q.setup.policies[sealPolicyKey{"unit", "SH", "pension", month}] = sealPolicy{tx.day, r}
	second := s.lockedQuote(ctx, "unit", "two")
	read := func(scope context.Context, want error) {
		t.Helper()
		v, e := s.applicablePolicy(scope, "unit", "SH", "pension", month)
		if !errors.Is(e, want) {
			t.Fatalf("read policy: %v want %v", e, want)
		}
		if e == nil {
			if *v.Policy.Lower != 11 || *v.Policy.Upper != 53 || *v.Policy.Employee != 14 || *v.Policy.Employer != 22 {
				t.Fatal("policy changed")
			}
			*v.Policy.Lower, *v.Policy.Upper, *v.Policy.Employee, *v.Policy.Employer = 0, 0, 0, 0
		}
	}
	read(first, nil)
	read(second, nil)
	read(s.lockedQuote(ctx, "other", "one"), errSourceRead)
	read(s.lockedQuote(s.WithPayrollOriginals(ctx), "unit", "one"), errSourceRead)
	read(dbtx.With(first, new(sealSourceTx)), errSourceRead)
	read((&Store{Instance: "other"}).lockedQuote(ctx, "unit", "one"), errSourceRead)
	tx.day = "2025-08-01"
	read(second, errSourceRead)
	tx.failed = context.Canceled
	read(first, context.Canceled)
	if tx.clockReads != 4 {
		t.Fatal("unexpected clock reads", tx.clockReads)
	}
}

func TestSealProofSelection(t *testing.T) {
	s := &Store{Instance: "one"}
	tx := new(sealSourceTx)
	ctx := s.WithSealOriginals(dbtx.With(t.Context(), tx))
	person, authority, account := f.NewID(), f.NewID(), f.NewID()
	scope := s.lockedQuote(ctx, authority, person)
	q := s.sealQuote(scope, tx)
	l := p.ObligationLine{EmployeeCents: 500, Enrollment: f.NewID(), EnrollmentVersion: f.NewID(), Kind: "medical", Account: account}
	l.Period = f.Period{From: "2025-07-01", Until: "2025-08-01"}
	rev := f.NewID()
	r := record{kind: "proof", person: person, account: account}
	r.ID, r.Authority, r.Revision, r.Period = f.NewID(), authority, rev, l.Period
	r.Proof = &p.ProofInput{Amount: new(int64(500)), Enrollment: l.Enrollment, EnrollmentVersion: l.EnrollmentVersion, BusinessDay: "2025-07-25", Status: "paid"}
	q.setup.originals[[3]string{"proof", "", rev}] = r
	q.setup.verifiedProofs[rev] = true
	if _, e := s.proof(scope, l, rev, false); e != nil {
		t.Fatal(e)
	}
	miss := func(c context.Context, line p.ObligationLine) {
		t.Helper()
		if _, err := s.proof(c, line, rev, true); !errors.Is(err, errSourceRead) {
			t.Fatal("missing fresh selection", err)
		}
	}
	miss(scope, l)
	q.setup.currentProofs[q.proofKey(l)] = rev
	if v, e := s.proof(scope, l, "", true); e != nil || v.Revision != rev || v.AmountCents != 500 {
		t.Fatal("verified source not reused", e)
	}
	miss(s.lockedQuote(ctx, authority, f.NewID()), l)
	miss(s.lockedQuote(ctx, f.NewID(), person), l)
	miss(dbtx.With(scope, new(sealSourceTx)), l)
	child := new(sealSourceTx)
	childCtx := context.WithValue(dbtx.With(ctx, child), quoteKey{}, &payrollQuote{setup: q.setup, tx: child, person: person, authority: authority})
	miss(childCtx, l)
	for _, change := range []func(*p.ObligationLine){
		func(v *p.ObligationLine) { v.Enrollment = f.NewID() },
		func(v *p.ObligationLine) { v.EnrollmentVersion = f.NewID() },
		func(v *p.ObligationLine) { v.Account = f.NewID() },
		func(v *p.ObligationLine) { v.Kind = "housing" },
		func(v *p.ObligationLine) { v.Period.From = "2025-07-02" },
	} {
		line := l
		change(&line)
		miss(scope, line)
	}
}
