//go:build integration

package bootstrap

import "net/http"

// Only the test binary mounts the pending routes before the coordinated cutover.
func RegularTestMux(runtime *Runtime) http.Handler {
	mux := http.NewServeMux()
	api := &API{Runtime: runtime}
	api.statutorySourceRoutes(mux)
	api.statutoryLedgerRoutes(mux)
	api.regularPayrollRoutes(mux)
	return mux
}
