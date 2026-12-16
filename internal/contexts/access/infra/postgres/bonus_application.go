package postgres

import (
	"reflect"
	"slices"
	"strings"

	"chnhcm.local/chnhcm/internal/contexts/access/domain"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
)

// Never admit these actions through the generic object or compound grant matcher.
func bonusApplicationIntent(in access.Intent) bool {
	return in.BonusApplication != nil || in.Kind == "bonus-application" || strings.HasPrefix(in.Action, "bonus.application.")
}

func (g *guard) bonusApplicationDecision(in access.Intent) access.Decision {
	var denied access.Decision
	plans := in.BonusApplication
	if plans == nil || !access.IsBonusApplicationAction(in.Action) || in.EnterpriseID != g.sourceEnterprise ||
		!reflect.DeepEqual(in, access.Intent{Kind: "bonus-application", Action: in.Action, EnterpriseID: in.EnterpriseID,
			BonusApplication: plans, PermissionOnly: true}) {
		return denied
	}
	q, t := plans.Qualification, plans.Target
	if !q.Valid(g.p.InstanceID) || !t.Valid(g.p.InstanceID) || q.EnterpriseID != in.EnterpriseID ||
		t.EnterpriseID != in.EnterpriseID || q.Kind != "compplan" || t.Kind != "compplan" || q.ObjectID != t.ObjectID {
		return denied
	}
	hasDuty := func(action string) bool {
		return slices.ContainsFunc(g.grants, func(grant access.Grant) bool {
			return grant.Action == action && grant.ScopeKind == "enterprise" && grant.ScopeID == in.EnterpriseID &&
				slices.Equal(grant.ReadFields, []string{"amount"}) && len(grant.WriteFields) == 0
		})
	}
	if !hasDuty("bonus.read") || !hasDuty(access.BonusApplicationRead) ||
		in.Action != access.BonusApplicationRead && !hasDuty(in.Action) ||
		in.Action == access.BonusApplicationAccept && !hasDuty("bonus.grant") {
		return denied
	}
	// Use the same historical intersection as PaySourceRead. Re-evaluate only
	// the required fields at commit, not unrelated plan fields in a projection.
	required := func(fact access.PaySourceFact, fields ...string) bool {
		d := g.paySourceDecision(access.Intent{Kind: "pay-source", Action: "compplan.history.read",
			EnterpriseID: in.EnterpriseID, PaySource: &fact})
		return d.Allowed && domain.ContainsAll(d.ReadFields, fields)
	}
	return access.Decision{Allowed: required(q, "scope") && required(t, "components", "amount", "percentage")}
}
