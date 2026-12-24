//go:build integration

package bootstrap_test

import (
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// The selected month predates the current management day. Every
// selection uses the real accumulator endpoint and the current grant.
func TestPayrollDepartmentScope327(t *testing.T) {
	x := jointPayrollNamed(t, "合成人员0000")
	db := x.f
	group := x.group326("DEPT327")
	x.membership(group, may326, "五月工资", "")
	deps := x.departments326()
	x.moveTo326([]*payrollCase{x}, deps[2], "2025-04-01")
	m := x.periodClerkFor("合成人员0000")
	m.issue326(m.payrollRole("工资查阅", "payroll.read"), group)
	balanceRole := m.payrollRole("累计查阅", "payroll.accumulator.read")
	long := m.issue326(balanceRole, group)
	var directed string
	for _, grant := range viewMgmt(t, m.root, "grants?subject="+m.account).Grants {
		if grant.Purpose == "employment" {
			directed = grant.ID
		}
	}
	if directed == "" {
		t.Fatal("缺原任职授权")
	}
	role := m.role("employment", "assignment_population", m.instance)
	issue := func(ancestor, grade string, from, until *time.Time) string {
		scope := &a.PayScope{Departments: []a.ScopeValue{{ID: ancestor, Children: true}}, PlanMode: "none", Grades: []a.ScopeValue{}, Plans: []a.ScopeValue{}}
		if grade != "" {
			scope.Grades = append(scope.Grades, a.ScopeValue{ID: grade})
		}
		req := a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: role.ID, ConfigID: role.ID, Source: "duty", PayScope: scope, From: from, Until: until}
		if until != nil {
			req.Source = "proxy"
		}
		return m.cmd(m.root, req, 200)["target"].(string)
	}
	active := issue(deps[1], "", nil, nil)
	path := payrollAPI + "/choices?purpose=person&businessAt=" + may326 + "&payerId=" + x.sample.entity + "&page=1"
	read := func(want int) {
		t.Helper()
		trace := new(trace326)
		stop := x.observe326(trace)
		defer stop()
		if want > 0 {
			m.expectMay326(x.sample.entity, 1, "", x)
		} else {
			m.expectMay326(x.sample.entity, 1, "")
		}
		heads, segments := trace.timings["departmentHead"].statements, trace.timings["department"].statements
		t.Log("入选、头、段", want, heads, segments)
		if heads != segments || heads != 3*want {
			t.Fatal("部门路径开销异常")
		}
	}
	read(1)
	// Temporarily remove or contradict projection rows only on the fresh
	// database. Restore each complete segment set before the next case.
	// Obtain both non-active states from normal department commands.
	// Only the inconsistent edge from an active child is a test fault.
	create := func(code, day string) planBody {
		body := departmentCreateBody(code, x.sample.bu)
		body["effectiveDate"] = day
		return x.b.call("POST", "/api/v1/departments", body, f.NewID(), 201)
	}
	future := create("FUTURE327", "2099-01-01")
	stopped := create("STOPPED327", "2024-01-01")
	x.b.call("POST", "/api/v1/departments/"+stopped["departmentId"].(string)+"/deactivate", planBody{
		"expectedSourceVersion": stopped["sourceVersion"], "anchorRecordId": stopped["targetRecordId"],
		"effectiveDate": "2025-01-01", "operationType": "DEACTIVATE", "operationReason": "ORG_RESTRUCTURING"}, f.NewID(), 201)
	var columns string
	must(t, db.admin.QueryRow(db.ctx, "SELECT string_agg(quote_ident(attname),',' ORDER BY attnum) FROM pg_attribute WHERE attrelid='organization.department_read_segment'::regclass AND attnum>0 AND NOT attisdropped AND attgenerated=''").Scan(&columns))
	for _, bad := range []struct {
		name, change string
		index        int
	}{
		{"缺起点", "DELETE FROM organization.department_read_segment WHERE object_id=$1", 2},
		{"缺父", "DELETE FROM organization.department_read_segment WHERE object_id=$1", 1},
		{"错父", "UPDATE organization.department_read_segment SET q_parent='" + deps[0] + "' WHERE object_id=$1", 2},
		{"父状态不符", "UPDATE organization.department_read_segment SET q_state='inactive' WHERE object_id=$1", 1},
		{"父首日不符", "UPDATE organization.department_read_segment SET q_first_date='2099-01-01' WHERE object_id=$1", 1},
		{"not_effective", "UPDATE organization.department_read_segment SET q_parent='" + future["departmentId"].(string) + "' WHERE object_id=$1", 2},
		{"inactive", "UPDATE organization.department_read_segment SET q_parent='" + stopped["departmentId"].(string) + "' WHERE object_id=$1", 2},
	} {
		func() {
			ctx := db.ctx
			conn, e := db.admin.Acquire(ctx)
			must(t, e)
			defer conn.Release()
			_, e = conn.Exec(ctx, "CREATE TEMP TABLE saved_segments327 AS SELECT * FROM organization.department_read_segment WHERE object_id=$1", deps[bad.index])
			must(t, e)
			defer func() {
				tx, e := conn.Begin(ctx)
				must(t, e)
				defer tx.Rollback(ctx)
				_, e = tx.Exec(ctx, "DELETE FROM organization.department_read_segment WHERE object_id=$1", deps[bad.index])
				must(t, e)
				_, e = tx.Exec(ctx, "INSERT INTO organization.department_read_segment ("+columns+") SELECT "+columns+" FROM saved_segments327; DROP TABLE saved_segments327")
				must(t, e)
				must(t, tx.Commit(ctx))
			}()
			changed, e := conn.Exec(ctx, bad.change, deps[bad.index])
			must(t, e)
			if changed.RowsAffected() == 0 {
				t.Fatal("未命中投影", bad.name)
			}
			if bad.name == "not_effective" || bad.name == "inactive" {
				// Keep local segment consistency, so a stale-segment failure
				// cannot masquerade as the cross-department check.
				_, e = conn.Exec(ctx, "UPDATE organization.department_read_segment SET q_seal=q_stored_seal WHERE object_id=$1", deps[2])
				must(t, e)
				var count int
				must(t, conn.QueryRow(ctx, "SELECT count(*) FROM organization.department_read_segment c JOIN organization.department_read_segment p ON (p.instance_id,p.object_id)=(c.instance_id,c.q_parent) WHERE c.object_id=$1 AND c.q_state='active' AND p.q_state=$2 AND c.q_seal=c.q_stored_seal AND p.q_seal=p.q_stored_seal AND c.span @> (now() AT TIME ZONE 'Asia/Shanghai')::date AND p.span @> (now() AT TIME ZONE 'Asia/Shanghai')::date", deps[2], bad.name).Scan(&count))
				if count != 1 {
					t.Fatal("当日父子状态不满足前提", bad.name, count)
				}
			}
			status, reply, e := m.clerk.response("GET", path, nil, "")
			must(t, e)
			t.Log("保留直接任职权并核部门", bad.name, status, reply["code"])
			if status != 503 || len(reply) != 2 || reply["items"] != nil || reply["hasMore"] != nil {
				t.Fatal("不完整部门仍可产生名单", bad.name)
			}
		}()
	}
	read(1)
	m.revoke(directed)
	read(1)
	m.revoke(active)
	staff := staffing307{t, db, x.b}
	outside := staff.create("grade", "G327", "")["id"].(string)
	independent := issue(deps[1], outside, nil, nil)
	read(0)
	m.revoke(independent)
	// Department eligibility is first determined after the parent lock.
	// Balance access is already used before the lock and must span the wait.
	issueBalance := func(from, until *time.Time) string {
		scope := &a.PayrollScope{Payer: a.ScopeValue{ID: x.sample.entity}, Definition: a.ScopeValue{ID: group["definitionId"].(string)}, Groups: []a.ScopeValue{{ID: group["id"].(string)}}}
		req := a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: balanceRole, ConfigID: balanceRole, Source: "duty", Attribution: scope, From: from, Until: until}
		if until != nil {
			req.Source = "proxy"
		}
		return m.cmd(m.root, req, 200)["target"].(string)
	}
	for _, change := range []struct {
		balance, first bool
		gap            time.Duration
	}{{false, false, time.Second}, {false, true, 0}, {true, false, 0}, {true, false, time.Second}} {
		gap := change.gap
		func() {
			ctx := db.ctx
			var until time.Time
			must(t, db.admin.QueryRow(ctx, "SELECT clock_timestamp()+interval '6 seconds'").Scan(&until))
			from := until.Add(gap)
			var short, next string
			if change.balance {
				if long != "" {
					m.revoke(long)
					long = ""
				}
				department := issue(deps[1], "", nil, nil)
				defer m.revoke(department)
				short = issueBalance(nil, &until)
				next = issueBalance(&from, nil)
			} else if change.first {
				next = issue(deps[1], "", &from, nil)
				previous := m.clerk.call("GET", path, nil, "", 200)
				if items, _ := previous["items"].([]any); len(items) != 0 {
					t.Fatal("部门权尚未开始已有名单")
				}
			} else {
				short = issue(deps[1], "", nil, &until)
				next = issue(deps[1], "", &from, nil)
			}
			defer m.revoke(next)
			tx, e := db.admin.Begin(ctx)
			must(t, e)
			defer tx.Rollback(ctx)
			_, e = tx.Exec(ctx, "SELECT 1 FROM organization.department WHERE department_id=$1 FOR UPDATE", deps[1])
			must(t, e)
			done := make(chan jointReply, 1)
			go func() {
				code, body, e := m.clerk.response("GET", path, nil, "")
				done <- jointReply{code, body, e}
			}()
			waiter := payBlocked321(x, tx.Conn().PgConn().PID())
			var active bool
			must(t, tx.QueryRow(ctx, "SELECT clock_timestamp()<$1 AND query LIKE '%FROM organization.department AS hp%FOR SHARE%' FROM pg_stat_activity WHERE pid=$2", until, waiter).Scan(&active))
			if !active {
				t.Fatal("未在有效期内等上级")
			}
			if short != "" {
				waitForStoredGrantExpiry(t, db, tx, short)
			}
			_, e = tx.Exec(ctx, "SELECT pg_sleep_until($1::timestamptz)", from)
			must(t, e)
			must(t, tx.Commit(ctx))
			got := <-done
			must(t, got.err)
			t.Log("上级锁等待期间，累计权、首次、交接空档、HTTP", change.balance, change.first, gap, got.status, got.body["code"])
			if !change.balance || gap == 0 {
				if got.status != 200 || len(got.body["items"].([]any)) != 1 {
					t.Fatal("连续接替未保留名单")
				}
			} else if got.status != 403 || len(got.body) != 2 || got.body["items"] != nil {
				t.Fatal("中断仍有名单", got.status)
			}
			read(1)
		}()
	}
}
