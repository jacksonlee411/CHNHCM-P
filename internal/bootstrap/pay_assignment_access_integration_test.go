//go:build integration

package bootstrap_test

import (
	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	"context"
	"errors"
	"net/url"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	staffdb "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func TestPayAssignmentAccessOutcomes(t *testing.T) {
	p := newPayScopeScenario(t)
	staff := p.runtime.Hires.(*staffdb.Store)
	const day = "2026-12-01"
	const today = "2026-12-16"
	p.today(today)
	origin, err := url.Parse(p.server.URL)
	must(t, err)
	cred := a.Credentials{Token: p.clerk.client.Jar.Cookies(origin)[0].Value, CSRF: p.clerk.csrf}
	// Keep the real assignment entry, original segment, and the live
	// management date separate, then advance the simulated department clock.
	acrossDay := func(independent bool) {
		t.Helper()
		for _, original := range []bool{false, true} {
			func() {
				tx, e := p.admin.Begin(p.ctx)
				must(t, e)
				defer tx.Rollback(p.ctx)
				g, e := p.clock.Guard(p.ctx, tx, cred)
				must(t, e)
				ctx := dbtx.With(g.Bind(p.ctx), tx)
				from := p.clock.Clock()
				post, e := staff.PayAssignment(ctx, p.enterprise, p.account, p.secondary, day, today, false)
				must(t, e)
				if !post.Active || post.CurrentDepartment != p.operations || post.SegmentFrom > day {
					t.Fatal("wrong original segment")
				}
				if original {
					// A fresh guard ensures the ordinary read cannot supply the
					// dependency that the original-term read itself must retain.
					g, e = p.clock.Guard(p.ctx, tx, cred)
					must(t, e)
					ok, e := staff.OriginalTermProbe(dbtx.With(g.Bind(p.ctx), tx), tx, g, from, post)
					must(t, e)
					if !ok {
						t.Fatal("original employment denied")
					}
				}
				must(t, g.ValidateUse())
				accessdb.SetIntegrationDepartmentDay(g, from.AddDate(0, 0, 1))
				check := g.ValidateUse()
				var problem *f.Fault
				if independent && check != nil || !independent && (!errors.As(check, &problem) || problem.Status != 403) {
					t.Fatalf("original=%t independent=%t check=%v", original, independent, check)
				}
				t.Log("13 原作用段、独立许可、跨日复查", original, independent, check)
			}()
		}
	}
	acrossDay(true)
	func() {
		first, e := p.admin.Begin(p.ctx)
		must(t, e)
		defer first.Rollback(p.ctx)
		tx := &censusTx326{Tx: first}
		g, e := p.clock.Guard(p.ctx, tx, cred)
		must(t, e)
		ctx, rows, e := staff.PayPopulation(dbtx.With(g.Bind(p.ctx), tx), []string{p.x.person}, f.Period{From: day, Until: "2027-01-01"}, today)
		must(t, e)
		if len(rows) != 1 || rows[0].Err != nil || len(rows[0].Periods) < 2 {
			t.Fatal("任职名册", rows)
		}
		check := func(cx context.Context, current *censusTx326, d string, writing bool, want int) {
			t.Helper()
			current.reads = 0
			post, err := staff.PayAssignment(cx, p.enterprise, p.account, p.secondary, day, d, writing)
			must(t, err)
			if current.reads != want || post.Assignment != p.secondary || !post.Active {
				t.Fatal("批量任职依据跨越读取边界", d, writing, current.reads, want)
			}
		}
		check(ctx, tx, today, false, 0)
		check(ctx, tx, today, true, 1)
		check(ctx, tx, "2026-12-17", false, 1)
		second, e := p.admin.Begin(p.ctx)
		must(t, e)
		defer second.Rollback(p.ctx)
		fresh := &censusTx326{Tx: second}
		g, e = p.clock.Guard(p.ctx, fresh, cred)
		must(t, e)
		check(dbtx.With(g.Bind(ctx), fresh), fresh, today, false, 1)
	}()
	// Only the private test database is used. Missing evidence is injected
	// inside the transaction and never committed.
	probe := func(run func(context.Context, pgx.Tx)) {
		t.Helper()
		tx, err := p.admin.Begin(p.ctx)
		must(t, err)
		defer tx.Rollback(p.ctx)
		g, err := p.clock.Guard(p.ctx, tx, cred)
		must(t, err)
		run(dbtx.With(g.Bind(p.ctx), tx), tx)
	}
	checkHidden := func(err, want error) {
		t.Helper()
		var problem *f.Fault
		if !errors.Is(err, want) || !errors.As(err, &problem) || *problem != *f.Fail(404, "ASSIGNMENT_UNAVAILABLE", "所选任职不可用") {
			t.Fatal("internal outcome or public denial changed", err)
		}
	}
	posts := func(ctx context.Context) ([]st.PayAssignment, error) {
		return staff.PayPersonPosts(ctx, p.enterprise, p.account, p.x.person, day, today)
	}
	const remove = `DELETE FROM staffing.assignment_segment s USING staffing.assignment_head h
		WHERE (s.instance_id,s.assignment_id,s.version)=(h.instance_id,h.assignment_id,h.version)
		AND h.instance_id=$1 AND h.assignment_id=$2`
	probe(func(ctx context.Context, tx pgx.Tx) {
		list, err := posts(ctx)
		must(t, err)
		if len(list) != 2 {
			t.Fatal("missing initial post")
		}
		_, err = tx.Exec(ctx, "ALTER TABLE staffing.assignment_segment DISABLE TRIGGER immutable_fact")
		must(t, err)
		tag, err := tx.Exec(ctx, remove+" AND s.period @> '2026-12-01'::date", p.instance, p.secondary)
		must(t, err)
		if tag.RowsAffected() != 1 {
			t.Fatal("missing gap fixture")
		}
		gap, err := staff.PayAssignment(ctx, p.enterprise, p.account, p.secondary, day, today, false)
		must(t, err)
		if gap.Active || gap.NextChange != today || gap.CurrentDepartment != p.operations {
			t.Fatal("lost gap boundary or management day", gap.NextChange)
		}
		list, err = posts(ctx)
		must(t, err)
		if len(list) != 1 || list[0].Assignment != p.main {
			t.Fatal("wrong gap exclusion")
		}
		_, err = tx.Exec(ctx, remove, p.instance, p.secondary)
		must(t, err)
		list, err = posts(ctx)
		checkHidden(err, st.PayAssignmentUnpublished)
		if list != nil {
			t.Fatal("missing placement returned partial census")
		}
	})
	probe(func(ctx context.Context, tx pgx.Tx) {
		before, e := staff.GrantTerms(ctx, "enterprise", p.enterprise, p.secondary, today, true)
		must(t, e)
		if len(before) != 1 || before[0].CurrentGrade != p.grade || before[0].MissingPlacement {
			t.Fatal("缺原始职级基准")
		}
		_, e = tx.Exec(ctx, "ALTER TABLE staffing.assignment_segment DISABLE TRIGGER immutable_fact")
		must(t, e)
		tag, e := tx.Exec(ctx, `UPDATE staffing.assignment_segment s SET grade_is_object=false FROM staffing.assignment_head h
 WHERE (s.instance_id,s.assignment_id,s.version)=(h.instance_id,h.assignment_id,h.version)
 AND h.instance_id=$1 AND h.assignment_id=$2 AND s.period @> $3::date AND s.grade_id IS NOT NULL`, p.instance, p.secondary, today)
		must(t, e)
		if tag.RowsAffected() != 1 {
			t.Fatal("未改变职级原件标识")
		}
		after, e := staff.GrantTerms(ctx, "enterprise", p.enterprise, p.secondary, today, true)
		must(t, e)
		if len(after) != 1 || after[0].CurrentGrade != "" || !after[0].MissingPlacement {
			t.Fatal("旧职级列不能覆盖缺失的发布原件")
		}
		term, found, e := staff.HRServiceReportTermAt(ctx, p.secondary, today)
		must(t, e)
		if !found || term.Grade != "" {
			t.Fatal("报表不得使用未发布的职级")
		}

	})
	probe(func(ctx context.Context, tx pgx.Tx) {
		// Withhold the publication in this transaction only. Keep the assignment
		// segment unchanged, so a reader using just its job ID would still pass.
		row, err := staff.PayAssignment(ctx, p.enterprise, p.account, p.secondary, day, today, false)
		must(t, err)
		if row.JobSource == "" || !f.ValidID(row.Job) {
			t.Fatal("missing job baseline")
		}
		_, err = tx.Exec(ctx, `CREATE OR REPLACE VIEW staffing.job_published_head AS
 SELECT h.instance_id,h.enterprise_id,h.id,h.code,h.source_id,h.source_no,h.first_date,v.publication
 FROM staffing.job h JOIN staffing.job_publication v ON (v.instance_id,v.object_id,v.source_id)=(h.instance_id,h.id,h.source_id)
 WHERE h.id <> '`+row.Job+`'::uuid`)
		must(t, err)
		_, err = staff.PayAssignment(ctx, p.enterprise, p.account, p.secondary, day, today, false)
		checkHidden(err, st.PayAssignmentUnpublished)
		terms, err := staff.GrantTerms(ctx, "enterprise", p.enterprise, p.secondary, today, true)
		must(t, err)
		if len(terms) != 1 || !terms[0].MissingPlacement {
			t.Fatal("缺职务发布时管理核对不得报告资料完整")
		}
	})
	p.revoke(p.secondaryEmploymentGrant)
	departmentGrant := p.grant(p.queryManager.role("employment", "department", p.operations), p.secondary, "duty", nil)
	acrossDay(false)
	p.revoke(departmentGrant)
	probe(func(ctx context.Context, tx pgx.Tx) {
		list, err := posts(ctx)
		must(t, err)
		if len(list) != 1 || list[0].Assignment != p.main {
			t.Fatal("denied secondary post changed main post")
		}
		_, err = staff.PayAssignment(ctx, p.enterprise, p.account, p.secondary, day, today, false)
		checkHidden(err, st.PayAssignmentDenied)
		_, err = staff.PayAssignment(ctx, p.enterprise, p.account, f.NewID(), day, today, false)
		checkHidden(err, st.PayAssignmentAbsent)
		_, err = tx.Exec(ctx, "DELETE FROM staffing.assignment_head WHERE instance_id=$1 AND assignment_id=$2", p.instance, p.secondary)
		must(t, err)
		list, err = posts(ctx)
		checkHidden(err, st.PayAssignmentUnpublished)
		if list != nil {
			t.Fatal("missing publication returned partial census")
		}
	})
	probe(func(ctx context.Context, tx pgx.Tx) {
		must(t, tx.Rollback(ctx))
		list, err := posts(ctx)
		if list != nil || !errors.Is(err, pgx.ErrTxClosed) {
			t.Fatal("lost storage error", err)
		}
	})
}

func checkServiceDay326(t *testing.T, p *payScopeScenario, day string) {
	t.Helper()
	origin, err := url.Parse(p.server.URL)
	must(t, err)
	cred := a.Credentials{Token: p.clerk.client.Jar.Cookies(origin)[0].Value, CSRF: p.clerk.csrf}
	raw, err := p.admin.Begin(p.ctx)
	must(t, err)
	defer raw.Rollback(p.ctx)
	tx := &censusTx326{Tx: raw}
	g, err := p.clock.Guard(p.ctx, tx, cred)
	must(t, err)
	ctx := dbtx.With(g.Bind(p.ctx), tx)
	var now time.Time
	must(t, tx.QueryRow(ctx, "select clock_timestamp()").Scan(&now))
	now = now.In(f.Shanghai)
	today := now.Format(time.DateOnly)
	staff := p.runtime.Hires.(*staffdb.Store)
	effective, err := time.Parse(time.DateOnly, day)
	must(t, err)
	ctx, _, err = staff.PayPopulation(ctx, []string{p.x.person}, f.Period{From: day, Until: effective.AddDate(0, 0, 1).Format(time.DateOnly)}, today)
	must(t, err)
	tx.reads = 0
	post, fact, err := staff.ServicePayAssignment(ctx, g, p.enterprise, p.secondary, day, today, false)
	must(t, err)
	if tx.reads != 1 || !post.Active || fact.Day != today || post.Assignment != p.secondary || day == today {
		t.Fatal("service and payroll date mismatch")
	}
	must(t, g.ValidateUse())
	midnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, f.Shanghai)
	if !accessdb.IntegrationDateChecks(g, midnight.Add(-time.Nanosecond)) || accessdb.IntegrationDateChecks(g, midnight) {
		t.Fatal("employee service assignment crossed midnight")
	}
	t.Log("13 HR 服务实际入口，采用日期", day, "管理日", today, "零点需重新判定")
}
