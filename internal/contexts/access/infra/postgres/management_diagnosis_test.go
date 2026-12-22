package postgres

import (
	"testing"
	"time"

	app "chnhcm.local/chnhcm/internal/contexts/access/application"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestPreviewNamesEveryDelegableField(t *testing.T) {
	labels := map[string]string{}
	for _, k := range append(app.DelegableReadFields(), app.DelegableWriteFields()...) {
		name := previewFieldNames[k]
		if name == "" || name == k || labels[name] != "" && labels[name] != k {
			t.Errorf("字段 %s 的变更提示缺失或无法区分：%s", k, name)
		}
		labels[name] = k
	}
}

func TestPreviewPopulationIdentity(t *testing.T) {
	row := func(children bool, grades ...string) previewRow {
		p := &a.PayScope{PlanMode: "none", Departments: []a.ScopeValue{{ID: "D", Children: children}}}
		for _, id := range grades {
			p.Grades = append(p.Grades, a.ScopeValue{ID: id})
		}
		return previewRow{active: true, grant: a.ManagedGrant{Subject: "S", Source: "duty", Purpose: "employment", PayScope: p}, terms: app.PermissionTerms{TargetKind: "assignment_population", Actions: []string{"employment.read"}}}
	}
	first, second := row(true, "P5", "P6"), row(true, "P6", "P5")
	second.grant.PayScope.Departments[0].Name = "更名后的部门"
	if !coversGrant(second, first) {
		t.Fatal("名称及排列变化不改变同一组部门和职级")
	}
	missing, imported, directed := first, first, first
	missing.grant.PayScope = nil
	imported.grant.Source = "migration"
	directed.terms.TargetKind = "enterprise"
	for _, other := range []previewRow{row(false, "P5", "P6"), row(true), row(true, "P6"), missing, imported, directed} {
		if sameTarget(first, other) || sameTarget(other, first) {
			t.Fatal("不同范围或不明确的对象不能认作相同对象", other)
		}
	}
}

func TestPreviewStableScopeIdentity(t *testing.T) {
	payer, definition, area, unit := f.NewID(), f.NewID(), f.NewID(), f.NewID()
	payroll := func(groups ...string) previewRow {
		scope := &a.PayrollScope{Payer: a.ScopeValue{ID: payer}, Definition: a.ScopeValue{ID: definition}}
		for _, id := range groups {
			scope.Groups = append(scope.Groups, a.ScopeValue{ID: id})
		}
		return previewRow{active: true, grant: a.ManagedGrant{Purpose: "payroll", Attribution: scope}}
	}
	service := func(name, subarea string, children bool) previewRow {
		scope := &a.HRServiceSelection{Area: a.HRServiceUnit{ID: area, Name: name, Revision: f.NewID()}, IncludeSubareas: children}
		if subarea != "" {
			scope.Subarea = &a.HRServiceUnit{ID: subarea, Revision: f.NewID()}
		}
		return previewRow{active: true, grant: a.ManagedGrant{Purpose: "hrservice", HRService: scope}}
	}
	first, second := payroll("甲", "乙"), payroll("乙", "甲")
	second.grant.Attribution.Groups[0].Name = "更名"
	if !coversGrant(first, second) || coversGrant(first, payroll("甲")) {
		t.Fatal("薪资组应比较完整集合")
	}
	second.grant.Attribution.Payer.ID = f.NewID()
	if coversGrant(first, second) {
		t.Fatal("计薪主体不同")
	}
	one := service("西区", unit, false)
	if !coversGrant(one, service("西部", unit, false)) || coversGrant(one, service("西区", f.NewID(), false)) || coversGrant(service("西区", "", true), service("西区", "", false)) {
		t.Fatal("服务区、子区和含下属标记须一致，更名不改变同一范围")
	}
}

func TestPreviewCombinedBusinessScopes(t *testing.T) {
	person, employer, dept, account := f.NewID(), f.NewID(), f.NewID(), f.NewID()
	row := func(kind, id string) previewRow {
		return previewRow{active: true, grant: a.ManagedGrant{Subject: "subject"}, scope: a.Definition{TargetKind: kind, TargetID: id}, terms: app.PermissionTerms{TargetKind: kind, TargetID: id}}
	}
	for _, kind := range []string{a.AdditionalJobScope, a.DirectHireScope} {
		grant := func(p, e, d string) previewRow {
			r := row(kind, f.NewID())
			r.scope.HirePersonID, r.scope.HireEmployerID, r.scope.HireDepartmentID = p, e, d
			return r
		}
		one := grant(person, employer, dept)
		if !coversGrant(one, grant(person, employer, dept)) {
			t.Fatal(kind, "独立发布的同一人员、单位和部门须能接替")
		}
		for _, other := range []previewRow{grant(f.NewID(), employer, dept), grant(person, f.NewID(), dept), grant(person, employer, f.NewID()), grant("", employer, dept)} {
			if sameTarget(one, other) {
				t.Fatal(kind, "三项中有一项缺失或不同")
			}
		}
	}
	for _, kind := range []string{"tax_withholding", "contribution_account"} {
		grant := func(id, p string) previewRow {
			r := row(kind, id)
			r.scope.StatutoryPersonID = a.OptionalText(p)
			return r
		}
		one := grant(account, person)
		all := row(kind+"_all", account)
		broken := grant(account, "")
		if !coversGrant(one, grant(account, person)) || !coversGrant(all, all) || sameTarget(broken, broken) {
			t.Fatal(kind, "须区分指定人员、全体和缺件")
		}
		for _, other := range []previewRow{grant(account, f.NewID()), grant(f.NewID(), person), broken, all} {
			if sameTarget(one, other) {
				t.Fatal(kind, "不同人员、账户或适用方式不得作为同范围许可")
			}
		}
	}
}

func TestDepartmentCandidateManagementDay326(t *testing.T) {
	// Ordinary employment queries need no pinned configuration ID, but the
	// selected department and assignment still belong to a management day.
	midnight := time.Date(2027, time.May, 1, 0, 0, 0, 0, f.Shanghai)
	role := a.Definition{ID: "current", DefinitionID: "role", Scope: "scope", EffectiveOn: "2027-01-01", Actions: []string{"employment.read", "employment.directory"}}
	for _, op := range []string{"assign", "delegate"} {
		m := manager{root: true, today: "2027-04-30", schedules: map[string][]a.Definition{"role": {role}}, versions: map[definitionKey]a.Definition{{"scope", "scope"}: {TargetKind: "department", TargetID: f.NewID()}}}
		if _, err := m.issueRole(op, "owner", "role", "", "", ""); err != nil {
			t.Fatal(err)
		}
		if !m.selectionCurrent(midnight.Add(-time.Nanosecond)) || m.selectionCurrent(midnight) {
			t.Fatal("跨管理日仍采用昨日部门任职", op)
		}
	}
}
