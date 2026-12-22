//go:build integration

package postgres

import (
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

// SetIntegrationDepartmentDay pairs a simulated assignment calendar with
// one isolated guard. Grant and session expiration always use database time.
func SetIntegrationDepartmentDay(g access.Guard, day time.Time) {
	g.(*guard).departmentCalendar = func(time.Time) string { return day.In(foundation.Shanghai).Format(time.DateOnly) }
}

// IntegrationDateChecks runs only the retained date and scope checks. This
// isolates midnight from session expiration without renewing a session.
func IntegrationDateChecks(g access.Guard, at time.Time) bool {
	for _, check := range g.(*guard).queryChecks {
		if !check(at) {
			return false
		}
	}
	return true
}
