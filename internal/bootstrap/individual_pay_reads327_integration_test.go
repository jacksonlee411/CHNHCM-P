//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	staffdb "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func TestIndividualPayReads327(t *testing.T) {
	x := jointPayrollNamed(t, "甲常规净薪")
	checkIndividualReads327(t, x, 1)
	x.additionalGradedPost("2025-07-01", x.grade)
	checkIndividualReads327(t, x, 2)
}

func checkIndividualReads327(t *testing.T, x *payrollCase, size int) {
	t.Helper()
	db := x.f
	tr := new(evidenceTrace327)
	cfg := db.runtime.Pool.Config().ConnConfig.Copy()
	cfg.Tracer = tr
	conn, err := pgx.ConnectConfig(db.ctx, cfg)
	must(t, err)
	defer conn.Close(db.ctx)
	tx, err := conn.Begin(db.ctx)
	must(t, err)
	defer tx.Rollback(db.ctx)
	payroll := db.runtime.Payroll.(*paydb.Store)
	g, err := payroll.Guard(db.ctx, tx, resultCredentials(t, x.b))
	must(t, err)
	ctx := dbtx.With(g.Bind(db.ctx), tx)
	person := x.sample.person
	var today, enterprise string
	must(t, tx.QueryRow(ctx, "SELECT (clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date::text,enterprise_id::text FROM organization.enterprise WHERE instance_id=$1", db.instance).Scan(&today, &enterprise))
	span := f.Period{From: "2025-07-01", Until: "2025-08-01"}
	staff := *payroll.BalancePosts.(*staffdb.Store)
	auth := staff.EmploymentQuery
	denied := false
	checks := 0
	staff.EmploymentQuery = func(ctx context.Context, tx pgx.Tx, who, action string, v a.QueryTerm, write bool, fields ...string) (bool, error) {
		checks++
		allowed, e := auth(ctx, tx, who, action, v, write, fields...)
		return allowed && !denied, e
	}
	resolve := func(scope context.Context, day string, expect int) int {
		t.Helper()
		checks = 0
		m := new(evidenceCalls327)
		tr.active = m
		start := time.Now()
		row, e := staff.PayAssignment(scope, enterprise, g.Principal().ID, x.id, day, today, false)
		tr.active = nil
		if denied {
			if !errors.Is(e, st.PayAssignmentDenied) || row.Person != "" {
				t.Fatal("复用原件越过现权", e)
			}
		} else if e != nil || row.Assignment != x.id || row.Person != person {
			t.Fatal("任职读取", day, e)
		}
		t.Log("任职数、任职日、是否拒绝、驱动、SQL、批、原身份、现权", size, day, denied, m.calls, m.sql, m.batches, m.identity, checks, time.Since(start))
		if expect == 0 && (m.calls > 2 || m.sql > 2 || m.batches != 0) {
			t.Fatal("受保护名册内任职查询超限", size, day, m.calls, m.sql, m.batches)
		}
		if checks != 1 || m.identity != expect {
			t.Fatal("任职复用或核权异常", checks, m.identity, expect)
		}
		return m.calls
	}
	capture := func(scope context.Context, owner string) context.Context {
		chosen := staff.IndividualPayReads(scope, span, today, owner)
		rows, e := staff.StatutoryPeriods(chosen, person, span)
		must(t, e)
		posts := map[string]bool{}
		for _, r := range rows {
			posts[r.Assignment] = true
		}
		if len(posts) != size || !posts[x.id] {
			t.Fatal("完整任职集合", len(posts), size)
		}
		return chosen
	}
	ordinary := resolve(ctx, span.From, 1)
	sub, e := tx.Begin(ctx)
	must(t, e)
	rolled := capture(dbtx.With(ctx, sub), person)
	must(t, sub.Rollback(ctx))
	resolve(dbtx.With(rolled, tx), span.From, 1)
	resolve(capture(ctx, f.NewID()), span.From, 1)
	active := capture(ctx, person)
	if n := resolve(active, span.From, 0); n >= ordinary {
		t.Fatal("复用未减少调用", n, ordinary)
	}
	resolve(active, "2025-07-31", 0)
	resolve(active, "2025-08-01", 1)
	resolve(active, today, 1)
	denied = true
	resolve(active, span.From, 0)
	must(t, g.ValidateUse())
}
