//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"reflect"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	benefitdb "chnhcm.local/chnhcm/internal/contexts/benefits/infra/postgres"
	b "chnhcm.local/chnhcm/internal/contexts/benefits/public"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Only the option and benefit actor are fixtures. Do not substitute a tax
// deduction or alter the contribution amount when the personal cost changes.
func (fee *payCost321) checkRegularCost(with jointTaxSession, cred, reverser f.Credentials, proposal p.ProposalCommand, assessment tax.EvaluateRequest, original p.Settlement) {
	x := fee.x
	t, db := x.t, x.f
	t.Helper()
	store := db.runtime.Payroll.(*paydb.Store)
	action := func(op, key string, cmd p.SettlementCommand) (p.Settlement, error) {
		cmd.Period = proposal.Period
		return store.SettlementAction(db.ctx, cred, x.id, op, key, cmd)
	}
	check := func(v p.Settlement, personal, main, total int64) {
		t.Helper()
		if v.Regular == nil || v.Regular.Current.Tax != 40350 || v.Regular.Current.Personal != personal || v.GrossCents != 2000000 || v.NetCents != total || len(v.Net) != 2 {
			t.Fatal("regular benefit", v.ID, v.Regular, v.Net)
		}
		for _, line := range v.Net {
			want := int64(800000)
			if line.Assignment == x.id {
				want = main
			}
			if line.Delta != want {
				t.Fatal("net allocation", line)
			}
		}
		t.Log("M13", v.ID, personal, main, total)
	}
	check(original, 167000, 992650, 1792650)
	recreate := func() p.Settlement {
		t.Helper()
		proposal.Trials = nil
		for _, trial := range original.Trials {
			row := x.b.call("POST", payrollAPI+"/assignments/"+trial.Assignment+"/trials", planBody{"periodId": proposal.Period}, f.NewID(), 200)
			proposal.Trials = append(proposal.Trials, row["id"].(string))
		}
		plan, err := store.Propose(db.ctx, cred, x.id, f.NewID(), proposal)
		must(t, err)
		assessment.Proposal, assessment.Revision = plan.ID, plan.Revision
		var ref tax.AssessmentRef
		must(t, with(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
			var err error
			ref, err = op.Evaluate(ctx, x.id, f.NewID(), assessment)
			return err
		}))
		if ref.Tax != 40350 {
			t.Fatal("fee altered tax", ref)
		}
		v, err := action("prepare", f.NewID(), p.SettlementCommand{Proposal: plan.ID, Revision: plan.Revision, Assessment: ref.ID, Member: ref.Member})
		must(t, err)
		return v
	}
	reject := func(v p.Settlement) {
		t.Helper()
		before := x.financialCounts()
		key := f.NewID()
		cmd := p.SettlementCommand{Candidate: v.ID}
		out, e := action("confirm", key, cmd)
		var fault *f.Fault
		if !errors.As(e, &fault) || fault.Status != 409 || !reflect.DeepEqual(out, p.Settlement{}) || before != x.financialCounts() || db.scalar("SELECT count(*) FROM payroll.personal_cost_entry") != 0 || db.scalar("SELECT count(*) FROM payroll.settlement_receipt WHERE request_id=$1", key) != 0 {
			t.Fatal("stale benefit", e, out.ID)
		}
		_, e = action("cancel", f.NewID(), cmd)
		must(t, e)
	}
	revised := fee.confirm(14000)
	reject(original)
	next := recreate()
	check(next, 169000, 990650, 1790650)
	must(t, pgx.BeginFunc(db.ctx, db.runtime.Pool, func(tx pgx.Tx) error {
		in := benefitdb.CostWithdrawal{Person: fee.in.Person, Enrollment: fee.in.Enrollment, Assignment: x.id, Month: fee.in.Month, Cost: revised.ID, Expected: revised.Revision}
		_, e := fee.store.WithdrawCost(dbtx.With(db.ctx, tx), fee.actor(), in, func(_ context.Context, actual b.PersonalCost, replay bool) error {
			if replay || actual.ID != revised.ID || actual.Revision != revised.Revision || actual.Assignment != x.id {
				return errors.New("withdrawal selected another source")
			}
			return nil
		})
		return e
	}))
	reject(next)
	empty := recreate()
	check(empty, 155000, 1004650, 1804650)
	replacement := newPayCost321(x, x.sample.person, x.id, "2025-07-13").confirm(14000)
	reject(empty)
	fresh := recreate()
	check(fresh, 169000, 990650, 1790650)
	key := f.NewID()
	cmd := p.SettlementCommand{Candidate: fresh.ID}
	x.failInserts326(func() error {
		rejected, err := action("confirm", key, cmd)
		if !reflect.DeepEqual(rejected, p.Settlement{}) ||
			db.scalar("SELECT count(*) FROM payroll.personal_cost_entry WHERE cost_id=$1", replacement.ID) != 0 {
			t.Fatal("个人费用写入中断后仍有结果或采用")
		}
		return err
	}, pgx.Identifier{"payroll", "personal_cost_entry"})
	other := f.NewID()
	var sealed, loser p.Settlement
	var won, conflict error
	x.contend327("payroll.settlement_receipt", func() { sealed, won = action("confirm", key, cmd) }, func() { loser, conflict = action("confirm", other, cmd) }, "payroll/settle/"+db.instance+"/"+x.sample.person+"/"+proposal.Period)
	must(t, won)
	var fault *f.Fault
	if !errors.As(conflict, &fault) || fault.Status != 409 || fault.Code != "M10_CONFLICT" || !reflect.DeepEqual(loser, p.Settlement{}) ||
		db.scalar("SELECT count(*) FROM payroll.settlement_receipt WHERE request_id=$1", other) != 0 ||
		db.scalar("SELECT count(*) FROM payroll.sealed_result WHERE candidate_id=$1", fresh.ID) != 1 ||
		db.scalar("SELECT count(*) FROM payroll.personal_cost_entry WHERE cost_id=$1", replacement.ID) != 1 {
		t.Fatal("同一候选争封未保持个人费用唯一采用", conflict)
	}
	t.Log("同一候选异号争封，一胜一冲突，个人费用只采用一笔")
	check(sealed, 169000, 990650, 1790650)
	replay, e := action("confirm", key, cmd)
	must(t, e)
	if replay.ID != sealed.ID || db.scalar("SELECT count(*) FROM payroll.personal_cost_entry WHERE cost_id=$1 AND result_id=$2 AND cents=14000", replacement.ID, sealed.ID) != 1 {
		t.Fatal("cost consumed twice")
	}
	offset, e := store.ReverseResult(db.ctx, reverser, sealed.ID, f.NewID(), p.ReverseCommand{Period: proposal.Period, Assignment: x.id})
	must(t, e)
	if offset.NetDelta != -1790650 || db.scalar("SELECT count(*) FROM payroll.personal_cost_entry WHERE cost_id=$1 AND cents=-14000 AND reversed_id IS NOT NULL", replacement.ID) != 1 || db.scalar("SELECT sum(cents) FROM payroll.personal_cost_entry") != 0 {
		t.Fatal("cost release", offset.ID)
	}
	t.Log("M13 consumption and release", replacement.ID, sealed.ID, offset.ID)
}
