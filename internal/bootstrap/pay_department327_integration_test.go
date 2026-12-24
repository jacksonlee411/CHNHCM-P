//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgconn"
	"net"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	orgapp "chnhcm.local/chnhcm/internal/contexts/organization/application"
	orgdb "chnhcm.local/chnhcm/internal/contexts/organization/infra/postgres"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Count a physical exchange at the first socket read after a write, not
// one per SQL statement. Do not inspect protocol or credential data.
type exchanges327 struct {
	net.Conn
	rounds *atomic.Int64
	sent   atomic.Bool
}

func (c *exchanges327) Write(b []byte) (int, error) {
	c.sent.Store(true)
	return c.Conn.Write(b)
}
func (c *exchanges327) Read(b []byte) (int, error) {
	if c.sent.Swap(false) {
		c.rounds.Add(1)
	}
	return c.Conn.Read(b)
}
func departmentProbe327(cfg *pgx.ConnConfig, tr *departmentTrace327) *atomic.Int64 {
	cfg.Tracer = tr
	count := new(atomic.Int64)
	countExchanges327(cfg, count)
	return count
}
func countExchanges327(cfg *pgx.ConnConfig, count *atomic.Int64) {
	dial := cfg.DialFunc
	cfg.DialFunc = func(ctx context.Context, network, address string) (net.Conn, error) {
		v, e := dial(ctx, network, address)
		if e != nil {
			return nil, e
		}
		return &exchanges327{Conn: v, rounds: count}, nil
	}
}

type departmentTrace327 struct {
	calls, batches, batchSQL int
	heads, segments          []pgx.TraceQueryStartData
}

func (m *departmentTrace327) TraceQueryStart(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	m.calls++
	if strings.HasPrefix(q.SQL, "SELECT department_id::text, head_source_id::text") {
		m.heads = append(m.heads, q)
	} else if strings.Contains(q.SQL, "SELECT h.department_id::text,h.head_source_id::text,h.enterprise_id::text,h.code,") {
		m.segments = append(m.segments, q)
	}
	return ctx
}
func (m *departmentTrace327) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func (m *departmentTrace327) TraceBatchStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceBatchStartData) context.Context {
	m.batches++
	return ctx
}
func (m *departmentTrace327) TraceBatchQuery(_ context.Context, _ *pgx.Conn, _ pgx.TraceBatchQueryData) {
	m.batchSQL++
}
func (m *departmentTrace327) TraceBatchEnd(context.Context, *pgx.Conn, pgx.TraceBatchEndData) {}
func (p *payScopeScenario) scopeTrace327() (*accessdb.Store, func(string, int, int)) {
	s := *p.runtime.Management.(*accessdb.Store)
	cfg := s.Pool.Config()
	cfg.MaxConns = 1
	cfg.MinConns = 0
	tr := new(departmentTrace327)
	count := departmentProbe327(cfg.ConnConfig, tr)
	pool, e := pgxpool.NewWithConfig(p.ctx, cfg)
	must(p.t, e)
	p.t.Cleanup(pool.Close)
	s.Pool = pool
	must(p.t, pool.Ping(p.ctx))
	*tr = departmentTrace327{}
	count.Store(0)
	start := time.Now()
	return &s, func(label string, heads, segments int) {
		calls, sql, rounds := tr.calls+tr.batches, tr.calls+tr.batchSQL, count.Swap(0)
		p.t.Log("部门管理、驱动、SQL、批、往返、头、目录", label, calls, sql, tr.batches, rounds, len(tr.heads), len(tr.segments), time.Since(start))
		// The first call prepares statements on a cold connection. Only
		// network observations have a small allowance for that preparation.
		limit := map[string]struct {
			calls, statements, batches int
			rounds                     int64
		}{
			"候选": {25, 25, 0, 48}, "预览": {61, 65, 2, 90}, "授予": {52, 56, 2, 56}, "重送": {41, 43, 1, 48},
		}[label]
		if calls > limit.calls || sql > limit.statements || tr.batches > limit.batches || int64(rounds) > limit.rounds ||
			len(tr.heads) != heads || len(tr.segments) != segments || rounds == 0 {
			p.t.Fatalf("部门目录批读超限 %s %d %d", label, len(tr.heads), len(tr.segments))
		}
		*tr = departmentTrace327{}
		start = time.Now()
	}
}

func TestPayDepartment327(t *testing.T) {
	db := fresh(t)
	admin := db.login("admin", db.password)
	store := db.runtime.Organization.(orgapp.Service).Store.(*orgdb.Store)
	bu := func(code string) string {
		return admin.call("POST", "/api/v1/business-units", createBody(code, "2020-01-01"), f.NewID(), 201)["buId"].(string)
	}
	first, next, independent := bu("PD_A"), bu("PD_B"), bu("PD_C")
	type record = map[string]any
	dep := func(code, unit, parent string) record {
		v := departmentCreateBody(code, unit)
		v["effectiveDate"] = "2025-01-01"
		if parent != "" {
			v["parentDepartmentId"] = parent
		}
		if unit == "" {
			delete(v, "managementBuId")
			v["managementMode"] = "inherit"
		} else {
			v["managementMode"] = "designated"
		}
		return admin.call("POST", "/api/v1/departments", v, f.NewID(), 201)
	}
	id := func(v record) string { return v["departmentId"].(string) }
	head := dep("PD_ROOT", first, "")
	root := id(head)
	mid := dep("PD_MIDDLE", "", root)
	middle := id(mid)
	leaf := id(dep("PD_LEAF", "", middle))
	const day = "2025-08-01"
	tr := new(departmentTrace327)
	cfg := db.runtime.Pool.Config().ConnConfig.Copy()
	rounds := departmentProbe327(cfg, tr)
	conn, err := pgx.ConnectConfig(db.ctx, cfg)
	must(t, err)
	defer conn.Close(db.ctx)
	app := func(fn func(context.Context, pgx.Tx)) {
		tx, e := conn.Begin(db.ctx)
		must(t, e)
		defer tx.Rollback(db.ctx)
		fn(dbtx.With(db.ctx, tx), tx)
	}
	probe := func(tx pgx.Tx, dir bool, count int) {
		t.Helper()
		queries := append(slices.Clone(tr.heads), tr.segments...)
		visits := map[string]float64{}
		for _, q := range queries {
			rows, e := tx.Query(db.ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+q.SQL, q.Args...)
			must(t, e)
			measurePlan326(t, rows, "department", func(table string, loops int, returned float64) {
				if loops > 1 {
					t.Error("同一部门节点内重复访问", table, loops)
				}
				if returned == 0 {
					t.Log("空探查", table, loops)
				}
			}, visits)
		}
		t.Log("部门目录、节点、累计访问", dir, count, visits)
		tables := []string{"department", "department_read_segment", "department_hierarchy_relation", "department_shape", "department_dictionary"}
		if dir {
			tables = append(tables, "department_management_policy", "department_management_period", "department_management_cutover")
		}
		for _, table := range tables {
			bound := 2 * count
			if dir {
				bound = 2 * db.scalar("SELECT count(*) FROM organization."+table)
			}
			if (visits[table] < 1 && bound > 0 && table != "department_management_cutover") || visits[table] > float64(bound) {
				t.Error("部门分表访问", table, visits[table], bound)
			}
		}
	}
	path := func(ids ...string) {
		app(func(ctx context.Context, tx pgx.Tx) {
			*tr = departmentTrace327{}
			rounds.Store(0)
			start := time.Now()
			observed, e := store.PayDepartmentLineage(ctx, ids[0], day)
			t.Log("定向路径层级、网络往返", len(ids), rounds.Load())
			must(t, e)
			t.Log("定向部门层数、调用、锁头、分段", len(ids), tr.calls, len(tr.heads), len(tr.segments), time.Since(start))
			if !slices.Equal(ids, observed) || len(tr.heads) != len(ids) || len(tr.segments) != len(ids) || tr.calls != 2*len(ids) {
				t.Fatal("部门路径", observed)
			}
			probe(tx, false, len(ids))
		})
	}
	directory := func(at, want string, protect bool, size int) map[string]a.ScopeValue {
		out := map[string]a.ScopeValue{}
		app(func(ctx context.Context, tx pgx.Tx) {
			*tr = departmentTrace327{}
			rounds.Store(0)
			start := time.Now()
			rows, e := store.PayDepartments(ctx, at, protect)
			t.Log("管理单位另计查询、批、批内语句、全程往返", tr.calls-len(tr.heads)-len(tr.segments), tr.batches, tr.batchSQL, rounds.Load())
			must(t, e)
			t.Log("批读部门、日期、保护、部门数、驱动、锁头、分段", at, protect, len(rows), tr.calls, len(tr.heads), len(tr.segments), time.Since(start))
			nHead := 0
			if protect {
				nHead = 1
			}
			if len(rows) != size || len(tr.segments) != 1 || len(tr.heads) != nHead {
				t.Fatal("部门数或批读次数")
			}
			for _, v := range rows {
				out[v.ID] = v
			}
			if size > 0 {
				if out[leaf].Unit != want || !slices.Equal(out[leaf].Ancestors, []string{middle, root}) || out[leaf].UnitName == "" {
					t.Fatal("沿用单位或上级", out[leaf])
				}
				probe(tx, true, size)
			}
		})
		return out
	}
	path(root)
	path(leaf, middle, root)
	directory(day, first, true, 3)
	directory(day, first, false, 3)
	directory("2024-12-31", "", false, 0)
	branch := id(dep("PD_SIDE", independent, middle))
	var other string
	for i := range 12 {
		other = id(dep(fmt.Sprintf("PD_OUT_%02d", i), first, ""))
	}
	post := func(old record, effective, reason string, fields record) record {
		return admin.call("POST", "/api/v1/departments/"+id(old)+"/records", record{
			"expectedSourceVersion": old["sourceVersion"], "anchorRecordId": old["targetRecordId"], "effectiveDate": effective,
			"operationType": "CHANGE", "operationReason": reason, "changes": fields}, f.NewID(), 201)
	}
	head = post(head, "2025-06-01", "ORGANIZATION_REASSIGNMENT", record{"managementBuId": next})
	post(head, "2025-07-01", "NAME_ADJUSTMENT", record{"name": "合成八月上级名称"})
	path(root)
	path(leaf, middle, root)
	before := directory("2025-05-31", first, true, 16)
	after := directory(day, next, true, 16)
	if before[branch].Unit != independent || after[branch].Unit != independent || before[root].Name == after[root].Name ||
		!strings.Contains(after[leaf].Path, after[root].Name) {
		t.Fatal("独立指定或沿用部门实际名称")
	}
	app(func(ctx context.Context, tx pgx.Tx) {
		for _, id := range []string{leaf, f.NewID()} {
			v, e := store.PayDepartmentLineage(ctx, id, "2024-12-31")
			if e == nil || v != nil {
				t.Fatal("未生效或未知起点")
			}
		}
	})
	for _, bad := range []struct {
		name, sql string
		dirOnly   bool
	}{
		{"缺起点", "DELETE FROM organization.department_read_segment WHERE object_id=$1 AND span @> '2025-08-01'::date", false},
		{"上级改指另一有效部门", "UPDATE organization.department_read_segment SET q_parent='" + branch + "' WHERE object_id=$1 AND span @> '2025-08-01'::date", false},
		{"投影状态改变", "UPDATE organization.department_read_segment SET q_state='inactive' WHERE object_id=$1 AND span @> '2025-08-01'::date", false},
		{"缺上级", "DELETE FROM organization.department_read_segment WHERE object_id='" + middle + "' AND q_parent=$1 AND span @> '2025-08-01'::date", false},
		{"缺管理期", "DELETE FROM organization.department_management_period WHERE department_id=$1 AND end_before IS NULL", true},
		{"重叠期", "INSERT INTO organization.department_management_period SELECT instance_id,department_id,'2025-07-20',end_before,actual_bu,specifying_department,specifying_record,specifying_revision FROM organization.department_management_period WHERE department_id=$1 AND end_before IS NULL", true},
		{"错单位", "UPDATE organization.department_management_period SET actual_bu='" + first + "' WHERE department_id=$1 AND end_before IS NULL", true},
		{"错原件", "UPDATE organization.department_management_period SET specifying_revision='" + f.NewID() + "' WHERE department_id=$1 AND end_before IS NULL", true},
	} {
		t.Run(bad.name, func(t *testing.T) {
			tx, e := db.admin.Begin(db.ctx)
			must(t, e)
			defer tx.Rollback(db.ctx)
			affected := leaf
			if bad.name == "缺上级" {
				affected = root
			}
			cmd, e := tx.Exec(db.ctx, bad.sql, affected)
			must(t, e)
			if cmd.RowsAffected() != 1 {
				t.Fatal("故障未注入", cmd.RowsAffected())
			}
			_, e = tx.Exec(db.ctx, "SET LOCAL ROLE chnhcm_app")
			must(t, e)
			ctx := dbtx.With(db.ctx, tx)
			v, e := store.PayDepartments(ctx, day, true)
			if e == nil || v != nil {
				t.Fatal("损坏目录仍返回", len(v))
			}
			p, e := store.PayDepartmentLineage(ctx, leaf, day)
			if bad.dirOnly {
				must(t, e)
				if len(p) != 3 {
					t.Fatal("路径误依赖管理期")
				}
			} else if e == nil || p != nil {
				t.Fatal("损坏路径仍返回", p)
			}
		})
	}
	// The original concrete-unit entry and authored policies can coexist
	// without an enterprise cutover. The old label does not imply inheritance.
	old := departmentCreateBody("PD_OLD", first)
	old["effectiveDate"] = "2025-01-01"
	oldID := id(admin.call("POST", "/api/v1/departments", old, f.NewID(), 201))
	if db.scalar("SELECT count(*) FROM organization.department_management_policy WHERE department_id=$1", oldID) != 0 {
		t.Fatal("样本含新策略")
	}
	mixed := directory(day, next, true, 17)
	if mixed[oldID].Unit != first || mixed[middle].Unit != next {
		t.Fatal("混合入口单位不符")
	}
	// A subtransaction may lose its own head locks, never the parent's.
	app(func(ctx context.Context, tx pgx.Tx) {
		probe := func(id string, held bool) {
			other, e := db.admin.Begin(ctx)
			must(t, e)
			defer other.Rollback(ctx)
			result, e := other.Exec(ctx, "SELECT 1 FROM organization.department WHERE department_id=$1 FOR UPDATE NOWAIT", id)
			if !held {
				must(t, e)
				if result.RowsAffected() != 1 {
					t.Fatal("缺少锁测部门")
				}
				return
			}
			var fail *pgconn.PgError
			if !errors.As(e, &fail) || fail.Code != "55P03" {
				t.Fatal("应持有部门头", e)
			}
		}
		_, e := store.PayDepartmentLineage(ctx, root, day)
		must(t, e)
		sub, e := tx.Begin(ctx)
		must(t, e)
		_, e = store.PayDepartmentLineage(dbtx.With(ctx, sub), leaf, day)
		must(t, e)
		probe(leaf, true)
		must(t, sub.Rollback(ctx))
		probe(root, true)
		probe(leaf, false)
		p, e := store.PayDepartmentLineage(ctx, leaf, day)
		must(t, e)
		if len(p) != 3 {
			t.Fatal("保存点回退后取件不全")
		}
		probe(leaf, true)
	})
	// Do not infer leaf protection from the final returned path. Check
	// NOWAIT in a third transaction while the parent is still locked.
	t.Run("等上级时已保护本级", func(t *testing.T) {
		holder, e := db.admin.Begin(db.ctx)
		must(t, e)
		defer holder.Rollback(db.ctx)
		_, e = holder.Exec(db.ctx, "SELECT 1 FROM organization.department WHERE department_id=$1 FOR UPDATE", middle)
		must(t, e)
		reader, e := conn.Begin(db.ctx)
		must(t, e)
		defer reader.Rollback(db.ctx)
		done := make(chan error, 1)
		go func() {
			v, e := store.PayDepartmentLineage(dbtx.With(db.ctx, reader), leaf, day)
			if e == nil && !slices.Equal(v, []string{leaf, middle, root}) {
				e = errors.New("上级等待后原路径不符")
			}
			done <- e
		}()
		unlock := sync.OnceFunc(func() { holder.Rollback(db.ctx) })
		defer func() { unlock(); must(t, <-done) }()
		waitForBlockedTransaction(t, db, holder.Conn().PgConn().PID())
		competitor, e := db.admin.Begin(db.ctx)
		must(t, e)
		defer competitor.Rollback(db.ctx)
		_, e = competitor.Exec(db.ctx, "SELECT 1 FROM organization.department WHERE department_id=$1 FOR UPDATE NOWAIT", leaf)
		var failure *pgconn.PgError
		if !errors.As(e, &failure) || failure.Code != "55P03" {
			t.Fatal("未持有本级头", e)
		}
	})
	// Let a normal change reach the final session update. A reader queued
	// behind the held head must resolve the replacement administrative edge.
	t.Run("等待上级改隶后读新路径", func(t *testing.T) {
		initial := store.Guard
		gate := make(chan uint32, 1)
		release := make(chan struct{})
		unblock := sync.OnceFunc(func() { close(release) })
		store.Guard = func(ctx context.Context, tx pgx.Tx, c a.Credentials) (a.Guard, error) {
			auth, e := initial(ctx, tx, c)
			if e != nil {
				return nil, e
			}
			return waitingDepartment327{auth, tx.Conn().PgConn().PID(), gate, release}, nil
		}
		type outcome struct {
			code int
			err  error
		}
		sent := make(chan outcome, 1)
		go func() {
			n, _, e := admin.response("POST", "/api/v1/departments/"+middle+"/records", record{
				"expectedSourceVersion": mid["sourceVersion"], "anchorRecordId": mid["targetRecordId"], "effectiveDate": "2025-07-15",
				"operationType": "CHANGE", "operationReason": "ORGANIZATION_REASSIGNMENT", "changes": record{"parentDepartmentId": other},
			}, f.NewID())
			sent <- outcome{n, e}
		}()
		defer func() { unblock(); store.Guard = initial }()
		var pid uint32
		select {
		case pid = <-gate:
		case res := <-sent:
			t.Fatal("未到改隶终检", res.code, res.err)
		case <-time.After(10 * time.Second):
			t.Fatal("未到改隶终检")
		}
		type result struct {
			path []string
			err  error
		}
		ch := make(chan result, 1)
		tx, e := conn.Begin(db.ctx)
		must(t, e)
		defer tx.Rollback(db.ctx)
		defer unblock()
		start := time.Now()
		go func() {
			v, e := store.PayDepartmentLineage(dbtx.With(db.ctx, tx), middle, day)
			ch <- result{v, e}
		}()
		waitForBlockedTransaction(t, db, pid)
		if db.scalar("SELECT count(*) FROM pg_stat_activity WHERE $1::int = any(pg_blocking_pids(pid)) AND query LIKE '%FROM organization.department AS hp%FOR SHARE%'", pid) != 1 {
			t.Fatal("未等到部门头")
		}
		unblock()
		res := <-sent
		got := <-ch
		if res.err != nil || res.code != 201 || got.err != nil || !slices.Equal(got.path, []string{middle, other}) {
			t.Fatal("等待后未按新版取件", res.code, res.err, got.err, got.path)
		}
		t.Log("终检放行后父边已变，等锁及取件用时", time.Since(start))
		earlier, e := store.PayDepartmentLineage(dbtx.With(db.ctx, tx), leaf, "2025-07-14")
		must(t, e)
		if !slices.Equal(earlier, []string{leaf, middle, root}) {
			t.Fatal("原日行政路径改变")
		}
	})
}

type waitingDepartment327 struct {
	a.Guard
	pid     uint32
	gate    chan<- uint32
	release <-chan struct{}
}

func (w waitingDepartment327) RecordSessionActivity(ctx context.Context) error {
	w.gate <- w.pid
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-w.release:
	}
	return w.Guard.RecordSessionActivity(ctx)
}

func query131Grant(t *testing.T, f *fixture, b *browser, kind, id, action string, fields []string) {
	t.Helper()
	tag, e := f.admin.Exec(f.ctx, `UPDATE access.subject_grant SET read_fields=$6 WHERE instance_id=$1 AND principal_id=$2 AND scope_kind=$3 AND scope_id=$4 AND action=$5`, f.instance, b.subject, kind, id, action, fields)
	must(t, e)
	if tag.RowsAffected() > 0 {
		return
	}
	_, e = f.admin.Exec(f.ctx, `INSERT INTO access.subject_grant(instance_id,grant_id,principal_id,scope_kind,scope_id,action,read_fields,write_fields) VALUES($1,gen_random_uuid(),$2,$3,$4,$5,$6,ARRAY[]::text[])`, f.instance, b.subject, kind, id, action, fields)
	must(t, e)
}

func payDepartmentAtCutover327(t *testing.T, db *fixture, day, child, root, unit string) {
	t.Helper()
	store := db.runtime.Organization.(orgapp.Service).Store.(*orgdb.Store)
	tx, e := db.runtime.Pool.Begin(db.ctx)
	must(t, e)
	defer tx.Rollback(db.ctx)
	ctx := dbtx.With(db.ctx, tx)
	rows, e := store.PayDepartments(ctx, day, true)
	must(t, e)
	if len(rows) != 2 {
		t.Fatal("切换前后目录数", len(rows))
	}
	for _, v := range rows {
		if v.Unit != unit || v.ID == child && !slices.Equal(v.Ancestors, []string{root}) {
			t.Fatal("切换前后单位或行政路径", day)
		}
	}
	path, e := store.PayDepartmentLineage(ctx, child, day)
	must(t, e)
	if !slices.Equal(path, []string{child, root}) {
		t.Fatal("切换前后任职部门路径", day)
	}
}
