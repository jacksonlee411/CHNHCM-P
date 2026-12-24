//go:build integration

package bootstrap_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	paydb "chnhcm.local/chnhcm/internal/contexts/payment/infra/postgres"
	pay "chnhcm.local/chnhcm/internal/contexts/payment/public"
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func taxValue[T any](x T) *T { return &x }

// This test isolates the real M11 and M14 stores. The protected M10 plan,
// M04 slices, M12 proofs and X03 decisions are independent fixture inputs.
func TestRegularIncomeLedger(t *testing.T) { runRegularIncomeLedger(t, false, false) }

// Start from a separately confirmed July. Only M11 and the M14 channel
// are real here. M04, M10, M12 and the statutory grants are controlled inputs.
func TestRegularIncomeTransfer(t *testing.T) { runRegularIncomeLedger(t, true, false) }

// The legacy case seeds a synthetic first promise from the former four-field
// request contract in a new disposable database. Never overwrite a revision.
func TestRegularIncomeLegacy(t *testing.T) { runRegularIncomeLedger(t, false, true) }

func TestRegularIncomeCrossYear(t *testing.T) { runIncomeFixture(t, false, false, "release") }
func runRegularIncomeLedger(t *testing.T, transfer, legacy bool) {
	runIncomeFixture(t, transfer, legacy, "")
}
func runIncomeFixture(t *testing.T, transfer, legacy bool, crossYear string) {
	runIncomeSeries(t, transfer, legacy, crossYear, false)
}

// The independent expected July and August amounts stay the same. Only the
// secondary assignment's allocation across payers changes in the large probe.
func TestLocalIncomeAuthority327(t *testing.T) {
	runIncomeSeries(t, false, false, "", true)
}

func runIncomeSeries(t *testing.T, transfer, legacy bool, crossYear string, measure bool) {
	runIncomeSample(t, fresh(t), transfer, legacy, crossYear, measure, nil, "")
}
func TestIncomeReversal327(t *testing.T) {
	for _, first := range []string{"recognize", "reverse"} {
		t.Run(first, func(t *testing.T) { runIncomeSample(t, fresh(t), false, false, "", false, nil, first) })
	}
}

func runIncomeSample(t *testing.T, h *fixture, transfer, legacy bool, crossYear string, measure bool, sample *appliedTarget327, race string) {
	runIncomeProbe327(t, h, transfer, legacy, crossYear, measure, sample, race, nil)
}

type incomeOpeningProbe327 func(*fixture, *taxdb.RegularStore, taxdb.SourceAccess, string, tax.Source)

func runIncomeProbe327(t *testing.T, h *fixture, transfer, legacy bool, crossYear string, measure bool, sample *appliedTarget327, race string, probe incomeOpeningProbe327) {
	next := f.NewID
	person, authority, subject, j1, j2 := next(), next(), next(), next(), next()
	period := f.Period{From: "2025-01-01", Until: "2026-01-01"}
	app := func(fn func(context.Context) error) error {
		return pgx.BeginFunc(h.ctx, h.runtime.Pool, func(tx pgx.Tx) error { return fn(dbtx.With(h.ctx, tx)) })
	}
	admin := func(fn func(context.Context) error) error {
		return pgx.BeginFunc(h.ctx, h.admin, func(tx pgx.Tx) error { return fn(dbtx.With(h.ctx, tx)) })
	}
	expectConflict := func(e error) {
		t.Helper()
		var fault *f.Fault
		if !errors.As(e, &fault) || fault.Status != 409 {
			t.Fatalf("expected conflict, got %v", e)
		}
	}
	// Fail the final insert after the business operation has produced its
	// return value, and require both the transaction and Go result to be empty.
	failReceipt := func(run func(context.Context) error) {
		t.Helper()
		counts := func() [6]int {
			return [6]int{h.scalar("SELECT count(*) FROM tax.assessment"), h.scalar("SELECT count(*) FROM tax.regular_assessment"), h.scalar("SELECT count(*) FROM tax.command_receipt"), h.scalar("SELECT count(*) FROM tax.promise"), h.scalar("SELECT count(*) FROM tax.ledger_entry"), h.scalar("SELECT count(*) FROM tax.payment_use")}
		}
		before := counts()
		h.exec(`CREATE FUNCTION tax.fail_fixture_receipt() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN RAISE EXCEPTION 'fixture receipt rejected'; END $$;
 CREATE TRIGGER fail_receipt BEFORE INSERT ON tax.command_receipt FOR EACH ROW EXECUTE FUNCTION tax.fail_fixture_receipt()`)
		err := app(run)
		h.exec(`DROP TRIGGER fail_receipt ON tax.command_receipt; DROP FUNCTION tax.fail_fixture_receipt()`)
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Message != "fixture receipt rejected" || before != counts() {
			t.Fatal("receipt failure did not roll back", err)
		}
	}
	payStore := &paydb.Store{Instance: h.instance}
	s := taxdb.RegularStore{Store: &taxdb.Store{Instance: h.instance}, Payments: payStore}
	use := tax.PrincipalUse{Period: period, EntityVersion: next(), EntityRevision: next(), PurposeVersion: next(), Declaration: next()}
	refs := tax.SourceAuthority{Authority: authority, AssignmentSource: next(), Purposes: []tax.PrincipalUse{use}}
	principals := map[string]tax.SourceAuthority{authority: refs}
	s.Principal = func(_ context.Context, id string, window f.Period, expected string) ([]tax.PrincipalUse, error) {
		r, ok := principals[id]
		if !ok || window != r.Purposes[0].Period || expected != "" && expected != r.Purposes[0].PurposeVersion {
			return nil, errors.New("wrong source")
		}
		return r.Purposes, nil
	}
	sourceJ2 := next()
	permit := func(_ context.Context, kind string, v tax.SourceCommand, prev *tax.Source) (tax.SourceAuthority, error) {
		if v.Action == "delete" && prev != nil {
			v.SourceValue = prev.SourceValue
		}
		a := refs
		a.Person = v.Person
		if a.Person != "" {
			a.Assignments = []tax.SourceSlice{{Assignment: j1, Source: refs.AssignmentSource, Employer: authority, Period: period, EntityVersion: use.EntityVersion, EntityRevision: use.EntityRevision, PurposeVersion: use.PurposeVersion, Declaration: use.Declaration}}
			if kind == "identity" && v.Person == person && !transfer && !legacy && !measure && crossYear == "" && sample == nil && (race == "" || race == "filing-prefix") {
				side := a.Assignments[0]
				side.Source, side.Assignment, side.From = sourceJ2, j2, "2025-07-01"
				a.Assignments = append(a.Assignments, side)
			}
		}
		return a, nil
	}
	splitDeclarations := !transfer && !legacy && !measure && crossYear == "" && sample == nil && race == ""
	positive := race == "adoption" || race == "adoption-fresh" || race == "filing-prefix"
	source := func(kind string, v tax.SourceValue) tax.Source {
		t.Helper()
		v.Period = period
		if kind == "deduction" && positive {
			if v.Deduction.Category == "none" {
				v.Until = "2025-08-01"
			} else {
				v.From = "2025-08-01"
			}
		}
		if kind == "deduction" && splitDeclarations {
			if v.Deduction.Proof == "NONE-AUG-327" {
				v.From = "2025-08-01"
			} else {
				v.Until = "2025-08-01"
			}
		}
		if kind == "opening" {
			v.From = "2025-01-01"
		}
		v.Authority = authority
		if kind == "registration" || kind == "policy" {
			v.PurposeVersion = use.PurposeVersion
		}
		var got tax.Source
		key := next()
		cmd := tax.SourceCommand{Action: "create", SourceValue: v}
		verifyOpening := splitDeclarations && kind == "opening" && v.Opening.Origin == "TAX06"
		if verifyOpening {
			rejectOpening327(t, h, &s, permit, subject, f.NewID(), cmd, "重复来源行", app)
			rejectOpening327(t, h, &s, permit, subject, f.NewID(), cmd, "一月负收入", app)
		}
		for attempt := range 2 {
			if verifyOpening && attempt == 1 {
				rejectOpening327(t, h, &s, permit, subject, key, cmd, "同号异额", app)
			}
			must(t, app(func(ctx context.Context) error {
				row, e := s.Maintain(ctx, permit, subject, key, kind, cmd)
				if got.ID != "" && (row.Revision != got.Revision || row.ID != got.ID) {
					return errors.New("changed source on retry")
				}
				got = row
				return e
			}))
		}
		t.Log(kind, got.ID, got.Revision)
		return got
	}
	var identity327 tax.Source
	var enablePolicy func()
	configure := func(number string) (tax.Source, tax.Source) {
		registration := source("registration", tax.SourceValue{Registration: &tax.Registration{Region: "SH", Number: number}})
		identity327 = source("identity", tax.SourceValue{Person: person, Scope: registration.Scope, Identity: &tax.Identity{Assignment: j1, Registration: registration.Revision, Residence: "resident", Method: "monthly", Evidence: "SYNTHETIC-" + number}})
		enablePolicy = func() {
			source("policy", tax.SourceValue{Scope: registration.Scope, Policy: &tax.Policy{Region: "SH", Published: "2018-12-21", Reference: "SH-2025", MonthlyExpense: 500000, Brackets: []tax.Bracket{
				{Ceiling: 3600000, Rate: 300}, {Ceiling: 14400000, Rate: 1000, Quick: 252000}, {Ceiling: 30000000, Rate: 2000, Quick: 1692000},
				{Ceiling: 42000000, Rate: 2500, Quick: 3192000}, {Ceiling: 66000000, Rate: 3000, Quick: 5292000}, {Ceiling: 96000000, Rate: 3500, Quick: 8592000}, {Rate: 4500, Quick: 18192000},
			}}})
		}
		if crossYear == "" {
			enablePolicy()
		}
		none := source("deduction", tax.SourceValue{Person: person, Scope: registration.Scope, Deduction: &tax.Deduction{Category: "none", Item: "none", Beneficiary: person, Proof: "NONE-2025-" + number, Revision: "1", Share: 10000, Amount: taxValue(int64(0))}})
		return registration, none
	}
	number := "TEST-T1"
	if sample != nil {
		number = "T" + person[:8]
	}
	registration, none := configure(number)
	if race == "filing" {
		checkFilingOrder327(h, &s, permit, subject, registration, identity327)
		return
	}
	if crossYear != "" {
		origin := source("opening", tax.SourceValue{Person: person, Scope: registration.Scope, Opening: &tax.Opening{Origin: "JAN-ZERO", NoPrior: true, Months: []tax.OpeningMonth{}}})
		checkDecemberPayroll(t, h, &s, payStore, origin, person, authority, subject, j1, refs, app, admin, crossYear, enablePolicy)
		return
	}
	opening := &tax.Opening{Origin: "TAX06", Through: "2025-06"}
	for n := 1; n <= 6; n++ {
		opening.Months = append(opening.Months, tax.OpeningMonth{
			Month: fmt.Sprintf("2025-%02d", n), Line: strconv.Itoa(n), Employed: taxValue(true), Income: taxValue(int64(800000)), Exempt: taxValue(int64(0)),
			Expenses: taxValue(int64(500000)), Special: taxValue(int64(155000)), Additional: taxValue(int64(0)), Other: taxValue(int64(0)), Relief: taxValue(int64(0)), Withheld: taxValue(int64(4350)),
		})
	}
	origin := source("opening", tax.SourceValue{Person: person, Scope: registration.Scope, Opening: opening})
	openingTotals := tax.LedgerAmounts{Income: 4800000, Expenses: 3000000, Special: 930000, Withheld: 26100}
	var entries []tax.LedgerEntry
	ledger := func(seq, withheld int64, status string) {
		t.Helper()
		must(t, app(func(ctx context.Context) error {
			state, e := s.LedgerAt(ctx, origin.Ledger, 0)
			if e != nil {
				return e
			}
			want := openingTotals
			if len(entries) > 0 {
				want = entries[len(entries)-1].Cumulative
			}
			if state.Entries == nil || !slices.Equal(state.Entries, entries) || state.OpeningTotals != openingTotals || state.LedgerAmounts != want || state.Version != seq || state.Withheld != withheld || state.Status != status {
				return fmt.Errorf("tax ledger %+v", state)
			}
			return nil
		}))
	}
	ledger(1, 26100, "confirmed")
	type roster struct{ first, second, source, begin, side string }
	jobs := map[string]roster{authority: {j1, j2, sourceJ2, "2025-01-01", "2025-07-01"}}
	s.Employment = func(_ context.Context, who, principal string, window f.Period) ([]tax.SourceSlice, error) {
		current, ok := jobs[principal]
		if who != person || !ok {
			return nil, errors.New("unexpected assignment lookup")
		}
		use := principals[principal].Purposes[0]
		if principal == authority {
			current.source = sourceJ2
		}
		window.From = max(window.From, current.begin)
		return []tax.SourceSlice{
			{Period: window, Employer: principal, Assignment: current.first, Source: principals[principal].AssignmentSource, EntityVersion: use.EntityVersion, EntityRevision: use.EntityRevision, PurposeVersion: use.PurposeVersion, Declaration: use.Declaration},
			{Period: f.Period{From: current.side, Until: window.Until}, Employer: principal, Assignment: current.second, Source: current.source, EntityVersion: use.EntityVersion, EntityRevision: use.EntityRevision, PurposeVersion: use.PurposeVersion, Declaration: use.Declaration},
		}, nil
	}
	// This independent M11 fixture supplies the full wage period without
	// requiring a payroll trial. The joint suite resolves the actual M04 publication.
	originalEmployment := s.Employment
	wageOriginals := map[string][]tax.SourceSlice{}
	s.WageUse = func(ctx context.Context, plan tax.Plan, result string, _ []tax.SourceSlice) ([]tax.SourceSlice, error) {
		if saved, ok := wageOriginals[plan.Revision]; ok {
			return slices.Clone(saved), nil
		}
		if result != "" {
			return nil, errors.New("missing original wage fixture")
		}
		month, e := time.Parse("2006-01", plan.Month)
		if e != nil {
			return nil, e
		}
		window := f.Period{From: plan.Month + "-01", Until: month.AddDate(0, 1, 0).Format(time.DateOnly)}
		uses, e := originalEmployment(ctx, plan.Person, plan.Authority, window)
		for i := range uses {
			uses[i].From = max(uses[i].From, window.From)
		}
		if e == nil {
			wageOriginals[plan.Revision] = slices.Clone(uses)
		}
		return uses, e
	}
	s.CheckSources = func(context.Context, string, bool) error { return nil }
	var adopted []string
	adoption := deductionSeries327{h: h, s: &s, channel: payStore, operator: subject, permit: permit, freshUntilAppend: race == "adoption-fresh"}
	var previous string
	var julyPlan tax.Plan
	var julyProof taxdb.ContributionBasis
	var out07, out08a paydb.LocalReversal
	var augPeriod, augResult string
	var netSum int64
	var july taxdb.LocalPromiseRef
	t1 := origin
	for i, tc := range []struct {
		name, month, day                        string
		gross, personal, tax, net, prior, after int64
	}{
		{"R07", "2025-07", "2025-07-25", 2000000, 155000, 40350, 1804650, 26100, 66450},
		{"R08", "2025-08", "2025-08-25", 2000000, 155000, 40350, 1804650, 66450, 106800},
		{"R08A", "2025-08", "2025-08-29", 200000, 0, 17200, 182800, 106800, 124000},
	} {
		v := int64(i + 1)
		// Two non-overlapping declarations, both adopted by August.
		// The July payment still depends on its one exact original.
		if i == 1 && splitDeclarations {
			value := none.SourceValue
			d := *none.Deduction
			d.Proof = "NONE-AUG-327"
			value.Deduction = &d
			none = source("deduction", value)
		}
		if transfer && i > 0 {
			v--
			if i == 1 {
				authority, j1, j2, sourceJ2, subject = next(), next(), next(), next(), next()
				period.From = "2025-08-01"
				use = tax.PrincipalUse{Period: period, EntityVersion: next(), EntityRevision: next(), PurposeVersion: next(), Declaration: next()}
				refs = tax.SourceAuthority{Authority: authority, AssignmentSource: next(), Purposes: []tax.PrincipalUse{use}}
				principals[authority] = refs
				jobs[authority] = roster{j1, j2, sourceJ2, period.From, period.From}
				registration, none = configure("TEST-T2")
				origin = source("opening", tax.SourceValue{Person: person, Scope: registration.Scope, Opening: &tax.Opening{Origin: "T2-FIRST", NoPrior: true, Months: []tax.OpeningMonth{}}})
				if origin.Ledger == t1.Ledger || origin.Scope == t1.Scope {
					t.Fatal("new principal reused old ledger")
				}
				tc.prior, tc.after = 0, 40350
				entries = nil
				openingTotals = tax.LedgerAmounts{}
			} else {
				tc.prior, tc.after, tc.tax, tc.net = 40350, 46350, 6000, 194000
			}
			tc.name = "T2-" + tc.name
		}
		if sample != nil {
			tc.name += "-" + person[:8]
		}
		plan := tax.Plan{ID: next(), Revision: next(), Period: next(), Month: tc.month, Person: person, Authority: authority, Assignment: j1, Assignments: []string{j1, j2},
			PlannedDate: tc.day, Order: 1, ContributionRevision: next(), Personal: tc.personal}
		previousPeriod := augPeriod
		proof := taxdb.ContributionBasis{Revision: plan.ContributionRevision, Expected: []string{}}
		if i < 2 {
			plan.Debits = []tax.NetTransfer{{Assignment: j1, Payer: authority, Cents: 155000}}
			plan.Lines = []tax.PlanLine{{ID: next(), Revision: next(), Assignment: j1, Payer: authority, Cents: 1200000}, {ID: next(), Revision: next(), Assignment: j2, Payer: authority, Cents: 800000}}
			for n, cents := range []int64{80000, 20000, 5000, 50000} {
				k := []string{"pension", "medical", "unemployment", "housing"}[n]
				proof.Expected = append(proof.Expected, k+"/"+tc.month)
				proof.Proofs = append(proof.Proofs, taxdb.ContributionProof{Person: person, Month: tc.month, Kind: k, Account: next(), Obligation: next(), Revision: next(), ProofRevision: next(), Origin: "SOCIAL", BusinessDay: tc.month + "-23", Event: "SOCIAL-" + tc.name, Line: k, SourceVersion: "1", Status: "paid", PaidOn: tc.month + "-23", Paid: cents, Limit: cents})
			}
			augPeriod = plan.Period
		} else {
			plan.Period, plan.Previous = augPeriod, previous
			plan.Lines = []tax.PlanLine{{ID: next(), Revision: next(), Assignment: j1, Payer: authority, Cents: 200000}}
		}
		if measure && i == 1 {
			plan.Lines[1].Cents = 300000
			for range 10 {
				plan.Lines = append(plan.Lines, tax.PlanLine{ID: next(), Revision: next(), Assignment: j2, Payer: next(), Cents: 50000})
			}
		}
		s.Plan = func(_ context.Context, id, revision string) (tax.Plan, error) {
			if id != plan.ID || revision != plan.Revision {
				return tax.Plan{}, errors.New("wrong plan")
			}
			return plan, nil
		}
		s.Contributions = func(context.Context, tax.Plan) (taxdb.ContributionBasis, error) { return proof, nil }
		input := tax.EvaluateRequest{Proposal: plan.ID, Revision: plan.Revision, Ledger: origin.Ledger, OpeningRevision: origin.Revision, ExpectedVersion: v}
		if race == "filing-prefix" {
			registration, identity327 = adoption.correctFiling(i, registration, identity327)
			if i == 2 {
				adoption.checkPrefix(origin, adopted)
				return
			}
			adopted = append(adopted, registration.Revision, identity327.Revision)
		}
		if positive {
			if i == 1 {
				adoption.declare(source, person, registration.Scope)
			}
			previous = adoption.round(i, plan, input)
			if i == 2 {
				return
			}
			continue
		}
		var ref tax.AssessmentRef
		assess := func(key string) error {
			return app(func(ctx context.Context) error {
				a, e := s.Assess(ctx, subject, "test", key, input)
				if e == nil {
					ref = a
				}
				return e
			})
		}
		if i == 0 && sample == nil {
			must(t, admin(func(ctx context.Context) error {
				if e := dbtx.Lock(ctx, "tax/deductions/"+h.instance+"/"+person); e != nil {
					return e
				}
				tx, _ := dbtx.Require(ctx)
				_, e := tx.Exec(ctx, `INSERT INTO tax.deduction_evidence(instance_id,proof_id,revision,person_id,category,item,beneficiary,period,share_bps,ceiling,enjoyed,verified,issued_at)
 SELECT $1,proof,'1',$2,'additional','elderCare','PARENT','[2025-06-01,2025-07-01)',10000,300000,0,true,issued
 FROM (VALUES ('JUNE','2025-06-28 08:00+08'::timestamptz),('JUNE2','2025-06-29 08:00+08'),('LATE','2025-07-25 16:00+00')) v(proof,issued)`, h.instance, person)
				return e
			}))
			rollback := errors.New("discard opening branch")
			for _, already := range []int64{0, 100000, 300000, -1} {
				checkOpening := !transfer && !legacy && !measure && crossYear == "" && race == ""
				branch := app
				if checkOpening && (already == 0 || already == 100000) {
					branch = adoption.tracedOpening
				}
				err := branch(func(ctx context.Context) error {
					d := &tax.Deduction{Category: "additional", Item: "elderCare", Beneficiary: "PARENT", Proof: "JUNE", Revision: "1", Share: 10000, Amount: taxValue(int64(300000))}
					if already < 0 {
						d.Proof = "LATE"
					}
					v := tax.SourceValue{Authority: authority, Scope: registration.Scope, Person: person, Period: f.Period{From: "2025-06-01", Until: "2025-07-01"}, Deduction: d}
					dec, e := s.Maintain(ctx, permit, subject, next(), "deduction", tax.SourceCommand{Action: "create", SourceValue: v})
					if e != nil {
						return e
					}
					if already < 0 {
						_, e = s.Assess(ctx, subject, "test", next(), input)
						expectConflict(e)
						return rollback
					}
					m := *opening
					m.Origin = "TAX06-CORRECTED"
					m.Months = append([]tax.OpeningMonth(nil), opening.Months...)
					if already > 0 {
						m.Months[5].Additional = taxValue(already)
						m.Months[5].Uses = []tax.DeductionUse{{Revision: dec.Revision, Share: 10000, Amount: already}}
					}
					prev := origin.SourceValue
					prev.Opening = &m
					revised, e := s.Maintain(ctx, permit, subject, next(), "opening", tax.SourceCommand{Action: "correct", Expected: origin.Revision, ID: origin.ID, SourceValue: prev})
					if e != nil {
						return e
					}
					changed := input
					changed.OpeningRevision = revised.Revision
					if checkOpening && already == 0 {
						adoption.zeroOpening(ctx, revised, dec.Revision)
					}
					checkJune := checkOpening && already == 100000
					if checkJune {
						adoption.missingOpening(ctx, revised, false)
						adoption.checkOpeningUse(ctx, revised, prev, dec, v, changed)
					}
					ref, e := s.Assess(ctx, subject, "test", next(), changed)
					if e != nil {
						return e
					}
					tx, _ := dbtx.Require(ctx)
					var added int64
					if e = tx.QueryRow(ctx, "SELECT coalesce(sum(cents),0) FROM tax.deduction_use WHERE instance_id=$1 AND assessment_revision=$2", h.instance, ref.ID).Scan(&added); e != nil {
						return e
					}
					if added != 300000-already || ref.Tax != 31350 {
						return fmt.Errorf("opening benefit already %d, added %d, tax %d", already, added, ref.Tax)
					}
					t.Log("opening benefit", ref.ID, already, added, ref.Tax)
					if transfer && already == 300000 {
						checkOtherWithholding327(t, ctx, &s, person, period)
					}
					if already > 0 {
						d.Proof = "JUNE2"
						_, e = s.Maintain(ctx, permit, subject, next(), "deduction", tax.SourceCommand{Action: "correct", ID: dec.ID, Expected: dec.Revision, SourceValue: v})
						if e != nil {
							return e
						}
						_, e = s.Assess(ctx, subject, "test", next(), changed)
						expectConflict(e)
						if checkJune {
							adoption.missingOpening(ctx, revised, true)
						}
						prior, e := s.LedgerAt(ctx, origin.Ledger, 0)
						if e != nil {
							return e
						}
						if prior.Status != "invalid" || prior.Version != 1 || prior.Withheld != 26100 || prior.Additional != already {
							return fmt.Errorf("invalid opening lost original %+v", prior)
						}
					}
					return rollback
				})
				if !errors.Is(err, rollback) {
					t.Fatal(err)
				}
				ledger(1, 26100, "confirmed")
			}
		}
		if i > 0 && !transfer && !legacy && sample == nil && !measure {
			// Use the actual preceding confirmation for the right period. Do not
			// infer the July result from rejection of a backdated August proposal.
			original, basis := plan, proof
			month, term, bearer, base, withheld, prior := "2025-07", previousPeriod, j1, int64(2415000), int64(6000), int64(66450)
			if i == 2 {
				month, term, bearer, base, withheld, prior = "2025-08", plan.Period, j2, 3760000, 17200, 106800
			}
			plan = tax.Plan{ID: next(), Revision: next(), Period: term, Month: month, Person: person, Authority: authority, Assignment: bearer, Assignments: []string{j1, j2}, PlannedDate: month + "-29", Order: 1, Previous: previous, ContributionRevision: next(), Lines: []tax.PlanLine{{ID: next(), Revision: next(), Assignment: bearer, Payer: authority, Cents: 200000}}}
			proof = taxdb.ContributionBasis{Revision: plan.ContributionRevision, Expected: []string{}}
			other := input
			other.Proposal, other.Revision = plan.ID, plan.Revision
			rollback := errors.New("discard separate timing and job comparison")
			e := app(func(ctx context.Context) error {
				a, e := s.Assess(ctx, subject, "test", next(), other)
				if e != nil {
					return e
				}
				tx, _ := dbtx.Require(ctx)
				var actual int64
				if e = tx.QueryRow(ctx, "SELECT taxable FROM tax.regular_assessment WHERE instance_id=$1 AND revision=$2", h.instance, a.ID).Scan(&actual); e != nil {
					return e
				}
				if actual != base || a.Tax != withheld || a.Assignment != bearer || a.Version != v {
					return fmt.Errorf("追加时序或承担任职不符 %s %d %+v", month, actual, a)
				}
				t.Log("原主体按时追加，办理日、是否换岗、应税、预扣", plan.PlannedDate, bearer == j2, actual, a.Tax)
				return rollback
			})
			if !errors.Is(e, rollback) {
				t.Fatal("追加对照", month, e)
			}
			ledger(v, prior, "confirmed")
			if splitDeclarations && i == 1 {
				// This exact plan, period, predecessor and contribution
				// evidence just succeeded against the July ledger.
				julyPlan, julyProof = plan, proof
			}
			plan.PlannedDate = month + "-25"
			e = app(func(ctx context.Context) error {
				_, e := s.Assess(ctx, subject, "test", next(), other)
				if e != nil {
					return e
				}
				return rollback
			})
			expectConflict(e)
			ledger(v, prior, "confirmed")
			plan, proof = original, basis
		}
		if i == 2 && !transfer && !legacy && sample == nil {
			// R08 is confirmed. A withdrawal from the July credit must
			// block the supplement before and after a channel enquiry.
			stop := errors.New("independent July withdrawal")
			var before [5]int
			totals := func() [5]int {
				return [5]int{h.scalar("SELECT count(*) FROM tax.regular_assessment"), h.scalar("SELECT count(*) FROM tax.command_receipt"), h.scalar("SELECT count(*) FROM tax.promise"), h.scalar("SELECT count(*) FROM tax.ledger_entry"), h.scalar("SELECT count(*) FROM tax.payment_use")}
			}
			before = totals()
			if splitDeclarations {
				currentPlan, currentProof := plan, proof
				plan, proof = julyPlan, julyProof
				late := input
				late.Proposal, late.Revision = plan.ID, plan.Revision
				if plan.Month != "2025-07" || plan.PlannedDate != "2025-07-29" || plan.Previous == "" || plan.Period == currentPlan.Period || late.ExpectedVersion != 3 || plan.Lines[0].Cents != 200000 {
					t.Fatal("倒录的七月原拟发、前件或累计账版本不符")
				}
				e := app(func(ctx context.Context) error {
					ref, e := s.Assess(ctx, subject, "test", next(), late)
					if ref.ID != "" || ref.Member != "" {
						t.Fatal("倒录返回成功件", ref.ID)
					}
					return e
				})
				var fault *f.Fault
				if !errors.As(e, &fault) || fault.Status != 409 || fault.Code != "M11_REGULAR_BASIS" || totals() != before {
					t.Fatal("八月确认后倒录七月未按时序拒绝或新增办理", e)
				}
				plan, proof = currentPlan, currentProof
				ledger(3, 106800, "confirmed")
				t.Log("八月已确认，按七月原期、前件和同一拟发倒录 2000 元，当前账版 3，拒绝且五表不增")
			}
			err := admin(func(ctx context.Context) error {
				if e := payStore.ImportLocalReversal(ctx, out07); e != nil {
					return e
				}
				for n := 0; n < 2; n++ {
					if n == 1 {
						original, err := payStore.Apply(ctx, subject, next(), pay.Source{Person: person, Period: out07.Period, Result: out07.Result}, pay.Command{Action: "query", Request: out07.Request}, func() error { return nil })
						if err != nil || original.Status != "REVIEW" {
							return fmt.Errorf("七月撤回查证 %s %v", original.Status, err)
						}
					}
					refused, e := s.Assess(ctx, subject, "test", next(), input)
					expectConflict(e)
					if refused != (tax.AssessmentRef{}) {
						return errors.New("撤回后仍交付追加评估")
					}
					tx, _ := dbtx.Require(ctx)
					var after [5]int
					if err := tx.QueryRow(ctx, "SELECT (SELECT count(*) FROM tax.regular_assessment),(SELECT count(*) FROM tax.command_receipt),(SELECT count(*) FROM tax.promise),(SELECT count(*) FROM tax.ledger_entry),(SELECT count(*) FROM tax.payment_use)").Scan(&after[0], &after[1], &after[2], &after[3], &after[4]); err != nil {
						return err
					}
					if after != before {
						return errors.New("七月撤回后仍新增八月评估或所得")
					}
				}
				return stop
			})
			if !errors.Is(err, stop) || totals() != before {
				t.Fatal("七月撤回分支", err)
			}
			t.Log("八月所得确认后撤七月，渠道查证前后均拒追加，五表无新增")
		}
		if i == 2 && !transfer {
			// Starting at the same confirmed R08, roll back each branch,
			// including its command receipts. No guessed policy or rate.
			rollback := errors.New("discard independent branch")
			branch := func(run func(context.Context) error) {
				t.Helper()
				if err := app(func(ctx context.Context) error {
					if e := run(ctx); e != nil {
						return e
					}
					return rollback
				}); !errors.Is(err, rollback) {
					t.Fatal(err)
				}
				ledger(3, 106800, "confirmed")
			}
			if !legacy && !measure && crossYear == "" && sample == nil && race == "" {
				checkFilingCorrections327(h, &s, permit, subject, registration, identity327, origin, input, &sourceJ2)
				ledger(3, 106800, "confirmed")
			}
			for _, edge := range []struct{ gross, tax, base, rate, quick int64 }{
				{40000, 1200, 3600000, 300, 0}, {40100, 1210, 3600100, 1000, 252000},
			} {
				plan.Lines[0].Cents = edge.gross
				branch(func(ctx context.Context) error {
					a, e := s.Assess(ctx, subject, "test", next(), input)
					if e != nil {
						return e
					}
					tx, _ := dbtx.Require(ctx)
					var base, rate, quick int64
					if e = tx.QueryRow(ctx, "SELECT taxable,rate_bps,quick FROM tax.regular_assessment WHERE instance_id=$1 AND revision=$2", h.instance, a.ID).Scan(&base, &rate, &quick); e != nil {
						return e
					}
					if a.Tax != edge.tax || base != edge.base || rate != edge.rate || quick != edge.quick {
						return fmt.Errorf("bracket %s %d %d %d %d", a.ID, a.Tax, base, rate, quick)
					}
					t.Log("bracket", a.ID, a.Tax, base, rate, quick)
					return nil
				})
			}
			plan.Lines[0].Cents = 200000
			plan.PlannedDate = "2025-07-29"
			expectConflict(assess(next()))
			plan.PlannedDate = tc.day
			declare := func(ctx context.Context, d tax.Deduction) error {
				v := tax.SourceValue{Person: person, Authority: authority, Scope: registration.Scope, Period: f.Period{From: "2025-07-01", Until: "2025-08-01"}, Deduction: &d}
				_, e := s.Maintain(ctx, permit, subject, next(), "deduction", tax.SourceCommand{Action: "create", SourceValue: v})
				return e
			}
			deduction := tax.Deduction{Category: "additional", Item: "elderCare", Beneficiary: "PARENT", Proof: "ELDER-07", Revision: "1", Share: 10000, Amount: taxValue(int64(300000))}
			expectConflict(app(func(ctx context.Context) error { return declare(ctx, deduction) }))
			must(t, admin(func(ctx context.Context) error {
				if e := dbtx.Lock(ctx, "tax/deductions/"+h.instance+"/"+person); e != nil {
					return e
				}
				tx, _ := dbtx.Require(ctx)
				_, e := tx.Exec(ctx, `INSERT INTO tax.deduction_evidence(instance_id,proof_id,revision,person_id,category,item,beneficiary,period,share_bps,ceiling,enjoyed,verified,issued_at)
 SELECT $1,proof,rev,$2,'additional','elderCare','PARENT','[2025-07-01,2025-08-01)',10000,300000,used,verified,'2025-08-28 11:00:00+08'
 FROM (VALUES ('ELDER-07','1',0,true),('USED','1',1,true),('PENDING','1',0,false),('OLD','1',0,true),('OLD','2',0,true)) v(proof,rev,used,verified)`, h.instance, person)
				return e
			}))
			for _, mode := range []string{"USED", "PENDING", "OLD", "beneficiary", "share", "over", "project"} {
				d := deduction
				switch mode {
				case "beneficiary":
					d.Beneficiary = "OTHER"
				case "share":
					d.Share--
				case "over":
					d.Amount = taxValue(int64(300001))
				case "project":
					d.Item = "majorMedical "
				default:
					d.Proof = mode
				}
				expectConflict(app(func(ctx context.Context) error { return declare(ctx, d) }))
			}
			branch(func(ctx context.Context) error {
				if e := declare(ctx, deduction); e != nil {
					return e
				}
				if e := s.CheckAdoption(ctx, augResult); e != nil {
					return e
				}
				a, e := s.Assess(ctx, subject, "test", next(), input)
				if e != nil {
					return e
				}
				tx, _ := dbtx.Require(ctx)
				var base, total, added, difference int64
				if e = tx.QueryRow(ctx, "SELECT taxable,theoretical,additional,difference FROM tax.regular_assessment WHERE instance_id=$1 AND revision=$2", h.instance, a.ID).Scan(&base, &total, &added, &difference); e != nil {
					return e
				}
				if a.Tax != 0 || base != 3460000 || total != 103800 || added != 300000 || difference != -3000 {
					return fmt.Errorf("supplement %s %d %d %d %d %d", a.ID, a.Tax, base, total, added, difference)
				}
				t.Log("supplement", a.ID, a.Tax, base, total, added, difference)
				if e = declare(ctx, deduction); e != nil {
					return e
				}
				_, e = s.Assess(ctx, subject, "test", next(), input)
				expectConflict(e)
				return nil
			})
		}
		// The ledger and amounts are identical. Only the explicitly selected
		// opening changes in a separate committed transaction.
		if v == 1 && sample == nil {
			readSelection := func() tax.LedgerView {
				t.Helper()
				var view tax.LedgerView
				must(t, app(func(ctx context.Context) error {
					var err error
					view, err = s.LedgerAt(ctx, origin.Ledger, 0)
					return err
				}))
				if view.Opening != origin.Revision || view.Version != 1 || view.Withheld != tc.prior {
					t.Fatal("unexpected opening", view)
				}
				return view
			}
			replace := func(label string) {
				t.Helper()
				data := origin.SourceValue
				copyOpening := *opening
				if i == 1 {
					copyOpening = tax.Opening{NoPrior: true, Months: []tax.OpeningMonth{}}
				}
				copyOpening.Origin = tc.name + "-" + label
				data.Opening = &copyOpening
				cmd := tax.SourceCommand{Action: "correct", Expected: origin.Revision, ID: origin.ID, SourceValue: data}
				request := next()
				must(t, app(func(ctx context.Context) error {
					row, err := s.Maintain(ctx, permit, subject, request, "opening", cmd)
					if err != nil {
						return err
					}
					if row.Ledger != origin.Ledger || row.Revision == origin.Revision || row.Previous != origin.Revision {
						return errors.New("opening identity")
					}
					origin = row
					return nil
				}))
				t.Log(tc.name, label, request, origin.Ledger, origin.Revision)
			}
			counts := func() [5]int {
				return [5]int{h.scalar("SELECT count(*) FROM tax.assessment"), h.scalar("SELECT count(*) FROM tax.regular_assessment"), h.scalar("SELECT count(*) FROM tax.command_receipt"), h.scalar("SELECT count(*) FROM tax.promise"), h.scalar("SELECT count(*) FROM tax.ledger_entry")}
			}
			selected := readSelection()
			if i == 0 && !transfer && !legacy && !measure && crossYear == "" && race == "" {
				checkOpeningRange327(h, &s, permit, subject, origin, 1)
				checkOpeningRange327(h, &s, permit, subject, origin, 2)
			}
			t.Log(tc.name, "O1", selected.ID, selected.Opening)
			replace("O2")
			before := counts()
			rejected := next()
			expectConflict(assess(rejected))
			if counts() != before {
				t.Fatal("unselected opening accepted")
			}
			input.OpeningRevision = readSelection().Opening
			accepted := next()
			must(t, assess(accepted))
			o2 := ref
			if o2.Tax != tc.tax {
				t.Fatal("changed tax after reselection")
			}
			t.Log(tc.name, "rejected", rejected, "reselected", accepted, o2.ID, o2.Member)
			replace("O3")
			if i == 0 && !transfer && !legacy && !measure && crossYear == "" && race == "" {
				if probe != nil {
					probe(h, &s, permit, subject, origin)
					return
				}
				checkOpeningRange327(h, &s, permit, subject, origin, 3)
			}
			before = counts()
			must(t, assess(accepted))
			if ref != o2 {
				t.Fatal("lost original assessment")
			}
			input.OpeningRevision = readSelection().Opening
			expectConflict(assess(accepted))
			stale := tax.CommitRequest{AssessmentRef: o2, Result: next(), Previous: plan.Previous, Person: person, Period: plan.Period, Gross: tc.gross, Personal: tc.personal, Net: tc.net, Transfers: []tax.NetTransfer{{Assignment: j1, Payer: authority, Cents: 1004650}, {Assignment: j2, Payer: authority, Cents: 800000}}}
			expectConflict(app(func(ctx context.Context) error { _, err := s.PayrollAssessment(ctx, o2.ID, true); return err }))
			expectConflict(app(func(ctx context.Context) error { _, err := s.Commit(ctx, stale); return err }))
			if counts() != before {
				t.Fatal("stale assessment changed originals")
			}
			if i == 0 {
				t1 = origin
			}
		}
		key := next()
		if i == 0 && sample == nil {
			failReceipt(func(ctx context.Context) error {
				got, e := s.Assess(ctx, subject, "test", key, input)
				if got != (tax.AssessmentRef{}) {
					t.Fatal("failed receipt exposed an assessment")
				}
				return e
			})
		}
		must(t, assess(key))
		must(t, assess(key))
		if ref.Tax != tc.tax {
			t.Fatalf("%s: %+v", tc.name, ref)
		}
		ledger(v, tc.prior, "confirmed")
		result := next()
		req := tax.CommitRequest{AssessmentRef: ref, Result: result, Previous: plan.Previous, Person: person, Period: plan.Period, Gross: tc.gross, Personal: tc.personal, Net: tc.net,
			Transfers: []tax.NetTransfer{{Assignment: j1, Payer: authority, Cents: tc.net}}}
		if i < 2 {
			req.Transfers[0].Cents = 1004650
			for _, l := range plan.Lines[1:] {
				req.Transfers = append(req.Transfers, tax.NetTransfer{Assignment: l.Assignment, Payer: l.Payer, Cents: l.Cents})
			}
		}
		if i < 2 && sample == nil {
			for _, mode := range []string{"post", "payer", "cent"} {
				bad := req
				bad.Transfers = append([]tax.NetTransfer{}, req.Transfers...)
				switch mode {
				case "post":
					bad.Transfers[1].Assignment = next()
				case "payer":
					bad.Transfers[0].Payer = next()
				case "cent":
					bad.Transfers[0].Cents--
					bad.Transfers[1].Cents++
				}
				expectConflict(app(func(ctx context.Context) error { _, e := s.Commit(ctx, bad); return e }))
			}
			ledger(v, tc.prior, "confirmed")
		}
		var committed tax.Commitment
		seal := func(ctx context.Context) error { var e error; committed, e = s.Commit(ctx, req); return e }
		injected := errors.New("injected commit rollback")
		if err := app(func(ctx context.Context) error {
			if e := seal(ctx); e != nil {
				return e
			}
			return injected
		}); !errors.Is(err, injected) {
			t.Fatal(err)
		}
		ledger(v, tc.prior, "confirmed")
		if legacy && i < 2 {
			// Write the old input digest at INSERT time only. Basis, amounts,
			// opening and present rights all remain valid in this counterexample.
			data := fmt.Sprintf(`evaluate/assessment/{"proposalId":"%s","proposalRevision":"%s","ledgerId":"%s","expectedVersion":%d}`, input.Proposal, input.Revision, input.Ledger, input.ExpectedVersion)
			digest := sha256.Sum256([]byte(data))
			h.exec(fmt.Sprintf(`CREATE FUNCTION tax.fixture_four_fields() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN NEW.digest := decode('%x','hex'); RETURN NEW; END $$;
 CREATE TRIGGER fixture_four BEFORE INSERT ON tax.assessment FOR EACH ROW EXECUTE FUNCTION tax.fixture_four_fields();
 CREATE TRIGGER fixture_four BEFORE INSERT ON tax.command_receipt FOR EACH ROW EXECUTE FUNCTION tax.fixture_four_fields()`, digest))
			oldKey := next()
			must(t, assess(oldKey))
			h.exec(`DROP TRIGGER fixture_four ON tax.assessment; DROP TRIGGER fixture_four ON tax.command_receipt; DROP FUNCTION tax.fixture_four_fields()`)
			req.AssessmentRef = ref
			must(t, app(func(ctx context.Context) error {
				got, e := s.OriginalAssessment(ctx, ref.ID)
				if e != nil {
					return e
				}
				if got != ref {
					return errors.New("legacy history changed")
				}
				_, e = s.PayrollAssessment(ctx, ref.ID, false)
				return e
			}))
			expectConflict(assess(oldKey))
			expectConflict(app(func(ctx context.Context) error { _, e := s.PayrollAssessment(ctx, ref.ID, true); return e }))
			expectConflict(app(seal))
			if h.scalar("SELECT count(*) FROM tax.promise WHERE revision=$1", ref.ID) != 0 {
				t.Fatal("adopted legacy assessment")
			}
			// Seed an independently committed old promise and its original
			// transfers, event and outbox. July must reverse. August must
			// recognize with the original payment lines, without re-assessing.
			id := next()
			must(t, admin(func(ctx context.Context) error {
				tx, _ := dbtx.Require(ctx)
				if _, e := tx.Exec(ctx, "INSERT INTO tax.promise(instance_id,id,revision,result_id) VALUES($1,$2,$3,$4)", h.instance, id, ref.ID, result); e != nil {
					return e
				}
				for _, l := range req.Transfers {
					if _, e := tx.Exec(ctx, `INSERT INTO tax.promise_payee(instance_id,commitment_id,assignment_id,payer_id,cents,line_id) VALUES($1,$2,$3,$4,$5,$6)`, h.instance, id, l.Assignment, l.Payer, l.Cents, next()); e != nil {
						return e
					}
				}
				if _, e := tx.Exec(ctx, `INSERT INTO tax.commitment(instance_id,person_id,month,result_id,previous_result,authority_id,source_revision,amount_cents,delta_cents) VALUES($1,$2,$3,$4,nullif($5,'')::uuid,$6,$7,$8,$9)`, h.instance, person, tc.month+"-01", result, req.Previous, authority, ref.ID, ref.MonthTax, ref.Tax); e != nil {
					return e
				}
				_, e := tx.Exec(ctx, "INSERT INTO tax.settlement_outbox(instance_id,result_id,source_revision) VALUES($1,$2,$3)", h.instance, result, ref.ID)
				return e
			}))
			must(t, app(func(ctx context.Context) error { var e error; committed, e = s.OriginalCommitment(ctx, id); return e }))
			t.Log("legacy", oldKey, ref.ID, result, id)
		} else {
			must(t, app(seal))
		}
		if sample != nil {
			*sample = appliedTarget327{result, plan, proof.Proofs}
			return
		}
		ledger(v, tc.prior, "pending")
		if splitDeclarations && i < 2 {
			checkPendingRead327(h, &s, result, i+1)
		}
		if measure || !transfer && !legacy && crossYear == "" && i == 2 {
			measurePromise327(h, req, committed, tc.day, authority)
		}
		expectConflict(assess(next()))
		if i != 1 {
			reversed, successor := result, next()
			release := func(ctx context.Context) error { return s.Reverse(ctx, reversed, successor) }
			if err := app(func(ctx context.Context) error {
				if e := release(ctx); e != nil {
					return e
				}
				return injected
			}); !errors.Is(err, injected) {
				t.Fatal(err)
			}
			ledger(v, tc.prior, "pending")
			must(t, app(release))
			ledger(v, tc.prior, "confirmed")
			expectConflict(app(release))
			expectConflict(app(func(ctx context.Context) error { return s.CheckAdoption(ctx, reversed) }))
			released := taxdb.LocalPromiseRef{ID: committed.ID, Revision: req.ID, Result: req.Result, Person: req.Person, Period: req.Period, Authority: authority}
			expectConflict(admin(func(ctx context.Context) error { return s.CheckLocalPayment(ctx, released, tc.day, nil) }))
			expectConflict(admin(func(ctx context.Context) error {
				return s.AcceptLocalIncome(ctx, released, taxdb.IndependentIncome{Person: person, Authority: authority, Result: reversed, Event: "released", Line: "1", Revision: "1", PaymentEvent: "released", PaidOn: tc.day, Gross: tc.gross, Personal: tc.personal, Tax: tc.tax, Net: tc.net})
			}))
			if h.scalar("SELECT count(*) FROM tax.income_evidence WHERE result_id=$1", reversed) != 0 {
				t.Fatal("已释放承诺产生新所得凭据")
			}
			t.Log("已释放承诺拒绝付款和所得原件", released.ID)
			must(t, app(func(ctx context.Context) error {
				id, event, e := s.SettlementEvent(ctx, successor)
				if e != nil {
					return e
				}
				var gross, amount int64
				if i == 2 {
					gross, amount = 2000000, 40350
				}
				if id == "" || event.AmountCents != amount || event.GrossCents != gross {
					return fmt.Errorf("bad release event %+v", event)
				}
				t.Log(tc.name, "release", reversed, successor, id, gross, amount)
				return nil
			}))
			expectConflict(assess(next()))
			plan.Previous = successor
			plan.ID, plan.Revision = next(), next()
			input.Proposal, input.Revision = plan.ID, plan.Revision
			must(t, assess(next()))
			if ref.Tax != tc.tax {
				t.Fatal(ref)
			}
			result = next()
			req.AssessmentRef, req.Result, req.Previous = ref, result, successor
			must(t, app(seal))
			ledger(v, tc.prior, "pending")
		}
		active := taxdb.LocalPromiseRef{ID: committed.ID, Revision: req.ID, Result: req.Result, Person: req.Person, Period: req.Period, Authority: authority}
		if i == 0 {
			july = active
		}
		if transfer && i == 1 {
			before := h.scalar("SELECT count(*) FROM tax.income_evidence")
			must(t, admin(func(ctx context.Context) error { return s.CheckLocalPayment(ctx, active, tc.day, nil) }))
			must(t, admin(func(ctx context.Context) error { return s.CheckLocalPayment(ctx, july, "2025-07-25", nil) }))
			for _, replace := range []func(*taxdb.LocalPromiseRef){
				func(r *taxdb.LocalPromiseRef) { r.ID = july.ID }, func(r *taxdb.LocalPromiseRef) { r.Revision = july.Revision },
				func(r *taxdb.LocalPromiseRef) { r.Result = july.Result }, func(r *taxdb.LocalPromiseRef) { r.Authority = july.Authority },
				func(r *taxdb.LocalPromiseRef) { r.Period = july.Period },
			} {
				bad := active
				replace(&bad)
				expectConflict(admin(func(ctx context.Context) error { return s.CheckLocalPayment(ctx, bad, tc.day, nil) }))
			}
			if before != h.scalar("SELECT count(*) FROM tax.income_evidence") {
				t.Fatal("跨账核付款产生所得凭据")
			}
			t.Log("同人同额异账，原承诺分别通过，交换承诺号、评估、结果、扣缴主体或期间全部拒绝", july.ID, active.ID)
		}
		confirmKey := next()
		var confirmation tax.Commitment
		recognize := func(ctx context.Context) error {
			var err error
			confirmation, err = s.RecognizeIncome(ctx, subject, confirmKey, committed.ID, tax.RecognitionRequest{Member: ref.Member, Expected: ref.ID})
			return err
		}
		expectConflict(app(recognize))
		src := pay.Source{Current: true, Person: person, Period: plan.Period, Result: result, Month: tc.month, Payees: []pay.Payee{{Assignment: j1, Payer: authority, Cents: 1004650}, {Assignment: j2, Payer: authority, Cents: 800000}}}
		if measure && i == 1 {
			src.Payees = nil
			for _, tr := range req.Transfers {
				src.Payees = append(src.Payees, pay.Payee{Assignment: tr.Assignment, Payer: tr.Payer, Cents: tr.Cents})
			}
		}
		if i == 2 {
			src.Payees[0].Cents = 1004650 + tc.net
		}
		execute := func(in pay.Command) pay.Attempt {
			var a pay.Attempt
			must(t, app(func(ctx context.Context) error {
				var e error
				a, e = payStore.Apply(ctx, subject, next(), src, in, func() error { return nil })
				return e
			}))
			return a
		}
		original := execute(pay.Command{Action: "prepare"})
		expectConflict(app(func(ctx context.Context) error { return s.Reverse(ctx, result, next()) }))
		if i == 2 {
			ledger(v, tc.prior, "pending")
			must(t, app(func(ctx context.Context) error {
				old, err := s.LedgerAt(ctx, origin.Ledger, v)
				if err != nil {
					return err
				}
				if old.Status != "confirmed" {
					return fmt.Errorf("historical sequence changed to %s", old.Status)
				}
				e, err := payStore.PaymentEvidence(ctx, person, plan.Period, previous)
				if err != nil {
					return err
				}
				if !e.Complete {
					return errors.New("pending supplement contaminated paid predecessor")
				}
				return nil
			}))
		}
		if len(original.Lines) != len(req.Transfers) {
			t.Fatal(original)
		}
		event := paydb.LocalCredit{Person: person, Period: plan.Period, Result: result, Request: original.ID, Event: "C-" + tc.name, Revision: "1", PaidOn: tc.day}
		for j, tr := range req.Transfers {
			event.Lines = append(event.Lines, pay.CreditLine{Line: original.Lines[j].ID, Assignment: tr.Assignment, Payer: tr.Payer, Reference: tc.name + "-J" + strconv.Itoa(j+1), Cents: tr.Cents})
		}
		must(t, admin(func(ctx context.Context) error { return payStore.ImportLocalCredit(ctx, event) }))
		taxRecord := taxdb.IndependentIncome{Person: person, Authority: authority, Result: result, Event: "T-" + tc.name, Line: "1", Revision: "1", PaymentEvent: event.Event, PaidOn: tc.day, Gross: tc.gross, Personal: tc.personal, Tax: tc.tax, Net: tc.net}
		late := measure || !transfer && !legacy && crossYear == "" && i == 2
		if !late {
			must(t, admin(func(ctx context.Context) error { return s.ImportIndependentIncome(ctx, taxRecord) }))
		}
		for _, line := range event.Lines {
			expectConflict(app(recognize))
			execute(pay.Command{Action: "credit", Request: original.ID, Line: line.Line, Reference: line.Reference, Amount: fmt.Sprintf("%d.%02d", line.Cents/100, line.Cents%100)})
		}
		if race != "" {
			// The credit is complete and the independent proof exists.
			// A channel reversal can race recognition at the payment lock.
			x := &payrollCase{t: t, f: h}
			before := h.scalar("SELECT count(*) FROM tax.command_receipt")
			l := event.Lines[0]
			reversal := paydb.LocalReversal{Result: result, Revision: event.Revision, PaidOn: event.PaidOn, Person: person, Period: plan.Period, Request: original.ID, Event: event.Event, Line: l.Line, Reference: l.Reference, Reversal: "REV-INCOME", ReversedOn: tc.day, Cents: 1}
			var firstErr, secondErr error
			accept := func() { firstErr = app(recognize) }
			reverse := func() {
				secondErr = admin(func(ctx context.Context) error { return payStore.ImportLocalReversal(ctx, reversal) })
			}
			lock := "payment/" + h.instance + "/" + person + "/" + plan.Period
			want := 0
			if race == "recognize" {
				x.contend327("tax.command_receipt", accept, reverse, lock)
				must(t, firstErr)
				expected := confirmation
				if !f.ValidID(expected.Recognition) {
					t.Fatal("先确认丢失所得号")
				}
				must(t, app(recognize))
				if confirmation != expected {
					t.Fatal("已确认原号重送发生变化")
				}
				want = 1
			} else {
				x.contend327("payment.local_reversal", reverse, accept, lock)
				expectConflict(firstErr)
				expectConflict(app(recognize))
				if confirmation != (tax.Commitment{}) {
					t.Fatal("撤回后仍交付所得")
				}
			}
			must(t, secondErr)
			if h.scalar("SELECT count(*) FROM tax.command_receipt") != before+want ||
				h.scalar("SELECT count(*) FROM tax.ledger_entry WHERE commitment_id=$1", committed.ID) != want ||
				h.scalar("SELECT count(*) FROM tax.payment_use") != len(event.Lines)*want ||
				h.scalar("SELECT count(*) FROM payment.local_reversal WHERE attempt_id=$1", original.ID) != 1 {
				t.Fatal("撤回与确认交错遗留重复记录", race)
			}
			err := app(func(ctx context.Context) error { return s.CheckAdoption(ctx, result) })
			if !tax.IsAdoptionChanged(err) {
				t.Fatal("撤回后原采用仍正常", race, err)
			}
			t.Log("所得确认与实付撤回等同一人期锁，先行、所得记录数、付款占用行", race, want, want*len(event.Lines))
			return
		}
		if late {
			// Before acceptance, a real reversal takes precedence. Roll this
			// isolated branch back so the very same proof can then win.
			originalRef := taxdb.LocalPromiseRef{ID: committed.ID, Revision: req.ID, Result: req.Result, Person: req.Person, Period: req.Period, Authority: authority}
			receipt := func(ctx context.Context) error { return s.AcceptLocalIncome(ctx, originalRef, taxRecord) }
			reverse := func(ctx context.Context) error {
				if err := s.CheckLocalPayment(ctx, originalRef, event.PaidOn, nil); err != nil {
					return err
				}
				l := event.Lines[0]
				return payStore.ImportLocalReversal(ctx, paydb.LocalReversal{Result: result, Revision: event.Revision, PaidOn: event.PaidOn, Person: person, Period: plan.Period, Request: original.ID, Event: event.Event, Line: l.Line, Reference: l.Reference, Reversal: "REV-FIRST", ReversedOn: tc.day, Cents: 1})
			}
			if err := admin(func(ctx context.Context) error {
				if err := reverse(ctx); err != nil {
					return err
				}
				expectConflict(receipt(ctx))
				return injected
			}); !errors.Is(err, injected) {
				t.Fatal(err)
			}
			measureReceipt327(h, req, committed, taxRecord)
			if measure && i == 1 {
				var first, second error
				x := &payrollCase{f: h, t: t}
				x.contend327("payment.local_reversal", func() { first = admin(reverse) }, func() { second = admin(receipt) }, "tax/source/"+h.instance+"/"+authority)
				must(t, first)
				must(t, second)
				expectConflict(app(recognize))
				if h.scalar("SELECT count(*) FROM tax.income_evidence WHERE result_id=$1", result) != 1 || h.scalar("SELECT count(*) FROM payment.local_reversal WHERE attempt_id=$1", original.ID) != 1 {
					t.Fatal("实付撤回后原件重送不唯一")
				}
				t.Log("撤回先行拒收新件，原件先行后撤回只回原件，拒绝新增所得", original.ID)
				return
			}
		}
		must(t, app(func(ctx context.Context) error { return s.CheckAdoption(ctx, result) }))
		if err := admin(func(ctx context.Context) error {
			l := event.Lines[0]
			if e := payStore.ImportLocalReversal(ctx, paydb.LocalReversal{Result: event.Result, Revision: event.Revision, PaidOn: event.PaidOn, Person: person, Period: plan.Period, Request: original.ID, Event: event.Event, Line: l.Line, Reference: l.Reference, Reversal: "REV-PENDING", ReversedOn: tc.day, Cents: 1}); e != nil {
				return e
			}
			expectConflict(s.CheckAdoption(ctx, result))
			return injected
		}); !errors.Is(err, injected) {
			t.Fatal(err)
		}
		if i == 1 && !transfer && !legacy && !measure && crossYear == "" && sample == nil && race == "" {
			if err := app(func(ctx context.Context) error {
				checkPendingFiling327(t, ctx, &s, permit, subject, registration, identity327, origin, result, recognize)
				if confirmation != (tax.Commitment{}) {
					t.Fatal("原承诺失效仍返回确认")
				}
				return injected
			}); !errors.Is(err, injected) {
				t.Fatal(err)
			}
		}
		// Same amounts do not prove that the original job or filing still applies.
		originalSource := sourceJ2
		sourceJ2 = next()
		expectConflict(app(recognize))
		sourceJ2 = originalSource
		change := func(ctx context.Context) error {
			v := none.SourceValue
			d := *v.Deduction
			d.Proof = "REPLACED"
			v.Deduction = &d
			_, e := s.Maintain(ctx, permit, subject, next(), "deduction", tax.SourceCommand{Action: "correct", ID: none.ID, Expected: none.Revision, SourceValue: v})
			return e
		}
		if err := app(func(ctx context.Context) error {
			if err := change(ctx); err != nil {
				return err
			}
			expectConflict(recognize(ctx))
			return injected
		}); !errors.Is(err, injected) {
			t.Fatal(err)
		}
		if err := app(func(ctx context.Context) error {
			if e := recognize(ctx); e != nil {
				return e
			}
			return injected
		}); !errors.Is(err, injected) {
			t.Fatal(err)
		}
		ledger(v, tc.prior, "pending")
		if i == 0 {
			failReceipt(recognize)
			if confirmation != (tax.Commitment{}) {
				t.Fatal("failed receipt exposed new recognition")
			}
		}
		must(t, app(recognize))
		expectConflict(app(func(ctx context.Context) error { return s.Reverse(ctx, result, next()) }))
		anchor := confirmation.Recognition
		if i == 0 {
			originalKey := confirmKey
			confirmKey = next()
			failReceipt(recognize)
			if confirmation != (tax.Commitment{}) {
				t.Fatal("failed receipt exposed original recognition")
			}
			confirmKey = originalKey
		}
		must(t, app(recognize))
		if anchor == "" || anchor != confirmation.Recognition {
			t.Fatal("changed recognition anchor")
		}
		if err := app(func(ctx context.Context) error {
			if err := change(ctx); err != nil {
				return err
			}
			expectConflict(s.CheckAdoption(ctx, result))
			return injected
		}); !errors.Is(err, injected) {
			t.Fatal(err)
		}
		var stamp time.Time
		must(t, h.admin.QueryRow(h.ctx, "SELECT recorded_at FROM tax.ledger_entry WHERE instance_id=$1 AND id=$2", h.instance, anchor).Scan(&stamp))
		expense := int64(500000)
		if i == 2 {
			expense = 0
		}
		sum := tax.LedgerAmounts{Income: []int64{6800000, 8800000, 9000000}[i], Expenses: []int64{3500000, 4000000, 4000000}[i], Special: []int64{1085000, 1240000, 1240000}[i], Withheld: tc.after}
		if transfer && i > 0 {
			sum.Income = []int64{0, 2000000, 2200000}[i]
			sum.Special = 155000
			sum.Expenses = 500000
		}
		entries = append(entries, tax.LedgerEntry{Sequence: v + 1, Recognition: anchor, Commitment: committed.ID, Assessment: ref.ID, Date: tc.day, Order: 1, RecordedAt: stamp.UTC().Format(time.RFC3339Nano),
			Current: tax.LedgerAmounts{Income: tc.gross, Expenses: expense, Special: tc.personal, Withheld: tc.tax}, Cumulative: sum})
		ledger(v+1, tc.after, "confirmed")
		if late || transfer {
			must(t, admin(func(ctx context.Context) error { return s.AcceptLocalIncome(ctx, active, taxRecord) }))
			bad := taxRecord
			bad.Revision += "B"
			expectConflict(admin(func(ctx context.Context) error { return s.AcceptLocalIncome(ctx, active, bad) }))
			if h.scalar("SELECT count(*) FROM tax.income_evidence WHERE result_id=$1", result) != 1 {
				t.Fatal("所得确认后原件重送不唯一")
			}
			t.Log("已确认所得原件同载可查、异载拒绝", committed.ID)
		}
		must(t, app(func(ctx context.Context) error {
			for j := 0; j <= len(entries); j++ {
				history, e := s.LedgerAt(ctx, origin.Ledger, int64(j+1))
				if e != nil {
					return e
				}
				if history.Entries == nil || !slices.Equal(history.Entries, entries[:j]) || history.OpeningTotals != openingTotals || history.Version != int64(j+1) || history.Status != "confirmed" || j == 0 && history.LastDate != "" {
					return fmt.Errorf("wrong prefix %d: %+v", j+1, history)
				}
			}
			return nil
		}))
		t.Log(tc.name, origin.Ledger, plan.ID, ref.ID, result, committed.ID, original.ID, anchor)
		if i == 0 {
			out07 = paydb.LocalReversal{Result: event.Result, Revision: event.Revision, PaidOn: event.PaidOn, Person: person, Period: plan.Period, Request: original.ID, Event: event.Event, Line: event.Lines[0].Line, Reference: event.Lines[0].Reference, Reversal: "REV-07", ReversedOn: "2025-08-30", Cents: 1}
		}
		if i == 2 {
			out08a = paydb.LocalReversal{Result: event.Result, Revision: event.Revision, PaidOn: event.PaidOn, Person: person, Period: plan.Period, Request: original.ID, Event: event.Event, Line: event.Lines[0].Line, Reference: event.Lines[0].Reference, Reversal: "REV-08A", ReversedOn: "2025-08-30", Cents: 1}
		}
		if i == 1 {
			augResult = result
		}
		previous = result
		must(t, app(func(ctx context.Context) error {
			actual, e := payStore.PaymentEvidence(ctx, person, plan.Period, result)
			if e != nil {
				return e
			}
			var amount int64
			for _, line := range actual.Lines {
				amount += line.Cents
			}
			if !actual.Complete || actual.PaidOn != tc.day || actual.Request != original.ID || amount != tc.net {
				return fmt.Errorf("payment %s: %+v", tc.name, actual)
			}
			netSum += amount
			return nil
		}))
	}
	if transfer {
		if netSum != 3803300 || netSum-3792100 != 11200 {
			t.Fatal("T2 net difference", netSum)
		}
		ledger(3, 46350, "confirmed")
		must(t, app(func(ctx context.Context) error {
			for _, want := range []struct {
				ledger                  string
				version, base, withheld int64
			}{{origin.Ledger, 3, 1545000, 46350}, {t1.Ledger, 2, 2215000, 66450}} {
				view, e := s.LedgerAt(ctx, want.ledger, 0)
				if e != nil {
					return e
				}
				if view.Status != "confirmed" || view.Version != want.version || view.Withheld != want.withheld || view.Income-view.Expenses-view.Special-view.Additional != want.base {
					return fmt.Errorf("transferred ledger %+v", view)
				}
				t.Log("independent ledger", view.ID, view.Scope, view.Version, want.base, view.Withheld)
			}
			return nil
		}))
		must(t, admin(func(ctx context.Context) error { return payStore.ImportLocalReversal(ctx, out07) }))
		ledger(3, 46350, "confirmed")
		must(t, app(func(ctx context.Context) error { return s.CheckAdoption(ctx, previous) }))
		return
	}
	if netSum != 3792100 {
		t.Fatal(netSum)
	}
	for _, test := range []struct {
		from, to string
		through  int64
	}{
		{"SELECT lower(period)::text,coalesce(upper(period)::text,'') FROM tax.source_record", "SELECT (lower(period)-1)::text,coalesce(upper(period)::text,'') FROM tax.source_record", 2},
		{"SELECT lower(period)::text,coalesce(upper(period)::text,'') FROM tax.source_record", "SELECT lower(period)::text,coalesce(upper(period)+1,lower(period)+90)::text FROM tax.source_record", 2},
		{"m.additional<>coalesce(u.used", "m.additional+1<>coalesce(u.used", 1},
	} {
		must(t, app(func(ctx context.Context) error {
			tx, e := dbtx.Require(ctx)
			if e != nil {
				return e
			}
			probe := &missingTaxEvidence{Tx: tx, before: test.from, after: test.to}
			view, e := s.LedgerAt(dbtx.With(ctx, probe), origin.Ledger, test.through)
			if probe.hits == 0 || e == nil || tax.IsAdoptionChanged(e) || !reflect.DeepEqual(view, tax.LedgerView{}) {
				return fmt.Errorf("incomplete evidence %s was accepted: %v hits=%d %+v", test.to, e, probe.hits, view)
			}
			return nil
		}))
	}
	ledger(4, 124000, "confirmed")
	// A changed job in this very row cannot mask a principal outage either.
	must(t, app(func(ctx context.Context) error {
		original, job, employment := s.Principal, sourceJ2, s.Employment
		defer func() { s.Principal, sourceJ2, s.Employment = original, job, employment }()
		// A real purpose resolver rejects an obsolete expected version
		// before returning the new spans. Historical reads must compare the
		// two complete spans instead of treating that conflict as absence.
		replacement := next()
		s.Principal = func(ctx context.Context, id string, period f.Period, expected string) ([]tax.PrincipalUse, error) {
			if expected != "" {
				return nil, f.Fail(409, "M02_PURPOSE_UNAVAILABLE", "用途版已改变")
			}
			got, e := original(ctx, id, period, "")
			got = slices.Clone(got)
			for i := range got {
				got[i].PurposeVersion = replacement
			}
			return got, e
		}
		oldLedger, e := s.LedgerAt(ctx, origin.Ledger, 2)
		if e != nil || oldLedger.Status != "invalid" || !slices.Equal(oldLedger.Entries, entries[:1]) {
			return fmt.Errorf("replaced purpose %v %+v", e, oldLedger)
		}
		sourceJ2 = next()
		outage := errors.New("principal did not return")
		s.Principal = func(context.Context, string, f.Period, string) ([]tax.PrincipalUse, error) { return nil, outage }
		view, e := s.LedgerAt(ctx, origin.Ledger, 2)
		if !errors.Is(e, outage) || !reflect.DeepEqual(view, tax.LedgerView{}) {
			return fmt.Errorf("job change masked outage %v %+v", e, view)
		}
		s.Principal = original
		for i := 0; i < 2; i++ {
			if i == 1 {
				s.Employment = func(context.Context, string, string, f.Period) ([]tax.SourceSlice, error) {
					return nil, taxdb.NoEmployment()
				}
			}
			view, e = s.LedgerAt(ctx, origin.Ledger, 2)
			if e != nil || view.Status != "invalid" || !slices.Equal(view.Entries, entries[:1]) {
				return fmt.Errorf("missing historic original %d %+v %v", i, view, e)
			}
		}
		return nil
	}))
	// Known changes cannot mask a later source failure.
	must(t, app(func(ctx context.Context) error {
		originalCheck := s.CheckSources
		defer func() { s.CheckSources = originalCheck }()
		for _, failure := range []error{f.Fail(409, "M11_ADOPTION_CHANGED", "合成同名码"), errors.Join(tax.AdoptionChanged(), errors.New("第二原因")), f.Fail(409, "OTHER_CONFLICT", "合成未知冲突"), errors.New("source dependency unavailable"), nil} {
			count := 0
			s.CheckSources = func(context.Context, string, bool) error {
				count++
				if count == 1 {
					return tax.AdoptionChanged()
				}
				return failure
			}
			short, e := s.LedgerAt(ctx, origin.Ledger, 2)
			if e != nil || short.Status != "invalid" || count != 1 || !slices.Equal(short.Entries, entries[:1]) {
				return fmt.Errorf("invalid first row %+v %v", short, e)
			}
			count = 0
			full, e := s.LedgerAt(ctx, origin.Ledger, 0)
			if failure != nil {
				if !errors.Is(e, failure) || count != 2 || !reflect.DeepEqual(full, tax.LedgerView{}) {
					return fmt.Errorf("mixed ledger failure %+v %v", full, e)
				}
			} else if e != nil || count != 3 || full.Status != "invalid" || !slices.Equal(full.Entries, entries) {
				return fmt.Errorf("unchecked invalid ledger %+v %v", full, e)
			}
		}
		return nil
	}))
	// Check two independent reversal branches, rolling the first one back.
	rollback := errors.New("isolated reversal")
	if err := admin(func(ctx context.Context) error {
		for stage := 0; stage < 3; stage++ {
			src := pay.Source{Person: person, Period: augPeriod, Result: previous}
			switch stage {
			case 1:
				if e := payStore.ImportLocalReversal(ctx, out08a); e != nil {
					return e
				}
				src.Result = augResult
				_, e := payStore.Apply(ctx, subject, next(), src, pay.Command{Action: "prepare"}, func() error { return nil })
				requirePaymentConflict(t, e)
			case 2:
				attempt, e := payStore.Apply(ctx, subject, next(), src, pay.Command{Action: "query", Request: out08a.Request}, func() error { return nil })
				if e != nil || attempt.Status != "REVIEW" {
					return fmt.Errorf("撤回查证 %s %v", attempt.Status, e)
				}
			}
			for _, ids := range [][]string{nil, {augResult}, {previous}, {augResult, previous}} {
				want := "IN_FLIGHT"
				if stage == 0 {
					want = "PAID"
					if len(ids) == 0 {
						want = "SEALED"
					}
				}
				status, e := payStore.SettlementPaymentStatus(ctx, person, augPeriod, ids, true)
				if e != nil {
					return e
				}
				if status != want {
					return fmt.Errorf("payment status stage=%d %v %s want %s", stage, ids, status, want)
				}
			}
		}
		tx, e := dbtx.Require(ctx)
		if e != nil {
			return e
		}
		injected := errors.New("reversed payment use missing")
		probe := &monthlyQuery{Tx: tx, clause: "FROM tax.payment_use WHERE", failure: injected, target: entries[2].Recognition}
		view, e := s.LedgerAt(dbtx.With(ctx, probe), origin.Ledger, 4)
		if !errors.Is(e, injected) || probe.calls != 1 || !reflect.DeepEqual(view, tax.LedgerView{}) {
			return fmt.Errorf("reversal hid missing original %v hits=%d %+v", e, probe.calls, view)
		}
		for through, want := range map[int64]string{3: "confirmed", 4: "invalid"} {
			v, e := s.LedgerAt(ctx, origin.Ledger, through)
			if e != nil {
				return e
			}
			if v.Status != want || !slices.Equal(v.Entries, entries[:through-1]) {
				return fmt.Errorf("reversal at %d: %+v", through, v)
			}
		}
		return rollback
	}); !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	ledger(4, 124000, "confirmed")
	must(t, admin(func(ctx context.Context) error { return payStore.ImportLocalReversal(ctx, out07) }))
	ledger(4, 124000, "invalid")
	expectConflict(app(func(ctx context.Context) error { return s.CheckAdoption(ctx, previous) }))
}

// Reuse the verified June deduction which has already been fully used
// by T1. Only the second unit's registration and opening are new. The
// enclosing test rolls this branch back before the real transfer series.
func checkOtherWithholding327(t *testing.T, ctx context.Context, s *taxdb.RegularStore, person string, period f.Period) {
	t.Helper()
	tx, e := dbtx.Require(ctx)
	must(t, e)
	authority, subject := f.NewID(), f.NewID()
	use := tax.PrincipalUse{Period: period, EntityVersion: f.NewID(), EntityRevision: f.NewID(), PurposeVersion: f.NewID(), Declaration: f.NewID()}
	ref := tax.SourceAuthority{Authority: authority, AssignmentSource: f.NewID(), Purposes: []tax.PrincipalUse{use}}
	assignment := f.NewID()
	permit := func(_ context.Context, _ string, v tax.SourceCommand, _ *tax.Source) (tax.SourceAuthority, error) {
		a := ref
		a.Person = v.Person
		if a.Person != "" {
			a.Assignments = []tax.SourceSlice{{Assignment: assignment, Source: ref.AssignmentSource, Employer: authority, Period: period, EntityVersion: use.EntityVersion, EntityRevision: use.EntityRevision, PurposeVersion: use.PurposeVersion, Declaration: use.Declaration}}
		}
		return a, nil
	}
	reg, e := s.Maintain(ctx, permit, subject, f.NewID(), "registration", tax.SourceCommand{Action: "create", SourceValue: tax.SourceValue{Period: period, Authority: authority, PurposeVersion: use.PurposeVersion, Registration: &tax.Registration{Region: "SH", Number: "SECOND-OPENING"}}})
	must(t, e)
	counts := func() [4]int {
		var out [4]int
		must(t, tx.QueryRow(ctx, "SELECT (SELECT count(*) FROM tax.ledger),(SELECT count(*) FROM tax.deduction_use),(SELECT count(*) FROM tax.command_receipt),(SELECT count(*) FROM tax.source_record)").Scan(&out[0], &out[1], &out[2], &out[3]))
		return out
	}
	before := counts()
	for _, proof := range []string{"JUNE", "JUNE2"} {
		branch, e := tx.Begin(ctx)
		must(t, e)
		sub := dbtx.With(ctx, branch)
		item := &tax.Deduction{Category: "additional", Item: "elderCare", Beneficiary: "PARENT", Proof: proof, Revision: "1", Share: 10000, Amount: taxValue(int64(300000))}
		value := tax.SourceValue{Scope: reg.Scope, Person: person, Authority: authority, Period: f.Period{From: "2025-06-01", Until: "2025-07-01"}, Deduction: item}
		d, e := s.Maintain(sub, permit, subject, f.NewID(), "deduction", tax.SourceCommand{Action: "create", SourceValue: value})
		must(t, e)
		// A distinct opening for T2. T1 already occupies each month of
		// social-insurance deductions. No such deduction is carried into T2.
		next := tax.Opening{Origin: "T2-JUNE-" + proof, Through: "2025-06"}
		for n := 1; n <= 6; n++ {
			zero := taxValue(int64(0))
			row := tax.OpeningMonth{Month: fmt.Sprintf("2025-%02d", n), Line: fmt.Sprintf("T2-%s-%d", proof, n), Employed: taxValue(n == 6), Income: zero, Exempt: zero, Expenses: zero, Special: zero, Additional: zero, Other: zero, Relief: zero, Withheld: zero}
			if n == 6 {
				row.Income = taxValue(int64(800000))
				row.Expenses = taxValue(int64(500000))
				row.Additional = taxValue(int64(300000))
			}
			next.Months = append(next.Months, row)
		}
		next.Months[5].Uses = []tax.DeductionUse{{Revision: d.Revision, Share: 10000, Amount: 300000}}
		prior := counts()
		save, e := branch.Begin(sub)
		must(t, e)
		cmd := tax.SourceCommand{Action: "create", SourceValue: tax.SourceValue{Scope: reg.Scope, Person: person, Authority: authority, Period: period, Opening: &next}}
		got, err := s.Maintain(dbtx.With(sub, save), permit, subject, f.NewID(), "opening", cmd)
		var fault *f.Fault
		if !errors.As(err, &fault) || fault.Status != 409 || got.Revision != "" || got.Ledger != "" {
			t.Fatal("另一主体重复使用六月扣除", proof, err)
		}
		// Validate the exact rejection point before the command rolls back.
		// A duplicate social-insurance month cannot fulfil this assertion.
		var monthly, uses, addition int
		must(t, save.QueryRow(ctx, `SELECT count(*),coalesce(sum(m.additional),0),
   (SELECT count(*) FROM tax.deduction_use WHERE deduction_revision=$2)
   FROM tax.opening o JOIN tax.opening_month m USING(instance_id,revision)
   WHERE o.origin=$1 AND m.special=0`, next.Origin, d.Revision).Scan(&monthly, &addition, &uses))
		attempted := counts()
		if monthly != 6 || addition != 300000 || uses != 0 || attempted[1] != prior[1] || attempted[2] != prior[2] || fault.Code != "M11_PENDING" {
			t.Fatal("未在六月专项附加采用处拒绝", proof, monthly, addition, uses, prior, attempted)
		}
		t.Log("第二主体到达六月，六个月专项扣除均零，专项附加3000元采用拒绝", proof)
		must(t, save.Rollback(ctx))
		if counts() != prior {
			t.Fatal("重复申报留下开账事实", proof)
		}
		must(t, branch.Rollback(ctx))
		if counts() != before {
			t.Fatal("原账被修改", proof)
		}
		t.Log("第一主体六月已享3000元，第二主体同月同项期初拒绝，回执与两账无新增", proof, fault.Code)
	}
}

// Compare all persisted rows, not only counts. The malformed statements
// precede the valid opening so that a uniqueness check cannot mask them.
func rejectOpening327(t *testing.T, h *fixture, s *taxdb.RegularStore, permit taxdb.SourceAccess, subject, key string, cmd tax.SourceCommand, reason string, app func(func(context.Context) error) error) {
	t.Helper()
	snapshot := func() (data [5][]string) {
		for i, table := range []string{"command_receipt", "source_record", "ledger", "opening", "opening_month"} {
			must(t, h.admin.QueryRow(h.ctx, "SELECT ARRAY(SELECT r::text FROM tax."+table+" r ORDER BY r::text)").Scan(&data[i]))
		}
		return
	}
	before := snapshot()
	v := *cmd.Opening
	v.Months = slices.Clone(v.Months)
	cmd.Opening = &v
	if len(v.Months) != 6 || v.Origin != "TAX06" {
		t.Fatal("个税期初样本不符")
	}
	code := "M11_REGULAR_BASIS"
	switch reason {
	case "重复来源行":
		v.Months[5].Line = v.Months[0].Line
	case "一月负收入":
		v.Months[0].Income = taxValue(int64(-1))
	case "同号异额":
		if len(before[3]) != 1 || len(before[4]) != 6 {
			t.Fatal("期初或月份数不符")
		}
		v.Months[5].Income = taxValue(int64(800001))
		code = "M11_PENDING"
	default:
		t.Fatal(reason)
	}
	err := app(func(ctx context.Context) error {
		row, err := s.Maintain(ctx, permit, subject, key, "opening", cmd)
		if row.ID != "" || row.Revision != "" {
			t.Fatal("错误申请返回期初原件", reason)
		}
		return err
	})
	var fault *f.Fault
	if !errors.As(err, &fault) || fault.Status != 409 || fault.Code != code || !reflect.DeepEqual(before, snapshot()) {
		t.Fatal("期初未按原规则拒绝或五表变化", reason, err)
	}
	t.Log("个税期初拒绝，回执、来源、累计账、期初及月明细不变", reason, code)
}
