//go:build integration

package bootstrap_test

import (
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"net/url"
	"reflect"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	c "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// Only the M12 quote is synthetic. Run the actual pay assignment, grant,
// mapping, period, persisted trial, payroll authority and adoption paths.
type proposalInsurance struct {
	c.RegularService
	revision string
	lines    []c.ObligationLine
}

func (s proposalInsurance) Quote(_ context.Context, in c.QuoteRequest) (c.QuoteResult, error) {
	if in.Purpose != "payroll" || len(in.Assignments) != 1 || in.Expected != "" && in.Expected != s.revision {
		return c.QuoteResult{}, errors.New("wrong payroll quote")
	}
	return c.QuoteResult{Lines: s.lines, Obligation: c.Obligation{Assignment: in.Assignments[0], Person: in.Person, Month: in.Month, Revision: s.revision, AmountCents: 155000}}, nil
}
func TestRegularPayrollProposal(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "常规工资拟发")
	const month = "2027-04"
	x.award("FIRST", month+"-01", "12000", nil)
	x.mapping(1, "")
	period := x.period(month, "CALENDAR")
	x.recover()
	trial := x.run(period, f.NewID())
	if trial["gross"] != "12000.00" {
		t.Fatal(trial["gross"])
	}
	origin, e := url.Parse(x.f.server.URL)
	must(t, e)
	cred := f.Credentials{Token: x.b.client.Jar.Cookies(origin)[0].Value, CSRF: x.b.csrf, Write: true}
	s := *x.f.runtime.Payroll.(*paydb.Store)
	ins := proposalInsurance{revision: f.NewID()}
	s.RegularContributions = func(a.Guard) c.RegularService { return ins }
	in := p.ProposalCommand{Period: period, PlannedDate: month + "-25", Order: 1, Trials: []string{trial["id"].(string)}}
	key := f.NewID()
	// A header alone cannot establish which employee amounts remain available.
	var conflict *f.Fault
	if bad, err := s.Propose(x.f.ctx, cred, x.id, key, in); !errors.As(err, &conflict) || conflict.Status != 409 || bad.ID != "" || x.f.scalar("SELECT count(*) FROM payroll.income_proposal") != 0 || x.f.scalar("SELECT count(*) FROM payroll.regular_receipt") != 0 {
		t.Fatal("incomplete quote", bad.ID, err)
	}
	ins.lines = regularLines327(x.id)
	v, err := s.Propose(x.f.ctx, cred, x.id, key, in)
	must(t, err)
	if v.Gross != 1200000 || v.Personal != 155000 || v.Assignment != x.id || !f.ValidID(v.Revision) {
		t.Fatal(v)
	}
	again, err := s.Propose(x.f.ctx, cred, x.id, key, in)
	must(t, err)
	if again.ID != v.ID || again.Revision != v.Revision {
		t.Fatal("retry created proposal")
	}
	in.PlannedDate = month + "-26"
	if _, err = s.Propose(x.f.ctx, cred, x.id, key, in); err == nil {
		t.Fatal("same key changed input")
	}
	if x.f.scalar("SELECT count(*) FROM payroll.income_member") != 1 || x.financialCounts() != [4]int{} {
		t.Fatal("proposal consumed a balance")
	}
	t.Log("trial", trial["id"], "proposal", v.ID, v.Revision, "gross", v.Gross, "personal", v.Personal)
}

// Seed a pre-321 confirmed publication in the disposable fixture only. This
// never goes through normal confirmation. Exercise the actual rejection first.
func (x *payrollCase) importPriorPublication(candidate string) planBody {
	x.t.Helper()
	return x.importPriorAs(x.b, candidate, f.NewID())
}

func (x *payrollCase) importPriorAs(who *browser, candidate, key string) planBody {
	x.t.Helper()
	var period string
	must(x.t, x.f.admin.QueryRow(x.f.ctx, "SELECT period_id::text FROM payroll.settlement_candidate WHERE instance_id=$1 AND id=$2", x.f.instance, candidate).Scan(&period))
	cmd := planBody{"periodId": period, "candidateId": candidate}
	before := x.financialCounts()
	who.call("POST", x.term+"/settlement/confirm", cmd, key, 409)
	if before != x.financialCounts() {
		x.t.Fatal("legacy confirmation changed payroll")
	}
	v, err := x.restoreOriginal(who.subject, period, candidate, key)
	must(x.t, err)
	replay := who.call("POST", x.term+"/settlement/confirm", cmd, key, 200)
	if replay["id"] != v.ID {
		x.t.Fatal("lost original publication", v.ID)
	}
	x.t.Log("historical payroll candidate", candidate, "publication", v.ID, "key", key)
	return replay
}

func (x *payrollCase) restoreOriginal(subject, period, candidate, key string) (v p.Settlement, err error) {
	store := x.f.runtime.Payroll.(*paydb.Store)
	err = pgx.BeginFunc(x.f.ctx, x.f.admin, func(tx pgx.Tx) error {
		var e error
		v, e = store.RestoreLegacyPublication(dbtx.With(x.f.ctx, tx), subject, x.id, key, p.SettlementCommand{Period: period, Candidate: candidate})
		return e
	})
	return
}

func regularLines327(assignment string) []c.ObligationLine {
	var lines []c.ObligationLine
	for _, line := range []struct {
		kind   string
		amount int64
	}{{"pension", 80000}, {"medical", 20000}, {"unemployment", 5000}, {"injury", 0}, {"housing", 50000}} {
		lines = append(lines, c.ObligationLine{ID: f.NewID(), Revision: f.NewID(), Assignment: assignment, Kind: line.kind, EmployeeCents: line.amount, AvailableCents: line.amount, Proof: c.Proof{Status: "paid", AmountCents: line.amount}})
	}

	return lines
}

// Classify the actual rule and trial origins. A name cannot turn a line
// into a wage. The existing controlled M12 quote isolates the M10 gate.
func TestPayrollWageSources327(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "定额工资来源核对")
	x.permitPayroll()
	x.group = x.payGroup("WAGE327", "CALENDAR", 10)
	x.membership(x.group, start321, "主岗计薪", "")
	m := newQueryManager(x.f, x.sample.bu)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, x.group)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, x.group)
	base := fixed321("F327", "10000")
	ratio := planBody{"id": f.NewID(), "code": "P327", "name": "当期比例项", "method": "PERCENTAGE", "proration": "CALENDAR", "percent": "10", "bases": []planBody{{"elementId": base["id"], "scope": "FULL_PERIOD"}}}
	u := unitPayroll321{payrollCase: x, g: x.group}
	first := u.rule(nil, start321, 200, base)
	second := u.rule(first, "2027-05-01", 200, base, ratio)
	origin, e := url.Parse(x.f.server.URL)
	must(t, e)
	cred := f.Credentials{Token: x.b.client.Jar.Cookies(origin)[0].Value, CSRF: x.b.csrf, Write: true}
	store := *x.f.runtime.Payroll.(*paydb.Store)
	ins := proposalInsurance{revision: f.NewID(), lines: regularLines327(x.id)}
	store.RegularContributions = func(a.Guard) c.RegularService { return ins }
	for _, tc := range []struct {
		month, gross string
		valid        bool
	}{{"2027-04", "10000.00", true}, {"2027-05", "11000.00", false}} {
		period := x.period(tc.month, "CALENDAR")
		x.recover()
		counts := func() [5]int {
			var out [5]int
			must(t, x.f.admin.QueryRow(x.f.ctx, `SELECT (SELECT count(*) FROM payroll.income_proposal),(SELECT count(*) FROM payroll.income_member),
     (SELECT count(*) FROM payroll.regular_receipt),(SELECT count(*) FROM payroll.balance_batch),(SELECT count(*) FROM payroll.balance_entry)`).Scan(&out[0], &out[1], &out[2], &out[3], &out[4]))
			return out
		}
		before := counts()
		trial := x.run(period, f.NewID())
		if trial["gross"] != tc.gross {
			t.Fatal("试算毛薪不符", tc.month, trial["gross"], trial["status"])
		}
		in := p.ProposalCommand{Period: period, PlannedDate: tc.month + "-25", Order: 1, Trials: []string{trial["id"].(string)}}
		key := f.NewID()
		if before[3] != 0 || before[4] != 0 || counts() != before {
			t.Fatal("试算提前写拟发、回执或累计", tc.month, before, counts())
		}
		attempt := func() (p.Proposal, error) { return store.Propose(x.f.ctx, cred, x.id, key, in) }
		deny := func() {
			t.Helper()
			v, e := attempt()
			var fault *f.Fault
			if !errors.As(e, &fault) || fault.Status != 409 || fault.Code != "M10_CONFLICT" || !reflect.DeepEqual(v, p.Proposal{}) || counts() != before {
				t.Fatal("不支持的来源进入拟发或入账", tc.month, e)
			}
			t.Log(tc.month, "来源拒绝", fault.Code, before)
		}
		want := first["revision"]
		if !tc.valid {
			deny()
			deny()
			updated := u.rule(second, "2027-05-01", 200, base)
			want = updated["revision"]
			if want == second["revision"] {
				t.Fatal("未改正五月方案")
			}
			x.recover()
			next := x.run(period, f.NewID())
			if next["gross"] != "10000.00" || next["id"] == trial["id"] || counts() != before {
				t.Fatal("五月重算未恢复定额或提前写累计")
			}
			in.Trials = []string{next["id"].(string)}
		} else {
			// A first payment cannot select additional income.
			in.Additional = []string{base["id"].(string)}
			deny()
			in.Additional = nil
		}
		got, e := attempt()
		must(t, e)
		retry, e := attempt()
		must(t, e)
		expected := before
		expected[0]++
		expected[1]++
		expected[2]++
		if got.Gross != 1000000 || got.ID != retry.ID || got.Revision != retry.Revision || counts() != expected || x.f.scalar("SELECT count(*) FROM payroll.income_member WHERE proposal_id=$1 AND kind='fixed' AND source_id=$2 AND source_revision=$3 AND cents=1000000", got.ID, base["id"], want) != 1 {
			t.Fatal("定额拟发或重送不符", got.Gross, counts())
		}
		t.Log("定额采用原项目和原修订，试算和拟发未入累计", tc.month, got.Gross, expected)
	}
}
