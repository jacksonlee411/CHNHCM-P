//go:build integration

package bootstrap_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"chnhcm.local/chnhcm/internal/bootstrap"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

// The salary context accepts population duties. Accessing a payroll term
// or a statutory original as a payroll reader still needs a directed grant.
func TestPayrollDirectedOriginals326(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "指定任职及税费原件")
	side := x.secondPost("2026-11-12")
	m := newQueryManager(x.f, x.sample.bu)
	m.grant(m.role("employment", "enterprise", m.enterprise), x.id, "duty", nil)
	// Isolate the existing payroll.read prerequisite on exactly this job.
	x.f.exec("INSERT INTO access.subject_grant(instance_id,grant_id,principal_id,scope_kind,scope_id,action,read_fields,write_fields) VALUES ($1,gen_random_uuid(),$2,'payroll_member',$3,'payroll.read',ARRAY['amount'],ARRAY[]::text[])", x.f.instance, m.account, x.id)
	role := m.role("basepay.history", "assignment_population", x.f.instance)
	scope := &access.PayScope{PlanMode: "none", Grades: []access.ScopeValue{}, Plans: []access.ScopeValue{}, Departments: []access.ScopeValue{{ID: x.sample.dep}}}
	m.cmd(m.root, access.ManagementCommand{Operation: "grant.issue", Subject: m.account, Role: role.ID, ConfigID: role.ID, Source: "duty", PayScope: scope}, 200)
	m.clerk.call("GET", payPath(x.id)+"/context?businessAt=2027-04-01", nil, "", 200)
	var originals []string
	for _, d := range []struct{ kind, role, other string }{{"tax", "withholding", "gross"}, {"contribution", "contribution", "employerAmount"}} {
		x.declare226(x.sample.entity, d.role)
		path := "/api/v1/" + d.kind + "/assignments/" + x.id + "/assessment?month=2027-04"
		in := planBody{"authorityId": x.sample.entity, "amount": "123.45", d.other: "1000.01", "region": "合成地区", "basisKind": "SYNTHETIC", "evidence": "原文"}
		first := x.historicalAssessment(path, in, foundation.NewID(), 200)
		originals = append(originals, path+"&revision="+first["revision"].(string))
		m.clerk.call("GET", path, nil, "", 404)
	}
	check := func(read bool, status int) {
		t.Helper()
		menu := m.clerk.call("GET", payrollAPI+"/access?assignmentId="+x.id, nil, "", 200)
		if menu["read"] != read {
			t.Fatalf("工资核算可读=%v，要求 %t", menu["read"], read)
		}
		for _, path := range originals {
			got := m.clerk.call("GET", path, nil, "", status)
			// 520: compare the entire response with a missing revision.
			if status == 404 {
				absent := m.clerk.call("GET", strings.Split(path, "&revision=")[0]+"&revision="+foundation.NewID(), nil, "", 404)
				if got["code"] != "STATUTORY_ORIGINAL" || !reflect.DeepEqual(got, absent) {
					t.Fatal("可区分无权原件与不存在的原件", got, absent)
				}
			}
			if status == 200 && got["record"].(planBody)["amountCents"] != 12345.0 {
				t.Fatal("原件金额未还原")
			}
		}
	}
	check(false, 404)
	other := m.grant(m.role("basepay.history", "enterprise", m.enterprise), side.id, "duty", nil)
	check(false, 404)
	m.revoke(other)
	current := m.grant(m.role("basepay", "enterprise", m.enterprise), x.id, "duty", nil)
	check(true, 404)
	m.revoke(current)
	grant := m.grant(m.role("basepay.history", "department", x.sample.dep), x.id, "duty", nil)
	check(true, 200)
	var next time.Time
	must(t, x.f.admin.QueryRow(x.f.ctx, "SELECT clock_timestamp()+interval '1 day'").Scan(&next))
	func() {
		defer bootstrap.AdvanceIntegrationManagementDay(x.f.runtime, next)()
		m.clerk.call("GET", payrollAPI+"/access?assignmentId="+x.id, nil, "", 403)
		for _, path := range originals {
			m.clerk.call("GET", path, nil, "", 403)
		}
	}()
	direct := m.grant(m.role("basepay.history", "enterprise", m.enterprise), x.id, "duty", nil)
	func() {
		defer bootstrap.AdvanceIntegrationManagementDay(x.f.runtime, next)()
		check(true, 200)
	}()
	m.revoke(direct)
	m.revoke(grant)
	check(false, 404)
}
