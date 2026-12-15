//go:build integration

package bootstrap_test

import (
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"net/url"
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
	for _, line := range []struct {
		kind   string
		amount int64
	}{{"pension", 80000}, {"medical", 20000}, {"unemployment", 5000}, {"injury", 0}, {"housing", 50000}} {
		ins.lines = append(ins.lines, c.ObligationLine{ID: f.NewID(), Revision: f.NewID(), Assignment: x.id, Kind: line.kind, EmployeeCents: line.amount, AvailableCents: line.amount, Proof: c.Proof{Status: "paid", AmountCents: line.amount}})
	}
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
