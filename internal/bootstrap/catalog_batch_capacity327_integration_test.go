//go:build integration && accesscapacity

package bootstrap_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	ac "chnhcm.local/chnhcm/internal/contexts/access/public"
	geo "chnhcm.local/chnhcm/internal/contexts/organization/application/geoarea"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// The two remaining batches of HK must each retain their own guard.
// Log out during the first one. Use a fresh session for the last one
// and revoke the actual creator grant before publication can begin.
func TestCatalogBatchAccess327(t *testing.T) {
	m := managed(t)
	h := m.fixture
	h.runtime.StopDraftCleanupForCapacity()
	must(t, h.runtime.InitializeCountryCatalog(h.ctx, ac.LoginInput{Login: "admin", Password: h.password}))
	p, cmds := geoPartial203(t, h)
	svc := h.runtime.GeoArea.(geo.Service)
	var subject, grant string
	must(t, h.admin.QueryRow(h.ctx, `SELECT p.principal_id::text,g.grant_id::text FROM access.principal p JOIN access.subject_grant g USING(instance_id,principal_id)
 WHERE p.instance_id=$1 AND p.login='admin' AND g.action='geoarea.create'`, h.instance).Scan(&subject, &grant))
	check := func(n int) {
		t.Helper()
		if h.scalar("SELECT count(*) FROM organization.geoarea") != n || h.scalar("SELECT sum(cardinality(source_refs)) FROM organization.geoarea_history") != n || h.scalar("SELECT count(*) FROM organization.geoarea_package") != 0 {
			t.Fatal("应当未发布且保留此前提交", n)
		}
	}
	c := geoCredentials203(t, h, "admin", h.password)
	ctx, cancel := context.WithCancel(h.ctx)
	defer cancel()
	n := 0
	interrupted := geo.Service{Store: areaBeforeWrite327{Store: svc.Store, wrap: func(u geo.Unit) geo.Unit {
		return areaDelay327{u, func() {
			n++
			if n == 8 {
				cancel()
			}
		}}
	}}}
	if e := interrupted.InitializeCatalog(ctx, c, p, cmds); e == nil || n != 8 {
		t.Fatal("中断没有停止本批", n, e)
	}
	check(1)
	for index, want := range []int{401, 403} {
		c := geoCredentials203(t, h, "admin", h.password)
		change := func() error {
			if want == 401 {
				return h.runtime.Access.Logout(h.ctx, c)
			}
			status, body, e := m.root.response("POST", "/api/v1/access/commands", ac.ManagementCommand{Operation: "grant.revoke", Request: f.NewID(), Instance: h.instance, Subject: subject, ID: grant, Revision: 1}, "")
			if e != nil {
				return e
			}
			if status != 200 {
				return fmt.Errorf("撤权 %d %v", status, body["code"])
			}
			return nil
		}
		type result struct {
			wait time.Duration
			err  error
		}
		finished := make(chan result, 1)
		attempted := 0
		after := func(string) error {
			attempted++
			if attempted != 1 {
				return nil
			}
			start := time.Now()
			go func() { e := change(); finished <- result{time.Since(start), e} }()
			for h.scalar("SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND cardinality(pg_blocking_pids(pid))>0") == 0 {
				select {
				case r := <-finished:
					finished <- r
					return fmt.Errorf("未发生预期的等待 %v", r.err)
				default:
				}
				if time.Since(start) > 3*time.Second {
					return errors.New("未观测到授权变更等锁")
				}
				time.Sleep(time.Millisecond)
			}
			return nil
		}
		probe := geo.Service{Store: areaBeforeWrite327{Store: svc.Store, wrap: func(u geo.Unit) geo.Unit { return areaBatchUnit327{u, after} }}}
		e := probe.InitializeCatalog(h.ctx, c, p, cmds)
		if attempted == 0 {
			t.Fatal("未进入在办批次", e)
		}
		select {
		case r := <-finished:
			must(t, r.err)
			t.Log("装载拒绝状态、授权变更耗时、在办条数", want, r.wait, attempted)
		case <-time.After(12 * time.Second):
			t.Fatal("授权变更没有完成")
		}
		for _, err := range []error{e, svc.InitializeCatalog(h.ctx, c, p, cmds)} {
			var fault *f.Fault
			if !errors.As(err, &fault) || fault.Status != want {
				t.Fatal("下一笔与重送均应拒绝", want, err)
			}
		}
		if attempted != 10 {
			t.Fatal("在办批次条数", attempted)
		}
		check(1 + (index+1)*10)
	}
}
