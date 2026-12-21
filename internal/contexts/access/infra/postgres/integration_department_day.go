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
