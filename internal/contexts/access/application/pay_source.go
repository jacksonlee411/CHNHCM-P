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

func validPaySourceRole(role, scope, fields access.Definition) bool {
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
