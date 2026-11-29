//go:build integration

package bootstrap_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	staffing "chnhcm.local/chnhcm/internal/contexts/staffing/application"
	"chnhcm.local/chnhcm/internal/contexts/staffing/application/hireprep"
	staffingdb "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

func TestLateHireUsesArrivalRuleAndWholeTermQuota(t *testing.T) {
	type M = map[string]any
	const arrival, july, last = "2026-06-15", "2026-07-01", "2026-08-31"
	first := bootstrap.FirstHireRuleInput{Version: "T02-employee-1", From: "2026-06-01", Until: july}
	x := setupAssignmentWithHireRule(t, "基础任职", first)
	db, b := x.h.f, x.h.b
	db.runtime.Staffing.(staffing.Service).Store.(*staffingdb.Store).Clock = func() time.Time {
		return time.Date(2026, 7, 20, 12, 0, 0, 0, f.Shanghai)
	}
	// Seed the synthetic customer's stricter edition alongside its immutable June rule.
	db.exec(`INSERT INTO staffing.hire_rule_source
		(instance_id,version,period,relationship,action,initial_state,primary_purpose,reasons,accepted_documents,require_known_expiry,require_inspection,subject_id)
		SELECT instance_id,'JULY-known-expiry',daterange($3::date,NULL,'[)'),relationship,action,initial_state,primary_purpose,reasons,accepted_documents,true,require_inspection,subject_id
		FROM staffing.hire_rule_source WHERE instance_id=$1 AND version=$2`, db.instance, first.Version, july)
	path := "/api/v1/assignment-policies"
	policies := b.call("GET", path, nil, "", 200)
	earlyID := policies["rows"].([]any)[0].(M)["id"].(string)
	countedID := f.NewID()
	published := b.call("POST", path, M{"expectedVersion": policies["version"], "insertAfter": earlyID,
		"row": M{"id": countedID, "category": "Employee", "purpose": "hire", "mode": "PositionCounted", "from": july}}, f.NewID(), 200)
	edition := b.call("GET", path+"?sourceVersion="+published["version"].(string), nil, "", 200)
	revisions := map[string]string{}
	for _, raw := range edition["rows"].([]any) {
		row := raw.(M)
		revisions[row["id"].(string)] = row["revision"].(string)
	}
	pos := b.call("POST", "/api/v1/positions", M{"code": "JULY316", "name": "七月占编岗", "operationType": "CREATE", "operationReason": "NEW_POSITION",
		"effectiveDate": first.From, "departmentId": x.dep, "jobId": x.job, "locationId": x.locations[0]}, f.NewID(), 201)["objectId"].(string)
	b.call("POST", "/api/v1/staffing-quotas", M{"positionId": pos, "effectiveDate": first.From, "quota": 1, "reason": "该岗核定一编"}, f.NewID(), 200)
	command := func(name, day string) M {
		person := b.call("POST", "/api/v1/persons", M{"submissionId": f.NewID(), "name": name,
			"primaryDocument": M{"kind": "passport", "number": f.NewID()}}, "", 200)["id"]
		return M{"person": person, "employer": x.entity, "department": x.dep, "job": x.job, "position": pos,
			"arrival": day, "lastDay": last, "notice": "核实到岗后登记"}
	}
	hires := "/api/v1/hires"
	newcomer := command("七月到岗", july)
	missing := b.call("POST", hires+"/preview", newcomer, "", 200)["missing"].([]any)
	if !reflect.DeepEqual(missing, []any{"expiryDate"}) || b.call("POST", hires, newcomer, f.NewID(), 409)["code"] != "HIRE_IDENTITY" {
		t.Fatal("七月到岗应按新材料要求办理", missing)
	}
	backdated := command("六月到岗", arrival)
	adopted := b.call("POST", hires+"/preview", backdated, "", 200)["adoption"].(M)
	backdated["expected"] = adopted
	saved := b.call("POST", hires, backdated, f.NewID(), 200)
	original := b.call("GET", "/api/v1/employment-actions/"+saved["action"].(string)+"?adoptedRef="+saved["revision"].(string), nil, "", 200)
	sources := original["sources"].(M)
	if sources["rule"] != first.Version || !reflect.DeepEqual(sources, adopted) {
		t.Fatal("七月补录未保留六月到岗时采用的规则和各段原采用", sources)
	}
	segments := sources["segments"].([]any)
	if len(segments) != 2 {
		t.Fatal(segments)
	}
	june, later := segments[0].(M), segments[1].(M)
	if june["from"] != arrival || june["until"] != july || june["policyVersion"] != published["version"] || june["policy"] != revisions[earlyID] || june["seats"] != 0. ||
		later["from"] != july || later["until"] != "2026-09-01" || later["policyVersion"] != published["version"] || later["policy"] != revisions[countedID] || later["position"] != pos || later["seats"] != 1. {
		t.Fatal("首任职须在政策生效日切换占编", segments)
	}
	other := command("同岗另一人", arrival)
	rejected := b.call("POST", hires, other, f.NewID(), 409)
	if rejected["code"] != "M03_QUOTA_SHORTAGE" || !strings.Contains(rejected["message"].(string), july+" 起缺 1 编") ||
		db.scalar("SELECT count(*) FROM staffing.employment WHERE person_id IN ($1,$2)", other["person"], newcomer["person"]) != 0 {
		t.Fatal("后段缺额应指出第一天并整笔拒绝", rejected)
	}
	juneView := b.call("GET", "/api/v1/assignments/"+saved["assignment"].(string)+"?businessAt=2026-06-30", nil, "", 200)
	if juneView["state"].(M)["seats"] != 0. {
		t.Fatal("六月的首任职不占岗位名额")
	}
	for day, want := range map[string]float64{july: 1, last: 1, "2026-09-01": 0} {
		got := b.call("GET", "/api/v1/positions/"+pos+"/replenishment?businessAt="+day, nil, "", 200)
		if got["occupied"] != want {
			t.Fatal(day, got)
		}
	}
}

func TestHire400CustomerRule(t *testing.T) {
	h := fresh(t)
	ctx := h.ctx
	cred := geoCredentials203(t, h, "admin", h.password)
	arrival := "2027-04-01"
	supplier := h.runtime.FirstHireRules
	want := hireprep.DirectEmployeeSample()
	missing := func(err error) {
		t.Helper()
		var fault *f.Fault
		if !errors.As(err, &fault) || fault.Code != "HIRE_RULE_UNAVAILABLE" {
			t.Fatalf("expected missing customer rule, got %v", err)
		}
	}
	_, err := supplier.FirstHireRule(ctx, cred, arrival)
	missing(err)
	var subject string
	must(t, h.admin.QueryRow(ctx, "SELECT principal_id::text FROM access.principal WHERE instance_id=$1 AND normalized_login='admin'", h.instance).Scan(&subject))
	period := f.Period{From: arrival, Until: "2027-05-01"}
	tx, err := h.admin.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	must(t, staffingdb.InitializeFirstHireRule(ctx, tx, h.instance, subject, want.Version, period))
	adopted, err := supplier.FirstHireRule(dbtx.With(ctx, tx), cred, arrival)
	must(t, err)
	if !reflect.DeepEqual(adopted, want) {
		t.Fatal("caller transaction did not see the entire customer rule")
	}
	must(t, tx.Rollback(ctx))
	_, err = supplier.FirstHireRule(ctx, cred, arrival)
	missing(err)

	input := bootstrap.InitInput{Instance: h.instance, EnterpriseCode: "LOCAL", EnterpriseName: "本地验证企业", Login: "admin", Password: h.password,
		FirstHireRule: &bootstrap.FirstHireRuleInput{Version: want.Version, From: period.From, Until: period.Until}}
	for range 2 {
		must(t, bootstrap.Initialize(ctx, h.admin, input))
	}
	for _, date := range []string{"2027-03-31", period.Until} {
		_, err = supplier.FirstHireRule(ctx, cred, date)
		missing(err)
	}
	for _, date := range []string{arrival, "2027-04-30"} {
		rule, err := supplier.FirstHireRule(ctx, cred, date)
		must(t, err)
		if !reflect.DeepEqual(rule, want) {
			t.Fatalf("incorrect rule for %s", date)
		}
	}
	input.FirstHireRule = &bootstrap.FirstHireRuleInput{Version: want.Version}
	must(t, bootstrap.Initialize(ctx, h.admin, input))
	input.FirstHireRule.From = period.From
	if bootstrap.Initialize(ctx, h.admin, input) == nil {
		t.Fatal("overwrote previous period")
	}
	if h.scalar("SELECT count(*) FROM staffing.hire_rule_source WHERE instance_id=$1 AND subject_id=$2 AND version=$3 AND upper(period)=$4::date", h.instance, subject, want.Version, period.Until) != 1 {
		t.Fatal("original rule or its attribution changed")
	}
	input.Instance = f.NewID()
	input.FirstHireRule.Version = "unknown"
	if bootstrap.Initialize(ctx, h.admin, input) == nil || h.scalar("SELECT count(*) FROM organization.enterprise WHERE instance_id=$1", input.Instance) != 0 {
		t.Fatal("invalid rule left a partial customer initialization")
	}
	input.FirstHireRule = nil
	must(t, bootstrap.Initialize(ctx, h.admin, input))
	other, err := bootstrap.Open(ctx, h.runtime.Pool.Config().ConnConfig.ConnString(), input.Instance)
	must(t, err)
	defer other.Close()
	login, err := other.Access.Login(ctx, access.LoginInput{Login: input.Login, Password: input.Password}, f.NewID())
	must(t, err)
	otherCred := f.Credentials{Token: login.Token, CSRF: login.Principal.CSRF, Write: true}
	_, err = other.FirstHireRules.FirstHireRule(ctx, otherCred, arrival)
	missing(err)
	input.FirstHireRule = &bootstrap.FirstHireRuleInput{Version: want.Version}
	must(t, bootstrap.Initialize(ctx, h.admin, input))
	for _, date := range []string{f.DefaultEffectiveDate, "2099-12-31"} {
		rule, err := other.FirstHireRules.FirstHireRule(ctx, otherCred, date)
		must(t, err)
		if !reflect.DeepEqual(rule, want) {
			t.Fatal("incorrect initial open-ended rule")
		}
	}
	must(t, h.runtime.Access.Logout(ctx, cred))
	if _, err = supplier.FirstHireRule(ctx, cred, arrival); err == nil {
		t.Fatal("revoked session read customer policy")
	}
}

func TestHire400RuleUpgradeFrom34(t *testing.T) {
	pool := newStaffingMigrationPool(t)
	ctx := t.Context()
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(v string) bool { return v <= "00034" })))
	input := bootstrap.InitInput{Instance: f.NewID(), EnterpriseCode: "OLD34", EnterpriseName: "原客户", Login: "admin", Password: f.NewID()}
	must(t, bootstrap.Initialize(ctx, pool, input))
	var original string
	must(t, pool.QueryRow(ctx, "SELECT head_source_id::text FROM organization.enterprise_profile WHERE instance_id=$1", input.Instance).Scan(&original))
	if bootstrap.CheckCurrentStorage(ctx, pool) == nil {
		t.Fatal("runtime accepted 34")
	}
	_, err := pool.Exec(ctx, "CREATE TABLE staffing.hire_rule_source(fixture boolean)")
	must(t, err)
	if bootstrap.Migrate(ctx, pool, migrations.Files) == nil {
		t.Fatal("conflicting partial schema admitted")
	}
	var last int
	must(t, pool.QueryRow(ctx, "SELECT max(version_id) FROM goose_db_version WHERE is_applied").Scan(&last))
	if last != 34 {
		t.Fatal("failed migration changed the ledger")
	}
	_, err = pool.Exec(ctx, "DROP TABLE staffing.hire_rule_source")
	must(t, err)
	must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
	must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
	must(t, bootstrap.CheckCurrentStorage(ctx, pool))
	var unchanged bool
	must(t, pool.QueryRow(ctx, `SELECT EXISTS(SELECT FROM organization.enterprise_profile WHERE instance_id=$1 AND head_source_id=$2)
	AND NOT EXISTS(SELECT FROM staffing.hire_rule_source)
	AND (SELECT count(*)=1 FROM goose_db_version WHERE version_id=35 AND is_applied)`, input.Instance, original).Scan(&unchanged))
	if !unchanged {
		t.Fatal("upgrade changed old data, assigned a rule, or duplicated the ledger")
	}
}
