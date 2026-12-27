//go:build integration

package bootstrap_test

import (
	benefitdb "chnhcm.local/chnhcm/internal/contexts/benefits/infra/postgres"
	b "chnhcm.local/chnhcm/internal/contexts/benefits/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"github.com/jackc/pgx/v5"
	"testing"
	"time"
)

func (s *sources331) replaceOnce332(t *testing.T, in planBody, employee string, net int) {
	t.Helper()
	head := in["revision"].(string)
	before := s.cards332(head, false)
	task := s.actor.call("POST", groupTasks331, s.impact(in, 1), f.NewID(), 200)
	s.finish331(in, task)
	for id, row := range s.cards332(head, false) {
		old := before[id]["outcome"].(planBody)
		fresh := row["outcome"].(planBody)
		if (id == employee) != (fresh["attempt"] != old["attempt"]) {
			t.Fatal("发生变动和换件的人员不符")
		}
		if id == employee {
			amount, _ := fresh["amounts"].(planBody)
			if amount["netCents"] != float64(net) {
				t.Fatal("补算后实发不符", net, amount["netCents"], fresh["issue"])
			}
		}
	}
	s.impact(in, 0)
}
func TestGroupDeductionsChanged332(t *testing.T) {
	v := roster331(t, 2)
	x, y := v.primary, v.staff[1]
	s := v.setup()
	s.actor.client.Timeout = time.Minute
	y.award("FIRST", "2025-01-01", "20000", nil)
	for _, m := range v.staff {
		s.enroll(m)
		s.opening(m)
	}
	c := newPayCost321(y, y.sample.person, y.id, "2025-07-12")
	in := v.freeze()
	v.finish331(in, v.step(in, nil, "start"))
	v.checkAmounts(t, v.actor, in, nil)
	previous, key := s.compareAll(t, in)
	c.confirm(12000)
	s.actor.call("POST", groupComparison332, previous, key, 409)
	s.replaceOnce332(t, in, y.sample.person, 1792650)
	s.compareAll(t, in)
	c.confirm(14000)
	s.replaceOnce332(t, in, y.sample.person, 1790650)
	cmd := benefitdb.CostWithdrawal{Person: y.sample.person, Enrollment: c.in.Enrollment, Assignment: y.id, Month: "2025-07", Cost: c.in.Cost, Expected: c.in.Expected}
	must(t, pgx.BeginFunc(x.f.ctx, x.f.runtime.Pool, func(tx pgx.Tx) error {
		_, e := c.store.WithdrawCost(dbtx.With(x.f.ctx, tx), c.actor(), cmd, func(_ context.Context, actual b.PersonalCost, replay bool) error {
			if actual.ID != cmd.Cost || actual.Revision != cmd.Expected || replay {
				t.Fatal("被撤回的费用错误")
			}
			return nil
		})
		return e
	}))
	s.replaceOnce332(t, in, y.sample.person, 1804650)
	s.compareAll(t, in)
}
func TestGroupCanceledTrial332(t *testing.T) {
	v := roster331(t, 2)
	x, y := v.primary, v.staff[1]
	s := v.setup()
	s.actor.client.Timeout = time.Minute
	y.award("FIRST", "2025-01-01", "20000", nil)
	for _, m := range v.staff {
		s.enroll(m)
		s.opening(m)
	}
	in := v.freeze()
	v.finish331(in, v.step(in, nil, "start"))
	previous, key := s.compareAll(t, in)
	var trial string
	must(t, x.f.admin.QueryRow(x.f.ctx, `SELECT i.trial_id::text FROM payroll.group_attempt a JOIN payroll.income_trial i USING(instance_id,proposal_id) WHERE a.instance_id=$1 AND a.person_id=$2`, x.f.instance, y.sample.person).Scan(&trial))
	s.actor.call("POST", payrollAPI+"/trials/"+trial+"/cancel", planBody{}, "", 200)
	s.actor.call("POST", groupComparison332, previous, key, 409)
	s.replaceOnce332(t, in, y.sample.person, 1804650)
	s.compareAll(t, in)
}
func TestGroupStaleSelection332(t *testing.T) {
	s, _, _, chosen := chosen331(t)
	v, c := s.batch331, s.actor
	y := v.staff[1]
	in := v.freeze()
	in["selections"] = chosen
	task := c.call("POST", groupTasks331, in, f.NewID(), 200)
	y.award("ADJUST", "2025-07-01", "20500", nil)
	v.finish331(in, task)
	v.checkAmounts(t, c, in, map[string]string{y.sample.person: "请核对本期试算和拟发收入"})
	s.replaceOnce332(t, in, y.sample.person, 1853150)
	s.compareAll(t, in)
}
