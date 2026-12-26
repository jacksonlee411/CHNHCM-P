//go:build integration

package bootstrap_test

import (
	"context"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestGroupOpeningRemoved332(t *testing.T) {
	s, opening, ref, selection := chosen331(t)
	v, who := s.batch331, s.actor
	x, y := v.primary, v.staff[1]
	in := v.freeze()
	in["selections"] = selection
	task := who.call("POST", groupTasks331, in, f.NewID(), 200)
	s.grant(who.subject, "tax_withholding_all", s.registration.Scope, "tax.correct", "", "taxOpening")
	must(t, s.with(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
		deleted, e := op.Change(ctx, "opening", f.NewID(), tax.SourceCommand{Action: "delete", ID: opening.ID, Expected: opening.Revision})
		if e != nil {
			return e
		}
		if deleted.Previous != opening.Revision || deleted.Action != "delete" {
			t.Fatal("删除未承接期初原号")
		}
		return nil
	}))
	t.Log("未正式承诺的已选评估不阻止删除误增的期初")
	opening.Opening.Origin += "-RESET"
	opening.Opening.Months[0].Income = new(int64(810000))
	fresh := s.saveTax("opening", opening.SourceValue)
	if fresh.Ledger != opening.Ledger || fresh.ID == opening.ID {
		t.Fatal("同账重建未换号")
	}
	t.Log("同账另号重建完成")

	done, _ := v.finish331(in, v.step(in, task, "advance"))
	if done["calculated"] != float64(1) || done["incomplete"] != float64(1) {
		t.Fatal("同账换号后未隔离本人")
	}
	v.checkAmounts(t, who, in, map[string]string{y.sample.person: "请由有权经办人核对本期扣缴资料及评估"})
	s.replaceOnce332(t, in, y.sample.person, 1804350)
	s.compareAll(t, in)
	if x.f.scalar("SELECT count(*) FROM tax.regular_assessment WHERE revision=$1", ref.ID) != 1 || x.f.scalar("SELECT count(*) FROM tax.promise") != 0 {
		t.Fatal("原评估丢失或已承诺")
	}
}
