//go:build integration

package bootstrap_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

// Queue the real requests behind a third transaction, observing both waiters
// in PostgreSQL before releasing it. Each new member starts outside May.
func TestPayrollMembershipOrders326(t *testing.T) {
	x := jointPayrollNamed(t, "主岗已入组")
	group := x.group326("MAY326")
	x.membership(group, may326, "五月已生效", "")
	m := x.newPeriodClerk()
	m.issue326(m.payrollRole("按月工资", "payroll.read"), group)
	m.issue326(m.payrollRole("按月累计", "payroll.accumulator.read"), group)
	visible := []*payrollCase{x}
	payer := x.sample.entity
	list := payrollAPI + "/choices?purpose=person&businessAt=" + may326 + "&payerId=" + payer + "&page=1"
	type reply struct {
		code int
		body planBody
		err  error
	}
	for i, writeFirst := range []bool{false, true} {
		y := x.hire326(i + 1)
		old := y.membership(group, "2025-06-01", "六月初始归组", "")
		m.employment326(y)
		m.expectMay326(payer, 1, "", visible...)
		held, err := x.f.admin.Begin(x.f.ctx)
		must(t, err)
		defer held.Rollback(x.f.ctx)
		_, err = held.Exec(x.f.ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "payroll/config/"+m.instance)
		must(t, err)
		pid := held.Conn().PgConn().PID()
		query, update := make(chan reply, 1), make(chan reply, 1)
		read := func() { c, b, e := m.clerk.response("GET", list, nil, ""); query <- reply{c, b, e} }
		write := func() {
			c, b, e := y.b.response("POST", y.term+"/membership", planBody{"from": may326, "basis": "五月补录", "expectedVersion": old["revision"], "shares": []planBody{{"groupId": group["id"], "percent": "100"}}}, f.NewID())
			update <- reply{c, b, e}
		}
		first, second := read, write
		if writeFirst {
			first, second = write, read
		}
		go first()
		waitForBlockedTransaction(t, x.f, pid)
		go second()
		deadline := time.Now().Add(4 * time.Second)
		for x.f.scalar("SELECT count(*) FROM pg_stat_activity WHERE $1::int=ANY(pg_blocking_pids(pid))", pid) < 2 {
			if time.Now().After(deadline) {
				t.Fatal("未观测到两笔业务同时等待归组写锁")
			}
			time.Sleep(10 * time.Millisecond)
		}
		must(t, held.Rollback(x.f.ctx))
		r, w := <-query, <-update
		must(t, r.err)
		must(t, w.err)
		if r.code != 200 || w.code != 200 || w.body["revision"] == old["revision"] || w.body["revision"] == nil {
			t.Fatal("归组与选人", writeFirst, r.code, r.body, w.code, w.body)
		}
		prior := slices.Clone(visible)
		visible = append(visible, y)
		sort326(visible)
		if writeFirst {
			prior = visible
		}
		rows := r.body["items"].([]any)
		if len(rows) != len(prior) || r.body["hasMore"] != false {
			t.Fatal("错误的人员范围", r.body)
		}
		for j, row := range rows {
			if row.(planBody)["personId"] != prior[j].sample.person {
				t.Fatal("人员遗漏或重复", writeFirst, r.body)
			}
		}
		m.expectMay326(payer, 1, "", visible...)
		t.Log("08 归组更正先提交", writeFirst, "当次选人", len(rows), "新请求", len(visible))
	}
}

// Count actual current-identity queries through the same pgx connection.
// A cached identity can suppress that query only in its original read.
type censusTx326 struct {
	pgx.Tx
	reads int
}

func (tx *censusTx326) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, "SELECT person_id FROM staffing.assignment WHERE") {
		tx.reads++
	}
	return tx.Tx.QueryRow(ctx, sql, args...)
}
