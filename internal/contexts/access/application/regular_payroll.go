package application

import (
	"reflect"
	"slices"
	"strings"

	"chnhcm.local/chnhcm/internal/contexts/access/domain"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

type regularDuty struct{ action, label, scope, read, write string }

var regularDuties = []regularDuty{
	{"tax.setup.read", "查看扣缴配置", "tax_principal", "taxSetup", ""},
	{"tax.setup", "维护扣缴配置", "tax_principal", "", "taxSetup"},
	{"tax.read", "查看个人扣缴账", "tax_withholding", "taxBasis", ""},
	{"tax.identity", "登记扣缴身份", "tax_withholding", "", "taxBasis"},
	{"tax.opening", "登记扣缴期初", "tax_withholding", "", "taxOpening"},
	{"tax.correct", "更正扣缴资料", "tax_withholding", "", "taxBasis taxOpening"},
	{"tax.evaluate", "评估应扣税款", "tax_withholding", "", ""},
	{"tax.recognize", "确认所得", "tax_withholding", "", ""},
	{"contribution.setup.read", "查看参缴配置", "contribution_principal", "contributionSetup", ""},
	{"contribution.setup", "维护参缴配置", "contribution_principal", "", "contributionSetup"},
	{"contribution.read", "查看个人参缴账", "contribution_account", "contributionBasis contributionEmployerAmount", ""},
	{"contribution.enroll", "办理参缴登记", "contribution_account", "", "contributionBasis"},
	{"contribution.determine", "核定参缴义务", "contribution_account", "", ""},
	{"contribution.reassess", "重新核定参缴义务", "contribution_account", "", ""},
	{"payroll.reverse", "反向处理工资", "payroll_attribution", "amount", ""},
	{"payroll.accumulator.read", "查看工资累计", "payroll_attribution", "amount", ""},
	{"payroll.accumulator.configure", "维护工资累计配置", "payroll_attribution", "amount", ""},
	{"payroll.accumulator.opening", "登记工资累计期初", "payroll_attribution", "amount", ""},
	{"payroll.accumulator.correct", "更正工资累计", "payroll_attribution", "amount", ""},
}

func dutyFor(action string) regularDuty {
	for _, d := range regularDuties {
		if d.action == action {
			return d
		}
	}
	return regularDuty{}
}

func IsRegularDuty(action string) bool { return dutyFor(action).scope != "" }
func IsStatutoryAction(action string) bool {
	d := dutyFor(action)
	return d.scope != "" && d.scope != "payroll_attribution"
}
func IsGroupDuty(action string) bool { return dutyFor(action).scope == "payroll_attribution" }

func StatutoryBase(kind string) string {
	switch kind {
	case "tax_principal", "contribution_principal", "tax_withholding", "tax_withholding_all", "contribution_account", "contribution_account_all":
		return strings.TrimSuffix(kind, "_all")
	}
	return ""
}
func StatutoryScope(kind string) bool { return StatutoryBase(kind) != "" }
func StatutoryPerson(kind string) bool {
	return kind == "tax_withholding" || kind == "contribution_account"
}

func statutoryField(f string) bool {
	switch f {
	case "taxSetup", "taxBasis", "taxOpening", "contributionSetup", "contributionBasis", "contributionEmployerAmount":
		return true
	}
	return false
}
func withStatutoryFields(v []string, write bool) []string {
	for _, d := range regularDuties {
		fields := d.read
		if write {
			fields = d.write
		}
		for _, f := range strings.Fields(fields) {
			if statutoryField(f) && !slices.Contains(v, f) {
				v = append(v, f)
			}
		}
	}
	return v
}

func (d regularDuty) valid(kind string, read, write []string) bool {
	if d.scope == "" || (kind != d.scope && StatutoryBase(kind) != d.scope) {
		return false
	}
	if d.action == "contribution.read" && slices.Equal(read, []string{"contributionBasis"}) {
		return len(write) == 0
	}
	if d.action == "tax.correct" && len(write) == 1 {
		return len(read) == 0 && slices.Contains(strings.Fields(d.write), write[0])
	}
	return sameFieldSet(strings.Fields(d.read), read) && sameFieldSet(strings.Fields(d.write), write)
}

func StatutoryIntent(in access.Intent) bool {
	return in.Statutory != nil || IsStatutoryAction(in.Action) || in.Kind == "statutory" || in.Kind == "statutory-entry"
}

// ValidStatutoryGrant checks the effective projection after the store has
// matched the original grant to its immutable scope and role.
func ValidStatutoryGrant(g access.Grant) bool {
	d := dutyFor(g.Action)
	if !IsStatutoryAction(g.Action) || g.Attribution != nil || g.HRService != nil ||
		!foundation.ValidID(g.ScopeID) || !foundation.ValidID(g.StatutoryTargetID) ||
		!d.valid(g.ScopeKind, g.ReadFields, g.WriteFields) {
		return false
	}
	if StatutoryPerson(g.ScopeKind) {
		return foundation.ValidID(g.StatutoryPersonID)
	}
	return g.StatutoryPersonID == ""
}

// CoversStatutoryGrant keeps the original projection as the upper bound.
// ScopeID identifies a definition revision, not a person or a real account.
func CoversStatutoryGrant(live, used access.Grant) bool {
	return live.Action == used.Action && live.StatutoryTargetID == used.StatutoryTargetID &&
		(live.StatutoryPersonID == "" || live.StatutoryPersonID == used.StatutoryPersonID) &&
		ValidStatutoryGrant(used) && ValidStatutoryGrant(live) &&
		domain.ContainsAll(live.ReadFields, used.ReadFields) && domain.ContainsAll(live.WriteFields, used.WriteFields)
}

// Each personal action must be covered by one complete grant. Never join a
// target from one scope to a person or a changed field from another.
func DecideStatutory(grants []access.Grant, instance, enterprise string, in access.Intent) access.Decision {
	var denied access.Decision
	d := dutyFor(in.Action)
	if !IsStatutoryAction(in.Action) || !foundation.ValidID(instance) || !foundation.ValidID(enterprise) || in.EnterpriseID != enterprise {
		return denied
	}
	bare := access.Intent{Action: in.Action, Kind: in.Kind, EnterpriseID: enterprise, Statutory: in.Statutory, Fields: in.Fields}
	if !reflect.DeepEqual(in, bare) {
		return denied
	}
	f := in.Statutory
	entry := in.Kind == "statutory-entry"
	if entry {
		if f != nil || d.read == "" || len(in.Fields) != 0 {
			return denied
		}
	} else if in.Kind != "statutory" || f == nil || !f.Valid(instance) || f.EnterpriseID != enterprise || f.ScopeKind != d.scope ||
		!d.valid(d.scope, strings.Fields(d.read), in.Fields) {
		return denied
	}
	var result access.Decision
	for _, g := range grants {
		if g.Action != in.Action || !ValidStatutoryGrant(g) {
			continue
		}
		if entry {
			return access.Decision{Allowed: true}
		}
		if g.StatutoryTargetID != f.ScopeID || g.StatutoryPersonID != "" && g.StatutoryPersonID != f.PersonID || !domain.ContainsAll(g.WriteFields, in.Fields) {
			continue
		}
		if !result.Allowed || len(result.ReadFields) < len(g.ReadFields) {
			result = access.Decision{Allowed: true, ReadFields: slices.Clone(g.ReadFields), WriteFields: slices.Clone(in.Fields)}
		}
	}
	return result
}
