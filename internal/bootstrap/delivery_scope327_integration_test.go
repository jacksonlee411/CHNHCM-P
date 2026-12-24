//go:build integration

package bootstrap_test

import (
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	payrollpg "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"reflect"
	"slices"
	"time"
)

// Compare the actual public selections in one transaction, before any
// failure injection. The full population is the independent comparison.
func (x *payrollCase) checkDelivery327(tr *bonusTrace327, span f.Period, unrelated bool, posts ...string) {
	t, h := x.t, x.f
	t.Helper()
	store := h.runtime.Payroll.(*payrollpg.Store)
	tx, err := h.runtime.Pool.Begin(t.Context())
	must(t, err)
	defer tx.Rollback(t.Context())
	ctx := dbtx.With(t.Context(), tx)
	person := x.sample.person
	for _, bad := range []c.DeliverySelection{{}, {Person: "invalid"}, {Assignment: "invalid"}, {Person: person, Assignment: x.id}, {Person: person, WholePeriod: true}, {Assignment: x.id, WholePeriod: true}} {
		if _, err := store.Feed.PeriodDeliveries(ctx, span, bad); err == nil {
			t.Fatal("无效待遇范围被采用")
		}
	}
	for _, sel := range []c.DeliverySelection{{Person: f.NewID()}, {Assignment: f.NewID()}} {
		none, e := store.Feed.PeriodDeliveries(ctx, span, sel)
		must(t, e)
		if len(none) != 0 {
			t.Fatal("空范围返回了待遇")
		}
	}
	get := func(kind string, sel c.DeliverySelection) []c.PeriodDelivery {
		t.Helper()
		start := tr.begin()
		rows, e := store.Feed.PeriodDeliveries(ctx, span, sel)
		must(t, e)
		calls, sql := tr.calls.Load()-start.calls, tr.sql.Load()-start.sql
		counts := []int64{tr.periods.Load(), tr.posts.Load(), tr.whole.Load(), tr.allowance.Load(), tr.allowPost.Load(), tr.allowAll.Load(), tr.reads.Load(), tr.byAssignment.Load(), tr.byRoster.Load()}
		t.Logf("待遇取件 %s 按人/岗/全期 基本工资 津贴 授予 %v 行 %d 调用 %d SQL %d 批 %d 耗时 %v", kind, counts, len(rows), calls, sql, tr.batches.Load(), time.Since(start.at))
		var expected []int64
		switch kind {
		case "本人":
			expected = []int64{1, 0, 0, 1, 0, 0, 1, 0, 0}
		case "任职":
			expected = []int64{0, 1, 0, 0, 1, 0, 0, 1, 0}
		case "全期":
			expected = []int64{0, 0, 1, 0, 0, 1, 0, 0, 1}
		}
		if !slices.Equal(counts, expected) || calls != 5 || sql != 5 || tr.batches.Load() != 0 {
			t.Fatal("待遇来源超出三次读取和两次发布锁", counts)
		}
		x.deliveryPlan327(sel, span, tr.baseQuery.Load(), tr.allowanceQuery.Load(), tr.grantQuery.Load())
		return rows
	}
	all := get("全期", c.DeliverySelection{WholePeriod: true})
	selectRows := func(include func(c.Delivery) bool) []c.PeriodDelivery {
		var selected []c.PeriodDelivery
		for _, r := range all {
			if include(r.Delivery) {
				selected = append(selected, r)
			}
		}
		return selected
	}
	equal := func(a, b []c.PeriodDelivery) bool {
		return slices.EqualFunc(a, b, func(x, y c.PeriodDelivery) bool { return reflect.DeepEqual(x, y) })
	}
	mine := get("本人", c.DeliverySelection{Person: person})
	if len(mine) == 0 || unrelated && len(all) <= len(mine) || !equal(mine, selectRows(func(d c.Delivery) bool { return d.Person == person })) {
		t.Fatal("本人待遇与全期有效发布不符", len(mine), len(all))
	}
	for _, id := range posts {
		if !equal(get("任职", c.DeliverySelection{Assignment: id}), selectRows(func(d c.Delivery) bool { return d.Assignment == id })) {
			t.Fatal("任职待遇与全期有效发布不符", id)
		}
	}
}

func (x *payrollCase) deliveryPlan327(sel c.DeliverySelection, span f.Period, queries ...*pgx.TraceQueryStartData) {
	t, h := x.t, x.f
	t.Helper()
	counts := map[string]float64{}
	for _, table := range []string{"award_original_quote_step", "award_effective_quote_step", "allowance_event_quote_step", "allowance_part_quote_step"} {
		t.Log("薪档步长明细", table, h.scalar("SELECT count(*) FROM "+pgx.Identifier{"compensation", table}.Sanitize()))
	}
	// Per-assignment reads resolve the latest assignment after publishing.
	// For a person the search is limited at the owner, including old parts.
	allow := h.scalar("SELECT count(DISTINCT source_id) FROM compensation.allowance_outbox WHERE instance_id=$1 AND ($2='' OR person_id=NULLIF($2,'')::uuid)", h.instance, sel.Person)
	awards := h.scalar(`SELECT count(*) FROM compensation.award_period p
 JOIN compensation.award_delivery d USING(instance_id,assignment_id,award_id,revision)
 WHERE p.instance_id=$1 AND d.purpose='BASE_PAY' AND p.valid_period && daterange($2::date,$3::date,'[)')
 AND ($4='' OR d.person_id=NULLIF($4,'')::uuid) AND ($5='' OR p.assignment_id=NULLIF($5,'')::uuid)`, h.instance, span.From, span.Until, sel.Person, sel.Assignment)
	grants := h.scalar("SELECT count(*) FROM compensation.bonus_grant WHERE instance_id=$1 AND effective_date>=$2 AND effective_date<$3 AND ($4='' OR person_id=NULLIF($4,'')::uuid)", h.instance, span.From, span.Until, sel.Person)
	probe := func(name string, times int, rows float64) {
		limit := map[string]int{"cte:parts": allow, "cte:latest": allow, "award_period": awards, "award_delivery": awards, "allowance_outbox": allow, "allowance_event_part": allow, "bonus_grant": grants, "bonus_grant_revision": grants, "bonus_outbox": grants, "bonus_revision_outbox": grants}
		if times > 0 && rows == 0 {
			t.Log("空探查", name, times)
		}
		if n, ok := limit[name]; ok && times > max(1, n) {
			t.Errorf("关联循环 %s %d 超过相交待遇、津贴来源或授予数 %d", name, times, n)
		}
	}
	for _, q := range queries {
		if q == nil {
			t.Fatal("本期待遇查询缺失")
		}
		rows, e := h.runtime.Pool.Query(h.ctx, "EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) "+q.SQL, q.Args...)
		must(t, e)
		measurePlan326(t, rows, "", probe, counts)
	}
	for name, v := range counts {
		total := h.scalar("SELECT count(*) FROM " + pgx.Identifier{"compensation", name}.Sanitize())
		t.Logf("待遇表 %s 访问 %.0f 表行 %d", name, v, total)
		if v > float64(2*total) {
			t.Errorf("待遇表累计访问超过本表两倍 %s", name)
		}
	}
}

// This intentional loss of a publication exists only in a transaction
// rolled back on the disposable test database, after normal processing.
func (x *payrollCase) requireCurrentPublication327(revision any) {
	t, h := x.t, x.f
	t.Helper()
	tx, e := h.admin.Begin(t.Context())
	must(t, e)
	defer tx.Rollback(t.Context())
	_, e = tx.Exec(t.Context(), "ALTER TABLE compensation.bonus_revision_outbox DISABLE TRIGGER USER")
	must(t, e)
	n, e := tx.Exec(t.Context(), "DELETE FROM compensation.bonus_revision_outbox WHERE instance_id=$1 AND revision_id=$2", h.instance, revision)
	must(t, e)
	if n.RowsAffected() != 1 {
		t.Fatal("未命中最新授予修订")
	}
	store := h.runtime.Payroll.(*payrollpg.Store)
	span := f.Period{From: "2027-09-01", Until: "2027-10-01"}
	ctx := dbtx.With(t.Context(), tx)
	if _, e := store.Feed.PeriodDeliveries(ctx, span, c.DeliverySelection{Person: x.sample.person}); e == nil {
		t.Fatal("末版未发布仍交付本人待遇")
	}
	rows, e := store.Feed.PeriodDeliveries(ctx, span, c.DeliverySelection{WholePeriod: true})
	must(t, e)
	if !slices.ContainsFunc(rows, func(d c.PeriodDelivery) bool {
		return d.Bonus != nil && d.Bonus.Person == x.sample.person && !d.Bonus.Withdrawn
	}) {
		t.Fatal("缺发布时全期读取未保留原口径")
	}
	t.Log("撤回末版缺发布，本人当期拒绝，原全期仅取已发布版本")
}
