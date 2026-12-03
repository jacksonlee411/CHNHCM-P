//go:build integration

package bootstrap_test

import (
	"testing"
	"time"

	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestPayrollSealedMappingSourceRevision(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "对应修订复核")
	const month = "2027-04"
	x.award("FIRST", month+"-01", "8000", nil)
	originalMapping := x.mapping(1, "")
	period := x.period(month, "CALENDAR")
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226(month, "8000", "0")

	root := x.term + "/settlement"
	confirm := func() planBody {
		t.Helper()
		candidate := x.b.call("POST", root+"/prepare", planBody{"periodId": period}, f.NewID(), 200)
		return x.b.call("POST", root+"/confirm", planBody{"periodId": period, "candidateId": candidate["id"]}, f.NewID(), 200)
	}
	publish := func(result planBody) planBody {
		t.Helper()
		return x.b.call("POST", payrollAPI+"/results/"+result["id"].(string)+"/publish", planBody{}, f.NewID(), 200)
	}
	view := func() planBody { return x.b.call("GET", root+"?periodId="+period, nil, "", 200) }
	first := confirm()
	firstSlip := publish(first)
	trialID := first["trials"].([]any)[0].(planBody)["id"].(string)
	if view()["needsReview"] == true {
		t.Fatal("变更前已经提示待核")
	}
	savedCounts := x.financialCounts()
	updated := x.mapOn("2027-04-16", "REG-BASE", 1, originalMapping["revision"].(string))
	original := x.b.call("GET", payrollAPI+"/trials/"+trialID, nil, "", 200)
	replay := x.b.call("GET", payrollAPI+"/trials/"+trialID+"/replay", nil, "", 200)
	pieces := original["lines"].([]any)
	if len(pieces) != 1 || pieces[0].(planBody)["mapping"].(planBody)["revision"] != originalMapping["revision"] ||
		original["status"] != "STALE" || replay["gross"] != "8000.00" || x.financialCounts() != savedCounts {
		t.Fatal("原试算、重演金额或正式账笔数未按预期保留")
	}
	needsReview := view()["needsReview"] == true
	second := confirm()
	secondSlip := publish(second)
	secondRows := second["trials"].([]any)[0].(planBody)["lines"].([]any)
	if len(secondRows) != 2 {
		t.Fatalf("新试算分段数 %d", len(secondRows))
	}
	left, right := secondRows[0].(planBody), secondRows[1].(planBody)
	if left["until"] != "2027-04-16" || right["from"] != "2027-04-16" ||
		left["mapping"].(planBody)["revision"] != originalMapping["revision"] ||
		right["mapping"].(planBody)["revision"] != updated["revision"] {
		t.Fatal("新试算未按生效日分别采用前、后版对应")
	}
	if second["previous"] != first["id"] || secondSlip["replaces"] != firstSlip["id"] {
		t.Fatal("工资或工资单未指向其前版")
	}
	x.restart()
	history := view()
	slips := make(map[any]any)
	for _, row := range history["slips"].([]any) {
		slip := row.(planBody)
		slips[slip["id"]] = slip["resultId"]
	}
	if len(slips) != 2 || slips[firstSlip["id"]] != first["id"] || slips[secondSlip["id"]] != second["id"] {
		t.Fatal("重启后两份工资单未各自关联原封存")
	}
	if view()["needsReview"] == true {
		t.Fatal("更正确认后仍待核")
	}
	t.Logf("原试算 %s 为 %v，旧额 %v；两份工资单 %v、%v，各自的封存 %v、%v；改对应后、更正确认前 needsReview=%t",
		trialID, original["status"], replay["gross"], firstSlip["id"], secondSlip["id"], first["id"], second["id"], needsReview)
	if !needsReview {
		t.Error("原试算已经失效且新试算须分段，封存工作台应提示核对来源变化")
	}
}

func TestPayrollStatutorySourceConfirmationTime(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "确认时刻核查")
	const month = "2027-04"
	x.award("FIRST", month+"-01", "8000", nil)
	x.mapping(1, "")
	period := x.period(month, "CALENDAR")
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226(month, "8000", "0")
	root := x.term + "/settlement"
	candidate := x.b.call("POST", root+"/prepare", planBody{"periodId": period}, f.NewID(), 200)
	seal := x.b.call("POST", root+"/confirm", planBody{"periodId": period, "candidateId": candidate["id"]}, f.NewID(), 200)
	for _, source := range []struct{ kind, table string }{
		{"tax", "tax.assessment"}, {"contribution", "contribution.obligation"},
	} {
		adopted := seal[source.kind].(planBody)
		revision := adopted["revision"].(string)
		path := "/api/v1/" + source.kind + "/assignments/" + x.id + "/assessment?month=" + month + "&revision=" + revision
		original := x.b.call("GET", path, nil, "", 200)["record"].(planBody)
		var stored time.Time
		must(t, x.f.admin.QueryRow(x.f.ctx, "SELECT recorded_at FROM "+source.table+" WHERE revision=$1", revision).Scan(&stored))
		if stored.IsZero() || original["revision"] != revision || original["month"] != month {
			t.Fatal("未取得已采用的该月确认原件", source.kind, revision)
		}
		t.Logf("%s 修订 %s 记录于 %s，原件 recordedAt=%v，封存依据 recordedAt=%v",
			source.kind, revision, stored.In(f.Shanghai).Format("2006-01-02 15:04:05"), original["recordedAt"], adopted["recordedAt"])
		for _, record := range []planBody{original, adopted} {
			raw, _ := record["recordedAt"].(string)
			exposed, err := time.Parse(time.RFC3339Nano, raw)
			if err != nil || !stored.Truncate(time.Second).Equal(exposed.Truncate(time.Second)) {
				t.Errorf("%s 的确认时刻未随修订完整回读", source.kind)
			}
		}
	}
}
