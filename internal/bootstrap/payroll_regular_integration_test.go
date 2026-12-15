//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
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
}

func (s proposalInsurance) Quote(_ context.Context, in c.QuoteRequest) (c.QuoteResult, error) {
	if in.Purpose != "payroll" || len(in.Assignments) != 1 || in.Expected != "" && in.Expected != s.revision {
		return c.QuoteResult{}, errors.New("wrong payroll quote")
	}
	return c.QuoteResult{Obligation: c.Obligation{Assignment: in.Assignments[0], Person: in.Person, Month: in.Month, Revision: s.revision, AmountCents: 155000}}, nil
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
