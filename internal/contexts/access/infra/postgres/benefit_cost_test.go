package postgres

import (
	"slices"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestBenefitCostSameAssignmentAndCurrentFields(t *testing.T) {
	ctx := t.Context()
	target := a.PayrollOriginTarget{InstanceID: foundation.NewID(), EnterpriseID: foundation.NewID(),
		AssignmentID: foundation.NewID(), AssignmentRevision: foundation.NewID(), PersonID: foundation.NewID(), Month: "2027-04", Kind: "deduction"}
	current := a.PayrollOriginFact{Target: target, RecordID: foundation.NewID(), Revision: foundation.NewID(),
		EnrollmentID: foundation.NewID(), EnrollmentRevision: foundation.NewID(), BusinessAt: "2027-04-20", Purpose: a.PersonalDeduction}
	first, withdrawn := current, current
	first.Revision, withdrawn.PreviouslyWithdrawn = "", true
	p := []string{"deductionAmount"}
	u := []string{"employerAmount"}
	both := []string{"deductionAmount", "employerAmount"}
	read := func(fields []string) a.Grant {
		return a.Grant{ScopeKind: a.PayrollSourceScope, ScopeID: target.AssignmentID, Action: a.DeductionRead, ReadFields: fields}
	}
	write := func(action string, fields []string) a.Grant {
		return a.Grant{ScopeKind: a.PayrollSourceScope, ScopeID: target.AssignmentID, Action: action, WriteFields: fields}
	}
	guardFor := func(grants ...a.Grant) *guard {
		return &guard{p: a.Principal{InstanceID: target.InstanceID}, sourceEnterprise: target.EnterpriseID, grants: grants}
	}
	confirm := write(a.DeductionConfirm, both)
	correct := write(a.DeductionCorrect, both)
	withdraw := write(a.DeductionWithdraw, nil)
	other := correct
	other.ScopeID = foundation.NewID()
	enterprise := confirm
	enterprise.ScopeKind, enterprise.ScopeID = "enterprise", target.EnterpriseID
	for _, tc := range []struct {
		name           string
		fact           a.PayrollOriginFact
		action         string
		fields         []string
		grants         []a.Grant
		entry, allowed bool
	}{
		{"first", first, confirm.Action, both, []a.Grant{read(both), confirm}, true, true},
		{"same enterprise", first, confirm.Action, both, []a.Grant{read(both), enterprise}, true, true},
		{"personal only cannot confirm", first, confirm.Action, p, []a.Grant{read(both), confirm}, false, false},
		{"confirm after withdrawal", withdrawn, confirm.Action, both, []a.Grant{read(both), confirm}, true, true},
		{"ordinary predecessor is not withdrawn", current, confirm.Action, both, []a.Grant{read(both), confirm}, true, false},
		{"employer read revoked", current, correct.Action, both, []a.Grant{read(p), correct}, false, false},
		{"employer write revoked", current, correct.Action, both, []a.Grant{read(both), write(correct.Action, p)}, false, false},
		{"two partial writes", current, correct.Action, both, []a.Grant{read(both), write(correct.Action, p), write(correct.Action, u)}, false, false},
		{"other post cannot contribute", current, correct.Action, both, []a.Grant{read(both), write(correct.Action, p), other}, false, false},
		{"employer only cannot correct", current, correct.Action, u, []a.Grant{read(both), correct}, false, false},
		{"both in either order", current, correct.Action, []string{"employerAmount", "deductionAmount"}, []a.Grant{read(both), correct}, true, true},
		{"personal only correction", current, correct.Action, p, []a.Grant{read(p), write(correct.Action, p)}, true, true},
		{"cannot correct a withdrawal", withdrawn, correct.Action, both, []a.Grant{read(both), correct}, true, false},
		{"withdraw without amounts", current, withdraw.Action, nil, []a.Grant{read(p), withdraw}, true, true},
		{"cannot withdraw twice", withdrawn, withdraw.Action, nil, []a.Grant{read(p), withdraw}, true, false},
		{"withdraw is not a correction", current, withdraw.Action, p, []a.Grant{read(both), withdraw}, false, false},
		{"no personal read", current, withdraw.Action, nil, []a.Grant{withdraw}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := guardFor(tc.grants...)
			entry, err := a.BenefitCostCommandEntry(ctx, g, tc.action, target, tc.fields)
			if err != nil || entry != tc.entry {
				t.Fatalf("entry=%v, expected %v, err=%v", entry, tc.entry, err)
			}
			d, err := a.PayrollOriginAccess(ctx, g, tc.action, tc.fact, tc.fields)
			if err != nil || d.Allowed != tc.allowed || len(d.ReadFields) != 0 ||
				d.Allowed && !slices.Equal(d.WriteFields, tc.fields) || !d.Allowed && len(d.WriteFields) != 0 {
				t.Fatalf("actual decision=%+v, expected allowed=%v, err=%v", d, tc.allowed, err)
			}
		})
	}

	for _, tc := range []struct {
		name                 string
		read                 func(*guard) (a.Decision, error)
		want                 []string
		keepPersonal, reject bool
	}{
		{"payroll", func(g *guard) (a.Decision, error) { return a.PayrollDeductionAccess(ctx, g, current) }, p, true, false},
		{"payroll loses personal", func(g *guard) (a.Decision, error) { return a.PayrollDeductionAccess(ctx, g, current) }, p, false, true},
		{"personal GET with audit", func(g *guard) (a.Decision, error) {
			return a.PayrollOriginAccess(ctx, g, a.DeductionRead, current, nil)
		}, []string{"deductionAmount", "sourceAudit"}, true, true},
		{"operator with audit", func(g *guard) (a.Decision, error) { return a.BenefitCostRead(ctx, g, current) }, []string{"deductionAmount", "employerAmount", "sourceAudit"}, true, true},
	} {
		t.Run("temporary audit expires during "+tc.name, func(t *testing.T) {
			g := guardFor()
			start := time.Now()
			end := start.Add(time.Hour)
			g.windows = []timedGrant{{permission: read([]string{"deductionAmount", "employerAmount", "sourceAudit"}), until: end}}
			if tc.keepPersonal {
				g.windows = append(g.windows, timedGrant{permission: read(p)})
			}
			g.selectAt(start)
			d, err := tc.read(g)
			if err != nil || !d.Allowed || !slices.Equal(d.ReadFields, tc.want) {
				t.Fatalf("before expiry: %+v %v", d, err)
			}
			g.selectAt(end)
			g.changedWindow = true
			if err := g.ValidateUse(); (err != nil) != tc.reject {
				t.Fatalf("expected commit rejection=%v, got %v", tc.reject, err)
			}
			// Inspect the new projection in a fresh request. Reusing a failed
			// transaction must never make its previous result deliverable again.
			windows := g.windows
			g = guardFor()
			g.windows = windows
			g.selectAt(end)
			d, err = tc.read(g)
			if err != nil || d.Allowed != tc.keepPersonal || tc.keepPersonal && !slices.Equal(d.ReadFields, p) {
				t.Fatalf("after expiry: %+v %v", d, err)
			}
		})
	}
	for _, kind := range []string{"operator", "personal source", "correct personal", "correct both", "replay both", "replay personal", "withdraw"} {
		t.Run("unit read expires during "+kind, func(t *testing.T) {
			g := guardFor()
			start := time.Now()
			end := start.Add(time.Hour)
			g.windows = []timedGrant{{permission: read(p)}, {permission: read(both), until: end}, {permission: correct}, {permission: withdraw}}
			g.selectAt(start)
			var d a.Decision
			var err error
			switch kind {
			case "operator":
				d, err = a.BenefitCostRead(ctx, g, current)
				if !slices.Equal(d.ReadFields, both) {
					t.Fatal("operator must see both fields before expiry", d)
				}
			case "personal source":
				d, err = a.PayrollOriginAccess(ctx, g, a.DeductionRead, current, nil)
				if !slices.Equal(d.ReadFields, p) {
					t.Fatal("personal source or payroll requested employer data", d)
				}
			case "correct personal", "withdraw", "replay personal":
				if kind == "replay personal" {
					d.Allowed, err = a.BenefitCostCommandEntry(ctx, g, correct.Action, target, p)
				} else if kind == "withdraw" {
					d, err = a.PayrollOriginAccess(ctx, g, withdraw.Action, current, nil)
				} else {
					d, err = a.PayrollOriginAccess(ctx, g, correct.Action, current, p)
				}
				if err != nil || !d.Allowed {
					t.Fatalf("before expiry: %+v %v", d, err)
				}
				d, err = a.PayrollOriginAccess(ctx, g, a.DeductionRead, current, nil)
				if !slices.Equal(d.ReadFields, p) {
					t.Fatal("unexpected employer data in personal response", d)
				}
			case "correct both":
				d, err = a.PayrollOriginAccess(ctx, g, correct.Action, current, both)
			case "replay both":
				d.Allowed, err = a.BenefitCostCommandEntry(ctx, g, correct.Action, target, both)
			}
			if err != nil || !d.Allowed {
				t.Fatalf("before expiry: %+v %v", d, err)
			}
			g.selectAt(end)
			g.changedWindow = true
			reject := kind == "operator" || kind == "correct both" || kind == "replay both"
			if err := g.ValidateUse(); (err != nil) != reject {
				t.Fatalf("expected commit rejection=%v, got %v", reject, err)
			}
		})
	}
}

func TestPinnedSourceIssueRequiresCurrentDay(t *testing.T) {
	midnight := time.Date(2027, 5, 1, 0, 0, 0, 0, foundation.Shanghai).UTC()
	before := midnight.Add(-time.Nanosecond)
	for _, tc := range []struct{ kind, action, future string }{
		{"enterprise", a.DeductionRead, a.DeductionRead},
		{a.PayrollSourceScope, a.DeductionRead, a.DeductionRead},
		{a.PayrollSourceScope, a.AttendanceRead, a.DeductionRead},
		{a.PayrollSourceScope, a.AbsenceRead, a.DeductionRead},
		{a.BenefitEnrollmentScope, a.BenefitEnrollmentRead, a.BenefitEnrollmentRead},
		{"compplan", "compplan.read", "compplan.history.read"},
		{"graderate", "graderate.read", "graderate.history.read"},
		{"grade", "grade.read", "grade.history.read"},
	} {
		for _, right := range []string{"assign", "delegate"} {
			t.Run(tc.kind+"/"+tc.action+"/"+right, func(t *testing.T) {
				current := a.Definition{ID: "today", DefinitionID: "role", EffectiveOn: "2027-04-01", Scope: "scope", Fields: "personal", Actions: []string{tc.action}}
				next := current
				next.Actions = []string{tc.future}
				next.EffectiveOn, next.ID, next.Fields = "2027-05-01", "tomorrow", "expanded"
				m := manager{root: true, today: "2027-04-30", versions: map[definitionKey]a.Definition{
					{"scope", "scope"}: {TargetKind: tc.kind, TargetID: foundation.NewID()},
				}, schedules: map[string][]a.Definition{"role": {current, next}}}
				role, err := m.issueRole(right, "owner", "role", "", "", current.ID)
				if err != nil || role.ID != current.ID {
					t.Fatalf("today's selection: %+v %v", role, err)
				}
				var from *time.Time
				if right == "assign" {
					from = &midnight
				}
				if err = m.checkPaySourceSchedule(role, from, nil); err != nil {
					t.Fatal(err)
				}
				if !m.selectionCurrent(before) || m.selectionCurrent(midnight) {
					t.Fatal("save crossed the selected configuration's day")
				}
				m.today = next.EffectiveOn
				if _, err = m.issueRole(right, "owner", "role", "", "", current.ID); err == nil {
					t.Fatal("stale configuration accepted")
				}
				if _, err = m.issueRole(right, "owner", "role", "", "", next.ID); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}
