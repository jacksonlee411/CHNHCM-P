//go:build integration

package bootstrap_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"chnhcm.local/chnhcm/internal/bootstrap"
	ac "chnhcm.local/chnhcm/internal/contexts/access/public"
	geo "chnhcm.local/chnhcm/internal/contexts/organization/application/geoarea"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

type areaTracer327 struct{ loads atomic.Int64 }

func (t *areaTracer327) TraceQueryStart(c context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	if strings.HasPrefix(d.SQL, "-- name: ReadGrants ") {
		t.loads.Add(1)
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
			extra := 1
			if skew {
				n := h.scalar("SELECT count(*) FROM access.bound_permission WHERE principal_id=$1", who)
				h.exec(`INSERT INTO access.subject_grant(instance_id,grant_id,principal_id,scope_kind,scope_id,action,read_fields,write_fields)
    SELECT instance_id,gen_random_uuid(),principal_id,scope_kind,scope_id,action,read_fields,write_fields FROM access.subject_grant CROSS JOIN generate_series(1,10) WHERE principal_id=$1 AND action='country.record.correct'`, who)
				if h.scalar("SELECT count(*) FROM access.bound_permission WHERE principal_id=$1", who) != n+10 {
					t.Fatal("未产生十份无关授权")
				}
				for _, action := range []string{"geoarea.create", "geoarea.history.read", "geoarea.read"} {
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
			for i, want := range []int{p.Count - 1 + extra + 2, 1} {
				trace.loads.Store(0)
				must(t, svc.InitializeCatalog(h.ctx, c, p, cmds))
				got := trace.loads.Load()
				t.Logf("round=%d grants=%d loads=%d", i, h.scalar("SELECT count(*) FROM access.bound_permission WHERE principal_id=$1", who), got)
				if got != int64(want) || h.scalar("SELECT count(*) FROM organization.geoarea") != p.Count || h.scalar("SELECT sum(cardinality(source_refs)) FROM organization.geoarea_history") != p.Count || h.scalar("SELECT count(*) FROM organization.geoarea_package") != 1 {
					t.Fatalf("要求 %d 次授权、每行一个来源且发布一次", want)
				}
			}
		})
	}
}
