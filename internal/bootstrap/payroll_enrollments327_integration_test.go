//go:build integration

package bootstrap_test

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	c "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func TestRegularEnrollment327(t *testing.T) { runRegularPayrollJoint(t, jointEnrollment327) }

type enrollmentTrace327 struct {
	trace326
	rounds               atomic.Int64
	list                 atomic.Pointer[pgx.TraceQueryStartData]
	main, headers, items atomic.Int64
}

func (tr *enrollmentTrace327) TraceConnectStart(ctx context.Context, q pgx.TraceConnectStartData) context.Context {
	countExchanges327(q.ConnConfig, &tr.rounds)
	return ctx
}
func (*enrollmentTrace327) TraceConnectEnd(context.Context, pgx.TraceConnectEndData) {}

func (tr *enrollmentTrace327) TraceQueryStart(ctx context.Context, conn *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	switch {
	// Current enrollments start from the immutable body. History instead
	// locates the applicable body from the revision, including deletions.
	case (strings.HasPrefix(q.SQL, "SELECT r.revision::text FROM contribution.") || strings.HasPrefix(q.SQL, "SELECT /* enrollment list */")) &&
		len(q.Args) == 8 && q.Args[1] == "enrollment":
		tr.main.Add(1)
		tr.list.Store(&pgx.TraceQueryStartData{SQL: q.SQL, Args: append([]any(nil), q.Args...)})
	case strings.Contains(q.SQL, "FROM contribution.source_record r WHERE instance_id=$1 AND category=$2"):
		tr.headers.Add(1)
	case strings.Contains(q.SQL, "FROM contribution.enrollment WHERE instance_id=$1 AND revision=$2"):
		tr.items.Add(1)
	}
	return tr.trace326.TraceQueryStart(ctx, conn, q)
}

func (x *payrollCase) checkEnrollments327(m *managementFixture, writer, employer, source string, save func(string, c.SourceValue) c.Source, tr *enrollmentTrace327) {
	t, h := x.t, x.f
	// The trace includes all connections. Do not count an unrelated
	// minute-based selection draft sweep during the HTTP request.
	h.runtime.StopDraftCleanupForCapacity()
	const day = "2025-07-01"
	const endpoint = "/api/v1/contribution/enrollments?businessAt=2025-07-01"
	person := x.sample.person
	name := "enroll-clerk"
	pass := f.NewID()
	subject := m.create(name, h.instance, pass)
	reader := h.login(name, pass)
	add := func(who, account, id, action, fields, write string) string {
		scope := a.Definition{TargetKind: "contribution_account", TargetID: account, StatutoryAt: a.OptionalText(day)}
		if id != "" {
			scope.StatutoryPersonID = a.OptionalText(id)
		}
		return firstIssue(m, who, firstRole(scope, action, fields, write), nil)
	}
	account := func(scheme string, rate int) c.Source {
		a := save("account", c.SourceValue{Account: &c.AccountInput{Employer: x.sample.entity, EmployerPurposeVersion: employer, Region: "SH", Scheme: scheme, Code: "LIST-" + scheme, Name: scheme, Unit: &rate}})
		return a
	}
	med := account("social", 20)
	fund := account("housing", 500)
	enroll := func(y *payrollCase, origin, kind string, acct c.Source, n int) c.Source {
		t.Helper()
		add(writer, acct.ID, y.sample.person, "contribution.read", "contributionBasis contributionEmployerAmount", "")
		add(writer, acct.ID, y.sample.person, "contribution.enroll", "", "contributionBasis")
		value := int64(800000 + 10000*n)
		row := save("enrollment", c.SourceValue{Enrollment: &c.EnrollmentInput{Account: acct.ID, AccountVersion: acct.Revision, Person: y.sample.person, Assignment: y.id, AssignmentSource: origin, Kind: kind, Eligibility: "enrolled", IncomeYear: 2024, Declared: &value}})
		e := row.Enrollment
		if e == nil || e.Person != y.sample.person || e.Account != acct.ID || e.Assignment != y.id || e.Kind != kind || e.Declared == nil || *e.Declared != value || e.IncomeSource != row.Revision || !f.ValidID(row.ID) {
			t.Fatal("登记原件不符", n)
		}
		row.Capabilities = map[string]c.Capability{"correct": {}, "delete": {}}
		return row
	}
	hire := func(n int) (*payrollCase, string) {
		y := x.hire326(3270 + n)
		revision := y.b.call("GET", "/api/v1/assignments/"+y.id+"?businessAt="+day, nil, "", 200)["sourceVersion"].(string)
		return y, revision
	}
	permit := func(id string, unit bool) string {
		fields := "contributionBasis"
		if unit {
			fields += " contributionEmployerAmount"
		}
		return add(subject, med.ID, id, "contribution.read", fields, "")
	}
	first := enroll(x, source, "medical", med, 0)
	grant := permit(person, true)
	visible := []c.Source{first}
	expectedPage := func(page int, want []c.Source) (planBody, []byte, int) {
		t.Helper()
		left, right := min(len(want), (page-1)*20), min(len(want), page*20)
		rows := append([]c.Source{}, want[left:right]...)
		expected := c.Page[c.Source]{Page: page, HasMore: len(want) > right, Items: rows}
		raw, e := json.Marshal(expected)
		must(t, e)
		var eq planBody
		must(t, json.Unmarshal(raw, &eq))
		return eq, raw, len(rows)
	}
	waiting := false
	compare := func(label, filter string, page int, want []c.Source) {
		t.Helper()
		before := sessionTimes326(reader)
		tr.list.Store(nil)
		tr.main.Store(0)
		tr.headers.Store(0)
		tr.items.Store(0)
		calls, sql := tr.calls.Load(), tr.sql.Load()
		path := endpoint + filter + fmt.Sprintf("&page=%d", page)
		tr.rounds.Store(0)
		read := func() hiddenResult327 { return reader.hiddenCall327("GET", path, nil, "") }
		var reply hiddenResult327
		if waiting {
			holder, err := h.admin.Begin(h.ctx)
			must(t, err)
			defer holder.Rollback(h.ctx)
			_, err = holder.Exec(h.ctx, "LOCK TABLE contribution.enrollment IN ACCESS EXCLUSIVE MODE")
			must(t, err)
			answer := make(chan hiddenResult327, 1)
			go func() { answer <- read() }()
			waitForBlockedTransaction(t, h, holder.Conn().PgConn().PID())
			must(t, holder.Rollback(h.ctx))
			reply = <-answer
		} else {
			reply = read()
		}
		must(t, reply.err)
		if reply.status != 200 {
			t.Fatal("登记页错误", label, reply.status, reply.body["code"])
		}
		got, elapsed, rounds := reply.body, reply.elapsed, tr.rounds.Load()
		calls, sql = tr.calls.Load()-calls, tr.sql.Load()-sql
		total := h.scalar("SELECT count(*) FROM contribution.source_record WHERE category='enrollment'")
		eq, raw, count := expectedPage(page, want)
		t.Log("登记", label, "总数、可见、页码、本页、驱动、SQL、目录、原件、明细、往返、锁等待、耗时", total, len(want), page, count, calls, sql, tr.main.Load(), tr.headers.Load(), tr.items.Load(), rounds, waiting, elapsed)
		if rounds < 1 || elapsed >= 10*time.Second || sessionTimes326(reader) == before || tr.main.Load() != 1 {
			t.Fatal("登记页超时、未计活或重复整页读取", label)
		}
		if label == "末页" && (len(want) == 20 || len(want) == 21) {
			n := int64(len(want))
			if tr.headers.Load() != n || tr.items.Load() != n || calls > 17+6*n || sql > 17+6*n {
				t.Error("参缴登记重复读取", n, tr.headers.Load(), tr.items.Load(), calls, sql)
			}
		}
		if !reflect.DeepEqual(got, eq) {
			t.Fatalf("登记页 %s 预期页界或原件不一致，首行预期与实际 %.680s %.680s", label, raw, fmt.Sprint(got))
		}
	}
	pair := func(label string) {
		compare(label, "", 1, visible)
		waiting = true
		compare(label, "", 1, visible)
		waiting = false
	}
	pair("只见甲医疗")
	hidden := enroll(x, source, "housing", fund, 0)
	pair("同人无权公积金")
	y, ySource := hire(99)
	enroll(y, ySource, "medical", med, 99)
	pair("另有无权人员")
	compare("指定甲", "&personId="+person, 1, visible)
	compare("不匹配", "&q=NONE-EMPTY", 1, nil)
	firstRevoke(m, subject, grant)
	permit(person, false)
	pair("撤单位金额")
	var last string
	for i := 1; i <= 20; i++ {
		other, origin := hire(i)
		v := enroll(other, origin, "medical", med, i)
		last = permit(other.sample.person, false)
		visible = append(visible, v)
		if i >= 19 {
			slices.SortFunc(visible, func(a, b c.Source) int { return strings.Compare(a.ID, b.ID) })
			compare("首页", "", 1, visible)
			compare("末页", "", 2, visible)
			waiting = true
			compare("末页", "", 2, visible)
			waiting = false
			q := tr.list.Load()
			must(t, pgx.BeginFunc(h.ctx, h.runtime.Pool, func(tx pgx.Tx) error {
				rows, e := tx.Query(h.ctx, q.SQL, q.Args...)
				if e != nil {
					return e
				}
				count := 0
				for rows.Next() {
					count++
				}
				if e = rows.Err(); e != nil {
					return e
				}
				if count != i+1 {
					t.Fatal("参缴登记联查人数", count, i+1)
				}
				for _, mode := range []string{"force_custom_plan", "force_generic_plan"} {
					if _, e = tx.Exec(h.ctx, "SET LOCAL plan_cache_mode="+mode); e != nil {
						return e
					}
					plan := taxPrepared327(t, h.ctx, tx, *q)
					t.Log("名单查询访问", i+1, mode, plan.total)
					// Each employee has a single segment, plus two hidden records.
					for _, table := range []string{"source_record", "enrollment"} {
						if read := plan.total[table]; read < float64(i+1) || read > float64(2*(i+3)) {
							t.Error("参缴名单联查访问超限", i+1, table, read)
						}
					}
				}
				return nil
			}))
			compare("按人", "&personId="+person, 1, []c.Source{first})
			compare("无匹配", "&q=NONE-EMPTY", 1, nil)
		}
	}
	firstRevoke(m, subject, last)
	var withdrawn c.Source
	for _, v := range visible {
		if *v.Enrollment.Declared == 1000000 {
			withdrawn = v
		}
	}
	if withdrawn.ID == "" {
		t.Fatal("未选中撤权记录")
	}
	rest := slices.DeleteFunc(slices.Clone(visible), func(v c.Source) bool { return v.ID == withdrawn.ID })
	compare("撤权", "", 1, rest)
	compare("撤权末页", "", 2, rest)
	permit(withdrawn.Enrollment.Person, false)
	compare("恢复末页", "", 2, visible)
	// A second loss of only employer amounts may not move the page boundary.
	grant = permit(person, true)
	compare("恢复单位金额", "", 1, visible)
	firstRevoke(m, subject, grant)
	compare("仅撤单位金额", "", 1, visible)
	compare("仅撤单位金额末页", "", 2, visible)
	compare("同筛选账户", "&accountId="+med.ID, 1, visible)
	compare("同筛选个人", "&personId="+withdrawn.Enrollment.Person, 1, []c.Source{withdrawn})
	compare("同筛选无匹配", "&q=NONE-EMPTY", 1, nil)
	// Deliberately hide one inaccessible detail (327 §7.45). Detecting
	// physical damage is deferred. The data still must not be disclosed,
	// and an explicit verification failure must not extend a session.
	h.exec("ALTER TABLE contribution.enrollment RENAME TO held_enrollment327; CREATE VIEW contribution.enrollment AS SELECT * FROM contribution.held_enrollment327 WHERE revision<>'" + hidden.Revision + "'::uuid; GRANT SELECT ON contribution.enrollment TO chnhcm_app")
	defer h.exec("DROP VIEW contribution.enrollment; ALTER TABLE contribution.held_enrollment327 RENAME TO enrollment")
	const facts = "SELECT (SELECT count(*) FROM contribution.source_record)+(SELECT count(*) FROM contribution.held_enrollment327)+(SELECT count(*) FROM contribution.command_receipt)"
	size := h.scalar(facts)
	for _, test := range []struct {
		filter string
		rows   []c.Source
	}{
		{"", visible},
		{"&accountId=" + med.ID, visible},
		{"&personId=" + withdrawn.Enrollment.Person, []c.Source{withdrawn}},
		{"&q=NONE-EMPTY", nil},
	} {
		before := sessionTimes326(reader)
		r := reader.hiddenCall327("GET", endpoint+test.filter, nil, "")
		t.Log("隔离库模拟无权登记缺明细", r.status, r.body["code"], r.elapsed)
		if r.err != nil || r.elapsed >= 10*time.Second || size != h.scalar(facts) {
			t.Fatal("登记查询异常、超时或写入业务记录", r.status, r.err)
		}
		if r.status == 200 {
			want, _, _ := expectedPage(1, test.rows)
			if !reflect.DeepEqual(want, r.body) {
				t.Fatal("隐藏无权明细后可见的登记、字段或页界变化")
			}
			continue
		}
		want := planBody{"code": "CONTRIBUTION_VERIFICATION", "message": "参缴依据暂时无法核实"}
		if r.status != 503 || !reflect.DeepEqual(want, r.body) || sessionTimes326(reader) != before {
			t.Fatal("无法核实登记时返回错误信息不符或续期", r.status)
		}
	}
}

// Read the same five real obligations before and after revoking only
// the employer amounts of the social insurance account.
func (x *payrollCase) checkUnitAmounts327(m *managementFixture, clerk *browser, subject, path string, accounts []string, grant func(string, string, string, string, string) string, expected c.ContributionView) {
	t := x.t
	t.Helper()
	var account string
	for _, v := range expected.Items {
		if v.Kind == "medical" {
			account = v.Account
		}
	}
	if !f.ValidID(account) {
		t.Fatal("缺医疗账户")
	}
	read := func(show bool) planBody {
		t.Helper()
		got := clerk.call("GET", "/api/v1/"+path, nil, "", 200)["regular"].(planBody)
		want := expected
		want.Items = slices.Clone(expected.Items)
		want.Capabilities = map[string]c.Capability{"reassess": {Allowed: show}}
		social := 0
		for i, line := range want.Items {
			if line.Account != account {
				if line.Kind != "housing" {
					t.Fatal("社保账户错误", line.Kind)
				}
				continue
			}
			social++
			if !show {
				line.PolicyVersion, line.BaseVersion = "", ""
				line.BaseCents, line.EmployerCents, line.EmployerDeltaCents = nil, nil, nil
				want.Items[i] = line
			}
		}
		if social != 4 || len(want.Items) != 5 {
			t.Fatal("应为社保四项、公积金一项")
		}
		raw, e := json.Marshal(want)
		must(t, e)
		var expectedJSON planBody
		must(t, json.Unmarshal(raw, &expectedJSON))
		if !reflect.DeepEqual(expectedJSON, got) {
			t.Fatal("单位金额、基数、重核权限或其余字段不符", show, expected.Month, expectedJSON["capabilities"], got["capabilities"])
		}
		return got
	}
	before := read(true)
	basis := func(fields string) string {
		return grant("contribution_account", account, "contribution.read", fields, "")
	}
	personal := basis("contributionBasis")
	firstRevoke(m, subject, accounts[0])
	read(false)
	accounts[0] = basis("contributionBasis contributionEmployerAmount")
	firstRevoke(m, subject, personal)
	if !reflect.DeepEqual(before, read(true)) {
		t.Fatal("恢复单位金额后核定明细有变化")
	}
	t.Log("核定个人五项与公积金不变，按权限隐藏并恢复社保四项单位额、差额、基数、政策版本与重核", expected.Month, expected.Revision)
}
