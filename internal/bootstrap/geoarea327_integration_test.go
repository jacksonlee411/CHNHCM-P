//go:build integration

package bootstrap_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"chnhcm.local/chnhcm/internal/bootstrap"
	ac "chnhcm.local/chnhcm/internal/contexts/access/public"
	geo "chnhcm.local/chnhcm/internal/contexts/organization/application/geoarea"
	orgdb "chnhcm.local/chnhcm/internal/contexts/organization/infra/postgres"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

type areaTracer327 struct {
	loads, full atomic.Int64
	query       atomic.Pointer[pgx.TraceQueryStartData]
}

func (t *areaTracer327) TraceQueryStart(c context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	if strings.HasPrefix(d.SQL, "-- name: ReadGrants ") {
		t.full.Add(1)
	}
	if strings.HasPrefix(d.SQL, "-- name: ReadCatalogGrants") {
		t.loads.Add(1)
		d.Args = append([]any(nil), d.Args...)
		t.query.Store(&d)
	}
	return c
}
func (*areaTracer327) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

type areaBeforeWrite327 struct {
	geo.Store
	before func()
	wrap   func(geo.Unit) geo.Unit
}

func (s areaBeforeWrite327) WithinGeoAreaWrite(ctx context.Context, c ac.Credentials, fn func(geo.Unit) error) error {
	if s.before != nil {
		s.before()
	}
	return s.Store.WithinGeoAreaWrite(ctx, c, func(u geo.Unit) error {
		if s.wrap != nil {
			u = s.wrap(u)
		}
		return fn(u)
	})
}

type areaBad327 struct {
	geo.Unit
	err error
}

func (u areaBad327) FindResult(ctx context.Context, id string) (*geo.Saved, error) {
	v, e := u.Unit.FindResult(ctx, id)
	if e == nil && v != nil {
		v.DecodeError = u.err
	}
	return v, e
}

type areaDelay327 struct {
	geo.Unit
	after func()
}

func (u areaDelay327) Persist(ctx context.Context, w geo.Write) (org.GeoAreaResult, error) {
	v, e := u.Unit.Persist(ctx, w)
	if e == nil {
		u.after()
	}
	return v, e
}

func TestGeoAreaAuthorization327(t *testing.T) {
	for _, skew := range []bool{false, true} {
		t.Run(fmt.Sprintf("extra=%t", skew), func(t *testing.T) {
			h := fresh(t)
			must(t, h.runtime.InitializeCountryCatalog(h.ctx, ac.LoginInput{Login: "admin", Password: h.password}))
			p, cmds := geoPartial203(t, h)
			who := h.login("admin", h.password).subject
			trace := new(areaTracer327)
			r, err := bootstrap.OpenForDiagnostics(h.ctx, h.runtime.Pool.Config().ConnString(), h.instance, trace)
			must(t, err)
			defer r.Close()
			svc := r.GeoArea.(geo.Service)
			c := geoCredentials203(t, h, "admin", h.password)
			protected := func() {
				if h.scalar("SELECT count(*) FROM organization.geoarea") != 1 || h.scalar("SELECT count(*) FROM organization.geoarea_package") != 0 || h.scalar("SELECT sum(cardinality(source_refs)) FROM organization.geoarea_history") != 1 {
					t.Fatal("失权或坏件时写入或发布")
				}
			}
			if skew {
				n := h.scalar("SELECT count(*) FROM access.bound_permission WHERE principal_id=$1", who)
				h.exec(`INSERT INTO access.subject_grant(instance_id,grant_id,principal_id,scope_kind,scope_id,action,read_fields,write_fields)
    SELECT instance_id,gen_random_uuid(),principal_id,scope_kind,scope_id,action,read_fields,write_fields FROM access.subject_grant CROSS JOIN generate_series(1,10) WHERE principal_id=$1 AND action='country.record.correct'`, who)
				if h.scalar("SELECT count(*) FROM access.bound_permission WHERE principal_id=$1", who) != n+10 {
					t.Fatal("未产生十份国家更正授权")
				}
				for _, action := range []string{"geoarea.create", "geoarea.history.read", "geoarea.read", "country.read"} {
					var sql string
					if action == "geoarea.create" {
						sql = "UPDATE access.subject_grant SET write_fields=array_remove(write_fields,'parentAreaId') WHERE principal_id=$1 AND action=$2"
					} else {
						sql = "DELETE FROM access.subject_grant WHERE principal_id=$1 AND action=$2"
					}
					var grant, kind, scope string
					var reads, writes []string
					must(t, h.admin.QueryRow(h.ctx, "SELECT grant_id,scope_kind,scope_id,read_fields,write_fields FROM access.subject_grant WHERE principal_id=$1 AND action=$2", who, action).Scan(&grant, &kind, &scope, &reads, &writes))
					blocked := geo.Service{Store: areaBeforeWrite327{Store: svc.Store, before: func() {
						h.exec(sql, who, action)
						if action == "geoarea.create" {
							h.exec("INSERT INTO access.subject_grant(instance_id,grant_id,principal_id,scope_kind,scope_id,action,read_fields,write_fields) VALUES($1,$2,$3,$4,$5,$6,$7,array_remove($8::text[],'code'))", h.instance, f.NewID(), who, kind, scope, action, reads, writes)
						}
					}}}
					var fault *f.Fault
					e := blocked.InitializeCatalog(h.ctx, c, p, cmds)
					if !errors.As(e, &fault) || fault.Status != 403 {
						t.Fatalf("%s 失权应为403，实际 %v", action, e)
					}
					protected()
					if action == "geoarea.create" {
						h.exec("DELETE FROM access.subject_grant WHERE principal_id=$1 AND action=$2", who, action)
					}
					h.exec("INSERT INTO access.subject_grant(instance_id,grant_id,principal_id,scope_kind,scope_id,action,read_fields,write_fields) VALUES($1,$2,$3,$4,$5,$6,$7,$8)", h.instance, f.NewID(), who, kind, scope, action, reads, writes)
				}
				short := geoCredentials203(t, h, "admin", h.password)
				digest := sha256.Sum256([]byte(short.Token))
				var expiry time.Time
				persisted := false
				late := geo.Service{Store: areaBeforeWrite327{Store: svc.Store, before: func() {
					must(t, h.admin.QueryRow(h.ctx, "UPDATE access.session SET idle_expires_at=clock_timestamp()+interval '2 seconds' WHERE instance_id=$1 AND token_digest=$2 RETURNING idle_expires_at", h.instance, digest[:]).Scan(&expiry))
				}, wrap: func(u geo.Unit) geo.Unit {
					return areaDelay327{u, func() { persisted = true; h.exec("SELECT pg_sleep_until($1::timestamptz)", expiry) }}
				}}}
				var fault *f.Fault
				if e := late.InitializeCatalog(h.ctx, short, p, cmds); !errors.As(e, &fault) || fault.Status != 401 {
					t.Fatalf("等候后会话过期 %v", e)
				}
				protected()
				if !persisted {
					t.Fatal("未在事务中保存区划即已过期")
				}
			}
			closed, e := svc.Resolve(h.ctx, c, cmds[1].SubmissionID)
			must(t, e)
			if closed.Outcome != "not_applied" {
				t.Fatal("未确认原号关闭")
			}
			injected := errors.New("broken original")
			bad := geo.Service{Store: areaBeforeWrite327{Store: svc.Store, wrap: func(u geo.Unit) geo.Unit { return areaBad327{u, injected} }}}
			if e := bad.InitializeCatalog(h.ctx, c, p, cmds); !errors.Is(e, injected) {
				t.Fatalf("坏原件生成续号 %v", e)
			}
			protected()
			// One initial read, two batches of ten, one publication.
			// The closed submission is checked inside the first batch.
			for i, want := range []int{4, 1} {
				trace.loads.Store(0)
				trace.full.Store(0)
				must(t, svc.InitializeCatalog(h.ctx, c, p, cmds))
				got := trace.loads.Load()
				t.Logf("round=%d grants=%d loads=%d", i, h.scalar("SELECT count(*) FROM access.bound_permission WHERE principal_id=$1", who), got)
				if trace.full.Load() != 0 || got != int64(want) || h.scalar("SELECT count(*) FROM organization.geoarea") != p.Count || h.scalar("SELECT sum(cardinality(source_refs)) FROM organization.geoarea_history") != p.Count || h.scalar("SELECT count(*) FROM organization.geoarea_package") != 1 {
					t.Fatalf("要求 %d 次授权、每行一个来源且发布一次", want)
				}
			}
			q := trace.query.Load()
			if q == nil || len(q.Args) != 2 || q.Args[0] != h.instance || q.Args[1] != who {
				t.Fatal("缺实际目录判权查询")
			}
			store := svc.Store.(*orgdb.Store)
			before := checkCatalogProjection327(t, h, store, c, q)
			// country.record.correct is inside the projection. Grow a separate
			// business purpose to test that no extra policy locks are taken.
			n := h.scalar("SELECT count(*) FROM access.bound_permission WHERE principal_id=$1", who)
			h.exec(`INSERT INTO access.subject_grant(instance_id,grant_id,principal_id,scope_kind,scope_id,action,read_fields,write_fields)
    SELECT instance_id,gen_random_uuid(),principal_id,scope_kind,scope_id,action,read_fields,write_fields FROM access.subject_grant CROSS JOIN generate_series(1,10) WHERE principal_id=$1 AND action='department.read'`, who)
			if h.scalar("SELECT count(*) FROM access.bound_permission WHERE principal_id=$1", who) != n+10 {
				t.Fatal("未形成无关用途偏斜")
			}
			if after := checkCatalogProjection327(t, h, store, c, q); after != before {
				t.Fatal("无关用途增加目录策略锁", before, after)
			}
			trace.loads.Store(0)
			trace.full.Store(0)
			must(t, svc.InitializeCatalog(h.ctx, c, p, cmds))
			if trace.loads.Load() != 1 || trace.full.Load() != 0 {
				t.Fatal("重送重复读权")
			}
			if skew {
				checkCatalogWindows327(t, h, store, c, who)
			}
		})
	}
}

// Compare the public projection of the two guards under the same principal
// lock. No values from the database or captured statements enter the log.
func checkCatalogProjection327(t *testing.T, h *fixture, s *orgdb.Store, c ac.Credentials, q *pgx.TraceQueryStartData) int {
	t.Helper()
	ctx := h.ctx
	tx, err := s.Pool.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	full, e := s.Guard(ctx, tx, c)
	must(t, e)
	if s.CatalogGuard == nil {
		t.Fatal("目录初始化未接入")
	}
	var prior, restored string
	must(t, tx.QueryRow(ctx, "SHOW enable_nestloop").Scan(&prior))
	catalog, e := s.CatalogGuard(ctx, tx, c)
	must(t, e)
	must(t, tx.QueryRow(ctx, "SHOW enable_nestloop").Scan(&restored))
	if prior != restored {
		t.Fatal("目录授权改变后续执行计划配置")
	}
	all := full.Grants()
	size := len(all)
	want := slices.DeleteFunc(all, func(g ac.Grant) bool {
		return !strings.HasPrefix(g.Action, "country.") && !strings.HasPrefix(g.Action, "geoarea.")
	})
	if len(want) < 14 || !reflect.DeepEqual(want, catalog.Grants()) {
		t.Fatal("目录动作、范围、字段或顺序不同")
	}
	must(t, full.ValidateUse())
	must(t, catalog.ValidateUse())
	_, err = tx.Exec(ctx, "SET LOCAL enable_nestloop=off")
	must(t, err)
	var locked int
	for _, mode := range []string{"force_custom_plan", "force_generic_plan"} {
		_, err = tx.Exec(ctx, "SET LOCAL plan_cache_mode="+mode)
		must(t, err)
		_, err = tx.Exec(ctx, "PREPARE catalog327(uuid,uuid) AS "+q.SQL)
		must(t, err)
		rows, e := tx.Query(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) EXECUTE catalog327($1,$2)", pgx.QueryExecModeSimpleProtocol, q.Args[0], q.Args[1])
		must(t, e)
		n := 0
		reads := map[string]float64{}
		measurePlan326(t, rows, "policy_version", func(name string, loops int, rows float64) {
			if name == "node:LockRows" {
				n += int(rows) * loops
			}
		}, reads)
		_, err = tx.Exec(ctx, "DEALLOCATE catalog327")
		must(t, err)
		t.Log("目录计划、授权、相关动作、锁定策略、三表访问", mode, size, len(want), n, reads["grant_assignment"], reads["grant_revision"], reads["policy_version"])
		visits := reads["grant_assignment"] + reads["grant_revision"] + reads["policy_version"]
		if visits == 0 || visits > float64(32*h.scalar("SELECT count(*) FROM access.grant_assignment")) {
			t.Fatalf("目录三表读取 %.0f 行", visits)
		}
		if n != 3*len(want) || locked != 0 && locked != n {
			t.Fatalf("目录锁定策略 %d，相关动作 %d", n, len(want))
		}
		locked = n
	}
	return locked
}

// Three two-action roles share the existing instance scope and field
// profile. Only the current, enabled role may contribute either action.
func checkCatalogWindows327(t *testing.T, h *fixture, s *orgdb.Store, c ac.Credentials, who string) {
	t.Helper()
	var scope, fields string
	must(t, h.admin.QueryRow(h.ctx, `SELECT r.scope_id,r.fields_id FROM access.subject_grant g
 JOIN access.grant_assignment a USING(instance_id,grant_id) JOIN access.grant_revision r USING(instance_id,grant_id,revision)
 WHERE g.principal_id=$1 AND g.action='country.read'`, who).Scan(&scope, &fields))
	active := f.NewID()
	ids := []string{active, f.NewID(), f.NewID()}
	seed, err := h.admin.Begin(h.ctx)
	must(t, err)
	defer seed.Rollback(h.ctx)
	write := func(stmt string, args ...any) {
		t.Helper()
		_, err := seed.Exec(h.ctx, stmt, args...)
		must(t, err)
	}
	for i, id := range ids {
		write(`INSERT INTO access.policy_version(instance_id,kind,version_id,definition_id,version_no,actions)
 VALUES($1,'role',$2,$2,1,ARRAY['country.read','country.history.read'])`, h.instance, id)
		write(`INSERT INTO access.grant_assignment(instance_id,grant_id,principal_id,source,purpose,revision,valid_from)
 VALUES($1,$2,$3,'development','country',1,CASE WHEN $4 THEN clock_timestamp()+interval '1 day' END)`, h.instance, id, who, i == 1)
		write(`INSERT INTO access.grant_revision(instance_id,grant_id,revision,role_id,scope_id,fields_id,operation)
 VALUES($1,$2,1,$2,$3,$4,'issue')`, h.instance, id, scope, fields)
	}
	write("UPDATE access.policy_version SET disabled_at=clock_timestamp() WHERE kind='role' AND version_id=$1", ids[2])
	must(t, seed.Commit(h.ctx))
	tx, err := s.Pool.Begin(h.ctx)
	must(t, err)
	defer tx.Rollback(h.ctx)
	full, err := s.Guard(h.ctx, tx, c)
	must(t, err)
	catalog, err := s.CatalogGuard(h.ctx, tx, c)
	must(t, err)
	for _, g := range []ac.Guard{full, catalog} {
		var actions []string
		for _, v := range g.Grants() {
			if !slices.Contains(ids, v.ID) {
				continue
			}
			if v.ID != active {
				t.Fatal("尚未生效或停用的角色提供了目录授权")
			}
			actions = append(actions, v.Action)
		}
		if !slices.Equal(actions, []string{"country.history.read", "country.read"}) {
			t.Fatal("多动作角色的授权不完整")
		}
		must(t, g.ValidateUse())
	}
}
