//go:build integration

package bootstrap_test

import (
	"fmt"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	payrollpg "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	staffdb "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestPayrollInputExchangeOrder321(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "321 多人原稿、跨期选期与更正并发互换")
	x.permitPayroll()
	g := x.payGroup("LOCK-APR", "CALENDAR", 10)
	later := x.payGroup("LOCK-JUN", "CALENDAR", 10)
	cal := x.memberCalendar(g, "2027-04", "", "", "")
	june := x.memberCalendar(later, "2027-06", "", "", "")
	low, high := reversedPositions321(x)
	t.Log("人员正序及任职反序", low, high, cal["periodId"], june["periodId"])
	for _, v := range []payPosition321{low, high} {
		x.f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history','use'])", x.f.instance, x.b.subject, v.id)
		person := *x
		person.id, person.term = v.id, payrollAPI+"/assignments/"+v.id
		member := person.membership(g, start321, "原计薪组", "")
		if v == high {
			person.membership(later, "2027-06-01", "仅大号人员新期转另一组", member["revision"].(string))
		}
	}
	m := newQueryManager(x.f, x.sample.bu)
	role := m.role("employment", "enterprise", m.enterprise)
	for _, v := range []payPosition321{low, high} {
		m.grant(role, v.id, "duty", nil)
	}
	fields := []string{"inputOperation", "inputAmount", "inputTarget"}
	grantCalculationRole(m, x.b.subject, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, g, later)
	grantCalculationRole(m, x.b.subject, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, g, later)
	grantCalculationRole(m, x.b.subject, a.PayrollInputRead, fields, nil, g)
	grantCalculationRole(m, x.b.subject, a.PayrollInputSubmit, nil, fields[:2], g)
	aprGrant := grantCalculationRole(m, m.account, a.PayrollInputRead, fields, nil, g)
	junGrant := grantCalculationRole(m, m.account, a.PayrollInputRead, fields, nil, later)
	grantCalculationRole(m, m.account, a.PayrollInputCorrect, nil, []string{"inputTarget"}, g)
	grantCalculationRole(m, m.account, a.PayrollInputWithdraw, nil, nil, g)
	u := &unitPayroll321{x, m, g, cal, cal["periodId"].(string)}
	extra := fixed321("ORDER-321", "30")
	u.rule(nil, start321, 200, extra)
	submit := func(id string) planBody {
		v := u.entry(extra, day321, "ADD", planBody{"amount": "12"})
		v["target"].(planBody)["assignmentId"] = id
		return x.b.call("POST", inputs321, v, f.NewID(), 200)
	}
	var ids []string
	var moves []planBody
	// High must precede low in the original input order as well.
	var maxLow string
	for i := 0; i < 10; i++ {
		h, l := submit(high.id), submit(low.id)
		ids = append(ids, h["id"].(string), l["id"].(string))
		maxLow = max(maxLow, l["id"].(string))
		moves = append(moves, h)
		if len(moves) > 1 && slices.ContainsFunc(moves, func(v planBody) bool { return v["id"].(string) < maxLow }) {
			break
		}
	}
	slices.Sort(ids)
	if !slices.ContainsFunc(moves, func(v planBody) bool { return v["id"].(string) < maxLow }) {
		t.Fatal("未构造逆序原单")
	}
	t.Log("原输入号序", ids)
	peer := x.f.login("admin", x.f.password)
	path := func(v payPosition321) string { return "/api/v1/assignments/" + v.id }
	source := func(v payPosition321, day string) any {
		return x.b.call("GET", path(v)+"?businessAt="+day, nil, "", 200)["sourceVersion"]
	}
	store := x.f.runtime.Payroll.(*payrollpg.Store)
	original := store.Assignments
	var step int
	cross := func(reversed bool, call func() <-chan jointReply) planBody {
		t.Helper()
		step++
		day := fmt.Sprintf("2027-07-%02d", step)
		exchange := planBody{"expectedSourceVersion": source(low, day), "peerSourceVersion": source(high, day), "peerAssignment": high.id, "businessDate": day, "operation": "Add", "notice": "原任按日对调" + day}
		swap := func() <-chan jointReply { return payCall321(peer, "POST", path(low)+"/position-exchanges", exchange) }
		if reversed {
			h, open := holdRuleCommit321(t, &x.f.runtime.Hires.(*staffdb.Store).Pool)
			defer open()
			changed := swap()
			pid := h.pid(t)
			reading := call()
			payBlocked321(x, pid)
			open()
			payResponse321(t, changed, 200)
			return payResponse321(t, reading, 200)
		}
		gate := &firstRead321{PayAssignments: original, held: make(chan heldPost321, 1), release: make(chan struct{})}
		store.Assignments = gate
		defer func() { store.Assignments = original }()
		open := sync.OnceFunc(func() { close(gate.release) })
		defer open()
		reading := call()
		var got heldPost321
		select {
		case got = <-gate.held:
		case r := <-reading:
			t.Fatal("事务未触及来源", r)
		case <-time.After(8 * time.Second):
			t.Fatal("未进入 M04 读")
		}
		if got.person != low.person {
			t.Fatal("未先锁人员小号", got.person)
		}
		changed := swap()
		payBlocked321(x, got.pid)
		open()
		response := payResponse321(t, reading, 200)
		payResponse321(t, changed, 200)
		return response
	}
	access := func() <-chan jointReply { return payCall321(m.clerk, "GET", inputs321+"/access", nil) }
	months := func(out planBody, want ...string) {
		t.Helper()
		var got []string
		for _, v := range out["periods"].([]any) {
			got = append(got, v.(planBody)["month"].(string))
		}
		if !slices.Equal(got, want) {
			t.Fatal("按授权和月份倒序", got, want)
		}
	}
	for _, reverse := range []bool{false, true} {
		result := cross(reverse, func() <-chan jointReply { return payCall321(m.clerk, "GET", inputs321, nil) })
		var got []string
		for _, raw := range result["items"].([]any) {
			row := raw.(planBody)
			if !slices.Contains(row["actions"].([]any), "withdraw") {
				t.Fatal("缺少当期撤行")
			}
			got = append(got, row["id"].(string))
		}
		if !slices.Equal(got, ids) {
			t.Fatal("原单顺序不得随锁序改变", got)
		}
		months(cross(reverse, access), "2027-06", "2027-04")
		sourceInput := moves[0]
		choices := cross(reverse, func() <-chan jointReply {
			return payCall321(m.clerk, "POST", inputs321+"/target-query", planBody{"inputId": sourceInput["id"], "expectedRevision": sourceInput["revision"], "businessAt": day321, "periodId": cal["periodId"], "directive": "ADD", "pageSize": 1, "page": 1})
		})
		if choices["total"] != float64(2) || len(choices["items"].([]any)) != 1 || choices["items"].([]any)[0].(planBody)["assignmentId"] != high.id {
			t.Fatal("候选应保留任职、页序", choices)
		}
	}
	for i, reverse := range []bool{false, true} {
		prior := moves[i]
		target := maps.Clone(prior["target"].(planBody))
		target["assignmentId"] = low.id
		cmd := planBody{"target": target, "directive": "ADD", "expectedRevision": prior["revision"], "value": prior["value"]}
		route := inputs321 + "/" + prior["id"].(string) + "/revisions"
		key := f.NewID()
		next := cross(reverse, func() <-chan jointReply {
			ch := make(chan jointReply, 1)
			go func() {
				code, data, err := m.clerk.response("POST", route, cmd, key)
				ch <- jointReply{code, data, err}
			}()
			return ch
		})
		repeat := m.clerk.call("POST", route, cmd, key, 200)
		if next["target"].(planBody)["assignmentId"] != low.id || next["revision"] != repeat["revision"] || next["previousRevision"] != prior["revision"] || u.counts() != [3]int{len(ids), len(ids) + i + 1, len(ids) + i + 1} {
			t.Fatal("移至小号只留一份后继", next, u.counts())
		}
		m.clerk.call("GET", inputOriginal321(prior), nil, "", 200)
		t.Log("跨人原单、后继、申请", prior["id"], next["revision"], key)
	}
	m.revoke(junGrant)
	months(payResponse321(t, access(), 200), "2027-04")
	m.revoke(aprGrant)
	months(payResponse321(t, access(), 200))
	u.assertEffectCount321(len(ids) + 4)
}
