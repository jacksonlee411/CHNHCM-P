//go:build integration

package bootstrap

import (
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
	"net/http"
)

// Only the test binary mounts the pending routes before the coordinated cutover.
func RegularTestMux(runtime *Runtime) http.Handler {
	mux := http.NewServeMux()
	api := &API{Runtime: runtime}
	api.statutorySourceRoutes(mux)
	api.statutoryLedgerRoutes(mux)
	api.regularPayrollRoutes(mux)
	return mux
}

// Exercise the catalogue navigation checks without replacing the catalogue's
// own visibility requirement or registering production handlers.
func RegularEntryForTest(ctx context.Context, rt *Runtime, cred f.Credentials, domain string) (map[string]bool, error) {
	if domain != "payroll" {
		return rt.statutoryWorkspace(ctx, cred, domain)
	}
	caps, e := rt.regular.payroll.RegularWorkspaceEntry(ctx, cred)
	if e != nil {
		return nil, e
	}
	v := map[string]bool{}
	for k, c := range caps {
		v[k] = c.Allowed
	}
	return v, nil
}
