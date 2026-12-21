package application

import (
	"strings"
	"testing"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
)

func TestGrantExplanationUsesOnlyVisibleConditions(t *testing.T) {
	for _, tc := range []struct {
		g    access.ManagedGrant
		want string
	}{
		{access.ManagedGrant{State: "revoked", Denied: true}, "已撤销"},
		{access.ManagedGrant{State: "expired"}, "从到期时刻起"},
		{access.ManagedGrant{State: "disabled"}, "配置不可用"},
		{access.ManagedGrant{State: "future", Denied: true}, "开始日"},
		{access.ManagedGrant{State: "active", Denied: true}, "此条拒绝生效中"},
		{access.ManagedGrant{State: "active", HRService: &access.HRServiceSelection{}}, "服务归属"},
		{access.ManagedGrant{State: "active", Attribution: &access.PayrollScope{}}, "薪资组"},
		{access.ManagedGrant{State: "active", Purpose: "basepay"}, "办理当天"},
		{access.ManagedGrant{State: "active", Purpose: "employment"}, "逐份核对任职"},
		{access.ManagedGrant{State: "active"}, "具体对象"},
		{access.ManagedGrant{}, "无法确认"},
	} {
		for _, state := range []string{"active", "disabled"} {
			g := tc.g
			g.Subject, g.BoundTarget, g.TargetLabel = "hidden-id", "hidden-post", "hidden-person"
			got := GrantExplanation(state, g)
			if !strings.Contains(got, tc.want) || strings.Contains(got, "hidden") || strings.Contains(got, "账号当前不可用") != (state == "disabled") ||
				strings.Contains(got, "此份许可生效中") != (g.State == "active" && !g.Denied) {
				t.Errorf("%s/%s: %s", state, g.State, got)
			}
		}
	}
}
