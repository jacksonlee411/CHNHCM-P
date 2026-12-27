//go:build integration && accesscapacity

package bootstrap_test

import (
	"bytes"
	"chnhcm.local/chnhcm/internal/bootstrap"
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A second, independent manager operates the regular browser. The two
// rendezvous points only control timing. All authorization is real.
func (s *sources331) revokeMenu334(t *testing.T, start, release, finish func()) {
	db := s.primary.f
	dist, e := filepath.Abs("../../apps/web/dist")
	must(t, e)
	server := httptest.NewUnstartedServer(nil)
	api := &bootstrap.API{Runtime: db.runtime, Origin: "http://" + server.Listener.Addr().String(), InsecureLocal: true}
	handler := api.Handler()
	files := http.FileServer(http.Dir(dist))
	cutoff := "/test-" + f.NewID()
	meet := make(chan chan struct{})
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST" && r.URL.Path == cutoff:
			wait := make(chan struct{})
			select {
			case meet <- wait:
			case <-r.Context().Done():
				return
			}
			select {
			case <-wait:
				w.WriteHeader(http.StatusNoContent)
			case <-r.Context().Done():
			}
		case strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/healthz" || r.URL.Path == "/readyz":
			handler.ServeHTTP(w, r)
		case strings.HasPrefix(r.URL.Path, "/assets/"):
			files.ServeHTTP(w, r)
		default:
			http.ServeFile(w, r, filepath.Join(dist, "index.html"))
		}
	})
	server.Start()
	defer server.Close()
	ctx, cancel := context.WithTimeout(db.ctx, 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "../../tests/e2e/payroll-group334-revoke.mjs", server.URL)
	data, e := json.Marshal(map[string]any{"password": s.management.password, "cutoff": cutoff})
	must(t, e)
	cmd.Stdin = bytes.NewReader(data)
	finished := make(chan error, 1)
	var output []byte
	go func() { out, e := cmd.CombinedOutput(); output = out; finished <- e }()
	for i, step := range []func(){start, finish} {
		select {
		case done := <-meet:
			step()
			close(done)
			if i == 0 {
				release()
			}
		case e = <-finished:
			t.Log(strings.TrimSpace(string(output)))
			t.Fatal("授权菜单未到达指定步骤", i, e)
		}
	}
	e = <-finished
	t.Log(strings.TrimSpace(string(output)))
	must(t, e)
}
