//go:build integration

package bootstrap_test

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	cfgdb "chnhcm.local/chnhcm/internal/contexts/configuration/infra/postgres"
	cfg "chnhcm.local/chnhcm/internal/contexts/configuration/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

const plans210 = "/api/v1/compensation/plans"
const rates210 = "/api/v1/compensation/grade-rates"

func TestPlanHRServiceScopeOriginal319(t *testing.T) {
	ctx, pool := t.Context(), newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
	store := cfgdb.Store{Instance: foundation.NewID()}
	enterprise, plan := foundation.NewID(), foundation.NewID()
	period := foundation.Period{From: "2027-02-01", Until: "2027-04-01"}
	// Directory originals and assignment facts are synthetic inputs to the real X02 store.
	member := func(kind, id, name string) cfg.Member {
		return cfg.Member{Choice: cfg.Choice{Group: "服务与职级", Dimension: kind, ID: id},
			Name: name, Source: foundation.NewID(), Record: foundation.NewID(), Revision: foundation.NewID()}
	}
	east := member(cfg.HRServiceArea, foundation.NewID(), "华东")
	shanghai := member(cfg.HRServiceSubarea, foundation.NewID(), "上海")
	p5 := member("grade", foundation.NewID(), "P5")
	save := func(members ...cfg.Member) string {
		t.Helper()
		spec := cfg.Scope{Mode: "SELECTED"}
		for _, m := range members {
			spec.Choices = append(spec.Choices, m.Choice)
		}
		var saved cfg.Policy
		must(t, pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) (err error) {
			saved, err = store.SavePlanScope(dbtx.With(ctx, tx), enterprise, plan, spec, period, members)
			return err
		}))
		return saved.Version
	}
	direct := save(east, p5)
	withChild := save(east, shanghai, p5)
	excluded := shanghai
	excluded.Group, excluded.Exclude = "", true
	withoutChild := save(east, shanghai, p5, excluded)
	facts := map[string]string{cfg.HRServiceSubarea: shanghai.ID, "grade": p5.ID}
	for _, tc := range []struct {
		version string
		want    string
		members []cfg.Member
	}{{direct, "EXCLUDED", []cfg.Member{east, p5}},
		{withChild, "ELIGIBLE", []cfg.Member{east, shanghai, p5}},
		{withoutChild, "EXCLUDED", []cfg.Member{east, shanghai, p5, excluded}}} {
		must(t, pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			policy, err := store.ReadPlanScope(dbtx.With(ctx, tx), enterprise, plan, tc.version)
			if err != nil {
				return err
			}
			if policy.Version != tc.version || policy.ObservedFor != period || len(policy.Members) != len(tc.members) {
				t.Fatalf("范围原件与保存版本不一致 %+v", policy)
			}
			for _, original := range tc.members {
				if !slices.Contains(policy.Members, original) {
					t.Fatalf("范围原件缺少保存时的目录修订 %+v", original)
				}
			}
			if got := store.Evaluate(policy, facts); got.Status != tc.want {
				t.Fatalf("重读 %s，判定 %+v，预期 %s", tc.version, got, tc.want)
			}
			return nil
		}))
	}
}

type planBody = map[string]any

func fixed210(code, name, amount, frequency string) planBody {
	return planBody{"id": foundation.NewID(), "code": code, "name": name, "nature": "ALLOWANCE", "method": "FIXED", "currency": "CNY", "frequency": frequency, "unit": "PER_" + frequency, "precision": 2, "amount": amount}
}
func sourceRow210(grade string, rate planBody, frequency string) planBody {
	return planBody{"id": foundation.NewID(), "code": "BASIC", "name": "基本工资", "nature": "BASIC", "method": "GRADE_RATE", "currency": "CNY", "frequency": frequency, "unit": "PER_" + frequency, "precision": 2, "rates": []planBody{{"gradeId": grade, "rateId": rate["objectId"]}}}
}
func target210(base, percent, freq string) planBody {
	return planBody{"id": foundation.NewID(), "code": "BONUS", "name": "目标奖金", "nature": "BONUS", "method": "PERCENT", "currency": "CNY", "frequency": freq, "unit": "PER_" + freq, "precision": 2, "baseId": base, "percent": percent, "rounding": "HALF_UP"}
}
func newPlan210(code string, scope planBody, rows ...planBody) planBody {
	return planBody{"action": "CREATE", "code": code, "effectiveDate": "2027-01-01", "changes": planBody{"name": code + " 制度", "scope": scope, "components": rows}}
}
func command210(action string, prior planBody, day string, changes planBody) planBody {
	out := planBody{"action": action, "recordId": prior["recordId"], "expectedRevision": prior["revision"], "expectedVersion": prior["sourceVersion"]}
	if day != "" {
		out["effectiveDate"] = day
	}
	if changes != nil {
		out["changes"] = changes
	}
	return out
}
func resultPath210(base string, result planBody) string {
	return base + "/" + result["objectId"].(string)
}
func component210(rec planBody, code string) planBody {
	for _, i := range rec["components"].([]any) {
		r := i.(planBody)
		if r["code"] == code {
			return r
		}
	}
	return nil
}
func TestCompensationPlanFixedAndPermissions(t *testing.T) {
	h := staffingSetup307(t)
	b, f := h.b, h.f
	enterprise := planBody{"mode": "ENTERPRISE"}
	allow := fixed210("ALLOW", "岗位津贴", "0", "MONTH")
	input := newPlan210("ALLOW-M", enterprise, allow)
	id := foundation.NewID()
	first := b.call("POST", plans210, input, id, 200)
	path := resultPath210(plans210, first)
	if v := b.call("POST", plans210, input, id, 200); !reflect.DeepEqual(v, first) {
		t.Fatal(v)
	}
	b.call("POST", plans210, input, foundation.NewID(), 409)
	if f.scalar("SELECT count(*) FROM configuration.plan_scope_version") != 1 {
		t.Fatal("failed duplicate left a policy")
	}
	initial := b.call("GET", path, nil, "", 200)["record"].(planBody)
	scope := initial["scope"].(planBody)["version"]
	if component210(initial, "ALLOW")["amount"] != "0.00" {
		t.Fatal(initial)
	}
	if got := b.call("GET", plans210+"?q=ALLOW-M", nil, "", 200)["total"]; got != float64(1) {
		t.Fatal(got)
	}
	allow["amount"] = "300"
	add := command210("ADD", first, "2027-10-01", planBody{"components": []planBody{allow}})
	second := b.call("POST", path, add, foundation.NewID(), 200)
	b.call("POST", path, add, foundation.NewID(), 409)
	for day, want := range map[string]string{"2027-09-30": "0.00", "2027-10-01": "300.00"} {
		r := b.call("GET", path+"/on-date?businessAt="+day, nil, "", 200)["record"].(planBody)
		if r["scope"].(planBody)["version"] != scope || component210(r, "ALLOW")["amount"] != want {
			t.Fatal(r)
		}
	}
	invalid := newPlan210("BAD", planBody{}, allow)
	b.call("POST", plans210, invalid, foundation.NewID(), 422)
	f.exec("UPDATE access.subject_grant SET read_fields=array_remove(read_fields,'amount') WHERE principal_id=$1 AND action='compplan.read'", b.subject)
	f.exec("UPDATE access.subject_grant SET write_fields=ARRAY['name'] WHERE principal_id=$1 AND action='compplan.correct'", b.subject)
	changed := b.call("POST", path, command210("CORRECT", second, "", planBody{"name": "仅改名称"}), foundation.NewID(), 200)
	r := b.call("GET", path+"/on-date?businessAt=2027-10-01", nil, "", 200)["record"].(planBody)
	if r["name"] != "仅改名称" || component210(r, "ALLOW")["amount"] != nil {
		t.Fatal(r)
	}
	allow["amount"] = nil
	b.call("POST", path, command210("CORRECT", changed, "", planBody{"components": []planBody{allow}}), foundation.NewID(), 403)
	reader := f.login("reader", f.readPassword)
	r = reader.call("GET", path+"/on-date?businessAt=2027-10-01", nil, "", 200)["record"].(planBody)
	if component210(r, "ALLOW")["amount"] != "300.00" {
		t.Fatal("hidden amount lost when renaming", r)
	}
	if r := b.call("GET", path+"/history?sourceVersion="+second["sourceVersion"].(string), nil, "", 200)["items"].([]any)[0].(planBody)["after"].(planBody); component210(r, "ALLOW")["amount"] != nil {
		t.Fatal("history disclosed restricted amount")
	}
	if f.scalar("SELECT count(*) FROM compensation.plan_version") != 3 {
		t.Fatal("unexpected plan version count")
	}
}
func TestCompensationPlanSharedRatesAndAdoptions(t *testing.T) {
	h := staffingSetup307(t)
	b := h.b
	grade := h.create("grade", "P5", "")["id"].(string)
	createRate := func(freq string, amounts planBody) planBody {
		return b.call("POST", rates210, planBody{"action": "CREATE", "gradeId": grade, "currency": "CNY", "frequency": freq, "unit": "PER_" + freq, "effectiveDate": "2027-01-01", "changes": amounts}, foundation.NewID(), 200)
	}
	monthly := createRate("MONTH", planBody{"form": "RANGE", "minimum": "10000", "maximum": "15000", "guidance": "12500"})
	annual := createRate("YEAR", planBody{"form": "FIXED", "amount": "180000.04"})
	enterprise := planBody{"mode": "ENTERPRISE"}
	mbasic := sourceRow210(grade, monthly, "MONTH")
	base := sourceRow210(grade, annual, "YEAR")
	allow := fixed210("ALLOW", "岗位津贴", "300", "MONTH")
	oallow := fixed210("ALLOW", "岗位津贴", "200", "MONTH")
	pro := b.call("POST", plans210, newPlan210("PRO-M", enterprise, mbasic, allow, target210(mbasic["id"].(string), "10", "MONTH")), foundation.NewID(), 200)
	ops := b.call("POST", plans210, newPlan210("OPS-M", enterprise, sourceRow210(grade, monthly, "MONTH"), oallow), foundation.NewID(), 200)
	bonus := target210(base["id"].(string), "12.50", "YEAR")
	annualFixed := fixed210("YEARLY", "固定年津贴", "1000.00", "YEAR")
	grouped := target210("", "10", "YEAR")
	grouped["code"] = "GROUPED"
	grouped["basis"] = planBody{"id": foundation.NewID(), "name": "年薪与固定年津贴", "members": []any{base["id"], annualFixed["id"]}}
	mgt := b.call("POST", plans210, newPlan210("MGT-Y", enterprise, base, bonus, annualFixed, grouped), foundation.NewID(), 200)
	record := func(path string, date string) planBody {
		return b.call("GET", path+"/on-date?businessAt="+date, nil, "", 200)["record"].(planBody)
	}
	mgtpath := resultPath210(plans210, mgt)
	propath := resultPath210(plans210, pro)
	opspath := resultPath210(plans210, ops)
	monthpath := resultPath210(rates210, monthly)
	if v := component210(record(mgtpath, "2027-01-01"), "BONUS")["targets"].([]any)[0].(planBody)["amount"]; v != "22500.01" {
		t.Fatal(v)
	}
	if v := component210(record(propath, "2027-01-01"), "BONUS")["targets"]; v != nil {
		t.Fatal("range became personal amount", v)
	}
	nextAnnual := b.call("POST", resultPath210(rates210, annual), command210("ADD", annual, "2027-07-01", planBody{"amount": "200000"}), foundation.NewID(), 200)
	year := b.call("GET", mgtpath, nil, "", 200)["record"].(planBody)
	targets := component210(year, "BONUS")["targets"].([]any)
	if len(targets) != 2 || targets[0].(planBody)["amount"] != "22500.01" || targets[0].(planBody)["endInclusive"] != "2027-06-30" ||
		targets[1].(planBody)["amount"] != "25000.00" || targets[1].(planBody)["from"] != "2027-07-01" {
		t.Fatal("annual target failed to follow the published rate periods", targets)
	}
	groupTargets := component210(year, "GROUPED")["targets"].([]any)
	if len(groupTargets) != 2 || groupTargets[0].(planBody)["amount"] != "18100.00" || groupTargets[0].(planBody)["endInclusive"] != "2027-06-30" ||
		groupTargets[1].(planBody)["amount"] != "20100.00" || groupTargets[1].(planBody)["from"] != "2027-07-01" {
		t.Fatal("具名基准须在每个薪标期间同时采用固定津贴", groupTargets)
	}
	b.call("POST", resultPath210(rates210, annual), command210("DELETE", nextAnnual, "", nil), foundation.NewID(), 200)
	bonus["baseId"] = bonus["id"]
	b.call("POST", mgtpath, command210("CORRECT", mgt, "", planBody{"components": []planBody{base, bonus}}), foundation.NewID(), 422)
	july := b.call("POST", monthpath, command210("ADD", monthly, "2027-07-01", planBody{"minimum": "11000", "guidance": "13500", "maximum": "16000"}), foundation.NewID(), 200)
	getRate := func(record planBody) planBody { return component210(record, "BASIC")["rates"].([]any)[0].(planBody) }
	b.call("GET", propath+"?businessAt=2027-07-01", nil, "", 400)
	b.call("GET", propath+"/on-date", nil, "", 422)
	b.call("GET", propath+"/on-date?businessAt=2027-07-01&recordId="+pro["recordId"].(string), nil, "", 400)
	readOnly := b.call("GET", propath+"/on-date?businessAt=2027-07-01", nil, "", 200)
	for _, field := range []string{"actions", "windows", "dates", "writable"} {
		if _, present := readOnly[field]; present {
			t.Fatalf("dated explanation contains maintenance field %s", field)
		}
	}
	detail := b.call("GET", propath+"?recordId="+pro["recordId"].(string), nil, "", 200)
	parts := getRate(detail["record"].(planBody))["periods"].([]any)
	if len(detail["dates"].([]any)) != 1 || len(parts) != 2 ||
		parts[0].(planBody)["endInclusive"] != "2027-06-30" || parts[1].(planBody)["from"] != "2027-07-01" ||
		parts[1].(planBody)["record"].(planBody)["recordId"] != july["recordId"] {
		t.Fatal("expected one plan record with two rate periods", detail)
	}

	for _, path := range []string{propath, opspath} {
		for day, want := range map[string]string{"2027-06-30": "15000.00", "2027-07-01": "16000.00"} {
			link := getRate(record(path, day))
			if link["rateId"] != monthly["objectId"] || link["record"].(planBody)["maximum"] != want || link["adopted"].(planBody)["sourceVersion"] != monthly["sourceVersion"] {
				t.Fatal(link)
			}
		}
	}
	// The unchanged January record is still the source when a new plan is saved after the July adjustment.
	late := b.call("POST", plans210, newPlan210("AFTER", enterprise, sourceRow210(grade, monthly, "MONTH")), foundation.NewID(), 200)
	l := getRate(record(resultPath210(plans210, late), "2027-01-01"))
	if l["adoptedHead"] != july["sourceVersion"] || l["adopted"].(planBody)["sourceVersion"] != monthly["sourceVersion"] {
		t.Fatal(l)
	}
	allow["amount"] = "350"
	oct := b.call("POST", propath, command210("ADD", pro, "2027-10-01", planBody{"components": []planBody{mbasic, allow}}), foundation.NewID(), 200)
	initialDetail := b.call("GET", propath+"?recordId="+pro["recordId"].(string), nil, "", 200)
	initialParts := getRate(initialDetail["record"].(planBody))["periods"].([]any)
	if initialParts[1].(planBody)["endInclusive"] != "2027-09-30" {
		t.Fatal("July rate escaped the selected plan record", initialParts)
	}
	if v := component210(record(opspath, "2027-10-01"), "ALLOW")["amount"]; v != "200.00" {
		t.Fatal(v)
	}
	b.call("POST", monthpath, command210("DELETE", july, "", nil), foundation.NewID(), 200)
	current := record(propath, "2027-10-01")
	if getRate(current)["record"].(planBody)["maximum"] != "15000.00" || component210(current, "ALLOW")["amount"] != "350.00" {
		t.Fatal(current)
	}
	orig := b.call("GET", propath+"/history?sourceVersion="+oct["sourceVersion"].(string), nil, "", 200)["items"].([]any)[0].(planBody)["after"].(planBody)
	if getRate(orig)["record"].(planBody)["maximum"] != "16000.00" || getRate(orig)["adopted"].(planBody)["sourceVersion"] != july["sourceVersion"] {
		t.Fatal(orig)
	}
	rd := b.call("GET", monthpath, nil, "", 200)
	stopRate := command210("CORRECT", planBody{"sourceVersion": rd["sourceVersion"], "recordId": rd["record"].(planBody)["recordId"], "revision": rd["record"].(planBody)["revision"]}, "", nil)
	stopRate["validThrough"] = "2027-12-31"
	b.call("POST", monthpath, stopRate, foundation.NewID(), 422)
	for i, p := range []planBody{oct, ops, late} {
		end := command210("CORRECT", p, "", nil)
		end["validThrough"] = "2027-12-31"
		b.call("POST", []string{propath, opspath, resultPath210(plans210, late)}[i], end, foundation.NewID(), 200)
		if i < 2 {
			b.call("POST", monthpath, stopRate, foundation.NewID(), 422)
		}
	}
	b.call("POST", monthpath, stopRate, foundation.NewID(), 200)
	reader := h.f.login("reader", h.f.readPassword)
	h.f.exec("UPDATE access.subject_grant SET read_fields=array_remove(read_fields,'effectiveDate') WHERE principal_id=$1 AND action='graderate.read'", reader.subject)
	for _, path := range []string{mgtpath, mgtpath + "/on-date?businessAt=2027-07-01"} {
		limited := reader.call("GET", path, nil, "", 200)["record"].(planBody)
		rate := getRate(limited)
		if rate["periods"] != nil || rate["record"] != nil || rate["businessAt"] != nil || rate["adopted"].(planBody)["businessAt"] != nil || rate["name"] == nil || component210(limited, "BONUS")["targets"] != nil {
			t.Fatal("unreadable rate dates produced an undated amount or a derived target", rate)
		}
	}
	h.f.exec("UPDATE access.subject_grant SET read_fields=array_remove(read_fields,'amount') WHERE principal_id=$1 AND action='compplan.read'", b.subject)
	limited := b.call("GET", mgtpath, nil, "", 200)["record"].(planBody)
	restrictedRate := getRate(limited)["periods"].([]any)[0].(planBody)["record"].(planBody)
	if restrictedRate["amount"] != nil || component210(limited, "BONUS")["targets"] != nil {
		t.Fatal("periods disclosed a restricted annual amount or its derivative")
	}
	h.f.exec("UPDATE access.subject_grant SET read_fields=array_append(array_remove(read_fields,'effectiveDate'),'amount') WHERE principal_id=$1 AND action='compplan.read'", b.subject)
	limited = b.call("GET", mgtpath, nil, "", 200)["record"].(planBody)
	if getRate(limited)["record"] != nil || component210(limited, "BONUS")["targets"] != nil {
		t.Fatal("maintenance presented the first day's rate as a whole-period amount without plan dates")
	}
	original := b.call("GET", mgtpath+"/history?sourceVersion="+mgt["sourceVersion"].(string), nil, "", 200)["items"].([]any)[0].(planBody)["after"].(planBody)
	source := getRate(original)["record"].(planBody)
	if source["amount"] != "180000.04" || source["effectiveDate"] != nil {
		t.Fatal("source revision did not preserve independently authorized historical amounts", source)
	}
	for _, view := range []planBody{limited, original} {
		rate := getRate(view)
		adopted := rate["adopted"].(planBody)
		if rate["periods"] != nil || rate["businessAt"] != nil || adopted["businessAt"] != nil || adopted["sourceVersion"] != annual["sourceVersion"] {
			t.Fatal("restricted adoption date or incomplete source identity", rate)
		}
	}
	b.call("GET", mgtpath+"/on-date?businessAt=2027-07-01", nil, "", 403)
}

func TestCompensationPlanLegacyInactiveDates(t *testing.T) {
	h := staffingSetup307(t)
	b := h.b
	grade := h.create("grade", "LEGACY-DATE", "")["id"].(string)
	rate := b.call("POST", rates210, planBody{"action": "CREATE", "gradeId": grade, "currency": "CNY", "frequency": "YEAR", "unit": "PER_YEAR", "effectiveDate": "2027-01-01", "changes": planBody{"form": "FIXED", "amount": "180000"}}, foundation.NewID(), 200)
	base := sourceRow210(grade, rate, "YEAR")
	plan := b.call("POST", plans210, newPlan210("LEGACY-DATE", planBody{"mode": "ENTERPRISE"}, base, target210(base["id"].(string), "10", "YEAR")), foundation.NewID(), 200)
	path := resultPath210(plans210, plan)

	// Old installations wrote independent DEACTIVATE records with a copy of the
	// former terms. Append that shape without changing the original revision.
	appendStop := func(table, owner, nameColumn, nameValue string, original planBody, day string) string {
		stop, revision, version := foundation.NewID(), foundation.NewID(), foundation.NewID()
		tx, err := h.f.admin.Begin(h.f.ctx)
		must(t, err)
		defer tx.Rollback(h.f.ctx)
		_, err = tx.Exec(h.f.ctx, fmt.Sprintf(`SELECT compensation.insert_%[1]s_record(r.instance_id,r.%[2]s,$2,$3,
 compensation.%[1]s_record(r) || jsonb_build_object('id',$2::uuid,'revision',$3::uuid,'start',$4::date,'active',false,'operation','DEACTIVATE'))
 FROM compensation.%[1]s_revision r WHERE r.revision=$1`, table, owner), original["revision"], stop, revision, day)
		must(t, err)
		_, err = tx.Exec(h.f.ctx, fmt.Sprintf(`INSERT INTO compensation.%[1]s_version(instance_id,%[2]s,id,predecessor,action,record_id,revision,
 operator_subject,operator_name,operator_login,operator_kind,operator_evidence,name_provided,login_provided)
 SELECT instance_id,%[2]s,$2,id,'DEACTIVATE',$3,$4,operator_subject,operator_name,operator_login,operator_kind,operator_evidence,name_provided,login_provided
 FROM compensation.%[1]s_version WHERE id=$1`, table, owner), original["sourceVersion"], version, stop, revision)
		must(t, err)
		_, err = tx.Exec(h.f.ctx, fmt.Sprintf(`UPDATE compensation.%s_period SET until_date=$2 WHERE revision=$1`, table), original["revision"], day)
		must(t, err)
		_, err = tx.Exec(h.f.ctx, fmt.Sprintf(`INSERT INTO compensation.%[1]s_period(instance_id,%[2]s,record_id,revision,start_date,active%[3]s)
 SELECT instance_id,%[2]s,record_id,revision,start_date,active%[4]s FROM compensation.%[1]s_revision WHERE revision=$1`, table, owner, nameColumn, nameValue), revision)
		must(t, err)
		_, err = tx.Exec(h.f.ctx, fmt.Sprintf(`UPDATE compensation.%[1]s o SET head=v.id FROM compensation.%[1]s_version v
 WHERE v.id=$1 AND o.instance_id=v.instance_id AND o.id=v.%[2]s`, table, owner), version)
		must(t, err)
		must(t, tx.Commit(h.f.ctx))
		return stop
	}
	stoppedRate := appendStop("grade_rate", "rate_id", "", "", rate, "2027-02-01")
	ratePath := resultPath210(rates210, rate)
	for _, day := range []string{"2027-02-01", "2027-02-28"} {
		if v := b.call("GET", ratePath+"/on-date?businessAt="+day, nil, "", 404); v["code"] != "M09_NO_APPLICABLE_VERSION" {
			t.Fatal(v)
		}
	}
	if r := b.call("GET", ratePath+"/on-date?businessAt=2027-01-31", nil, "", 200)["record"].(planBody); r["amount"] != "180000.00" {
		t.Fatal(r)
	}
	if r := b.call("GET", ratePath+"?recordId="+stoppedRate, nil, "", 200)["record"].(planBody); r["status"] != "INACTIVE" {
		t.Fatal(r)
	}

	stop := appendStop("plan", "plan_id", ",name", ",name", plan, "2027-03-01")
	dated := func(day string) planBody {
		return b.call("GET", path+"/on-date?businessAt="+day, nil, "", 200)["record"].(planBody)
	}
	if component210(dated("2027-01-31"), "BONUS")["targets"].([]any)[0].(planBody)["amount"] != "18000.00" {
		t.Fatal("lost the last valid day's annual target")
	}
	feb := dated("2027-02-01")
	ref := component210(feb, "BASIC")["rates"].([]any)[0].(planBody)
	if ref["record"] != nil || ref["businessAt"] != "2027-02-01" || component210(feb, "BONUS")["targets"] != nil {
		t.Error("inactive rate still valued the plan on its stop date", ref)
	}
	january := b.call("GET", path+"?recordId="+plan["recordId"].(string), nil, "", 200)["record"].(planBody)
	parts := component210(january, "BASIC")["rates"].([]any)[0].(planBody)["periods"].([]any)
	if len(parts) != 2 || parts[1].(planBody)["from"] != "2027-02-01" || parts[1].(planBody)["endInclusive"] != "2027-02-28" || parts[1].(planBody)["record"] != nil {
		t.Fatal("maintenance did not preserve the inactive rate interval", parts)
	}
	if got := b.call("GET", path+"/on-date?businessAt=2027-03-01", nil, "", 404)["code"]; got != "M09_NO_APPLICABLE_VERSION" {
		t.Fatal(got)
	}
	if got := b.call("GET", path+"?recordId="+stop, nil, "", 200)["record"].(planBody)["status"]; got != "INACTIVE" {
		t.Fatal("lost the maintenance identity", got)
	}
	original := b.call("GET", path+"/history?sourceVersion="+plan["sourceVersion"].(string), nil, "", 200)["items"].([]any)[0].(planBody)["after"].(planBody)
	if got := component210(original, "BASIC")["rates"].([]any)[0].(planBody)["record"].(planBody)["revision"]; got != rate["revision"] {
		t.Fatal("lost the adopted rate revision", got)
	}
	// A copied inactive boundary may be revised by propagation without an
	// independent change. Its current aggregate head still attests the revision.
	for _, tc := range []struct{ table, owner, record, path string }{{"plan", "plan_id", stop, path}, {"grade_rate", "rate_id", stoppedRate, ratePath}} {
		revision := foundation.NewID()
		h.f.exec(fmt.Sprintf(`SELECT compensation.insert_%[1]s_record(r.instance_id,r.%[2]s,r.record_id,$2,compensation.%[1]s_record(r)||jsonb_build_object('revision',$2::uuid))
			FROM compensation.%[1]s_revision r WHERE r.record_id=$1 AND NOT r.active`, tc.table, tc.owner), tc.record, revision)
		h.f.exec(fmt.Sprintf("UPDATE compensation.%s_period SET revision=$2 WHERE record_id=$1", tc.table), tc.record, revision)
		got := b.call("GET", tc.path+"?recordId="+tc.record, nil, "", 200)["record"].(planBody)
		if got["revision"] != revision || got["status"] != "INACTIVE" {
			t.Fatal("旧停用段未按本次修订读出", got)
		}
		b.call("GET", tc.path+"/on-date?businessAt=2027-03-10", nil, "", 404)
	}

}

func TestCompensationPlanScopedReferences(t *testing.T) {
	h := legalSetup206(t)
	b := h.b
	st := &staffing307{t, h.f, b}
	entity := h.create("A210", "CN", "legal_person")["id"].(string)
	other := h.create("B210", "CN", "legal_person")["id"].(string)
	family := st.create("jobfamily", "PRO210", "")
	prof := family["id"].(string)
	ops := st.create("jobfamily", "OPS210", "")["id"].(string)
	member := func(dim, id string, exclude bool) planBody {
		return planBody{"dimension": dim, "id": id, "exclude": exclude}
	}
	choices := []planBody{member("legalEntity", entity, false), member("legalEntity", other, false), member("jobFamily", prof, false), member("jobFamily", ops, false), member("jobFamily", ops, true)}
	scope := planBody{"mode": "SELECTED", "choices": choices}
	row := fixed210("ALLOW", "岗位津贴", "300", "MONTH")
	p := b.call("POST", plans210, newPlan210("SCOPED210", scope, row), foundation.NewID(), 200)
	path := resultPath210(plans210, p)
	info := b.call("GET", path, nil, "", 200)["record"].(planBody)["scope"].(planBody)
	if len(info["members"].([]any)) != 5 {
		t.Fatal(info)
	}
	for _, c := range []struct {
		legal, fam string
		want       bool
	}{{entity, prof, true}, {other, prof, true}, {entity, ops, false}, {"", prof, false}} {
		got := b.call("GET", path+"/applicability?businessAt=2027-01-01&legalEntityId="+c.legal+"&jobFamilyId="+c.fam, nil, "", 200)
		if got["applicable"] != c.want {
			t.Fatal(c, got)
		}
	}
	legacyCatalogGap(t, st, "jobfamily", prof, "2027-03-01", "2027-04-01", "四月系列")
	before := h.f.scalar("SELECT count(*) FROM configuration.plan_scope_version")
	gap := b.call("POST", plans210, newPlan210("GAP210", scope, row), foundation.NewID(), 422)
	if gap["field"] != "scope" {
		t.Fatal(gap)
	}
	if h.f.scalar("SELECT count(*) FROM configuration.plan_scope_version") != before {
		t.Fatal("failed scope adopted")
	}
	// A name-only correction does not re-adopt the old scope or any hidden amounts.
	h.policy("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action='legalentity.read'", b.subject)
	limited := b.call("GET", path, nil, "", 200)["record"].(planBody)["scope"].(planBody)
	if limited["restricted"] != true {
		t.Fatal(limited)
	}
	relabel := b.call("POST", path, command210("CORRECT", p, "", planBody{"name": "限定范围计划"}), foundation.NewID(), 200)
	b.call("POST", path, command210("CORRECT", relabel, "", planBody{"scope": planBody{"mode": "ENTERPRISE"}}), foundation.NewID(), 403)
}

func TestCompensationPlanReferenceOnlyAndGradeMapping(t *testing.T) {
	h := staffingSetup307(t)
	b, f := h.b, h.f
	p4 := h.create("grade", "P4", "")["id"].(string)
	p5 := h.create("grade", "P5", "")["id"].(string)
	newRate := func(grade string) planBody {
		return b.call("POST", rates210, planBody{"action": "CREATE", "gradeId": grade, "currency": "CNY", "frequency": "MONTH", "unit": "PER_MONTH", "effectiveDate": "2027-01-01", "changes": planBody{"form": "FIXED", "amount": "4200.00"}}, foundation.NewID(), 200)
	}
	r4, r5 := newRate(p4), newRate(p5)
	f.exec("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action IN ('graderate.read','graderate.history.read')", b.subject)
	b.call("GET", resultPath210(rates210, r4), nil, "", 404)
	query := plans210 + "/rate-candidates?businessAt=2027-01-01&currency=CNY&frequency=MONTH&q=P"
	choices := b.call("GET", query, nil, "", 200)["items"].([]any)
	if len(choices) != 2 {
		t.Fatal(choices)
	}
	for _, value := range choices {
		r := value.(planBody)
		if r["name"] == nil || r["amount"] != nil || r["form"] != nil {
			t.Fatal(r)
		}
	}
	grades := []planBody{{"dimension": "grade", "id": p4}, {"dimension": "grade", "id": p5}}
	scope := planBody{"mode": "SELECTED", "choices": grades}
	row := sourceRow210(p4, r4, "MONTH")
	allowance := fixed210("ALLOW", "本计划津贴", "300", "MONTH")
	input := newPlan210("GRADE-MAP", scope, row, allowance)
	if m := b.call("POST", plans210, input, foundation.NewID(), 422); m["field"] != "components.0.rates" {
		t.Fatal(m)
	}
	row["rates"] = []planBody{{"gradeId": p4, "rateId": r4["objectId"]}, {"gradeId": p5, "rateId": r5["objectId"]}}
	saved := b.call("POST", plans210, input, foundation.NewID(), 200)
	doc := b.call("GET", resultPath210(plans210, saved), nil, "", 200)["record"].(planBody)
	links := component210(doc, "BASIC")["rates"].([]any)
	if len(links) != 2 {
		t.Fatal(links)
	}
	for _, value := range links {
		link := value.(planBody)
		if link["record"] != nil || link["open"] == true || link["adopted"] != nil || link["name"] == nil {
			t.Fatal(link)
		}
	}
	f.exec("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action='graderate.reference'", b.subject)
	// This correction changes only the plan's separate fixed allowance. The
	// original standard mapping is not re-adopted under unrelated permissions.
	patch := planBody{"components": []planBody{{"id": row["id"]}, {"id": allowance["id"], "amount": "325"}}}
	b.call("POST", resultPath210(plans210, saved), command210("CORRECT", saved, "", patch), foundation.NewID(), 200)
	reader := f.login("reader", f.readPassword)
	after := reader.call("GET", resultPath210(plans210, saved), nil, "", 200)["record"].(planBody)
	if component210(after, "ALLOW")["amount"] != "325.00" || component210(after, "BASIC")["rates"].([]any)[0].(planBody)["adopted"].(planBody)["sourceVersion"] != r4["sourceVersion"] {
		t.Fatal(after)
	}
	b.call("GET", query, nil, "", 403)
	for _, rate := range []any{r4["objectId"], foundation.NewID()} {
		row["rates"] = []planBody{{"gradeId": p4, "rateId": rate}}
		b.call("POST", plans210, newPlan210("DENIED-M", planBody{"mode": "ENTERPRISE"}, row), foundation.NewID(), 403)
	}
}

// A scope retaining a grade records its exact prior name; only adopting the
// source anew rechecks the corrected catalog segment and complete coverage.
func TestCompensationPlanGradeChangeAndOriginalScope(t *testing.T) {
	h := staffingSetup307(t)
	b := h.b
	grade := h.create("grade", "P5-ORIGIN", "")
	id := grade["id"].(string)
	rate := b.call("POST", rates210, planBody{"action": "CREATE", "gradeId": id, "currency": "CNY", "frequency": "YEAR", "unit": "PER_YEAR", "effectiveDate": "2027-01-01", "changes": planBody{"form": "FIXED", "amount": "180000"}}, foundation.NewID(), 200)
	basic := sourceRow210(id, rate, "YEAR")
	bonus := target210(basic["id"].(string), "12.50", "YEAR")
	scope := planBody{"mode": "SELECTED", "choices": []planBody{{"dimension": "grade", "id": id}}}
	initial := b.call("POST", plans210, newPlan210("P5-ORIG-Y", scope, basic, bonus), foundation.NewID(), 200)
	path := resultPath210(plans210, initial)
	first := func() planBody {
		return b.call("GET", path+"/history?sourceVersion="+initial["sourceVersion"].(string), nil, "", 200)["items"].([]any)[0].(planBody)["after"].(planBody)
	}
	before := first()
	member := before["scope"].(planBody)["members"].([]any)[0].(planBody)
	if member["name"] != "资料 P5-ORIGIN" || member["sourceVersion"] != grade["headSourceVersion"] {
		t.Fatal("initial scope source differs", member)
	}
	for _, rows := range [][]planBody{{bonus}, {basic, {"id": bonus["id"], "currency": "USD"}}} {
		refused := b.call("POST", path, command210("CORRECT", initial, "", planBody{"components": rows}), foundation.NewID(), 422)
		if !strings.HasPrefix(refused["field"].(string), "components.") {
			t.Fatal(refused)
		}
	}
	h.correct("grade", grade, planBody{"name": "更名后专业五级"}, nil, 200)
	grade = h.detail("grade", id, "")
	family := h.create("jobfamily", "PRO-ORIGIN", "")
	refined := planBody{"mode": "SELECTED", "choices": []planBody{{"dimension": "grade", "id": id}, {"dimension": "jobFamily", "id": family["id"]}}}
	changed := b.call("POST", path, command210("ADD", initial, "2027-02-01", planBody{"scope": refined, "description": "将适用对象限于专业系列"}), foundation.NewID(), 200)
	day := b.call("GET", path+"/on-date?businessAt=2027-02-01", nil, "", 200)["record"].(planBody)
	var adoptedName any
	for _, m := range day["scope"].(planBody)["members"].([]any) {
		if m.(planBody)["dimension"] == "grade" {
			adoptedName = m.(planBody)["name"]
		}
	}
	if adoptedName != "更名后专业五级" || !reflect.DeepEqual(before, first()) {
		t.Fatal("corrected source or original lost")
	}
	legacyCatalogGap(t, h, "grade", id, "2027-03-01", "2027-04-01", "四月职级")
	rejected := b.call("POST", path, command210("ADD", changed, "2027-02-15", planBody{"description": "涉及期间缺口"}), foundation.NewID(), 422)
	if !strings.Contains(rejected["message"].(string), "2027-03-01") || !reflect.DeepEqual(before, first()) {
		t.Fatal("missing March gap or changed prior adoption", rejected)
	}
	if h.f.scalar("SELECT count(*) FROM compensation.plan_version") != 2 {
		t.Fatal("failed changes wrote a plan revision")
	}
	h.f.exec("UPDATE access.subject_grant SET read_fields=ARRAY['name'] WHERE principal_id=$1 AND action='grade.history.read'", b.subject)
	m := first()["scope"].(planBody)["members"].([]any)[0].(planBody)
	if m["name"] != "资料 P5-ORIGIN" || m["code"] != nil {
		t.Fatal("历史职级标签超出原对象的历史字段", m)
	}
	h.f.exec("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action='grade.history.read'", b.subject)
	if scope := first()["scope"].(planBody); scope["members"] != nil || scope["restricted"] != true {
		t.Fatal("职级只有现名时披露了历史适用成员", scope)
	}

}

func TestCompensationNamedGroupsAndBases225(t *testing.T) {
	h := legalSetup206(t)
	st := staffing307{t, h.f, h.b}
	a := h.create("A225", "CN", "legal_person")["id"].(string)
	b := h.create("B225", "CN", "legal_person")["id"].(string)
	pro := st.create("jobfamily", "DEV225", "")["id"].(string)
	ops := st.create("jobfamily", "SALE225", "")["id"].(string)
	stop := st.create("grade", "X225", "")["id"].(string)
	good := st.create("grade", "P225", "")["id"].(string)
	choice := func(group, dim, id string) planBody { return planBody{"group": group, "dimension": dim, "id": id} }
	choices := []planBody{choice("甲研发", "legalEntity", a), choice("甲研发", "jobFamily", pro), choice("乙销售", "legalEntity", b), choice("乙销售", "jobFamily", ops), {"dimension": "grade", "id": stop, "exclude": true}}
	base, skill := fixed210("BASE", "基本工资", "10000", "MONTH"), fixed210("SKILL", "技能工资", "2000", "MONTH")
	base["nature"] = "BASIC"
	one := target210(base["id"].(string), "10", "MONTH")
	combo := target210("", "10", "MONTH")
	combo["code"] = "COMBO"
	members := []string{base["id"].(string), skill["id"].(string)}
	group := planBody{"id": foundation.NewID(), "name": "基本和技能", "members": members}
	combo["basis"] = group
	scope := planBody{"mode": "SELECTED", "choices": choices}
	first := h.b.call("POST", plans210, newPlan210("PLAN225", scope, base, skill, one, combo), foundation.NewID(), 200)
	path := resultPath210(plans210, first)
	for _, tc := range []struct{ entity, family, grade, status, match string }{
		{a, pro, good, "ELIGIBLE", "甲研发"}, {b, ops, good, "ELIGIBLE", "乙销售"},
		{a, ops, good, "EXCLUDED", ""}, {b, pro, good, "EXCLUDED", ""}, {a, pro, stop, "EXCLUDED", ""},
		{a, pro, "", "NEEDS_INFO", "甲研发"}, {a, "", good, "NEEDS_INFO", ""}, {a, ops, "", "EXCLUDED", ""},
	} {
		got := h.b.call("GET", path+"/applicability?businessAt=2027-04-01&legalEntityId="+tc.entity+"&jobFamilyId="+tc.family+"&gradeId="+tc.grade, nil, "", 200)
		if got["status"] != tc.status || (got["applicable"] == true) != (tc.status == "ELIGIBLE") || got["businessAt"] != "2027-04-01" || tc.match != "" && got["matchedGroups"].([]any)[0] != tc.match {
			t.Fatal(tc, got)
		}
	}
	rec := h.b.call("GET", path, nil, "", 200)["record"].(planBody)
	for code, expected := range map[string]string{"BONUS": "1000.00", "COMBO": "1200.00"} {
		if got := component210(rec, code)["targets"].([]any)[0].(planBody)["amount"]; got != expected {
			t.Fatal(code, got)
		}
	}
	before := h.f.scalar("SELECT count(*) FROM compensation.plan_revision")
	group["members"] = []string{members[0], members[0]}
	h.b.call("POST", path, command210("CORRECT", first, "", planBody{"scope": planBody{"mode": "ENTERPRISE"}, "components": []planBody{base, skill, one, combo}}), foundation.NewID(), 422)
	group["members"] = []string{combo["id"].(string), members[1]}
	h.b.call("POST", path, command210("CORRECT", first, "", planBody{"components": []planBody{base, skill, one, combo}}), foundation.NewID(), 422)
	if before != h.f.scalar("SELECT count(*) FROM compensation.plan_revision") {
		t.Fatal("失败的整版修改留下了修订")
	}
}

func TestCompensationPlanQueryNavigation516(t *testing.T) {
	h := staffingSetup307(t)
	b := h.b
	create := func(code string) string {
		input := newPlan210(code, planBody{"mode": "ENTERPRISE"}, fixed210("ALLOW", "合成津贴", "300", "MONTH"))
		input["effectiveDate"] = "2099-01-01"
		return resultPath210(plans210, b.call("POST", plans210, input, foundation.NewID(), 200))
	}
	first, second := create("NAV516-A"), create("NAV516-B")
	create("OTHER516")
	url := first + "/navigation?q=NAV516&status=FUTURE&direction="
	next := b.call("GET", url+"next", nil, "", 200)
	if next["position"] != float64(2) || next["count"] != float64(2) || next["targetId"] != strings.TrimPrefix(second, plans210+"/") || next["nextId"] != nil {
		t.Fatal(next)
	}
	if edge := b.call("GET", url+"previous", nil, "", 200); edge["targetId"] != nil || edge["count"] != nil {
		t.Fatal(edge)
	}
	b.call("GET", first+"/navigation?direction=current&q=OTHER516", nil, "", 409)
	b.call("GET", url+"bad", nil, "", 422)
	if v := b.call("GET", first, nil, "", 200); v["selectedRecordIsFuture"] != true {
		t.Fatal(v)
	}
	h.f.exec("UPDATE access.subject_grant SET read_fields=array_remove(array_remove(read_fields,'effectiveDate'),'status') WHERE principal_id=$1 AND action='compplan.read'", b.subject)
	b.call("GET", url+"current", nil, "", 403)
	if v := b.call("GET", first, nil, "", 200); v["selectedRecordIsFuture"] != nil {
		t.Fatal(v)
	}
	h.f.exec("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action='compplan.read'", b.subject)
	b.call("GET", first+"/navigation?direction=next", nil, "", 404)
}
