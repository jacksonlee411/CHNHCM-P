//go:build integration

package bootstrap_test

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"reflect"
	"strings"
	"testing"
)

type raiseWorkbook struct {
	x               *payrollCase
	path, line, ref string
}

func (x *payrollCase) openRaise(in planBody) raiseWorkbook {
	id := x.b.call("POST", raisePath, in, f.NewID(), 200)["cycleId"].(string)
	path := raisePath + "/" + id
	lines := x.b.call("GET", path, nil, "", 200)["lines"].([]any)
	return raiseWorkbook{x, path, lines[0].(planBody)["id"].(string), in["pools"].([]planBody)[0]["reference"].(string)}
}
func (w raiseWorkbook) action(action string, version int, parts []planBody) planBody {
	body := planBody{"action": action, "lineId": w.line, "expectedVersion": version}
	if len(parts) > 0 {
		body["parts"] = parts
	}
	return body
}
func (w raiseWorkbook) post(action string, version int, parts []planBody, status int) planBody {
	return w.x.b.call("POST", w.path, w.action(action, version, parts), f.NewID(), status)
}
func (w raiseWorkbook) pool(reference string, available, reserved, committed int) {
	w.x.t.Helper()
	for _, row := range w.x.b.call("GET", w.path, nil, "", 200)["pools"].([]any) {
		p := row.(planBody)
		if p["reference"] == reference {
			if p["availableCents"] != float64(available) || p["reservedCents"] != float64(reserved) || p["committedCents"] != float64(committed) {
				w.x.t.Fatal("资金流水与余额", p)
			}
			return
		}
	}
	w.x.t.Fatal("缺少拨付", reference)
}
func TestSpringRaiseAllocation(t *testing.T) {
	x := newPayrollPlan(t, "MONTH", "沈妍", "", false)
	x.award("FIRST", "2026-11-01", "10000", nil)
	annual := x.openRaise(springRaise(x.id, "ANNUAL", "年化池"))
	no := annual.post("RESERVE", 0, raiseParts(annual.ref), 409)
	if no["code"] != "RAISE_BUDGET" || !strings.Contains(no["message"].(string), "1000.00") {
		t.Fatal(no)
	}
	annual.pool(annual.ref, 500000, 0, 0)
	w := x.openRaise(springRaise(x.id, "FISCAL", "本财年池"))
	parts := raiseParts(w.ref)
	w.post("RESERVE", 0, parts[:1], 200)
	w.pool(w.ref, 230000, 270000, 0)
	w.post("RESERVE", 1, parts, 200)
	w.pool(w.ref, 50000, 450000, 0)
	if x.f.scalar("SELECT reserved_delta FROM compensation.raise_budget_entry WHERE line_id=$1 AND version=2", w.line) != 180000 {
		t.Fatal("改额没有按差额入账")
	}
	w.post("RELEASE", 2, nil, 200)
	w.pool(w.ref, 500000, 0, 0)
	w.post("RESERVE", 3, parts, 200)
	confirm := w.action("CONFIRM", 4, nil)
	deniedKey := f.NewID()
	x.f.exec("DELETE FROM access.fixture_base_pay_grant WHERE assignment_id=$1 AND action='adjust'", x.id)
	deniedLine := x.b.call("GET", w.path, nil, "", 200)["lines"].([]any)[0].(planBody)
	if deniedLine["canConfirm"] != false || deniedLine["canReadOriginal"] != true {
		t.Fatal("工作表的现权动作和原件读权", deniedLine)
	}
	x.b.call("POST", w.path, confirm, deniedKey, 403)
	if x.f.scalar("SELECT count(*) FROM compensation.award_revision") != 1 || x.f.scalar("SELECT count(*) FROM compensation.raise_receipt WHERE request_id=$1", deniedKey) != 0 {
		t.Fatal("撤去031调薪权后新增核定或回执")
	}
	w.pool(w.ref, 50000, 450000, 0)
	x.f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) VALUES($1,$2,$3,'adjust')", x.f.instance, x.b.subject, x.id)
	failedKey := checkRaiseRollback(t, w)
	w.pool(w.ref, 50000, 450000, 0)
	type reply struct {
		key  string
		code int
		v    planBody
		e    error
	}
	ch := make(chan reply, 2)
	start := make(chan struct{})
	for i, b := range []*browser{x.b, x.f.login("admin", x.f.password)} {
		go func() {
			<-start
			key := f.NewID()
			if i == 0 {
				key = failedKey
			}
			code, v, e := b.response("POST", w.path, confirm, key)
			ch <- reply{key, code, v, e}
		}()
	}
	close(start)
	var award string
	for range 2 {
		r := <-ch
		must(t, r.e)
		if r.code != 200 {
			t.Fatal("双会话确认", r.code, r.v)
		}
		if award != "" && award != r.v["awardId"] {
			t.Fatal("同一行产生两份后继", r.v)
		}
		award = r.v["awardId"].(string)
		if retry := x.b.call("POST", w.path, confirm, r.key, 200); !reflect.DeepEqual(retry, r.v) {
			t.Fatal("同号确认", retry)
		}
	}
	w.pool(w.ref, 50000, 0, 450000)
	if x.f.scalar("SELECT count(*) FROM compensation.award_revision WHERE assignment_id=$1 AND amount=10500 AND effective_date='2027-04-01'", x.id) != 1 || x.f.scalar("SELECT count(*) FROM compensation.raise_allocation WHERE line_id=$1 AND state='CONFIRMED'", w.line) != 1 {
		t.Fatal("唯一后继和预算转用")
	}
	x.restart()
	w.pool(w.ref, 50000, 0, 450000)
}
func TestSpringRaiseConflictsAndTwoPools(t *testing.T) {
	x := newPayrollPlan(t, "MONTH", "两个拨付来源", "", false)
	x.award("FIRST", "2026-11-01", "10000", nil)
	create := springRaise(x.id, "FISCAL", "绩效池")
	create["pools"] = append(create["pools"].([]planBody), planBody{"reference": "普调池", "measure": "ANNUAL", "fundedCents": 240000})
	w := x.openRaise(create)
	parts := raiseParts(w.ref)
	parts[1]["reference"] = "普调池"
	parts[1]["monthlyCents"] = 20100
	w.post("RESERVE", 0, parts, 409)
	w.pool(w.ref, 500000, 0, 0)
	w.pool("普调池", 240000, 0, 0)
	parts[1]["monthlyCents"] = 20000
	w.post("RESERVE", 0, parts, 200)
	w.pool(w.ref, 230000, 270000, 0)
	w.pool("普调池", 0, 240000, 0)
	conflict := x.openRaise(springRaise(x.id, "FISCAL", "另一周期拨付"))
	conflict.post("RESERVE", 0, raiseParts(conflict.ref), 200)
	basis := x.b.call("GET", x.pay+"/context?businessAt=2027-04-01&planId="+x.plan, nil, "", 200)["selectedBasis"].(planBody)
	x.b.call("POST", rates210+"/"+basis["rateId"].(string), planBody{"action": "ADD", "effectiveDate": "2027-04-01", "recordId": basis["rateRecord"], "expectedRevision": basis["rateRevision"], "expectedVersion": basis["rateSource"], "changes": planBody{"maximum": "14000"}}, f.NewID(), 200)
	stale := f.NewID()
	r := x.b.call("POST", w.path, w.action("CONFIRM", 1, nil), stale, 409)
	if r["code"] != "RAISE_BAND_CHANGED" || x.f.scalar("SELECT count(*) FROM compensation.raise_receipt WHERE request_id=$1", stale) != 0 {
		t.Fatal("薪带换版后的旧预占", r)
	}
	w.post("RESERVE", 1, parts, 200)
	conflict.post("RESERVE", 1, raiseParts(conflict.ref), 200)
	w.post("CONFIRM", 2, nil, 200)
	w.pool(w.ref, 230000, 0, 270000)
	w.pool("普调池", 0, 0, 240000)
	key := f.NewID()
	r = x.b.call("POST", conflict.path, conflict.action("CONFIRM", 2, nil), key, 409)
	if r["code"] != "RAISE_BASIS_CHANGED" || x.f.scalar("SELECT count(*) FROM compensation.raise_receipt WHERE request_id=$1", key) != 0 || x.f.scalar("SELECT count(*) FROM compensation.award_revision") != 2 {
		t.Fatal("同日冲突", r)
	}
	conflict.pool(conflict.ref, 50000, 450000, 0)
}
