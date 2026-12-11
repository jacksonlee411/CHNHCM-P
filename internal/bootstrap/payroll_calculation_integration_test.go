//go:build integration

package bootstrap_test

import (
	"context"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	payrollpg "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	"chnhcm.local/chnhcm/internal/foundation"
)

// This case exercises the M10 transactions, installed schema and HTTP routes
// independently of the separate X03 provider candidate.
func TestPayrollCalculationPrograms129(t *testing.T) {
	x := newPayrollCase(t, "MONTH")
	x.award("FIRST", "2027-04-01", "8000", nil)
	x.mapping(1, "")
	x.permitPayroll()
	x.group = x.payGroup("PG-129", "WEEKDAYS", 10)
	x.membership(x.group, "2026-11-01", "首次任用通知", "")
	cal := x.memberCalendar(x.group, "2027-04", "", "", "")
	period := cal["periodId"].(string)
	store, ok := x.f.runtime.Payroll.(*payrollpg.Store)
	if !ok {
		t.Fatal("the payroll API must use the PostgreSQL store")
	}
	store.CalculationPolicy = func(_ context.Context, guard a.Guard, _, _, _ string, fact payrollpg.CalculationPolicyFact, _ *payrollpg.CalculationPolicyFact, _ []string) (a.Decision, error) {
		return a.Decision{Allowed: guard.Principal().ID == x.b.subject && fact.Program.Definition == x.group["definitionId"]}, nil
	}
	store.InputPolicy = payrollpg.InputPolicy{
		Entry: func(_ context.Context, guard a.Guard, _, _, _ string) (a.Decision, error) {
			return a.Decision{Allowed: guard.Principal().ID == x.b.subject}, nil
		},
		Decide: func(_ context.Context, guard a.Guard, _, _, _ string, next payrollpg.InputPolicyFact, _ *payrollpg.InputPolicyFact, _ []string) (a.Decision, error) {
			allowed := guard.Principal().ID == x.b.subject && next.Input.Target.Assignment == x.id && len(next.Scope) > 0
			return a.Decision{Allowed: allowed, ReadFields: []string{"inputAmount", "inputRate", "inputQuantity"}}, nil
		},
	}
	base, dependent := foundation.NewID(), foundation.NewID()
	program := x.b.call("POST", payrollAPI+"/rules", planBody{
		"definitionId": x.group["definitionId"], "from": "2027-04-01",
		"elements": []planBody{
			{"id": base, "code": "FIXED-129", "name": "具名固定收入", "method": "FIXED", "proration": "NONE", "amount": "100"},
			{"id": dependent, "code": "RATIO-129", "name": "前序比例收入", "method": "PERCENTAGE", "proration": "NONE", "percent": "10",
				"bases": []planBody{{"elementId": base, "scope": "FULL_PERIOD"}}},
		},
		"roundingRules": []planBody{},
	}, foundation.NewID(), 200)
	x.b.call("GET", payrollAPI+"/rules/"+program["id"].(string)+"/revisions/"+program["revision"].(string), nil, "", 200)
	assertTrial := func(wantGross, wantRule string) planBody {
		t.Helper()
		trial := x.run(period, foundation.NewID())
		if trial["gross"] != wantGross {
			t.Fatalf("gross %v, want %s", trial["gross"], wantGross)
		}
		for _, entry := range trial["lines"].([]any) {
			line := entry.(planBody)
			if line["resultItem"] == "RATIO-129" {
				if line["displayAmount"] != wantRule || line["originalLine"] == nil {
					t.Fatalf("wrong dependent original: %v", line)
				}
				return trial
			}
		}
		t.Fatal("missing the configured dependent earning")
		return nil
	}
	assertTrial("8110.00", "10.00")
	target := planBody{"assignmentId": x.id, "periodId": period, "calendarId": cal["id"], "elementId": base, "businessAt": "2027-04-20"}
	const inputs = payrollAPI + "/inputs"
	data := planBody{"entryKey": foundation.NewID(), "target": target, "directive": "ADD", "value": planBody{"amount": "30"}}
	added := x.b.call("POST", inputs, data, foundation.NewID(), 200)
	repeated := x.b.call("POST", inputs, data, foundation.NewID(), 200)
	if added["id"] != repeated["id"] || added["revision"] != repeated["revision"] {
		t.Fatal("a new request key replaced the original hand entry")
	}
	original := assertTrial("8143.00", "13.00")
	x.b.call("POST", inputs, planBody{"entryKey": foundation.NewID(), "target": target, "directive": "OVERRIDE", "value": planBody{"amount": "200"}}, foundation.NewID(), 200)
	updated := assertTrial("8253.00", "23.00")
	x.b.call("POST", inputs+"/"+added["id"].(string)+"/withdrawals", planBody{"expectedRevision": added["revision"]}, foundation.NewID(), 200)
	assertTrial("8220.00", "20.00")
	old := x.b.call("GET", payrollAPI+"/trials/"+original["id"].(string)+"/replay", nil, "", 200)
	if old["gross"] != "8143.00" {
		t.Fatal("replay must use the original rules and amount", old["gross"])
	}
	comp := x.b.call("GET", payrollAPI+"/trials/"+updated["id"].(string)+"/comparison?previousTrialId="+original["id"].(string), nil, "", 200)
	if comp["difference"] != "110.00" {
		t.Fatal("both authorized originals should have their exact gross difference", comp)
	}
}
