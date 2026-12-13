//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	payrollpg "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	staffdb "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func (u *unitPayroll321) rulesOnly321() *browser {
	u.t.Helper()
	m := u.clerk
	owner := m.create("rule-term-321", m.owner, m.password)
	grantCalculationRole(m, owner, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, u.g)
	grantCalculationRole(m, owner, a.PayrollRuleMaintain, nil, []string{a.PayrollRuleField}, u.g)
	return u.f.login("rule-term-321", m.password)
}

// Hold just the next commit on the selected service's private test pool.
// Both requests still use their normal transactions, public ports and locks.
type ruleCommit321 struct {
	once    sync.Once
	at      chan uint32
	proceed chan struct{}
}

func (h *ruleCommit321) TraceQueryStart(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	if strings.EqualFold(q.SQL, "commit") {
		h.once.Do(func() {
			h.at <- c.PgConn().PID()
			select {
			case <-ctx.Done():
			case <-h.proceed:
			}
		})
	}
	return ctx
}
func (*ruleCommit321) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func holdRuleCommit321(t *testing.T, pool **pgxpool.Pool) (*ruleCommit321, func()) {
	t.Helper()
	h := &ruleCommit321{at: make(chan uint32, 1), proceed: make(chan struct{})}
	base := *pool
	cfg := base.Config()
	cfg.ConnConfig.Tracer = h
	traced, err := pgxpool.NewWithConfig(t.Context(), cfg)
	must(t, err)
	*pool = traced
	release := sync.OnceFunc(func() { close(h.proceed) })
	t.Cleanup(func() {
		release()
		*pool = base
		traced.Close()
	})
	return h, release
}

func (h *ruleCommit321) pid(t *testing.T) uint32 {
	t.Helper()
	select {
	case v := <-h.at:
		return v
	case <-time.After(10 * time.Second):
		t.Fatal("未到达实际事务提交点")
		return 0
	}
}

func postRule321(b *browser, cmd planBody, key string) <-chan jointReply {
	reply := make(chan jointReply, 1)
	go func() {
		status, data, err := b.response("POST", ruleAPI, cmd, key)
		reply <- jointReply{status, data, err}
	}()
	return reply
}

func ruleConflict321(t *testing.T, got planBody, message string) {
	t.Helper()
	if !maps.Equal(got, planBody{"code": "M10_CONFLICT", "message": message}) {
		t.Fatal("规则拒绝应只给出准确的业务提示", got)
	}
}

const stillUsed321 = "待移除项目仍有当前日历排除或一次输入引用"
const busyRule321 = "规则引用正在变化，请重新核对后再试"

func ruleReplay321(t *testing.T, b *browser, cmd planBody, key string, result planBody) {
	t.Helper()
	again := b.call("POST", ruleAPI, cmd, key, 200)
	read := b.call("GET", ruleAPI+"/receipts/"+key, nil, "", 200)["result"].(planBody)
	for _, row := range []planBody{again, read} {
		if row["id"] != result["id"] || row["revision"] != result["revision"] {
			t.Fatal("原申请应返回原规则及其修订", row["id"], row["revision"])
		}
	}
}

func endCommand321(source any) planBody {
	return planBody{"date": middle321, "meaning": "first-inactive", "expectedSourceVersion": source, "notice": "兼岗合成样本到期"}
}

func TestPayrollStopRuleTerm321(t *testing.T) {
	main := newPayrollNamed(t, "MONTH", "321 兼岗先有整月停止再缩短任期")
	side := main.secondPost(start321)
	root := "/api/v1/assignments/" + side.id
	const moveDay = "2027-04-05"
	state := func() planBody {
		return side.b.call("GET", root+"?businessAt="+moveDay, nil, "", 200)
	}
	move := side.b.call("POST", root+"/location-changes", planBody{"businessDate": moveDay, "expectedSourceVersion": state()["sourceVersion"], "location": side.sample.locations[1]}, foundation.NewID(), 200)
	u, _ := unitPayrollCase321(side, start321, start321)
	x, y := fixed321("KEEP-321", "0"), fixed321("ENDED-321", "300")
	first := u.rule(nil, start321, 200, x, y)
	last := u.rule(first, middle321, 200, x, y)
	stop := u.entry(y, "2027-04-10", "STOP", nil)
	delete(stop, "value")
	original := u.b.call("POST", inputs321, stop, foundation.NewID(), 200)
	full := u.trial("8000.00")
	rules := u.rulesOnly321()
	change := planBody{"id": first["id"], "definitionId": u.g["definitionId"], "action": "correct", "from": middle321, "sourceRevision": last["revision"], "expectedRevision": last["revision"], "elements": []planBody{x}}
	n, inputs := ruleCounts(side), u.counts()
	ruleConflict321(t, rules.call("POST", ruleAPI, change, foundation.NewID(), 409), stillUsed321)

	// Source publishes first. The early 409 must be a lock conflict, not
	// the ordinary rejection against the previous full-month assignment.
	prior := state()
	key := foundation.NewID()
	source, releaseSource := holdRuleCommit321(t, &u.f.runtime.Hires.(*staffdb.Store).Pool)
	defer releaseSource()
	ending := payCall321(u.b, "POST", root+"/end", endCommand321(prior["sourceVersion"]))
	t.Log("离岗发布提交前持锁", source.pid(t))
	busy := payResponse321(t, postRule321(rules, change, key), 409)
	ruleConflict321(t, busy, busyRule321)
	if ruleCounts(side) != n || u.counts() != inputs {
		t.Fatal("发布冲突不得留下规则、修订、输入或回执")
	}
	releaseSource()
	payResponse321(t, ending, 200)
	rules.call("GET", ruleAPI+"/receipts/"+key, nil, "", 404)
	ended := state()
	half := u.trial("4000.00")
	if ended["sourceVersion"] == prior["sourceVersion"] || ended["lastActive"] != "2027-04-15" || u.f.scalar("SELECT count(*) FROM payroll.membership_period WHERE instance_id=$1 AND assignment_id=$2 AND period @> '2027-04-16'::date", u.f.instance, u.id) != 1 {
		t.Fatal("16 日为离岗首日，原归组仍在", ended["lastActive"])
	}

	// After the exit the same request can commit. A second source write
	// must now wait until the successful payroll transaction releases it.
	store := u.f.runtime.Payroll.(*payrollpg.Store)
	consumer, releaseRule := holdRuleCommit321(t, &store.Pool)
	defer releaseRule()
	retry := postRule321(rules, change, key)
	holder := consumer.pid(t)
	correction := planBody{"businessDate": moveDay, "expectedRevision": move["revision"], "expectedSourceVersion": ended["sourceVersion"], "location": side.sample.locations[2]}
	relocate := payCall321(u.b, "POST", root+"/location-changes/"+move["action"].(string)+"/correct", correction)
	waiter := payBlocked321(side, holder)
	releaseRule()
	later := payResponse321(t, retry, 200)
	fixed := payResponse321(t, relocate, 200)
	current := state()
	if current["sourceVersion"] == ended["sourceVersion"] || current["lastActive"] != "2027-04-15" || fixed["action"] != move["action"] || fixed["revision"] == move["revision"] {
		t.Fatal("同岗地点更正应产生新版本并保留离岗首日")
	}
	t.Log("停止修订、整月与到期后试算、移除下半月的请求与状态", original["revision"], full["id"], half["id"], key, 409, 200)
	t.Log("移除先提交、地点更新等待、原与新地点修订", holder, waiter, move["revision"], fixed["revision"])
	real := store.PayPeriods
	store.PayPeriods = nil
	ruleReplay321(t, rules, change, key, later)
	store.PayPeriods = real
	change["from"], change["sourceRevision"], change["expectedRevision"] = start321, first["revision"], later["revision"]
	ruleConflict321(t, rules.call("POST", ruleAPI, change, foundation.NewID(), 409), stillUsed321)
	if ruleCounts(side) != [3]int{1, 3, 3} || u.counts() != inputs {
		t.Fatal("在任的前段不得移除，拒绝不留写")
	}
	after := u.trial("4000.00")
	for _, trial := range []planBody{full, half, after} {
		u.replay(trial)
	}
	got := u.b.call("GET", inputOriginal321(original), nil, "", 200)
	if got["revision"] != original["revision"] || got["directive"] != "STOP" {
		t.Fatal("缩短任期不得改写原停止")
	}
	t.Log("后段更正、再算和计数", later["revision"], after["id"], ruleCounts(side))
}

type activeCall321 struct {
	id     string
	span   foundation.Period
	active bool
}

type observePeriod321 struct {
	st.PayPeriodMatcher
	err   error
	calls []activeCall321
}

func (o *observePeriod321) HasActivePayDay(ctx context.Context, id string, span foundation.Period) (bool, error) {
	var yes bool
	err := o.err
	if err == nil {
		yes, err = o.PayPeriodMatcher.HasActivePayDay(ctx, id, span)
	}
	o.calls = append(o.calls, activeCall321{id, span, yes})
	return yes, err
}

func TestPayrollStopRuleMultiple321(t *testing.T) {
	u := newUnitPayroll321(t, "321 一份移除申请含两份兼岗的停止")
	// Two distinct hires, both active throughout April before the exit.
	low, high := u.secondPost(start321), u.additionalGradedPost("2027-03-15", u.grade)
	if low.id == high.id || low.id == u.id || high.id == u.id {
		t.Fatal("须有三个不同的任职", low.id, high.id, u.id)
	}
	if low.id > high.id {
		low, high = high, low
	}
	x, y := fixed321("KEEP-321", "0"), fixed321("MULTI-321", "300")
	first := u.rule(nil, start321, 200, x, y)
	last := u.rule(first, middle321, 200, x, y)
	create := func(side *payrollCase) planBody {
		t.Helper()
		side.membership(u.g, start321, "兼岗整月归组", "")
		stop := u.entry(y, "2027-04-10", "STOP", nil)
		delete(stop, "value")
		stop["target"].(planBody)["assignmentId"] = side.id
		return u.b.call("POST", inputs321, stop, foundation.NewID(), 200)
	}
	second, initial := create(high), create(low)
	path := "/api/v1/assignments/" + low.id
	prior := u.b.call("GET", path+"?businessAt=2027-04-15", nil, "", 200)
	u.b.call("POST", path+"/end", endCommand321(prior["sourceVersion"]), foundation.NewID(), 200)
	before := u.trial("8300.00")
	rules := u.rulesOnly321()
	store := u.f.runtime.Payroll.(*payrollpg.Store)
	observed := &observePeriod321{PayPeriodMatcher: store.PayPeriods}
	store.PayPeriods = observed
	change := planBody{"id": first["id"], "definitionId": u.g["definitionId"], "action": "correct", "from": middle321, "sourceRevision": last["revision"], "expectedRevision": last["revision"], "elements": []planBody{x}}
	key := foundation.NewID()
	n, inputs := ruleCounts(u.payrollCase), u.counts()
	ruleConflict321(t, rules.call("POST", ruleAPI, change, key, 409), stillUsed321)
	span := foundation.Period{From: middle321, Until: "2027-05-01"}
	want := []activeCall321{{low.id, span, false}, {high.id, span, true}}
	if !slices.Equal(observed.calls, want) || ruleCounts(u.payrollCase) != n || u.counts() != inputs {
		t.Fatal("先遇到已离岗仍须核在岗者，且不留写", observed.calls)
	}
	rules.call("GET", ruleAPI+"/receipts/"+key, nil, "", 404)
	unchanged := u.trial("8300.00")
	removed := u.b.call("POST", inputs321+"/"+second["id"].(string)+"/withdrawals", planBody{"expectedRevision": second["revision"]}, foundation.NewID(), 200)
	observed.calls = nil
	accepted := rules.call("POST", ruleAPI, change, key, 200)
	ruleReplay321(t, rules, change, key, accepted)
	if !slices.Equal(observed.calls, want[:1]) || ruleCounts(u.payrollCase) != [3]int{1, 3, 3} || u.counts() != [3]int{2, 3, 3} {
		t.Fatal("撤仍在岗者后仅需核离岗者一次", observed.calls, ruleCounts(u.payrollCase), u.counts())
	}
	after := u.trial("8150.00")
	for _, trial := range []planBody{before, unchanged, after} {
		u.replay(trial)
	}
	for _, old := range []planBody{initial, second} {
		if got := u.b.call("GET", inputOriginal321(old), nil, "", 200); got["directive"] != "STOP" || got["revision"] != old["revision"] {
			t.Fatal("撤回不覆盖停止原件", old["revision"])
		}
	}
	t.Log("先离岗后在岗的调用、两笔停止、撤后岗、原键与移除修订", want, initial["revision"], second["revision"], removed["revision"], key, accepted["revision"])
	t.Log("第三岗 8300、拒绝后 8300、撤后岗再办 8150", before["id"], unchanged["id"], after["id"])
}

func TestPayrollStopRuleLatest321(t *testing.T) {
	u := newUnitPayroll321(t, "321 停止改为算零、失败回滚和删除恢复")
	x, y := fixed321("KEEP-321", "0"), fixed321("LATEST-321", "300")
	first := u.rule(nil, start321, 200, x, y)
	last := u.rule(first, middle321, 200, x, y)
	stop := u.entry(y, day321, "STOP", nil)
	delete(stop, "value")
	original := u.b.call("POST", inputs321, stop, foundation.NewID(), 200)
	rules := u.rulesOnly321()
	early := planBody{"id": first["id"], "definitionId": u.g["definitionId"], "action": "correct", "from": start321, "sourceRevision": first["revision"], "expectedRevision": last["revision"], "elements": []planBody{x}}
	key := foundation.NewID()
	store := u.f.runtime.Payroll.(*payrollpg.Store)
	real := store.PayPeriods
	calls := &observePeriod321{PayPeriodMatcher: real}
	store.PayPeriods = calls
	// Rule read alone cannot invoke the matcher via a write request.
	grantCalculationRole(u.clerk, u.clerk.account, a.PayrollRuleRead, []string{a.PayrollRuleField}, nil, u.g)
	u.clerk.clerk.call("POST", ruleAPI, early, foundation.NewID(), 403)
	if len(calls.calls) != 0 {
		t.Fatal("无规则办理权不得探查任期")
	}
	verify := func() {
		t.Helper()
		if ruleCounts(u.payrollCase) != [3]int{1, 2, 2} || u.counts() != [3]int{1, 1, 1} {
			t.Fatal("拒写发生业务变化")
		}
		rules.call("GET", ruleAPI+"/receipts/"+key, nil, "", 404)
	}
	for _, fault := range []error{
		nil, errors.New("private failure"),
		&foundation.Fault{Status: 409, Code: "OTHER", Message: "private source message", Field: "private field"},
		&foundation.Fault{Status: 404, Code: "ASSIGNMENT_CHANGED", Message: "private source message", Field: "private field"},
	} {
		store.PayPeriods = nil
		if fault != nil {
			calls.err = fault
			store.PayPeriods = calls
		}
		got := rules.call("POST", ruleAPI, early, key, 503)
		if !maps.Equal(got, planBody{"code": "M10_DEPENDENCY_UNAVAILABLE", "message": "暂时无法核对规则引用，请稍后重试"}) {
			t.Fatal("源不可用不得透传判定错误", got)
		}
		verify()
	}
	calls.err = fmt.Errorf("private: %w", &foundation.Fault{Status: 409, Code: "ASSIGNMENT_CHANGED", Message: "private source message", Field: "private field"})
	ruleConflict321(t, rules.call("POST", ruleAPI, early, key, 409), busyRule321)
	verify()
	store.PayPeriods = real
	ruleConflict321(t, rules.call("POST", ruleAPI, early, key, 409), stillUsed321)
	verify()

	// The prior version still contains Y, so restoring it needs no matcher.
	store.PayPeriods = nil
	drop := planBody{"id": last["id"], "definitionId": u.g["definitionId"], "action": "delete", "from": middle321, "sourceRevision": last["revision"], "expectedRevision": last["revision"]}
	deleted := rules.call("POST", ruleAPI, drop, foundation.NewID(), 200)
	again := rules.call("POST", ruleAPI, planBody{"action": "insert", "from": middle321, "definitionId": u.g["definitionId"], "id": first["id"], "expectedRevision": deleted["revision"], "elements": []planBody{x, y}}, foundation.NewID(), 200)
	store.PayPeriods = real
	grantCalculationRole(u.clerk, u.b.subject, a.PayrollInputCorrect, nil, []string{"inputOperation", "inputTarget"}, u.g)
	reset := u.b.call("POST", inputs321+"/"+original["id"].(string)+"/revisions", planBody{"target": original["target"], "expectedRevision": original["revision"], "directive": "ZERO"}, foundation.NewID(), 200)
	early["expectedRevision"] = again["revision"]
	changed := rules.call("POST", ruleAPI, early, foundation.NewID(), 200)
	// Restoring the first version would now remove Y from the ZERO's day.
	drop["sourceRevision"], drop["expectedRevision"] = again["revision"], changed["revision"]
	n, inputs := ruleCounts(u.payrollCase), u.counts()
	store.PayPeriods = nil
	ruleConflict321(t, rules.call("POST", ruleAPI, drop, foundation.NewID(), 409), stillUsed321)
	if ruleCounts(u.payrollCase) != n || u.counts() != inputs {
		t.Fatal("恢复前版不得破坏算零引用")
	}
	for _, orig := range []planBody{original, reset} {
		got := u.b.call("GET", inputOriginal321(orig), nil, "", 200)
		if got["revision"] != orig["revision"] || got["directive"] != orig["directive"] {
			t.Fatal("原停止和更正后的算零应可独立读")
		}
	}
	t.Log("缺口和三种错误 503、包装冲突 409、恢复后引用 409、原键、停止与算零", key, original["revision"], reset["revision"])
	t.Log("断开仍可恢复、重插、前段移除、后段拒写后计数", deleted["revision"], again["revision"], changed["revision"], n, inputs)
}

func TestPayrollStopRuleCut321(t *testing.T) {
	u := newUnitPayroll321(t, "321 只保护明示截止前的停止段")
	const cut = "2027-04-10"
	x, y := fixed321("KEEP-321", "0"), fixed321("LIMIT-321", "300")
	first := u.rule(nil, start321, 200, x, y)
	mid := u.rule(first, cut, 200, x, y)
	last := u.rule(mid, middle321, 200, x, y)
	stop := u.entry(y, cut, "STOP", nil)
	delete(stop, "value")
	stop["stopUntil"] = middle321
	original := u.b.call("POST", inputs321, stop, foundation.NewID(), 200)
	rules := u.rulesOnly321()
	change := planBody{"id": first["id"], "definitionId": u.g["definitionId"], "action": "correct", "expectedRevision": last["revision"], "elements": []planBody{x}}
	remove := func(src planBody, want int) planBody {
		change["from"], change["sourceRevision"] = src["from"], src["revision"]
		result := rules.call("POST", ruleAPI, change, foundation.NewID(), want)
		if want == 200 {
			change["expectedRevision"] = result["revision"]
		}
		return result
	}
	n, inputs := ruleCounts(u.payrollCase), u.counts()
	ruleConflict321(t, remove(mid, 409), stillUsed321)
	if ruleCounts(u.payrollCase) != n || u.counts() != inputs {
		t.Fatal("中段拒绝不留写")
	}
	early := remove(first, 200)
	late := remove(last, 200)
	old := u.b.call("GET", inputOriginal321(original), nil, "", 200)
	if old["stopUntil"] != middle321 || old["directive"] != "STOP" || u.counts() != inputs || ruleCounts(u.payrollCase) != [3]int{1, 5, 5} {
		t.Fatal("明示截止和原件须保留")
	}
	t.Log("停止10日至16日前、中段拒绝计数、前后移除", original["revision"], n, inputs, early["revision"], late["revision"])
}
