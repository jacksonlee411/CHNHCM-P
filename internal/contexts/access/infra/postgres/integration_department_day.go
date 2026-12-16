//go:build integration

package postgres

import (
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

// SetIntegrationDepartmentDay aligns one isolated guard with a simulated
// service date. Authorization lifetimes and session clocks remain real.
func SetIntegrationDepartmentDay(g access.Guard, day time.Time) {
	g.(*guard).departmentCalendar = func(time.Time) string { return day.In(foundation.Shanghai).Format(time.DateOnly) }
}
