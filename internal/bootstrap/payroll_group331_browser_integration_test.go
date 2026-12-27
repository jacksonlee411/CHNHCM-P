//go:build integration && accesscapacity

package bootstrap_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"chnhcm.local/chnhcm/internal/bootstrap"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// This supplementary desktop lane shares its isolated payroll database
// with the HTTP assertions below. Credentials are never passed in argv.
func (s *sources331) menu(t *testing.T, zoom bool, missing int) {
	s.menuVisit(t, zoom, missing, t.Name())
}
func (s *sources331) menuVisit(t *testing.T, zoom bool, missing int, page string) {
	t.Helper()
	db := s.primary.f
	dist, e := filepath.Abs("../../apps/web/dist")
	must(t, e)
	index := filepath.Join(dist, "index.html")
	_, e = os.Stat(index)
	must(t, e)
	server := httptest.NewUnstartedServer(nil)
	api := &bootstrap.API{Runtime: db.runtime, Origin: "http://" + server.Listener.Addr().String(), InsecureLocal: true}
	handler := api.Handler()
	files := http.FileServer(http.Dir(dist))
	lost := t.Name() == "TestGroupMenu331" && os.Getenv("CHNHCM_GROUP_MENU_LOST") == "1"
	var rosterCommands, starts atomic.Int32
	loseRosterReply := func() bool {
		// Each original command is followed by its receipt-only lookup.
		n := rosterCommands.Add(1)
		return n == 1 || n == 3
	}
	var cutoff string
	withdraw := make(chan chan struct{})
	if page == "TestGroupMenuCut334" {
		cutoff = "/test-" + f.NewID()
	}
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cutoff != "" && r.URL.Path == cutoff && r.Method == "POST" {
			done := make(chan struct{})
			select {
			case withdraw <- done:
			case <-r.Context().Done():
				return
			}
			select {
			case <-done:
				w.WriteHeader(http.StatusNoContent)
			case <-r.Context().Done():
			}
			return
		}
		// Lose the first transport response only after the real transaction
		// succeeds. No request, authorization decision or reply is faked.
		if lost && r.Method == "POST" && ((r.URL.Path == roster328 && loseRosterReply()) || (r.URL.Path == groupTasks331 && starts.Add(1) == 1)) {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, r)
			if rec.Code != 200 {
				t.Errorf("断开前的原办理失败 %d", rec.Code)
			}
			// Send real headers and the beginning of the response before
			// disconnecting. A closed idle connection alone can be retried
			// transparently by a browser without surfacing a fetch failure.
			w.Header().Set("Content-Type", rec.Header().Get("Content-Type"))
			w.Header().Set("Content-Length", fmt.Sprint(rec.Body.Len()))
			w.WriteHeader(rec.Code)
			_, _ = w.Write(rec.Body.Bytes()[:1])
			w.(http.Flusher).Flush()
			t.Log("回复传送中断", r.URL.Path)
			panic(http.ErrAbortHandler)
		}
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/healthz" || r.URL.Path == "/readyz":
			handler.ServeHTTP(w, r)
		case strings.HasPrefix(r.URL.Path, "/assets/"):
			files.ServeHTTP(w, r)
		default:
			http.ServeFile(w, r, index)
		}
	})
	server.Start()
	defer server.Close()
	ctx, cancel := context.WithTimeout(db.ctx, 12*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "../../tests/e2e/payroll-group331.mjs", server.URL)
	data, e := json.Marshal(map[string]any{"login": "statutory331", "password": s.loginPassword, "count": len(s.staff), "missing": missing, "zoom": zoom, "lost": lost, "changes": page == "TestGroupMenu332", "cutoff": cutoff, "seal": page == "TestGroupMenu334" || cutoff != "", "months": page == "TestGroupAdjacentMonths334"})
	must(t, e)
	cmd.Stdin = bytes.NewReader(data)
	var output []byte
	if cutoff == "" {
		output, e = cmd.CombinedOutput()
	} else {
		finished := make(chan error, 1)
		go func() {
			data, e := cmd.CombinedOutput()
			output = data
			finished <- e
		}()
		select {
		case done := <-withdraw:
			s.manager.revoke(s.sideDuty334)
			close(done)
			e = <-finished
		case e = <-finished:
			t.Log(strings.TrimSpace(string(output)))
			t.Fatal("未触发兼岗撤权", e)
		}
	}
	t.Log(strings.TrimSpace(string(output)))
	must(t, e)
	if lost && rosterCommands.Load() != 4 {
		t.Fatal("冻结、取消及原号查回次数不符")
	}
}
func TestGroupMenu331(t *testing.T) {
	n := 100
	if os.Getenv("CHNHCM_GROUP_MENU_SMALL") == "1" {
		n = 3
	}
	if os.Getenv("CHNHCM_GROUP_MENU") != "1" {
		t.Skip("supplementary desktop test, requires make build")
	}
	start := time.Now()
	v := roster331(t, n)
	s := v.setup()
	// Names and personnel numbers need an additional directory duty. The
	// general processing tests exercise the same roster without that duty.
	if n > 10 {
		people := make([]string, n)
		for i, member := range v.staff {
			people[i] = member.sample.person
		}
		v.primary.f.exec(`SELECT access.import_query_grant($1,$2,gen_random_uuid(),'migration','directory.read',
     ARRAY['name','number'],ARRAY[id],NULL,NULL,NULL,NULL,false,NULL,NULL,NULL)
 FROM unnest($3::uuid[]) people(id)`, v.primary.f.instance, v.actor.subject, people)
	} else {
		reader := s.manager.role("directory", "enterprise", s.manager.enterprise)
		for i, member := range v.staff {
			s.manager.grantMatching(reader, member.sample.person, "duty", nil, fmt.Sprintf("合成人员%04d", i+1))
		}

	}
	pending := map[string]string{}
	for i, x := range v.staff {
		if i > 0 {
			x.award("FIRST", "2025-01-01", "20000", nil)
		}
		if i == n-1 && os.Getenv("CHNHCM_GROUP_MENU_GAP") == "1" {
			pending[x.sample.person] = "请从参缴业务核对本期义务和缴付"
		} else {
			s.enroll(x)
		}
		s.opening(x)
		if (i+1)%10 == 0 {
			t.Log("已备齐", i+1, "人", time.Since(start))
		}
	}
	t.Log("本次菜单前置", n, time.Since(start))
	s.menu(t, os.Getenv("CHNHCM_GROUP_MENU_ZOOM") == "1", len(pending))
	v.actor.client.Timeout = 22 * time.Second
	got := v.actor.call("GET", v.path, nil, "", 200)
	revision := got["current"]
	if os.Getenv("CHNHCM_GROUP_MENU_LOST") == "1" {
		versions := got["versions"].([]any)
		if len(versions) != 1 || versions[0].(planBody)["cancelled"] != true || got["canCancel"] == true || got["canStart"] == true {
			t.Fatal("取消查回后批次或权限不符")
		}
		revision = versions[0].(planBody)["revision"]
	}
	v.checkAmounts(t, v.actor, planBody{"revision": revision}, pending)
	if v.primary.f.scalar("SELECT count(*) FROM payroll.group_task") != 1 ||
		v.primary.f.scalar("SELECT count(*) FROM payroll.group_roster") != 1 ||
		v.primary.f.scalar("SELECT count(*) FROM payroll.group_attempt") != n {
		t.Fatal("正常菜单重送多办或少办")
	}
}
