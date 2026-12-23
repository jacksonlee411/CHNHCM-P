//go:build integration

package bootstrap_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	h "chnhcm.local/chnhcm/internal/contexts/staffing/application/hireprep"
	staffdb "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type additionalTrace327 struct {
	trace326
	batches, parts, sources []pgx.TraceQueryStartData
	clocks                  int
}

func (tr *additionalTrace327) TraceQueryStart(ctx context.Context, c *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	switch {
	case strings.HasPrefix(q.SQL, "SELECT department_id::text,head_source_id::text FROM (") && strings.Contains(q.SQL, "FROM organization.department"),
		strings.HasPrefix(q.SQL, "SELECT b.department_id::text,b.enterprise_id::text,b.code,b.first_record_id::text") && strings.Contains(q.SQL, "FROM organization.department_history h"):
		q.Args = append([]any(nil), q.Args...)
		tr.sources = append(tr.sources, q)
	case strings.HasPrefix(q.SQL, "SELECT r.object_id::text FROM organization.department_read_segment r"):
		q.Args = append([]any(nil), q.Args...)
		tr.batches = append(tr.batches, q)
	case strings.Contains(q.SQL, "lower(part)::text") && strings.Contains(q.SQL, "staffing.assignment_placement_details s"):
		q.Args = append([]any(nil), q.Args...)
		tr.parts = append(tr.parts, q)
	case q.SQL == "SELECT clock_timestamp()":
		tr.clocks++
	}
	return tr.trace326.TraceQueryStart(ctx, c, q)
}

// This store uses the same composition and subject. An isolated one-connection
// pool separates its calls from fixture creation and records physical reads.
func (x assignmentFixture) measureAdditional327(cred a.Credentials, source, version, august string, permit func(string, string) string) {
	db := x.h.f
	t, ctx := db.t, db.ctx
	t.Helper()
	st := *db.runtime.Hires.(*staffdb.Store)
	cfg := st.Pool.Config()
	cfg.MaxConns = 1
	tr := &additionalTrace327{}
	rounds := departmentProbe327(cfg.ConnConfig, nil)
	cfg.ConnConfig.Tracer = tr
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	must(t, err)
	defer pool.Close()
	st.Pool = pool
	match := st.AdditionalTargets
	search := "合成兼岗筛选"
	create := func(n int) string {
		return x.addCandidate327(fmt.Sprintf("AJ327%03d", n), fmt.Sprintf("%s%03d", search, n), "2026-01-01")["departmentId"].(string)
	}
	last := create(999)
	permit(a.AdditionalJob, last)
	permit(a.AdditionalJobTarget, last)
	var batches, raw, live int
	st.AdditionalTargets = func(ctx context.Context, tx pgx.Tx, actor, person, employer string, ids []string) ([]string, error) {
		before, calls := tr.clocks, tr.sql.Load()
		result, err := match(ctx, tx, actor, person, employer, ids)
		if err != nil {
			return nil, err
		}
		if len(ids) < 1 || len(ids) > 64 || tr.clocks != before+1 || tr.sql.Load() != calls+1 {
			t.Fatal("专权逐人或逐部门重新加载", len(ids), tr.clocks-before, tr.sql.Load()-calls)
		}
		batches++
		raw += len(ids)
		live += len(result)
		return result, nil
	}
	read := func(size, page int, until string, warm bool) (int64, int64, int64) {
		t.Helper()
		batches, raw, live = 0, 0, 0
		tr.parts, tr.batches, tr.sources = nil, nil, nil
		sql, calls := tr.sql.Load(), tr.calls.Load()
		rounds.Store(0)
		rows, e := st.SecondaryOptions(ctx, cred, source, h.SecondaryOption{Kind: "department", Search: search, From: "2026-07-01", LastDay: until, Page: page})
		must(t, e)
		sql, calls, net := tr.sql.Load()-sql, tr.calls.Load()-calls, rounds.Load()
		t.Log("部门、页、止日、暖、驱动、SQL、往返、候选查询、取时", size, page, until, warm, calls, sql, net, len(tr.batches), batches)
		if len(tr.sources) != 2 || raw != size || live != 1 || batches != (size+63)/64 || len(tr.batches) != size/64+1 || len(tr.parts) != 1 || page == 1 && (len(rows) != 1 || rows[0].ID != last) || page == 2 && len(rows) != 0 {
			t.Fatal("过滤与分页顺序或查询次数不符", size, batches, raw, live, len(rows), len(tr.parts), len(tr.batches), len(tr.sources))
		}
		if warm && page == 1 {
			spans := 1
			if until == "2026-08-31" {
				// August has the transfer on the 1st and the published job change on the 15th.
				spans = 3
			}
			tr.plan(t, db, pool, spans, source, version, x.dep, august)
		}
		return calls, sql, net
	}
	read(1, 1, "2026-07-31", false)
	read(1, 1, "2026-07-31", true)
	read(1, 1, "2026-08-31", false)
	calls, sql, net := read(1, 1, "2026-08-31", true)
	for i := 1; i <= 64; i++ {
		create(i)
		if i < 63 {
			continue
		}
		c, s, n := read(i+1, 1, "2026-08-31", true)
		if c > calls+2 || s > sql+2 || n > net+2 {
			t.Fatal("仅增候选量时专权查询放大", calls, sql, net, c, s, n)
		}
		read(i+1, 2, "2026-08-31", false)
	}
	// The department may be located internally by code. The appointment
	// selector displays a label, so a code-only match must not be returned.
	none, e := st.SecondaryOptions(ctx, cred, source, h.SecondaryOption{Kind: "department", Search: "AJ327999", From: "2026-07-01", LastDay: "2026-08-31", Page: 1})
	must(t, e)
	if len(none) > 0 {
		t.Fatal("仅编码命中却显示兼岗部门")
	}
	for i := 1; i <= 20; i++ {
		x.addCandidate327(fmt.Sprintf("FX327%03d", i), search+"未来", "2028-01-01")
	}
	c0, s0, n0 := read(65, 1, "2026-08-31", true)
	b := x.h.b
	for i := 1; i <= 3; i++ {
		person := b.call("POST", "/api/v1/persons", planBody{"submissionId": foundation.NewID(), "name": fmt.Sprintf("合成无关首聘%d", i), "primaryDocument": planBody{"kind": "passport", "number": fmt.Sprintf("AJ327%05d", i)}}, "", 200)["id"].(string)
		other := b.call("POST", "/api/v1/hires", planBody{"person": person, "employer": x.entity, "department": x.dep, "job": x.job, "arrival": "2026-07-01", "location": x.locations[0], "notice": "合成同期首聘"}, foundation.NewID(), 200)
		if other["assignment"] == source || other["assignment"] == nil {
			t.Fatal("缺同期无关任职")
		}
	}
	c1, s1, n1 := read(65, 1, "2026-08-31", true)
	t.Log("三人同期首聘前后，原岗三段及65部门，驱动、SQL、往返", c0, s0, n0, c1, s1, n1)
	if c1 > c0 || s1 > s0 || n1 > n0 {
		t.Fatal("同期无关任职增加查询或往返")
	}
	x.positionPages327(search, last, create)
}
func (tr *additionalTrace327) plan(t *testing.T, db *fixture, pool *pgxpool.Pool, spans int, source, version, original, august string) {
	t.Helper()
	q := tr.batches[0]
	active := db.scalar("SELECT count(*) FROM organization.department_read_segment WHERE instance_id=$1 AND span @> $2::date AND q_state='active'", db.instance, q.Args[2])
	segments := db.scalar("SELECT count(*) FROM organization.department_read_segment WHERE instance_id=$1", db.instance)
	queries := append([]pgx.TraceQueryStartData{tr.parts[0]}, tr.batches...)
	var heads, projections float64
	for i, q := range append(queries, tr.sources...) {
		rows, e := pool.Query(db.ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+q.SQL, q.Args...)
		must(t, e)
		seen := map[string]float64{}
		headLoops := 0
		_, _, loops := measurePlan326(t, rows, "assignment_segment", func(table string, n int, _ float64) {
			if table == "department" {
				headLoops += n
			}
		}, seen)
		t.Log("原任职或候选部门访问", i, seen)
		if i > 0 && i <= len(tr.batches) {
			_, ok := seen["department"]
			if !ok || headLoops < 1 || headLoops > active || seen["department"] > float64(active) || seen["department_read_segment"] > float64(segments) || seen["department_read_segment"] < float64(active) {
				t.Fatal("部门候选访问超限或缺少实际计划", i, seen, headLoops, active, segments)
			}
			heads += seen["department"]
			projections += seen["department_read_segment"]
		}
		if i > len(tr.batches) && (seen["department"] != 1 || seen["department_history"] != float64(i-len(tr.batches)-1)) {
			t.Fatal("单个获权部门反复取原件", i, seen)
		}
		if i == 0 {
			if len(q.Args) != 5 || q.Args[0] != db.instance || q.Args[1] != source || q.Args[2] != version {
				t.Fatal("未限定本实例原任职及确版")
			}
			parts, err := pool.Query(db.ctx, q.SQL, q.Args...)
			must(t, err)
			starts, e := pgx.CollectRows(parts, func(r pgx.CollectableRow) (string, error) {
				var id, from, until string
				err := r.Scan(&id, &from, &until)
				return id + ":" + from + "~" + until, err
			})
			must(t, e)
			want := original + ":2026-07-01~2026-08-01"
			if spans == 3 {
				want += "," + august + ":2026-08-01~2026-08-15," + august + ":2026-08-15~2026-09-01"
			}
			if strings.Join(starts, ",") != want {
				t.Fatal("原版实际生效段", starts, "预期", want)
			}
		}
		if i == 0 && (loops != 1 || seen["assignment_segment"] != float64(spans)) {
			t.Fatal("原版分段读取异常", spans, loops, seen)
		}
	}
	t.Log("候选总段、当日活动、批、累计头、累计投影", segments, active, len(tr.batches), heads, projections)
}
func (x assignmentFixture) addCandidate327(code, name, day string) planBody {
	v := departmentCreateBody(code, x.bu)
	v["name"], v["effectiveDate"] = name, day
	return x.h.b.call("POST", "/api/v1/departments", v, foundation.NewID(), 201)
}

func (x assignmentFixture) positionPages327(prefix, last string, create func(int) string) {
	db, b := x.h.f, x.h.b
	t := db.t
	t.Helper()
	var first string
	for i := 65; i <= 100; i++ {
		id := create(i)
		if i == 65 {
			first = id
		}
	}
	read := func(needle, day string, page int) []planBody {
		t.Helper()
		got := b.call("POST", "/api/v1/positions/reference-context?field=departmentId", planBody{"action": "CREATE", "effectiveDate": day, "code": "P327", "name": "岗位候选", "operationType": "CREATE", "operationReason": "NEW_POSITION", "referenceQ": needle, "referencePage": page, "referencePageSize": 100}, "", 200)
		rows := got["items"].([]any)
		if got["hasMore"] != (needle == prefix && page == 1) {
			t.Fatal("错误后续页", page, needle, len(rows))
		}
		var values []planBody
		for _, row := range rows {
			values = append(values, row.(planBody))
		}
		return values
	}
	const day = "2026-07-01"
	page := read(prefix, day, 1)
	if len(page) != 100 || page[64]["id"] != first {
		t.Fatal("岗位部门首100条有误", len(page))
	}
	for i, v := range page {
		if v["code"] != fmt.Sprintf("AJ327%03d", i+1) {
			t.Fatal("岗位部门排序", i, v["code"])
		}
	}
	expect := func(name, date, id string, number int) {
		t.Helper()
		rows := read(name, date, number)
		if id == "" && len(rows) == 0 {
			return
		}
		if len(rows) != 1 || rows[0]["id"] != id {
			t.Fatal("岗位候选不符", name, date, number, len(rows))
		}
	}
	expect(prefix, day, last, 2)
	expect("aj327999", day, last, 1)
	old := x.addCandidate327("RE327", "晴川旧称", "2026-01-01")
	id := old["departmentId"].(string)
	b.call("POST", "/api/v1/departments/"+id+"/records", planBody{"expectedSourceVersion": old["sourceVersion"], "anchorRecordId": old["targetRecordId"], "effectiveDate": "2026-08-01", "operationType": "CHANGE", "operationReason": "NAME_ADJUSTMENT", "changes": planBody{"name": "晴川新称"}}, foundation.NewID(), 201)
	expect("晴川旧称", day, id, 1)
	expect("晴川旧称", "2026-08-01", "", 1)
	expect("晴川新称", "2026-08-01", id, 1)
	t.Log("M03 部门候选 101 条，首100末1，编码与历史更名通过")
}
