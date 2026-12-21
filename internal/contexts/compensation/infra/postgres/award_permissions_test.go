package postgres

import (
	"slices"
	"testing"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
)

func TestAwardFormOnlyUsesApplicableAction(t *testing.T) {
	for _, tc := range []struct {
		n      int
		active bool
		wanted []string
	}{{0, true, []string{"first"}}, {1, true, []string{"adjust"}}, {1, false, nil}} {
		var checked []string
		r := access.BasePayRights{MayWrite: func(action string, _ bool, _ ...string) bool {
			checked = append(checked, action)
			return false
		}}
		if got := awardActions(r, tc.n, tc.active); len(got) != 0 || !slices.Equal(checked, tc.wanted) {
			t.Fatalf("got %v for %v, checked %v", got, tc, checked)
		}
	}
}
