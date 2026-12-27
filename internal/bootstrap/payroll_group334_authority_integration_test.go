//go:build integration

package bootstrap_test

import (
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"testing"
	"time"
)

func TestGroupAuthorityOrder334(t *testing.T) {
	v := roster331(t, 2)
	x := v.primary
	db := x.f
	s := v.setup()
	v.staff[1].award("FIRST", "2025-01-01", "20000", nil)
	for _, member := range v.staff {
		s.enroll(member)
		s.opening(member)
	}
	in := v.freeze()
	v.finish331(in, v.step(in, nil, "start"))
	m := s.manager
	role := m.payrollRole("代理和正式封存", "payroll.seal")
	actor := s.actor
	actor.client.Timeout = 80 * time.Second
	m.root.client.Timeout = 80 * time.Second
	pending := s.reviewSeal(t, in, false)
	type reply struct {
		status int
		body   planBody
		err    error
	}
	post := func(who *browser, path string, body any, key string) <-chan reply {
		c := make(chan reply, 1)
		go func() { status, b, err := who.response("POST", path, body, key); c <- reply{status, b, err} }()
		return c
	}
	empty := func() {
		for _, table := range []string{"payroll.group_seal", "payroll.group_seal_member", "payroll.sealed_result", "tax.promise", "contribution.deduction"} {
			if db.scalar("SELECT count(*) FROM "+table) != 0 {
				t.Fatal("授权失效后仍提交", table)
			}
		}
	}
	for _, order := range []string{"expired", "withdrawn", "sealed"} {
		var stamp string
		var expiry time.Time
		if order == "expired" {
			must(t, db.admin.QueryRow(db.ctx, "SELECT clock_timestamp()+interval '9 seconds'").Scan(&expiry))
			stamp = m.groupDuty(role, &expiry, x.group)
		} else {
			stamp = m.groupDuty(role, nil, x.group)
		}
		cmd := s.reviewSeal(t, in, true)
		if cmd["proof"] != pending["proof"] {
			t.Fatal("单独授予封存权限改变了计薪依据")
		}
		tx, e := db.admin.Begin(db.ctx)
		must(t, e)
		defer tx.Rollback(db.ctx)
		if order == "withdrawn" {
			_, e = tx.Exec(db.ctx, "SELECT policy_no FROM access.policy_guard WHERE instance_id=$1 AND principal_id=$2 FOR UPDATE", db.instance, actor.subject)
			must(t, e)
		} else {
			must(t, dbtx.Lock(dbtx.With(db.ctx, tx), "payroll/group-run/"+db.instance+"/"+x.sample.entity+"/"+x.group["id"].(string)+"/"+v.period))
		}
		wait := func(n int) {
			t.Helper()
			limit := time.Now().Add(18 * time.Second)
			for db.scalar(`WITH RECURSIVE waiting(pid) AS (
    VALUES ($1::integer)
    UNION
    SELECT a.pid FROM pg_stat_activity a JOIN waiting w ON w.pid=ANY(pg_blocking_pids(a.pid))
    WHERE a.datname=current_database()
   ) SELECT count(*)-1 FROM waiting`, int(tx.Conn().PgConn().PID())) < n {
				if time.Now().After(limit) {
					t.Fatal("未达到指定的办理顺序", order, n)
				}
				time.Sleep(20 * time.Millisecond)
			}
		}
		key := f.NewID()
		revoke := func() <-chan reply {
			return post(m.root, "/api/v1/access/commands", a.ManagementCommand{Operation: "grant.revoke", Subject: actor.subject, ID: stamp, Revision: 1, Instance: db.instance, Request: f.NewID()}, "")
		}
		var result, withdrawn <-chan reply
		if order == "withdrawn" {
			withdrawn = revoke()
			wait(1)
			result = post(actor, groupSeal334, cmd, key)
			wait(2)
		} else {
			result = post(actor, groupSeal334, cmd, key)
			wait(1)
			if order == "sealed" {
				withdrawn = revoke()
				wait(2)
			} else {
				for db.scalar("SELECT (clock_timestamp()>$1::timestamptz)::integer", expiry) == 0 {
					time.Sleep(50 * time.Millisecond)
				}
			}
		}
		must(t, tx.Commit(db.ctx))
		r := <-result
		must(t, r.err)
		if withdrawn != nil {
			w := <-withdrawn
			must(t, w.err)
			if w.status != 200 {
				t.Fatal("撤权未提交", order, w.status)
			}
		}
		if order == "sealed" {
			if r.status != 200 || db.scalar("SELECT count(*) FROM payroll.group_seal_member") != 2 || db.scalar("SELECT count(*) FROM tax.promise") != 2 {
				t.Fatal("先提交的正式结果缺失", r.status)
			}
		} else {
			if r.status != 403 {
				t.Fatal("撤权或代理期满未拒绝", order, r.status, r.body["code"])
			}
			empty()
		}
		actor.call("POST", groupSeal334, cmd, key, 403)
		t.Log("按实际先后顺序核封存、撤权及原号重送", order, r.status)
	}
}
