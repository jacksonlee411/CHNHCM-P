//go:build integration

package bootstrap_test

import (
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"net/url"
	"testing"
	"time"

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
	var v p.Settlement
	ctx := x.f.ctx
	must(x.t, x.f.admin.QueryRow(ctx, "SELECT payroll.candidate_original_result($1,$2)", x.f.instance, candidate).Scan(&v))
	if v.BonusOnly || v.ID != candidate {
		x.t.Fatal("expected original regular candidate")
	}
	before := x.financialCounts()
	x.b.call("POST", x.term+"/settlement/confirm", planBody{"periodId": v.Period, "candidateId": v.ID}, f.NewID(), 409)
	if before != x.financialCounts() {
		x.t.Fatal("legacy confirmation changed payroll")
	}
	v.ID, v.State, v.Time = f.NewID(), "SEALED", time.Now().UTC().Format(time.RFC3339Nano)
	store := x.f.runtime.Payroll.(*paydb.Store)
	err := pgx.BeginFunc(ctx, x.f.admin, func(tx pgx.Tx) error {
		ctx := dbtx.With(ctx, tx)
		_, err := tx.Exec(ctx, `WITH h AS (
 INSERT INTO payroll.sealed_result(instance_id,id,period_id,person_id,candidate_id,previous_result)
 VALUES($1,$2,$3,$4,$5,nullif($6,'')::uuid) RETURNING instance_id,id)
 SELECT payroll.seal_original_store(instance_id,id,$7::jsonb) FROM h`, x.f.instance, v.ID, v.Period, v.Person, v.Candidate, v.Previous, v)
		if err != nil {
			return err
		}
		if err = store.Tax.Adopt(ctx, v.Person, v.Month, v.Tax.Revision, v.ID, v.Previous, v.GrossCents); err != nil {
			return err
		}
		if err = store.Contributions.Adopt(ctx, v.Person, v.Month, v.Contribution.Revision, v.ID, v.Previous, v.GrossCents); err != nil {
			return err
		}
		for _, line := range v.Net {
			if line.Delta == 0 {
				continue
			}
			_, err = tx.Exec(ctx, `INSERT INTO payroll.payable(instance_id,id,result_id,assignment_id,payer_id,delta_cents) VALUES($1,$2,$3,$4,$5,$6)`, x.f.instance, f.NewID(), v.ID, line.Assignment, line.Payer, line.Delta)
			if err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, "INSERT INTO payroll.settlement_outbox(instance_id,result_id) VALUES($1,$2)", x.f.instance, v.ID)
		return err
	})
	must(x.t, err)
	data, err := json.Marshal(v)
	must(x.t, err)
	var out planBody
	must(x.t, json.Unmarshal(data, &out))
	x.t.Log("historical payroll candidate", candidate, "publication", v.ID)
	return out
}
