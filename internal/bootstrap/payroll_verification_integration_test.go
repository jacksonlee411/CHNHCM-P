//go:build integration

package bootstrap_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	contribdb "chnhcm.local/chnhcm/internal/contexts/contribution/infra/postgres"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	pay "chnhcm.local/chnhcm/internal/contexts/payment/public"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	people "chnhcm.local/chnhcm/internal/contexts/personnel/public"
	staffdb "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type jointTaxSession func(func(context.Context, a.Guard, *taxdb.Operator) error) error
type jointTaxHTTP func(*browser, string, string, any, any, int) []byte

type evidenceProbe struct {
	pay.EvidenceReader
	alter   func(*pay.Evidence)
	failure error
	calls   int
}

func (v *evidenceProbe) PaymentEvidence(ctx context.Context, person, period, result string) (pay.Evidence, error) {
	v.calls++
	ev, err := v.EvidenceReader.PaymentEvidence(ctx, person, period, result)
	if err != nil {
		return pay.Evidence{}, err
	}
	if v.failure != nil {
		return pay.Evidence{}, v.failure
	}
	if v.alter != nil {
		v.alter(&ev)
	}
	return ev, nil
}

func checkUnregisteredIncome(t *testing.T, with jointTaxSession, id string) {
	t.Helper()
	unavailable := errors.New("unavailable payment")
	for _, changed := range []bool{false, true} {
		for _, failure := range []error{nil, unavailable} {
			must(t, with(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
				read := &evidenceProbe{EvidenceReader: op.Payments, failure: failure}
				op.Payments = read
				original := op.CheckSources
				op.CheckSources = func(ctx context.Context, result string, reversing bool) error {
					if e := original(ctx, result, reversing); e != nil {
						return e
					}
					if changed {
						return tax.AdoptionChanged()
					}
					return nil
				}
				v, e := op.CommitmentAt(ctx, id, false, nil)
				if read.calls != 1 {
					return fmt.Errorf("payment not independently checked %d: %v", read.calls, e)
				}
				if failure != nil {
					if !errors.Is(e, failure) || !reflect.DeepEqual(v, tax.CommitmentView{}) {
						return fmt.Errorf("payment failure leaked %+v: %v", v, e)
					}
					return nil
				}
				want := "pending"
				if changed {
					want = "invalid"
				}
				if e != nil || v.Preview.Status != want || v.Capabilities["recognize"].Allowed {
					return fmt.Errorf("missing withholding %s %+v: %v", want, v, e)
				}
				return nil
			}))
		}
	}
}

type monthlyPosts struct {
	*staffdb.Store
	failure error
	calls   int
}

func (s *monthlyPosts) StatutoryPeriods(ctx context.Context, id string, period f.Period) ([]st.StatutoryPeriod, error) {
	rows, e := s.Store.StatutoryPeriods(ctx, id, period)
	if e == nil && period == (f.Period{From: "2025-07-01", Until: "2025-08-01"}) {
		s.calls++
		return nil, s.failure
	}
	return rows, e
}

// Inject after the real bulk read. Embedding the staffing store alone
// promotes its PayPopulation method, bypassing a StatutoryPeriods probe.
type monthlyRoster struct {
	*monthlyPosts
	perPerson bool
}

func (s *monthlyRoster) PayPopulation(ctx context.Context, ids []string, period f.Period, today string) (context.Context, []st.StatutoryEntry, error) {
	next, entries, err := s.Store.PayPopulation(ctx, ids, period, today)
	if err != nil || period != (f.Period{From: "2025-07-01", Until: "2025-08-01"}) || len(entries) == 0 || entries[0].Err != nil {
		return next, entries, err
	}
	s.calls++
	if s.perPerson {
		entries[0] = st.StatutoryEntry{Err: s.failure}
		return next, entries, nil
	}
	return ctx, nil, s.failure
}

type monthlyIdentity struct {
	people.StatutoryIdentities
	failure error
	calls   int
}

func (s *monthlyIdentity) StatutoryPerson(ctx context.Context, id string) (people.Summary, error) {
	v, e := s.StatutoryIdentities.StatutoryPerson(ctx, id)
	if e != nil {
		return v, e
	}
	s.calls++
	return people.Summary{}, s.failure
}

type monthlyQuery struct {
	pgx.Tx
	target  string
	clause  string
	failure error
	calls   int
}

func (s *monthlyQuery) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if strings.Contains(sql, s.clause) && (s.target == "" || len(args) > 1 && args[1] == s.target) {
		s.calls++
		return nil, s.failure
	}
	return s.Tx.Query(ctx, sql, args...)
}

func checkAdoptedOriginals(t *testing.T, with jointTaxSession, ledger, promise string) {
	t.Helper()
	for _, clause := range []string{"FROM contribution.proof q JOIN", "FROM contribution.adoption_line a LEFT JOIN"} {
		for _, changed := range []bool{false, true} {
			must(t, with(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
				tx, e := dbtx.Require(ctx)
				if e != nil {
					return e
				}
				failure := f.Fail(409, "CONTRIBUTION_CHANGED", "private-month")
				q := &monthlyQuery{Tx: tx, clause: clause, failure: failure}
				ctx = dbtx.With(ctx, q)
				original := op.Principal
				count := 0
				op.Principal = func(ctx context.Context, owner string, period f.Period, expected string) ([]tax.PrincipalUse, error) {
					uses, e := original(ctx, owner, period, expected)
					if changed && e == nil {
						for i := range uses {
							uses[i].PurposeVersion = ledger
						}
						count++
					}
					return uses, e
				}
				v, e := op.ReadLedger(ctx, ledger, 0)
				if !errors.Is(e, failure) || q.calls == 0 || changed && count == 0 || !reflect.DeepEqual(v, tax.LedgerView{}) {
					return fmt.Errorf("original %s, changed %v, hits %d: %v %+v", clause, changed, q.calls, e, v)
				}
				q.calls = 0
				preview, e := op.CommitmentAt(ctx, promise, false, nil)
				if !errors.Is(e, failure) || q.calls == 0 || !reflect.DeepEqual(preview, tax.CommitmentView{}) {
					return fmt.Errorf("promise %s, hits %d: %v %+v", clause, q.calls, e, preview)
				}
				return nil
			}))
		}
	}
}

type refusedOriginal struct{ failure error }

func (v refusedOriginal) Scan(...any) error { return v.failure }
func (s *monthlyQuery) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, s.clause) {
		s.calls++
		return refusedOriginal{s.failure}
	}
	return s.Tx.QueryRow(ctx, sql, args...)
}

func (x *payrollCase) checkMonthlyFailures(social *contribdb.Store, with jointTaxSession, http jointTaxHTTP, clerk *browser, period, ledger, chooser, promise, recognition string, req tax.RecognitionRequest) {
	t := x.t
	t.Helper()
	original := *social
	defer func() { *social = original }()
	posts := original.Posts.(*staffdb.Store)
	before := paymentFacts(x.f)
	private := "PRIVATE-L10-DEPENDENCY"
	mixed := errors.Join(f.Fail(409, "CONTRIBUTION_CHANGED", private), errors.New("unavailable"))
	for _, test := range []struct {
		stage string
		cause error
	}{
		{"post", f.Fail(409, "ASSIGNMENT_CHANGED", private)},
		{"post", f.Fail(409, "CONTRIBUTION_CHANGED", private)},
		{"post", f.Fail(404, "UNKNOWN", private)},
		{"post", mixed},
		{"post", f.Fail(401, "AUTH_REQUIRED", private)},
		{"post", fmt.Errorf("level 1: %w", fmt.Errorf("level 2: %w", f.Fail(401, "AUTH_REQUIRED", private)))},
		{"post", f.Fail(401, "UNKNOWN", private)},
		{"post", errors.Join(errors.New(private), f.Fail(401, "AUTH_REQUIRED", private))},
		{"post", errors.Join(f.Fail(401, "AUTH_REQUIRED", private), errors.New(private))},
		{"person", f.Fail(403, "UNKNOWN", private)},
		{"purpose", f.Fail(409, "M02_PURPOSE_UNAVAILABLE", private)},
		{"purpose", errors.Join(org.StatutoryPurposeInapplicable(), errors.New(private))},
		{"purpose", errors.Join(errors.New(private), org.StatutoryPurposeInapplicable())},
	} {
		*social = original
		identity := &monthlyIdentity{StatutoryIdentities: original.People, failure: test.cause}
		periods := &monthlyPosts{Store: posts, failure: test.cause}
		calls := 0
		switch test.stage {
		case "person":
			social.People = identity
		case "post":
			social.Posts = periods
		case "purpose":
			social.Purpose = func(ctx context.Context, g a.Guard, owner string, q org.PurposeCheck) ([]org.LegalAdoption, error) {
				refs, e := original.Purpose(ctx, g, owner, q)
				if e == nil && q.Period == (f.Period{From: "2025-07-01", Until: "2025-08-01"}) {
					calls++
					return nil, test.cause
				}
				return refs, e
			}
		}
		status, code := 503, "M11_VERIFICATION"
		var cause *f.Fault
		_, mixedCause := test.cause.(interface{ Unwrap() []error })
		if !mixedCause && errors.As(test.cause, &cause) && cause.Code == "AUTH_REQUIRED" && cause.Status == 401 {
			status, code = 401, "AUTH_REQUIRED"
		}
		hits := func() int { return identity.calls + periods.calls + calls }
		must(t, with(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
			normal := op.Employment
			annual := false
			op.Employment = func(ctx context.Context, id, owner string, p f.Period) ([]tax.SourceSlice, error) {
				spans, e := normal(ctx, id, owner, p)
				if e == nil && p.From == "2025-01-01" && len(spans) > 0 {
					annual = true
				}
				return spans, e
			}
			v, e := op.ReadLedger(ctx, ledger, 0)
			if !annual || hits() == 0 || e == nil || tax.IsAdoptionChanged(e) || !reflect.DeepEqual(v, tax.LedgerView{}) {
				return fmt.Errorf("%s annual=%v hits=%d: %v %+v", test.stage, annual, hits(), e, v)
			}
			return nil
		}))
		for _, path := range []string{"tax/ledgers/" + ledger, chooser, "tax/commitments/" + promise, "tax/recognitions/" + recognition, "tax/commitments/" + promise + "/recognitions"} {
			n := hits()
			var key string
			var body any
			if strings.HasSuffix(path, "/recognitions") {
				key = f.NewID()
				body = req
			}
			var fault f.Fault
			raw := http(clerk, path, key, body, &fault, status)
			if hits() <= n || fault.Code != code {
				t.Fatal(test.stage, path, fault, hits())
			}
			for _, field := range []string{private, ledger, promise, "withheldCents", "capabilities", "grossCents", "netCents", "invalid"} {
				if bytes.Contains(raw, []byte(field)) {
					t.Fatal(test.stage, path, field)
				}
			}
		}
		n := hits()
		issue := x.b.call("GET", x.term+"/settlement?periodId="+period, nil, "", status)
		if hits() <= n || issue["code"] != code || issue["results"] != nil || issue["needsReview"] != nil || strings.Contains(fmt.Sprint(issue), private) {
			t.Fatal(test.stage, "desk", issue)
		}
		assertPaymentUnchanged(t, x.f, before)
		t.Log("L10", test.stage, test.cause, hits(), issue["code"], ledger, promise, recognition)
	}
}

// Simulate a declared scope wider than its surviving evidence, or a month
// with a positive deduction but no uses. Only change the SELECT projection
// for this transaction, never mutate adopted facts.
type missingTaxEvidence struct {
	pgx.Tx
	before, after string
	target        string
	hits          int
}

func (s *missingTaxEvidence) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, s.before) && (s.target == "" || len(args) > 1 && args[1] == s.target) {
		s.hits++
		sql = strings.Replace(sql, s.before, s.after, 1)
	}
	return s.Tx.QueryRow(ctx, sql, args...)
}

func checkMismatchedTransfer(t *testing.T, with jointTaxSession, promise, result string) {
	t.Helper()
	for _, change := range []func(*pay.Evidence){
		func(e *pay.Evidence) { e.PaidOn = "2025-07-26" },
		func(e *pay.Evidence) { e.Request = "" },
		func(e *pay.Evidence) { e.Lines[0].Assignment = f.NewID() },
		func(e *pay.Evidence) { e.Lines[0].Line = "" },
		func(e *pay.Evidence) { e.Lines[0].Cents++; e.Lines[1].Cents-- },
	} {
		for _, changed := range []bool{false, true} {
			must(t, with(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
				probe := &evidenceProbe{EvidenceReader: op.Payments, alter: func(ev *pay.Evidence) {
					if !ev.Complete || len(ev.Lines) != 2 {
						t.Fatal("expected two cleared lines")
					}
					change(ev)
				}}
				op.Payments = probe
				if changed {
					check := op.CheckSources
					op.CheckSources = func(ctx context.Context, id string, reversing bool) error {
						if e := check(ctx, id, reversing); e != nil {
							return e
						}
						return tax.AdoptionChanged()
					}
				}
				v, e := op.CommitmentAt(ctx, promise, false, nil)
				if e == nil || tax.IsAdoptionChanged(e) || probe.calls != 1 || !reflect.DeepEqual(v, tax.CommitmentView{}) {
					return fmt.Errorf("unregistered invalid transfer: %v %+v", e, v)
				}
				if e = op.CheckAdoption(ctx, result); e == nil || tax.IsAdoptionChanged(e) || probe.calls != 2 {
					return fmt.Errorf("invalid transfer at settlement: %v", e)
				}
				return nil
			}))
		}
	}
}

type brokenPayRights struct {
	a.BasePayAuthorizer
	cause error
	calls int
}

func (b *brokenPayRights) BasePayRights(context.Context, string, a.QueryTerm) (a.BasePayRights, error) {
	b.calls++
	return a.BasePayRights{}, b.cause
}

func (x *payrollCase) checkBrokenPayRights(store *paydb.Store, http jointTaxHTTP, b *browser, path, period, id string) {
	t := x.t
	t.Helper()
	original := store.PayAccess
	defer func() { store.PayAccess = original }()
	private := f.Fail(403, "PRIVATE_PAY_ACCESS", "私有授权错误")
	unknown := errors.New("private-rights-provider")
	for _, cause := range []error{private, errors.Join(private, unknown), errors.Join(unknown, private)} {
		rights := &brokenPayRights{BasePayAuthorizer: original, cause: cause}
		store.PayAccess = rights
		var fault f.Fault
		raw := http(b, path, "", nil, &fault, 503)
		if rights.calls == 0 || fault.Code != "M11_VERIFICATION" {
			t.Fatal("tax link", rights.calls, string(raw))
		}
		n := rights.calls
		desk := x.b.call("GET", x.term+"/settlement?periodId="+period, nil, "", 503)
		if rights.calls <= n || desk["code"] != "M10_VERIFICATION" {
			t.Fatal("settlement hidden", desk)
		}
		for _, field := range []string{private.Code, "私有授权错误", unknown.Error(), id, "results", "needsReview", "netCents", "capabilities"} {
			if bytes.Contains(raw, []byte(field)) || strings.Contains(fmt.Sprint(desk), field) {
				t.Fatal("exposed", field)
			}
		}
	}
}

type failedTaxRead struct {
	a.Guard
	kind, action string
	after        int
	hits         *int
	cause        error
}

func (g *failedTaxRead) Decide(ctx context.Context, in a.Intent) (a.Decision, error) {
	d, err := g.Guard.Decide(ctx, in)
	if err == nil && d.Allowed && in.Action == g.action && in.Kind == g.kind {
		*g.hits++
		if *g.hits > g.after {
			return a.Decision{}, g.cause
		}
	}
	return d, err
}

// A registered declaration may precede settlement at the bank. The
// independent registration must still match the promised result.
func checkEarlyRecord(t *testing.T, with jointTaxSession, promise, result string) {
	t.Helper()
	for _, field := range []struct{ before, after string }{
		{"to_char(paid_on,'YYYY-MM-DD'),gross,personal,withheld,net FROM tax.income_evidence", "to_char(paid_on+1,'YYYY-MM-DD'),gross,personal,withheld,net FROM tax.income_evidence"},
		{"gross,personal,withheld,net FROM tax.income_evidence", "gross,personal,withheld+1,net FROM tax.income_evidence"},
	} {
		for _, changed := range []bool{false, true} {
			must(t, with(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
				tx, e := dbtx.Require(ctx)
				if e != nil {
					return e
				}
				probe := &missingTaxEvidence{Tx: tx, before: field.before, after: field.after, target: result}
				ctx = dbtx.With(ctx, probe)
				if changed {
					original := op.CheckSources
					op.CheckSources = func(ctx context.Context, id string, reversing bool) error {
						if err := original(ctx, id, reversing); err != nil {
							return err
						}
						return tax.AdoptionChanged()
					}
				}
				v, e := op.CommitmentAt(ctx, promise, false, nil)
				if e == nil || tax.IsAdoptionChanged(e) || probe.hits != 1 || !reflect.DeepEqual(v, tax.CommitmentView{}) {
					return fmt.Errorf("invalid pre-registration: %v %+v", e, v)
				}
				if e = op.CheckAdoption(ctx, result); e == nil || tax.IsAdoptionChanged(e) || probe.hits != 2 {
					return fmt.Errorf("invalid registration at settlement: %v", e)
				}
				return nil
			}))
		}
	}
}

// A failed roster read is not an empty choice. Only the caller's actual
// authentication failure may keep its public status.
func (x *payrollCase) checkBalanceRosterFailures(store *paydb.Store, http jointTaxHTTP, b *browser, cred f.Credentials, payer, person string) {
	t, db := x.t, x.f
	t.Helper()
	orig := store.BalancePosts
	defer func() { store.BalancePosts = orig }()
	path := "payroll/choices?purpose=person&businessAt=2025-07-01&payerId=" + payer
	q := p.RegularBrowse{Purpose: "person", Day: "2025-07-01", Payer: payer}
	valid := func() {
		v, err := store.RegularChoices(db.ctx, cred, q)
		must(t, err)
		if len(v.Items) != 1 || v.Items[0].ID != person {
			t.Fatal("balance people", v)
		}
	}
	valid()
	private := f.Fail(409, "PRIVATE_ROSTER", "private-roster")
	expired := f.Fail(401, "AUTH_REQUIRED", "private-expiry")
	for _, cause := range []error{private, f.Fail(404, "M10_UNAVAILABLE", "private-absence"), f.Fail(403, "M10_FORBIDDEN", "private-denial"), expired, errors.Join(private, expired), errors.Join(expired, private)} {
		for _, pathKind := range []string{"individual", "batch", "entry"} {
			posts := &monthlyPosts{Store: orig.(*staffdb.Store), failure: cause}
			if pathKind == "individual" {
				type individual interface {
					st.StatutorySources
					st.StatutoryCandidates
				}
				store.BalancePosts = struct{ individual }{posts}
			} else {
				store.BalancePosts = &monthlyRoster{monthlyPosts: posts, perPerson: pathKind == "entry"}
			}
			want, code := 503, "M10_VERIFICATION"
			if cause == expired {
				want, code = 401, "AUTH_REQUIRED"
			}
			got, err := store.RegularChoices(db.ctx, cred, q)
			var fault *f.Fault
			if !errors.As(err, &fault) || fault.Status != want || fault.Code != code || !errors.Is(err, cause) || posts.calls != 1 || !reflect.DeepEqual(got, p.RegularPage[p.RegularChoice]{}) {
				t.Fatal("balance unavailable", pathKind, err, got, posts.calls)
			}
			var result f.Fault
			raw := http(b, path, "", nil, &result, want)
			if result.Code != code || posts.calls != 2 || bytes.Contains(raw, []byte("private-")) || bytes.Contains(raw, []byte(person)) || bytes.Contains(raw, []byte("items")) {
				t.Fatal("balance leaked", pathKind, string(raw), posts.calls)
			}
		}
	}
	store.BalancePosts = orig
	valid()
}
