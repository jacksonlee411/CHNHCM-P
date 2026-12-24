//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"testing"

	ac "chnhcm.local/chnhcm/internal/contexts/access/public"
	geo "chnhcm.local/chnhcm/internal/contexts/organization/application/geoarea"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// Inject a fault after the real writes, inside the per-object savepoint.
type areaBatchUnit327 struct {
	geo.Unit
	after func(string) error
}

func (u areaBatchUnit327) Persist(ctx context.Context, w geo.Write) (org.GeoAreaResult, error) {
	r, err := u.Unit.Persist(ctx, w)
	if err == nil {
		err = u.after(r.SubmissionID)
	}
	return r, err
}

type lostAreaCommit327 struct{ geo.Store }

func (s lostAreaCommit327) WithinGeoAreaWrite(ctx context.Context, c ac.Credentials, fn func(geo.Unit) error) error {
	if e := s.Store.WithinGeoAreaWrite(ctx, c, fn); e != nil {
		return e
	}
	return f.Fail(503, "M02_RESULT_PENDING", "模拟数据库已提交但未收到结果")
}

func TestGeoAreaBatch327(t *testing.T) {
	h := fresh(t)
	must(t, h.runtime.InitializeCountryCatalog(h.ctx, ac.LoginInput{Login: "admin", Password: h.password}))
	p, cmds := geoPartial203(t, h)
	c := geoCredentials203(t, h, "admin", h.password)
	service := h.runtime.GeoArea.(geo.Service)
	run := func(store geo.Store, after func(string) error) error {
		s := geo.Service{Store: areaBeforeWrite327{Store: store, wrap: func(u geo.Unit) geo.Unit { return areaBatchUnit327{u, after} }}}
		return s.InitializeCatalog(h.ctx, c, p, cmds)
	}
	check := func(n int) {
		t.Helper()
		if got := h.scalar("SELECT count(*) FROM organization.geoarea"); got != n || h.scalar("SELECT sum(cardinality(source_refs)) FROM organization.geoarea_history") != n || h.scalar("SELECT count(*) FROM organization.geoarea_package") != 0 {
			t.Fatalf("应有 %d 条未发布记录及来源，实际 %d 条", n, got)
		}
	}
	expect := func(err error, code string) {
		t.Helper()
		var fault *f.Fault
		if !errors.As(err, &fault) || fault.Code != code {
			t.Fatalf("预期 %s，实得 %v", code, err)
		}
	}
	count := 0
	stopped := errors.New("模拟第八条存储中断")
	err := run(service.Store, func(string) error {
		count++
		if count == 8 {
			return stopped
		}
		return nil
	})
	if !errors.Is(err, stopped) || count != 8 {
		t.Fatal("中断错误", count, err)
	}
	check(1)
	var ids []string
	expect(run(lostAreaCommit327{service.Store}, func(id string) error { ids = append(ids, id); return nil }), "M02_RESULT_PENDING")
	if len(ids) != 10 {
		t.Fatal("提交结果不明的批次条数", len(ids))
	}
	check(11)
	for _, id := range ids {
		row, e := service.Resolve(h.ctx, c, id)
		must(t, e)
		if row.Outcome != "accepted" || row.GeoAreaID != nil || row.SourceVersion != nil {
			t.Fatal("提交结果或未发布保护错误")
		}
	}
	// The next run must skip all eleven accepted records. Preserve the
	// three successes and the fourth terminal, including on replay.
	var batch []string
	for range 2 {
		expect(run(service.Store, func(id string) error {
			batch = append(batch, id)
			if len(batch) == 4 {
				return f.Fail(409, "M02_CODE_CONFLICT", "模拟业务拒绝")
			}
			return nil
		}), "M02_CODE_CONFLICT")
		if len(batch) != 4 {
			t.Fatal("拒绝后又尝试保存", len(batch))
		}
		check(14)
		row, e := service.Resolve(h.ctx, c, batch[3])
		must(t, e)
		if row.Outcome != "rejected" || row.ErrorCode == nil || *row.ErrorCode != "M02_CODE_CONFLICT" || row.GeoAreaID != nil || row.SourceVersion != nil {
			t.Fatal("未保留拒绝或暴露未发布资料")
		}
	}
}
