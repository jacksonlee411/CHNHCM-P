//go:build integration

package bootstrap_test

import (
	"reflect"
	"strings"
	"testing"

	"chnhcm.local/chnhcm/internal/foundation"
)

func TestCompensation408VersionCoverage(t *testing.T) {
	h := staffingSetup307(t)
	b, f := h.b, h.f
	grade := h.create("grade", "P5-GAP408", "")["id"].(string)
	scope := planBody{"mode": "ENTERPRISE"}
	rate := planBody{"action": "CREATE", "gradeId": grade, "currency": "CNY", "frequency": "MONTH", "unit": "PER_MONTH", "effectiveDate": "2027-01-01", "validThrough": "2027-02-28", "changes": planBody{"form": "RANGE", "minimum": "10000", "maximum": "15000"}}
	jan := b.call("POST", rates210, rate, foundation.NewID(), 200)
	rp := resultPath210(rates210, jan)
	apr := b.call("POST", rp, command210("ADD", jan, "2027-04-01", nil), foundation.NewID(), 200)
	if apr["recordId"] == jan["recordId"] {
		t.Fatal("identical amounts across a gap require distinct versions")
	}
	row := sourceRow210(grade, jan, "MONTH")
	counts := func() []int {
		var result []int
		for _, table := range []string{"compensation.grade_rate_revision", "compensation.grade_rate_version", "compensation.grade_rate_outbox", "compensation.plan", "compensation.plan_revision", "compensation.plan_version", "compensation.plan_rate_use", "compensation.plan_outbox", "configuration.plan_scope_version"} {
			result = append(result, int(f.scalar("SELECT count(*) FROM "+table)))
		}
		return result
	}
	makePlan := func(code, start, end string) planBody {
		p := newPlan210(code, scope, row)
		p["effectiveDate"] = start
		if end != "" {
			p["validThrough"] = end
		}
		return p
	}
	early := b.call("POST", plans210, makePlan("EARLY408", "2027-01-01", "2027-02-28"), foundation.NewID(), 200)
	later := b.call("POST", plans210, makePlan("LATE408", "2027-04-01", "2027-06-30"), foundation.NewID(), 200)
	b.call("POST", plans210, makePlan("INSIDE408", "2027-04-15", "2027-06-30"), foundation.NewID(), 200)
	for _, c := range []struct{ code, start, end string }{{"START408", "2027-03-01", "2027-03-05"}, {"CROSS408", "2027-01-01", "2027-06-30"}, {"OPEN408", "2027-01-01", ""}} {
		before := counts()
		input := makePlan(c.code, c.start, c.end)
		key := foundation.NewID()
		rejected := b.call("POST", plans210, input, key, 422)
		if rejected["field"] != "components.0.rates" || !strings.Contains(rejected["message"].(string), "2027-03-01") {
			t.Fatal(rejected)
		}
		b.call("POST", plans210, input, key, 422)
		if !reflect.DeepEqual(counts(), before) {
			t.Fatal("failed plan changed policy, use, revision or event")
		}
	}
	b.call("GET", rp+"/on-date?businessAt=2027-03-01", nil, "", 404)
	b.call("GET", resultPath210(plans210, early)+"/on-date?businessAt=2027-03-01", nil, "", 404)
	stale := command210("DELETE", apr, "", nil)
	before := counts()
	b.call("POST", rp, stale, foundation.NewID(), 422)
	if !reflect.DeepEqual(before, counts()) {
		t.Fatal("rejected deletion changed a source or use")
	}
	// A July change supersedes an open April version with no discontinuity.
	july := b.call("POST", rp, command210("ADD", apr, "2027-07-01", planBody{"minimum": "11000"}), foundation.NewID(), 200)
	shared := b.call("POST", plans210, makePlan("SHARED408", "2027-06-01", "2027-09-30"), foundation.NewID(), 200)
	future := b.call("POST", plans210, makePlan("FUTURE408", "2027-08-01", ""), foundation.NewID(), 200)
	short := command210("CORRECT", july, "", nil)
	short["validThrough"] = "2027-08-31"
	b.call("POST", rp, short, foundation.NewID(), 422)
	end := func(p planBody, day string) {
		cmd := command210("CORRECT", p, "", nil)
		cmd["validThrough"] = day
		b.call("POST", resultPath210(plans210, p), cmd, foundation.NewID(), 200)
	}
	end(shared, "2027-08-31")
	reader := f.login("reader", f.readPassword)
	f.exec("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action='compplan.read'", b.subject)
	b.call("GET", resultPath210(plans210, future), nil, "", 404)
	before = counts()
	err := b.call("POST", rp, short, foundation.NewID(), 422)
	if strings.Contains(err["message"].(string), "FUTURE408") || strings.Contains(err["message"].(string), future["objectId"].(string)) || !reflect.DeepEqual(before, counts()) {
		t.Fatal("hidden future use was exposed or modified")
	}
	if r := reader.call("GET", resultPath210(plans210, later)+"/on-date?businessAt=2027-04-01", nil, "", 200)["record"].(planBody); r["revision"] != later["revision"] {
		t.Fatal(r)
	}
	f.exec("INSERT INTO access.subject_grant(instance_id,grant_id,principal_id,scope_kind,scope_id,action,read_fields,write_fields) SELECT instance_id,gen_random_uuid(),$1,scope_kind,scope_id,action,read_fields,write_fields FROM access.subject_grant WHERE principal_id=$2 AND action='compplan.read'", b.subject, reader.subject)
	end(future, "2027-08-31")
	b.call("POST", rp, short, foundation.NewID(), 200)
}

func TestCompensation408DeleteReceiptAcrossGap(t *testing.T) {
	h := staffingSetup307(t)
	b := h.b
	grade := h.create("grade", "P5-DEL408", "")["id"]
	for _, kind := range []string{"rate", "plan"} {
		t.Run(kind, func(t *testing.T) {
			path, receipts := rates210, "/api/v1/compensation/grade-rate-receipts/"
			create := planBody{"action": "CREATE", "gradeId": grade, "currency": "CNY", "frequency": "YEAR", "unit": "PER_YEAR", "effectiveDate": "2027-01-01", "changes": planBody{"form": "FIXED", "amount": "180000.04"}}
			change := planBody{"amount": "180000.05"}
			if kind == "plan" {
				path, receipts = plans210, "/api/v1/compensation/plan-receipts/"
				create = newPlan210("DELETE408", planBody{"mode": "ENTERPRISE"}, fixed210("A", "津贴", "350", "MONTH"))
				change = planBody{"name": "七月误增计划"}
			}
			create["validThrough"] = "2027-02-28"
			first := b.call("POST", path, create, foundation.NewID(), 200)
			path = resultPath210(path, first)
			b.call("POST", path, command210("DELETE", first, "", nil), foundation.NewID(), 422)
			july := b.call("POST", path, command210("ADD", first, "2027-07-01", change), foundation.NewID(), 200)
			key := foundation.NewID()
			in := command210("DELETE", july, "", nil)
			deleted := b.call("POST", path, in, key, 200)
			if deleted["applicable"] != nil || deleted["deleted"] != true || deleted["revision"] != july["revision"] || deleted["businessAt"] != "2027-07-01" {
				t.Fatal(deleted)
			}
			lookup := path + "/on-date"
			b.call("GET", lookup+"?businessAt=2027-07-01", nil, "", 404)
			orig := b.call("GET", path+"/history?sourceVersion="+deleted["sourceVersion"].(string), nil, "", 200)["items"].([]any)[0].(planBody)
			if orig["action"] != "DELETE" || orig["before"].(planBody)["revision"] != july["revision"] || orig["operator"] == nil || orig["recordedAt"] == nil {
				t.Fatal(orig)
			}
			extend := command210("CORRECT", first, "", nil)
			extend["expectedVersion"] = deleted["sourceVersion"]
			extend["validThrough"] = ""
			continuous := b.call("POST", path, extend, foundation.NewID(), 200)
			next := b.call("POST", path, command210("ADD", continuous, "2027-07-01", change), foundation.NewID(), 200)
			replacementRequest := foundation.NewID()
			now := b.call("POST", path, command210("DELETE", next, "", nil), replacementRequest, 200)["applicable"].(planBody)
			if now["recordId"] != first["recordId"] || now["revision"] != continuous["revision"] || now["sourceVersion"] != continuous["sourceVersion"] {
				t.Fatal(now)
			}
			if !reflect.DeepEqual(b.call("POST", receipts+key+"/resolve", nil, "", 200), deleted) || !reflect.DeepEqual(b.call("POST", path, in, key, 200), deleted) {
				t.Fatal("the first receipt followed a later write")
			}
			b.call("POST", path, command210("DELETE", next, "", nil), key, 409)
			historyAction, field := "graderate.history.read", "amount"
			if kind == "plan" {
				historyAction, field = "compplan.history.read", "code"
			}
			h.f.exec("UPDATE access.subject_grant SET read_fields=ARRAY[$3]::text[] WHERE principal_id=$1 AND action=$2", b.subject, historyAction, field)
			limited := b.call("GET", receipts+replacementRequest, nil, "", 200)
			target := limited["applicable"].(planBody)
			if target["businessAt"] != nil || target["revision"] != continuous["revision"] || limited["businessAt"] != "2027-07-01" {
				t.Fatal("原采用日期与此次办理日期未分别裁剪", limited)
			}
			h.f.exec("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action=$2", b.subject, historyAction)
			if got := b.call("GET", receipts+replacementRequest, nil, "", 200); got["applicable"] != nil || got["openOriginal"] == true {
				t.Fatal("撤回历史权后仍披露接管修订", got)
			}

		})
	}
}
