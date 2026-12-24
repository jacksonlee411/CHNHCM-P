//go:build integration && accesscapacity

package bootstrap_test

import (
	"context"
	"math"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"chnhcm.local/chnhcm/internal/bootstrap"
	accessapp "chnhcm.local/chnhcm/internal/contexts/access/application"
	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	ac "chnhcm.local/chnhcm/internal/contexts/access/public"
	geo "chnhcm.local/chnhcm/internal/contexts/organization/application/geoarea"
	orgdb "chnhcm.local/chnhcm/internal/contexts/organization/infra/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type catalogProbe327 struct {
	trace326
	wire, full, projected, locks, tx, saves atomic.Int64
}

func (p *catalogProbe327) TraceQueryStart(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	switch {
	case strings.HasPrefix(q.SQL, "-- name: ReadGrants "):
		p.full.Add(1)
	case strings.HasPrefix(q.SQL, "-- name: ReadCatalogGrants"):
		p.projected.Add(1)
	case strings.HasPrefix(q.SQL, "SET LOCAL jit=off;"):
		p.sql.Add(3)
	case strings.HasPrefix(q.SQL, "begin"):
		p.tx.Add(1)
	case strings.HasPrefix(q.SQL, "savepoint"):
		p.saves.Add(1)
	case strings.Contains(q.SQL, "pg_advisory_xact_"):
		p.locks.Add(1)
	}
	return p.trace326.TraceQueryStart(ctx, c, q)
}

type catalogWrites327 struct {
	geo.Store
	durations []time.Duration
	snapshot  func()
}

func (w *catalogWrites327) WithinGeoAreaWrite(ctx context.Context, c ac.Credentials, fn func(geo.Unit) error) error {
	at := time.Now()
	err := w.Store.WithinGeoAreaWrite(ctx, c, fn)
	w.durations = append(w.durations, time.Since(at))
	// HK commits 1 + 10 + 10 rows and publishes. CN commits
	// 9 + 297*10 more rows by the 3,000-object checkpoint.
	if len(w.durations) == 4 || len(w.durations) == 302 {
		w.snapshot()
	}
	return err
}

// Use D327_OBSERVE=1 for access counts. The default run times the normal
// uninstrumented code on a fresh database, including initial login and logout.
func TestFixedCatalogCapacity327(t *testing.T) {
	h := fresh(t)
	h.runtime.StopDraftCleanupForCapacity()
	observe := os.Getenv("D327_OBSERVE") == "1"
	if observe {
		h.exec("CREATE EXTENSION pg_stat_statements")
	}
	for _, u := range []struct {
		login, pass, profile string
		reader               bool
	}{{"admin", h.password, "registrar", false}, {"reader", h.readPassword, "reader", true}} {
		must(t, bootstrap.Initialize(h.ctx, h.admin, bootstrap.InitInput{Instance: h.instance, EnterpriseCode: "LOCAL", EnterpriseName: "本地验证企业", Start: "2020-01-01", Login: u.login, Password: u.pass, ReadOnly: u.reader, DevelopmentFixture: true, PersonnelProfile: u.profile, PersonalProfileFixture: true, HireIdentityFixture: !u.reader, EmploymentFixture: !u.reader, SensitiveProfileFixture: !u.reader}))
	}
	t.Log("grants, policies", h.scalar("SELECT count(*) FROM access.grant_assignment"), h.scalar("SELECT count(*) FROM access.policy_version"))
	login := ac.LoginInput{Login: "admin", Password: h.password}
	if observe {
		p := new(catalogProbe327)
		cfg := h.runtime.Pool.Config()
		cfg.ConnConfig.Tracer = p
		countExchanges327(cfg.ConnConfig, &p.wire)
		pool, err := pgxpool.NewWithConfig(h.ctx, cfg)
		must(t, err)
		defer pool.Close()
		must(t, pool.Ping(h.ctx))
		s := h.runtime.GeoArea.(geo.Service).Store.(*orgdb.Store)
		s.Pool = pool
		h.runtime.Access.(accessapp.Service).Port.(*accessdb.Store).Pool = pool
		w := &catalogWrites327{Store: s}
		h.runtime.GeoArea = geo.Service{Store: w}
		var mark int
		var flushes int64
		wait := (&payrollCase{t: t, f: h}).observeWaits326()
		defer func() { n, blocked := wait(); t.Log("lock samples, blocked", n, blocked) }()
		w.snapshot = func() {
			stats := pool.Stat()
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			t.Logf("writes=%d full=%d catalog=%d driver=%d sql=%d wire=%d tx=%d saves=%d advisory=%d cpu_us=%d allocated=%d heap=%d conns=%d busy=%d pool_wait=%s", len(w.durations), p.full.Load(), p.projected.Load(), p.calls.Load()-flushes, p.sql.Load()-flushes, p.wire.Load()-flushes, p.tx.Load(), p.saves.Load(), p.locks.Load(), cpu326(), m.TotalAlloc, m.HeapAlloc, stats.TotalConns(), stats.AcquiredConns(), stats.EmptyAcquireWaitTime())
			_, e := pool.Exec(h.ctx, "select pg_stat_force_next_flush()")
			must(t, e)
			flushes++
			var seq, idx int64
			var plan, db float64
			must(t, h.admin.QueryRow(h.ctx, `SELECT SUM(seq_tup_read),SUM(idx_tup_fetch) FROM pg_stat_user_tables WHERE schemaname='access' AND relname IN ('grant_assignment','grant_revision','policy_version')`).Scan(&seq, &idx))
			must(t, h.admin.QueryRow(h.ctx, `SELECT coalesce(sum(total_plan_time),0),coalesce(sum(total_exec_time),0) FROM pg_stat_statements WHERE userid='chnhcm_api'::regrole AND query NOT LIKE '%pg_stat_force_next_flush%'`).Scan(&plan, &db))
			t.Logf("rows=%d seq=%d index=%d planning_ms=%.3f execution_ms=%.3f", h.scalar("SELECT count(*) FROM organization.geoarea"), seq, idx, plan, db)
			values := slices.Clone(w.durations[mark:])
			mark = len(w.durations)
			if n := len(values); n > 0 {
				slices.Sort(values)
				t.Log("write transactions incl publication, n, p50, p95, max", n, values[(n-1)/2], values[int(math.Ceil(.95*float64(n)))-1], values[n-1])
			}
		}
		w.snapshot()
		defer w.snapshot()
	}
	at := time.Now()
	must(t, h.runtime.InitializeCountryCatalog(h.ctx, login))
	t.Log("countries", time.Since(at))
	if observe {
		h.runtime.GeoArea.(geo.Service).Store.(*catalogWrites327).snapshot()
	}
	for round := 0; round < 2; round++ {
		at = time.Now()
		must(t, h.runtime.InitializeGeoAreaCatalog(h.ctx, login))
		t.Log("areas, observed, round, elapsed", observe, round, time.Since(at))
		if observe && round == 0 {
			h.runtime.GeoArea.(geo.Service).Store.(*catalogWrites327).snapshot()
		}
		if h.scalar("SELECT count(*) FROM organization.geoarea") != 3630 || h.scalar("SELECT sum(cardinality(source_refs)) FROM organization.geoarea_history") != 3630 || h.scalar("SELECT count(*) FROM organization.geoarea_package") != 4 {
			t.Fatal("目录、来源或发布数不符")
		}
	}
}
