package application

import (
	"slices"
	"strings"

	"chnhcm.local/chnhcm/internal/contexts/access/domain"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
)

var paySourceDuties = []struct {
	kind, name, menu string
	fields           []string
}{
	{"compplan", "薪酬计划", "设置 → 薪酬配置 → 薪酬计划", strings.Fields("code name description scope components amount rates percentage effectiveDate reason status operator")},
	{"graderate", "职级薪标", "设置 → 薪酬配置 → 职级薪酬标准", strings.Fields("gradeId currency frequency unit precision form amount minimum guidance maximum effectiveDate reason status operator")},
	{"grade", "职级", "设置 → 职务配置 → 职级", strings.Fields("code name effectiveDate operationType operationReason description status")},
}

var planSetupFields = strings.Fields("code name effectiveDate scope components rates")
var rateReferenceFields = strings.Fields("gradeId currency frequency unit precision")

func validPaySourceRole(role, scope, fields access.Definition) bool {
	if scope.TargetKind == "enterprise" && len(role.Actions) == 1 {
		switch role.Actions[0] {
		case "compplan.read":
			return len(fields.Write) == 0 && len(fields.Read) > 0 &&
				domain.ContainsAll(append(slices.Clone(planSetupFields), "status"), fields.Read)
		case "compplan.create":
			return len(fields.Write) > 0 && domain.ContainsAll(planSetupFields, fields.Write) &&
				domain.ContainsAll(planSetupFields, fields.Read)
		case "compplan.correct":
			return slices.Equal(fields.Write, []string{"scope"}) && domain.ContainsAll([]string{"scope"}, fields.Read)
		case "grade.read":
			return len(fields.Write) == 0 && slices.Contains(fields.Read, "name") &&
				domain.ContainsAll([]string{"name", "code"}, fields.Read)
		case "graderate.reference":
			return len(fields.Write) == 0 && sameFieldSet(rateReferenceFields, fields.Read)
		}
	}
	for _, duty := range paySourceDuties {
		if scope.TargetKind == duty.kind {
			return len(role.Actions) > 0 && len(fields.Read) > 0 && len(fields.Write) == 0 &&
				domain.ContainsAll([]string{duty.kind + ".read", duty.kind + ".history.read"}, role.Actions) &&
				domain.ContainsAll(duty.fields, fields.Read)
		}
	}
	return false
}

func paySourceActions(actions []string) bool {
	return slices.ContainsFunc(actions, func(action string) bool {
		kind, _, _ := strings.Cut(action, ".")
		return access.IsPaySourceKind(kind)
	})
}
