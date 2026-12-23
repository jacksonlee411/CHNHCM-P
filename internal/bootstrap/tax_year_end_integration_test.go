//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	paydb "chnhcm.local/chnhcm/internal/contexts/payment/infra/postgres"
	pay "chnhcm.local/chnhcm/internal/contexts/payment/public"
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

func TestRegularIncomeCrossYearOpening(t *testing.T) {
	for _, mode := range []string{"opening_first", "promise_rollback"} {
		t.Run(mode, func(t *testing.T) { runIncomeFixture(t, false, false, mode) })
	}
}

// M04 intersections, M10 proposals and M12 proofs are supplied independently.
// Use actual assessment, promise, local payment evidence and ledger confirmation.
func checkDecemberPayroll(t *testing.T, h *fixture, s *taxdb.RegularStore, bank *paydb.Store, opening tax.Source,
	person, authority, subject, job string, refs tax.SourceAuthority, app, admin func(func(context.Context) error) error, mode string, enablePolicy func()) {
	id := f.NewID
	ref := refs.Purposes[0]
	span := tax.SourceSlice{Assignment: job, Employer: authority, Source: refs.AssignmentSource,
		EntityVersion: ref.EntityVersion, EntityRevision: ref.EntityRevision, PurposeVersion: ref.PurposeVersion, Declaration: ref.Declaration}
	s.Employment = func(_ context.Context, p, owner string, window f.Period) ([]tax.SourceSlice, error) {
		if p != person || owner != authority || window.From < "2025-01-01" {
			return nil, errors.New("wrong January post")
		}
		v := span
		v.Period = window
		return []tax.SourceSlice{v}, nil
	}
	decVersion, decDeclaration := id(), id()
	s.WageUse = func(_ context.Context, plan tax.Plan, _ string, _ []tax.SourceSlice) ([]tax.SourceSlice, error) {
		m, e := time.Parse("2006-01", plan.Month)
		if e != nil {
			return nil, e
		}
		v := span
		v.Period = f.Period{From: plan.Month + "-01", Until: m.AddDate(0, 1, 0).Format(time.DateOnly)}
		if plan.Month == "2024-12" {
			v.PurposeVersion, v.Declaration = decVersion, decDeclaration
		}
		return []tax.SourceSlice{v}, nil
	}
	oldSpan := span
	oldSpan.PurposeVersion, oldSpan.Declaration = decVersion, decDeclaration
	priorOwner, priorScope, priorRefs := authority, opening.Scope, refs
	if mode != "release" {
		// A different principal cannot use the same per-authority lock.
		// Only the person's deductions serialize these competing writers.
		priorOwner = id()
		oldSpan.Employer, oldSpan.Assignment, oldSpan.Source = priorOwner, id(), id()
		oldSpan.EntityVersion, oldSpan.EntityRevision, oldSpan.PurposeVersion, oldSpan.Declaration = id(), id(), id(), id()
		period := f.Period{From: "2024-01-01", Until: "2025-01-01"}
		priorRefs = tax.SourceAuthority{Authority: priorOwner, AssignmentSource: oldSpan.Source, Purposes: []tax.PrincipalUse{{Period: period, EntityVersion: oldSpan.EntityVersion, EntityRevision: oldSpan.EntityRevision, PurposeVersion: oldSpan.PurposeVersion, Declaration: oldSpan.Declaration}}}
		must(t, app(func(ctx context.Context) error {
			permit := func(context.Context, string, tax.SourceCommand, *tax.Source) (tax.SourceAuthority, error) {
				return priorRefs, nil
			}
			reg, e := s.Maintain(ctx, permit, subject, id(), "registration", tax.SourceCommand{Action: "create", SourceValue: tax.SourceValue{Authority: priorOwner, Period: period, PurposeVersion: oldSpan.PurposeVersion, Registration: &tax.Registration{Region: "SH", Number: "TEST-PRIOR"}}})
			if e != nil {
				return e
			}
			priorScope = reg.Scope
			return nil
		}))
	}
	opening24 := decemberOpening(s, subject, person, priorOwner, priorScope, priorRefs, oldSpan)
	s.CheckSources = func(context.Context, string, bool) error { return nil }
	for i, want := range []struct {
		month, date                 string
		tax, net, special, withheld int64
	}{
		{"2024-12", "2025-01-25", 45000, 1800000, 0, 45000},
		{"2025-01", "2025-01-29", 55350, 1789650, 155000, 100350},
	} {
		plan := tax.Plan{ID: id(), Revision: id(), Period: id(), Month: want.month, Person: person, Authority: authority,
			Assignment: job, Assignments: []string{job}, PlannedDate: want.date, Order: 1, ContributionRevision: id(), Personal: 155000,
			Debits: []tax.NetTransfer{{Assignment: job, Payer: authority, Cents: 155000}},
			Lines:  []tax.PlanLine{{ID: id(), Revision: id(), Assignment: job, Payer: authority, Cents: 2000000}}}
		proof := taxdb.ContributionProof{Person: person, Month: want.month, Kind: "pension", Account: id(), Obligation: id(),
			Revision: id(), ProofRevision: id(), Origin: "SOCIAL", Event: "SOC-" + want.month, Line: "1", SourceVersion: "1",
			BusinessDay: want.month + "-23", Status: "paid", PaidOn: want.month + "-23", Paid: 155000, Limit: 155000}
		s.Plan = func(_ context.Context, key, rev string) (tax.Plan, error) {
			if key != plan.ID || rev != plan.Revision {
				return tax.Plan{}, errors.New("wrong cross-year proposal")
			}
			return plan, nil
		}
		s.Contributions = func(context.Context, tax.Plan) (taxdb.ContributionBasis, error) {
			return taxdb.ContributionBasis{Revision: plan.ContributionRevision, Expected: []string{"pension/" + plan.Month}, Proofs: []taxdb.ContributionProof{proof}}, nil
		}
		in := tax.EvaluateRequest{Ledger: opening.Ledger, ExpectedVersion: int64(1 + i), OpeningRevision: opening.Revision, Proposal: plan.ID, Revision: plan.Revision}
		key := id()
		if i == 0 {
			// Supply the 2025 policy only after proving that a December
			// wage paid in January cannot proceed without that year's rule.
			counts := func() [6]int {
				return [6]int{h.scalar("SELECT count(*) FROM tax.assessment"), h.scalar("SELECT count(*) FROM tax.regular_assessment"), h.scalar("SELECT count(*) FROM tax.promise"), h.scalar("SELECT count(*) FROM tax.ledger_entry"), h.scalar("SELECT count(*) FROM tax.command_receipt"), h.scalar("SELECT count(*) FROM tax.ledger")}
			}
			before := counts()
			if h.scalar("SELECT count(*) FROM tax.tax_policy") != 0 {
				t.Fatal("应尚未提供年度政策")
			}
			var rejected tax.AssessmentRef
			e := app(func(ctx context.Context) error {
				var err error
				rejected, err = s.Assess(ctx, subject, "cross-year", key, in)
				return err
			})
			var fault *f.Fault
			if !errors.As(e, &fault) || fault.Status != 409 || rejected != (tax.AssessmentRef{}) || counts() != before {
				t.Fatal("跨年缺政策未拒绝或有新增", e)
			}
			t.Log("十二月工资一月发放，缺当年政策拒绝、六表零新增，同号待重试", fault.Code)
			enablePolicy()
		}
		var a tax.AssessmentRef
		for range 2 {
			must(t, app(func(ctx context.Context) error {
				got, e := s.Assess(ctx, subject, "cross-year", key, in)
				if e != nil {
					return e
				}
				if got.Tax != want.tax || a.ID != "" && got != a {
					return fmt.Errorf("assessment %+v", got)
				}
				a = got
				return nil
			}))
		}
		if h.scalar(`SELECT count(*) FROM tax.applied_proof p JOIN tax.regular_assessment r USING(instance_id,revision)
 WHERE p.revision=$1 AND p.proof_revision=$2 AND p.paid_on=$3::date AND p.status='paid' AND p.paid=155000 AND r.special=$4 AND r.expenses=500000`,
			a.ID, proof.ProofRevision, proof.PaidOn, want.special) != 1 {
			t.Fatal("paid proof or annual use changed")
		}
		result := id()
		cmd := tax.CommitRequest{AssessmentRef: a, Person: person, Period: plan.Period, Result: result, Gross: 2000000, Personal: 155000, Net: want.net,
			Transfers: []tax.NetTransfer{{Assignment: job, Payer: authority, Cents: want.net}}}
		var committed tax.Commitment
		seal := func(ctx context.Context) error {
			var e error
			committed, e = s.Commit(ctx, cmd)
			return e
		}
		if i == 0 {
			importPrior := func(ctx context.Context) error { _, err := opening24(ctx); return err }
			if mode != "release" {
				if mode == "opening_first" {
					e := raceDecember(t, h, importPrior, seal, false)
					var fault *f.Fault
					if !errors.As(e, &fault) || fault.Status != 409 || committed.ID != "" {
						t.Fatal("committed after competing opening", e, committed)
					}
				} else {
					must(t, raceDecember(t, h, seal, importPrior, true))
				}
				if h.scalar("SELECT count(*) FROM tax.promise WHERE revision=$1", a.ID) != 0 ||
					h.scalar("SELECT count(*) FROM tax.commitment WHERE result_id=$1", result) != 0 ||
					h.scalar("SELECT count(*) FROM tax.opening_month WHERE month='2024-12-01' AND special=155000") != 1 ||
					h.scalar("SELECT count(*) FROM tax.regular_assessment WHERE revision=$1", a.ID) != 1 {
					t.Fatal("competing transactions left partial writes")
				}
				must(t, app(func(ctx context.Context) error {
					src, e := opening24(ctx)
					if e != nil {
						return e
					}
					if src.Scope != priorScope || src.Revision == "" || src.Ledger == opening.Ledger {
						return errors.New("unmatched prior")
					}
					t.Log(mode, "owner", priorOwner, "opening", src.ID, src.Revision, "evaluation", key, a.ID, "uncommitted result", result)
					return nil
				}))
				return
			}
			// A visible opening must block both a new assessment and use of
			// an assessment that predates that opening. Then undo only the fixture.
			rollback := errors.New("discard prior opening")
			err := app(func(ctx context.Context) error {
				if e := importPrior(ctx); e != nil {
					return e
				}
				fresh, e := s.Assess(ctx, subject, "cross-year", id(), in)
				var fault *f.Fault
				if !errors.As(e, &fault) || fault.Status != 409 || fresh != (tax.AssessmentRef{}) {
					return fmt.Errorf("assessment after opening %+v %v", fresh, e)
				}
				e = seal(ctx)
				if !errors.As(e, &fault) || fault.Status != 409 || committed.ID != "" {
					return fmt.Errorf("promise after opening %+v %v", committed, e)
				}
				return rollback
			})
			if !errors.Is(err, rollback) {
				t.Fatal(err)
			}
			// A rolled-back opening leaves exactly the second writer's promise.
			must(t, raceDecember(t, h, importPrior, seal, true))
			if committed.ID == "" || h.scalar("SELECT count(*) FROM tax.promise WHERE revision=$1", a.ID) != 1 || h.scalar("SELECT count(*) FROM tax.opening_month WHERE month='2024-12-01'") != 0 {
				t.Fatal("unexpected opening or missing promise")
			}
			released, successor := committed.ID, id()
			must(t, app(func(ctx context.Context) error { return s.Reverse(ctx, result, successor) }))
			must(t, app(func(ctx context.Context) error {
				got, e := s.Assess(ctx, subject, "cross-year", key, in)
				if got != a || e != nil {
					return fmt.Errorf("released replay %+v %v", got, e)
				}
				return nil
			}))
			if h.scalar("SELECT count(*) FROM tax.promise_release WHERE commitment_id=$1 AND result_id=$2", released, successor) != 1 {
				t.Fatal("release changed")
			}
			t.Log("released", key, a.ID, result, released, successor)
			plan.Previous, plan.ID, plan.Revision = successor, id(), id()
			in.Proposal, in.Revision, key = plan.ID, plan.Revision, id()
			must(t, app(func(ctx context.Context) error {
				var e error
				a, e = s.Assess(ctx, subject, "cross-year", key, in)
				return e
			}))
			result = id()
			cmd.AssessmentRef, cmd.Result, cmd.Previous = a, result, successor
			if a.Tax != want.tax {
				t.Fatal("changed after release", a)
			}
			// Once this promise has committed, the lookup did not spend the
			// December deduction. Importing that year's totals is still valid.
			must(t, raceDecember(t, h, seal, importPrior, false))
			must(t, app(func(ctx context.Context) error {
				prior, e := opening24(ctx)
				if e != nil {
					return e
				}
				if prior.Revision == "" || prior.Ledger == opening.Ledger {
					return errors.New("wrong calendar ledger")
				}
				t.Log("prior opening", prior.ID, prior.Revision, prior.Ledger)
				return nil
			}))
			if h.scalar("SELECT count(*) FROM tax.opening_month WHERE month='2024-12-01' AND special=155000") != 1 || h.scalar("SELECT count(*) FROM tax.promise WHERE revision=$1", a.ID) != 1 {
				t.Fatal("lost concurrent opening or commitment")
			}
		} else {
			must(t, app(seal))
		}
		src := pay.Source{Current: true, Person: person, Period: plan.Period, Result: result, Month: plan.Month, Payees: []pay.Payee{{Assignment: job, Payer: authority, Cents: want.net}}}
		execute := func(command pay.Command) pay.Attempt {
			var v pay.Attempt
			must(t, app(func(ctx context.Context) error {
				var e error
				v, e = bank.Apply(ctx, subject, id(), src, command, func() error { return nil })
				return e
			}))
			return v
		}
		attempt := execute(pay.Command{Action: "prepare"})
		line := pay.CreditLine{Line: attempt.Lines[0].ID, Assignment: job, Payer: authority, Reference: "BANK-" + plan.Month, Cents: want.net}
		event := paydb.LocalCredit{Person: person, Period: plan.Period, Result: result, Request: attempt.ID, Event: "C-" + plan.Month, Revision: "1", PaidOn: want.date, Lines: []pay.CreditLine{line}}
		must(t, admin(func(ctx context.Context) error { return bank.ImportLocalCredit(ctx, event) }))
		income := taxdb.IndependentIncome{Person: person, Authority: authority, Result: result, Event: "T-" + plan.Month, Line: "1", Revision: "1", PaymentEvent: event.Event, PaidOn: want.date,
			Gross: cmd.Gross, Personal: cmd.Personal, Tax: want.tax, Net: cmd.Net}
		must(t, admin(func(ctx context.Context) error { return s.ImportIndependentIncome(ctx, income) }))
		execute(pay.Command{Action: "credit", Request: attempt.ID, Line: line.Line, Reference: line.Reference, Amount: fmt.Sprintf("%d.%02d", want.net/100, want.net%100)})
		receipt := id()
		var confirmed string
		for range 2 {
			must(t, app(func(ctx context.Context) error {
				got, e := s.RecognizeIncome(ctx, subject, receipt, committed.ID, tax.RecognitionRequest{Member: a.Member, Expected: a.ID})
				if e != nil {
					return e
				}
				if got.Recognition == "" || confirmed != "" && confirmed != got.Recognition {
					return errors.New("changed income on replay")
				}
				confirmed = got.Recognition
				return nil
			}))
		}
		must(t, app(func(ctx context.Context) error {
			v, e := s.LedgerAt(ctx, opening.Ledger, 0)
			if e != nil {
				return e
			}
			if len(v.Entries) != 1+i || v.Status != "confirmed" || v.Special != want.special || v.Expenses != 500000 || v.Withheld != want.withheld {
				return fmt.Errorf("wrong cumulative amounts %+v", v)
			}
			return nil
		}))
		t.Log("wage", plan.Month, "date", want.date, "proof", proof.ProofRevision, "evaluation", key, a.ID, "promise", committed.ID, "payment", attempt.ID, "income", receipt, confirmed, "tax", want.tax, "net", want.net)
	}
}

// This opening belongs to the preceding income year. A monthly total
// cannot tell whether the December proof has already been used.
func decemberOpening(s *taxdb.RegularStore, subject, person, authority, scope string, refs tax.SourceAuthority, span tax.SourceSlice) func(context.Context) (tax.Source, error) {
	v := tax.SourceValue{Period: f.Period{From: "2024-01-01", Until: "2025-01-01"}, Person: person, Authority: authority, Scope: scope,
		Opening: &tax.Opening{Origin: "SOURCE-2024", Through: "2024-12"}}
	for i := 1; i <= 12; i++ {
		v.Opening.Months = append(v.Opening.Months, tax.OpeningMonth{
			Month: fmt.Sprintf("2024-%02d", i), Line: fmt.Sprint(i), Employed: taxValue(true),
			Income: taxValue(int64(800000)), Exempt: taxValue(int64(0)), Expenses: taxValue(int64(500000)),
			Special: taxValue(int64(155000)), Additional: taxValue(int64(0)), Other: taxValue(int64(0)), Relief: taxValue(int64(0)), Withheld: taxValue(int64(4350)),
		})
	}
	span.Period = v.Period
	refs.Person = person
	refs.Assignments = []tax.SourceSlice{span}
	refs.Purposes = []tax.PrincipalUse{{Period: span.Period, EntityVersion: span.EntityVersion, EntityRevision: span.EntityRevision, PurposeVersion: span.PurposeVersion, Declaration: span.Declaration}}
	permit := func(context.Context, string, tax.SourceCommand, *tax.Source) (tax.SourceAuthority, error) {
		return refs, nil
	}
	key := f.NewID()
	return func(ctx context.Context) (tax.Source, error) {
		return s.Maintain(ctx, permit, subject, key, "opening", tax.SourceCommand{Action: "create", SourceValue: v})
	}
}

// Observe the actual lock before releasing the first transaction. Running the
// two operations sequentially would not exercise the recheck after waiting.
func raceDecember(t *testing.T, h *fixture, first, second func(context.Context) error, rollback bool) error {
	t.Helper()
	ctx := h.ctx
	owner, err := h.runtime.Pool.Begin(ctx)
	must(t, err)
	defer owner.Rollback(ctx)
	other, err := h.runtime.Pool.Begin(ctx)
	must(t, err)
	defer other.Rollback(ctx)
	must(t, first(dbtx.With(ctx, owner)))
	pid := other.Conn().PgConn().PID()
	done := make(chan error, 1)
	go func() { done <- second(dbtx.With(ctx, other)) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var blocked bool
		e := h.admin.QueryRow(ctx, "SELECT $1::integer=ANY(pg_blocking_pids($2::integer))", int32(owner.Conn().PgConn().PID()), int32(pid)).Scan(&blocked)
		if e != nil || time.Now().After(deadline) {
			_ = owner.Rollback(ctx)
			t.Fatal("missing cross-year lock", e, <-done)
		}
		if blocked {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if rollback {
		err = owner.Rollback(ctx)
	} else {
		err = owner.Commit(ctx)
	}
	next := <-done
	must(t, err)
	if next != nil {
		return next
	}
	return other.Commit(ctx)
}
