//go:build integration

package bootstrap_test

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"reflect"
	"testing"
	"time"
)

const groupTasks331 = roster328 + "/tasks"

type batch331 struct {
	actor        *browser
	primary      *payrollCase
	staff        []*payrollCase
	side         *payrollCase
	extra        []*payrollCase
	office       *payrollCase
	period, path string
}

func roster331(t *testing.T, n int) *batch331 {
	return pair331(t, n, "12000", "8000", "2025-07-01")
}
func pair331(t *testing.T, n int, main, extra, sideFrom string) *batch331 {
	return pairCalendar334(t, n, main, extra, sideFrom, "2025-07-25", "当月发薪")
}
func pairCalendar334(t *testing.T, n int, main, extra, sideFrom, payDay, basis string) *batch331 {
	x := jointPayrollBand(t, "合成人员0001", "25000")
	x.mapping(1, "")
	x.group = x.group326("G1")
	v := &batch331{actor: x.b, primary: x, staff: []*payrollCase{x}}
	v.period = x.memberCalendar(x.group, "2025-07", payDay, basis, "")["periodId"].(string)
	v.path = roster328 + "?periodId=" + v.period + "&payerId=" + x.sample.entity + "&groupId=" + x.group["id"].(string)
	start := "2025-01-01"
	x.membership(x.group, start, "本组主岗", "")
	x.award("FIRST", start, main, nil)
	v.side = x.additionalGradedPost(sideFrom, x.grade)
	v.side.award("FIRST", sideFrom, extra, nil)
	v.side.membership(x.group, sideFrom, "兼岗归组", "")
	v.extra = []*payrollCase{v.side}
	office := *x
	v.office = &office
	v.extend(n)
	return v
}
func (v *batch331) extend(n int) {
	x, office := v.primary, v.office
	for i := len(v.staff) + 1; i <= n; i++ {
		if i%100 == 0 {
			*x.b = *x.f.login("admin", x.f.password)
			x.t.Log("331 建立任职", i)
		}
		if i == 21 {
			body := createBody("G1-B", "2024-01-01")
			body["name"] = "乙组织"
			office.sample.bu = x.b.call("POST", "/api/v1/business-units", body, f.NewID(), 201)["buId"].(string)
			dep := departmentCreateBody("G1-B", office.sample.bu)
			dep["effectiveDate"] = "2024-01-01"
			office.sample.dep = x.b.call("POST", "/api/v1/departments", dep, f.NewID(), 201)["departmentId"].(string)
		}
		y, _ := v.newHire331(i, "2025-01-01")
		if i%100 == 1 {
			y.award("FIRST", "2025-01-01", "12000", nil)
			side := y.additionalGradedPost("2025-07-01", x.grade)
			side.award("FIRST", "2025-07-01", "8000", nil)
			side.membership(x.group, "2025-07-01", "兼岗归组", "")
			v.extra = append(v.extra, side)
		}
		v.staff = append(v.staff, y)
	}
}

func (v *batch331) freeze() planBody {
	x := v.primary
	started := time.Now()
	preview := x.b.call("GET", v.path, nil, "", 200)
	read := time.Since(started)
	if preview["visible"] != float64(len(v.staff)) || preview["assignments"] != float64(len(v.staff)+len(v.extra)) {
		x.t.Fatal("清点人数、兼岗不符")
	}
	input := planBody{"periodId": v.period, "payerId": x.sample.entity, "groupId": x.group["id"], "preview": preview["preview"], "action": "freeze"}
	if preview["current"] != nil {
		input["expectedVersion"] = preview["current"]
	}
	started = time.Now()
	header := x.b.call("POST", roster328, input, f.NewID(), 200)
	if x.t.Name() == "TestGroupCapacity334" || x.t.Name() == "TestGroupPayrollCapacity331" {
		frozen := time.Since(started)
		x.t.Logf("roster327 n=%d assignments=%d preview=%s freeze=%s", len(v.staff), len(v.staff)+len(v.extra), read, frozen)
		if read >= 10*time.Second || frozen >= 15*time.Second {
			x.t.Error("清点或冻结超限")
		}
	}
	return planBody{"periodId": v.period, "payerId": x.sample.entity, "groupId": x.group["id"], "action": "start", "revision": header["revision"]}
}
func (v *batch331) step(in, task planBody, action string) planBody {
	x := v.primary
	cmd := planBody{"periodId": v.period, "payerId": x.sample.entity, "groupId": x.group["id"], "action": action, "revision": in["revision"]}
	if task != nil {
		cmd["taskId"], cmd["step"] = task["taskId"], task["step"]
	}
	key := f.NewID()
	result := v.actor.call("POST", groupTasks331, cmd, key, 200)
	if !reflect.DeepEqual(result, v.actor.call("POST", groupTasks331, cmd, key, 200)) {
		x.t.Fatal("同号重取不一致")
	}
	cmd["periodId"] = f.NewID()
	v.actor.call("POST", groupTasks331, cmd, key, 409)
	return result
}
func (v *batch331) advance(in, task planBody) planBody {
	return planBody{"periodId": v.period, "groupId": in["groupId"], "payerId": in["payerId"], "revision": in["revision"], "action": "advance", "taskId": task["taskId"], "step": task["step"]}
}

func TestGroupTask331(t *testing.T) {
	v := roster331(t, 2)
	x0 := v.primary
	peek := v.actor.call("GET", v.path, nil, "", 200)
	v.actor.call("POST", roster328, planBody{"periodId": v.period, "payerId": x0.sample.entity, "groupId": x0.group["id"], "preview": peek["preview"], "action": "freeze", "receiptOnly": true}, f.NewID(), 409)
	if x0.f.scalar("SELECT count(*) FROM payroll.group_roster") != 0 {
		t.Fatal("仅查回执却实际冻结了名单")
	}
	in := v.freeze()
	task := v.step(in, nil, "start")
	v.primary.b.call("POST", groupTasks331, in, f.NewID(), 409)
	old := task
	task = v.step(in, task, "pause")
	if task["processing"] != float64(0) || task["waiting"] != float64(2) || task["state"] != "PAUSED" {
		t.Fatal("暂停未归还待办", task)
	}
	task = v.step(in, task, "resume")
	v.primary.b.call("POST", groupTasks331, planBody{"periodId": v.period, "groupId": in["groupId"], "payerId": in["payerId"], "revision": in["revision"], "action": "advance", "taskId": old["taskId"], "step": old["step"]}, f.NewID(), 409)
	task, _ = v.finish331(in, task)
	if task["incomplete"] != float64(2) || task["state"] != "DONE" {
		t.Fatal("无参缴或无工资未按人隔离", task)
	}
}

// Stage size depends on the time left after lock waits. Verify the bounds
// on every receipt, including short stages and the very last person.
func (v *batch331) finish331(in, task planBody) (planBody, int) {
	count := len(v.staff)
	steps := 0
	for task["state"] == "RUNNING" && steps < count {
		next := v.step(in, task, "advance")
		completed := func(v planBody) float64 { return v["calculated"].(float64) + v["incomplete"].(float64) }
		advanced := completed(next) - completed(task)
		if advanced < 1 || advanced > task["processing"].(float64) || next["taskId"] != task["taskId"] || next["step"] == task["step"] || completed(next)+next["waiting"].(float64)+next["processing"].(float64) != float64(count) {
			v.primary.t.Fatal("分段人数或领取凭据不符")
		}
		task = next
		steps++
	}
	if task["state"] != "DONE" {
		v.primary.t.Fatal("未在完整人数内办结")
	}
	return task, steps
}

func (v *batch331) newHire331(i int, from string) (*payrollCase, planBody) {
	x, office := v.primary, v.office
	y := office.hire326(i)
	y.f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history','first','adjust','correct','withdraw','use'])", y.f.instance, y.b.subject, y.id)
	y.pay = "/api/v1/compensation/assignments/" + y.id + "/base-pay"
	path := "/api/v1/assignments/" + y.id
	version := y.b.call("GET", path+"?businessAt=2024-01-01", nil, "", 200)
	if version["state"].(planBody)["grade"] == nil {
		y.b.call("POST", path+"/grade-records", planBody{"businessDate": "2024-01-01", "expectedSourceVersion": version["sourceVersion"], "grade": x.grade, "notice": "合成职级"}, f.NewID(), 200)
	}
	membership := y.membership(x.group, from, "本组主岗", "")

	return y, membership
}
