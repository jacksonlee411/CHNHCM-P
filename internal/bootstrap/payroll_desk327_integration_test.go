//go:build integration

package bootstrap_test

import (
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPayrollDeskRead327(t *testing.T) {
	deskSample327(t, 20, func(x *payrollCase, n int) {
		if n == 1 || n == 20 {
			x.deskCheck327(n)
		}
	})
}

func deskSample327(t *testing.T, n int, check func(*payrollCase, int)) {
	x := jointPayrollNamed(t, "合成人员0000")
	x.f.runtime.StopDraftCleanupForCapacity()
	x.group = x.group326("EAST")
	west := x.group326("WEST")
	const month = "2025-05"
	const day = "2024-01-01"
	x.memberCalendar(x.group, month, "", "", "")
	x.memberCalendar(west, month, "", "", "")
	x.mapping(1, "")
	for i := 0; i < n; i++ {
		y := x
		if i > 0 {
			y = x.hire326(i)
			y.pay = "/api/v1/compensation/assignments/" + y.id + "/base-pay"
			x.f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history','first','adjust','correct','withdraw','use'])", x.f.instance, x.b.subject, y.id)
			root := "/api/v1/assignments/" + y.id
			term := x.b.call("GET", root+"?businessAt="+day, nil, "", 200)
			if current, _ := term["state"].(planBody)["grade"].(planBody); current == nil {
				x.b.call("POST", root+"/grade-records", planBody{"businessDate": day, "expectedSourceVersion": term["sourceVersion"], "grade": x.grade, "notice": "合成任用职级"}, f.NewID(), 200)
			}
		}
		g := x.group
		if i%2 == 1 {
			g = west
		}
		y.membership(g, may326, "合成归组", "")
		y.award("FIRST", day, fmt.Sprint(5000+i), nil)
		check(x, i+1)
	}
}

type deskTrace327 struct {
	trace326
	wire, heads, jobs, people atomic.Int64
	groups, members           atomic.Int64
	group, member             atomic.Pointer[pgx.TraceQueryStartData]
	head, job                 atomic.Pointer[pgx.TraceQueryStartData]
}

func (tr *deskTrace327) TraceQueryStart(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	switch {
	case strings.HasPrefix(q.SQL, "SELECT payroll.membership_original_value(instance_id,revision),lower("):
		tr.members.Add(1)
		q.Args = append([]any(nil), q.Args...)
		tr.member.Store(&q)
	case strings.HasPrefix(q.SQL, "SELECT payroll.group_original_value(instance_id,revision),lower("):
		tr.groups.Add(1)
		q.Args = append([]any(nil), q.Args...)
		tr.group.Store(&q)
	case strings.Contains(q.SQL, "FOR SHARE OF h") && strings.Contains(q.SQL, "staffing.employment_action"):
		tr.heads.Add(1)
		q.Args = append([]any(nil), q.Args...)
		tr.head.Store(&q)
	case strings.Contains(q.SQL, "SELECT source_id,publication FROM staffing.job_published_head"):
		tr.jobs.Add(1)
		q.Args = append([]any(nil), q.Args...)
		tr.job.Store(&q)
	case strings.HasPrefix(q.SQL, "SELECT person_id FROM staffing.assignment WHERE instance_id="):
		tr.people.Add(1)
	}
	return tr.trace326.TraceQueryStart(ctx, c, q)
}

// The reference keeps all original M04 methods but omits the optional
// request-local reuse. Compare the complete HTTP response on the same data.
type deskReference327 struct{ st.PayAssignments }

func (x *payrollCase) deskCheck327(n int) {
	h, t := x.f, x.t
	t.Helper()
	store := h.runtime.Payroll.(*paydb.Store)
	old, posts := store.Pool, store.Assignments
	defer func() { store.Pool, store.Assignments = old, posts }()
	var baseline planBody
	var prior int64
	for _, reference := range []bool{true, false} {
		tr := new(deskTrace327)
		cfg := old.Config()
		cfg.ConnConfig.Tracer = tr
		countExchanges327(cfg.ConnConfig, &tr.wire)
		pool, e := pgxpool.NewWithConfig(h.ctx, cfg)
		must(t, e)
		store.Pool, store.Assignments = pool, posts
		if reference {
			store.Assignments = deskReference327{posts}
		}
		at := time.Now()
		body := x.b.call("GET", payrollAPI+"/workbench?pageSize=20", nil, "", 200)
		elapsed := time.Since(at)
		pool.Close()
		tr.reconcile(t, true)
		rows, _ := body["terms"].([]any)
		if body["total"] != float64(n) || len(rows) != n {
			t.Fatal("工作台人员或行数", n, body["total"], len(rows))
		}
		seen := map[string]bool{}
		for _, r := range rows {
			seen[r.(planBody)["name"].(string)] = true
		}
		for i := range n {
			if !seen[fmt.Sprintf("合成人员%04d", i)] {
				t.Fatal("工作台缺少预定人员", i)
			}
		}
		t.Log("工作台人数、逐次读取、取人员、任职头、职务、驱动、SQL、往返、耗时", n, reference, tr.people.Load(), tr.heads.Load(), tr.jobs.Load(), tr.calls.Load(), tr.sql.Load(), tr.wire.Load(), elapsed)
		t.Log("归组分摊、薪资组期间", n, reference, tr.members.Load(), tr.groups.Load())
		if reference {
			baseline = body
			prior = tr.calls.Load()
			continue
		}
		if !reflect.DeepEqual(body, baseline) {
			t.Error("工作台复用后资料、权限或顺序改变", n)
		}
		if tr.members.Load() != int64(n) || tr.groups.Load() != int64(min(2, n)) {
			t.Error("同一任职或薪资组反复读取", n, tr.members.Load(), tr.groups.Load())
		}
		if tr.heads.Load() != int64(n) || tr.jobs.Load() != 1 || tr.people.Load() != int64(n) || tr.calls.Load() >= prior || tr.wire.Load() == 0 {
			t.Error("工作台重复读取或缺少测量", n)
		}
		for table, q := range map[string]*pgx.TraceQueryStartData{"assignment_head": tr.head.Load(), "job": tr.job.Load(), "membership_revision": tr.member.Load(), "group_revision": tr.group.Load()} {
			if q == nil {
				t.Fatal("未捕获读取", table)
			}
			must(t, pgx.BeginFunc(h.ctx, old, func(tx pgx.Tx) error {
				rows, e := tx.Query(h.ctx, q.SQL, q.Args...)
				if e != nil {
					return e
				}
				for rows.Next() {
				}
				if e = rows.Err(); e != nil {
					return e
				}
				for _, mode := range []string{"force_custom_plan", "force_generic_plan"} {
					if _, e = tx.Exec(h.ctx, "SET LOCAL plan_cache_mode="+mode); e != nil {
						return e
					}
					plan := taxPrepared327(t, h.ctx, tx, *q)
					// The job_published_head view expands to both the head and its
					// publication. Count the underlying job records, once per role.
					limit := float64(1)
					if table == "job" {
						limit = 2
					}
					if table == "membership_revision" || table == "group_revision" {
						limit = float64(max(8, 4*n))
					}
					if read := plan.total[table]; read < 1 || read > limit {
						t.Error("工作台原件访问异常", table, read, limit)
					}
				}
				return nil
			}))
		}
	}
}
