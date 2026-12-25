//go:build integration

package bootstrap_test

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"chnhcm.local/chnhcm/internal/bootstrap"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// Compare a real command, its preview, and the visible grant after commit.
// A restricted administrator must see the same view with or without an
// independent, hidden assignment. Include policy, events and activity.
func TestAccessDiagnosis326(t *testing.T) {
	m := managed(t)
	op := m.login("admin", m.fixture.password)
	bu := op.call("POST", "/api/v1/business-units", createBody("DIAG326", "2020-01-01"), f.NewID(), 201)["buId"].(string)
	pwd := f.NewID()
	clerk := m.create("person326", bu, pwd)
	limitedID := m.create("limited326", bu, pwd)
	limited := m.login("limited326", pwd)
	role := func(name string, fields []string) a.Definition {
		t.Helper()
		r := m.cmd(m.root, a.ManagementCommand{Operation: "role.add", Version: &a.Definition{Kind: "role", EffectiveOn: "1900-01-01", Name: name, Actions: []string{"department.read"}}, NewScope: &a.Definition{Kind: "scope", Name: "本单位", TargetKind: "bu", TargetID: bu}, NewFields: &a.Definition{Kind: "fields", Name: name + "可读项", Read: fields}}, 200)["target"].(string)
		for _, d := range viewMgmt(t, m.root, "roles?object="+r).Versions {
			if d.ID == r {
				return d
			}
		}
		t.Fatal("角色不存在")
		return a.Definition{}
	}
	first := role("名录一", []string{"code", "name"})
	ceiling := role("可委派范围", []string{"code", "name"})
	mandate := m.cmd(m.root, a.ManagementCommand{Operation: "mandate.issue", Subject: limitedID, Limit: &a.ManagementLimit{Owner: bu, Rights: []string{"account", "assign", "policy"}, Role: ceiling.ID, Scope: ceiling.Scope, Fields: ceiling.Fields, MaxProxyDays: 1}}, 200)
	snapshot := func() [5]int {
		return [5]int{
			m.scalar("SELECT count(*) FROM access.grant_assignment"),
			m.scalar("SELECT count(*) FROM access.grant_revision"),
			m.scalar("SELECT count(*) FROM access.management_receipt"),
			m.scalar("SELECT count(*) FROM access.security_event"),
			m.scalar("SELECT policy_no FROM access.policy_guard WHERE principal_id=$1", clerk)}
	}
	preview := func(b *browser, cmd a.ManagementCommand, status int) string {
		t.Helper()
		cmd.Instance = m.instance
		if cmd.Request == "" {
			cmd.Request = f.NewID()
		}
		before := snapshot()
		v := b.call("POST", "/api/v1/access/preview", cmd, "", status)
		if snapshot() != before {
			t.Fatal("预览改变了授予、修订、回执、审计或授权版本")
		}
		raw, e := json.Marshal(v)
		must(t, e)
		return string(raw)
	}
	ceilingChange := viewMgmt(t, m.root, "roles?object="+ceiling.ID).RoleRecords[0]
	ceilingChange.RecordID = ""
	ceilingChange.EffectiveOn = time.Now().In(f.Shanghai).AddDate(0, 0, 2).Format(time.DateOnly)
	ceilingChange.Actions = []string{"department.read", "department.history.read"}
	changed := preview(m.root, a.ManagementCommand{Operation: "role.add", Version: &ceilingChange, Revision: 1}, 200)
	if !strings.Contains(changed, "管理委派") || !strings.Contains(changed, "可委派动作") || !strings.Contains(changed, "历史") || !strings.Contains(changed, "编码") {
		t.Fatal("同名角色调整未说明委派动作和字段", changed)
	}
	ceilingStop := viewMgmt(t, m.root, "roles?object="+ceiling.ID).RoleRecords[0]
	ceilingStop.RecordID = ""
	ceilingStop.Inactive = true
	ceilingStop.EffectiveOn = time.Now().In(f.Shanghai).AddDate(0, 0, 1).Format(time.DateOnly)
	for _, cmd := range []a.ManagementCommand{
		{Operation: "role.add", Version: &ceilingStop, Revision: 1},
		{Operation: "mandate.revoke", Subject: limitedID, ID: mandate["target"].(string)},
	} {
		got := preview(m.root, cmd, 200)
		if !strings.Contains(got, "limited326") || !strings.Contains(got, "管理委派") || !strings.Contains(got, "业务授权") || !strings.Contains(got, "不再生效") {
			t.Fatal("预览漏掉受委派管理员", got)
		}
	}
	issue := a.ManagementCommand{Operation: "grant.issue", Subject: clerk, Role: first.ID, Scope: first.Scope, Fields: first.Fields, Source: "duty", Request: f.NewID()}
	if got := preview(limited, issue, 200); !strings.Contains(got, "名录一") || !strings.Contains(got, "仅列") {
		t.Fatal(got)
	}
	preview(m.login("person326", pwd), issue, 403)
	granted := m.cmd(limited, issue, 200)["target"].(string)
	for _, pair := range [][2]string{{"scope", first.Scope}, {"fields", first.Fields}} {
		impact := viewMgmt(t, limited, "roles?object="+pair[1]+"&panel=references&state=impact").Impact
		if impact == nil || impact.Token == "" || impact.Grants != 1 {
			t.Fatal("本职授权引用不完整", pair[0], impact)
		}
		got := preview(limited, a.ManagementCommand{Operation: "version.disable", Version: &a.Definition{Kind: pair[0]}, ID: pair[1], Revision: 1, ImpactToken: impact.Token}, 200)
		if !strings.Contains(got, "person326") || !strings.Contains(got, "不再生效") {
			t.Fatal("停用前须说明失去的可管理分工", got)
		}
	}
	preview(limited, issue, 409)
	issue.Request = ""
	revoke := a.ManagementCommand{Operation: "grant.revoke", Subject: clerk, ID: granted, Revision: 1}
	path := "grants?subject=" + clerk + "&record=" + granted
	show := func(b *browser) string {
		t.Helper()
		v := viewMgmt(t, b, path)
		for _, g := range v.Grants {
			if g.ID == granted {
				return strings.Join(g.Diagnosis, " ")
			}
		}
		t.Fatal("授权检索未定位")
		return ""
	}
	limited.call("GET", "/api/v1/access/grants?subject="+clerk+"&panel=diagnosis&source=directory&q=人员", nil, "", 403)
	full := func() []a.ManagementView {
		return []a.ManagementView{viewMgmt(t, limited, "grants?q=person326"), viewMgmt(t, limited, path), viewMgmt(t, limited, "grants?subject="+clerk+"&panel=events")}
	}
	initial := full()
	restricted := show(limited)
	if !strings.Contains(restricted, "仅显示获管分工") {
		t.Fatal(restricted)
	}
	record := viewMgmt(t, m.root, "roles?object="+first.ID).RoleRecords[0]
	record.RecordID = ""
	record.Inactive = true
	record.EffectiveOn = time.Now().In(f.Shanghai).AddDate(0, 0, 3).Format(time.DateOnly)
	future := a.ManagementCommand{Operation: "role.add", Version: &record, Revision: 1}
	future.Request, future.Instance = f.NewID(), m.instance
	beforeFuture := snapshot()
	if _, err := m.runtime.Management.PreviewManagement(m.ctx, resultCredentials(t, m.root), future); err != nil {
		t.Fatalf("未来预览 %T %v", err, err)
	}
	if beforeFuture != snapshot() {
		t.Fatal("预览修改了配置")
	}
	if got := preview(m.root, future, 200); !strings.Contains(got, record.EffectiveOn) || !strings.Contains(got, "person326") || !strings.Contains(got, "不再生效的分工") {
		t.Fatal("未来停用未列受影响账号", got)
	}
	if len(viewMgmt(t, m.root, "roles?object="+first.ID).RoleRecords) != 1 {
		t.Fatal("预览留下未来角色记录")
	}
	// The same assigned role can lose and regain access in the interval
	// between two proposed dates.
	stop := record
	stop.EffectiveOn = time.Now().In(f.Shanghai).AddDate(0, 0, 1).Format(time.DateOnly)
	m.cmd(m.root, a.ManagementCommand{Operation: "role.add", Version: &stop, Revision: 1}, 200)
	for _, entry := range viewMgmt(t, m.root, "roles?object="+first.ID).RoleRecords {
		if entry.EffectiveOn != stop.EffectiveOn {
			continue
		}
		entry.EffectiveOn = record.EffectiveOn
		moved := preview(m.root, a.ManagementCommand{Operation: "role.correct", Version: &entry, Revision: 2, ID: entry.ID}, 200)
		if !strings.Contains(moved, stop.EffectiveOn) || !strings.Contains(moved, record.EffectiveOn) || !strings.Contains(moved, "person326") {
			t.Fatal("漏报停用日调整", moved)
		}
	}
	initial = full()
	issue.Source = "proxy"
	until := time.Now().Add(48 * time.Hour)
	issue.Until = &until
	preview(limited, issue, 403)
	m.cmd(m.root, issue, 200)
	if got := show(limited); got != restricted || !reflect.DeepEqual(initial, full()) {
		t.Fatal("泄漏其他分工", got)
	}
	if got := show(m.root); !strings.Contains(got, "本职和代理") {
		t.Fatal(got)
	}
	if got := preview(m.root, revoke, 200); !strings.Contains(got, "仍有另一份") || !strings.Contains(got, "已撤销") {
		t.Fatal(got)
	}
	if got := preview(limited, revoke, 200); strings.Contains(got, "另一份") {
		t.Fatal(got)
	}
	m.cmd(m.root, revoke, 200)
	preview(m.root, revoke, 409)
	// These fields are not bound at the current date. Their only reference
	// is a future role version held by a separate account.
	replacement := role("次日字段", []string{"code"})
	pending := role("未来查询", []string{"code", "name"})
	futureUser := m.create("future326", bu, pwd)
	m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: futureUser, Role: pending.ID, Scope: pending.Scope, Fields: pending.Fields, Source: "duty"}, 200)
	entry := viewMgmt(t, m.root, "roles?object="+pending.ID).RoleRecords[0]
	entry.RecordID = ""
	entry.EffectiveOn = stop.EffectiveOn
	entry.Fields = replacement.Fields
	m.cmd(m.root, a.ManagementCommand{Operation: "role.add", Version: &entry, Revision: 1}, 200)
	impact := viewMgmt(t, m.root, "roles?object="+replacement.Fields+"&panel=references&state=impact").Impact
	if impact == nil || impact.Token == "" || impact.Grants != 1 {
		t.Fatal("遗漏未来引用", impact)
	}
	disable := a.ManagementCommand{Operation: "version.disable", Version: &a.Definition{Kind: "fields"}, ID: replacement.Fields, Revision: 1, ImpactToken: impact.Token}
	got := preview(m.root, disable, 200)
	if !strings.Contains(got, "future326") || !strings.Contains(got, entry.EffectiveOn+" · 不再生效") {
		t.Fatal("未来停用未显示受影响的账号和日期", got)
	}
	// Use separate recipients to keep the count and each version reference
	// independent of earlier scenarios, including a hidden future proxy.
	for _, scenario := range []string{"start", "expiry", "hidden", "mandate", "grant-reference", "mandate-reference"} {
		t.Run("window/"+scenario, func(t *testing.T) {
			login := "window326-" + scenario
			subject := m.create(login, bu, pwd)
			r := role("限时查阅 "+scenario, []string{"code", "name"})
			path := "grants?q=" + login
			who := m.root
			if scenario == "hidden" {
				who = limited
			}
			if strings.HasSuffix(scenario, "-reference") {
				path = "roles?object=" + r.ID + "&panel=references&state=impact"
			} else if scenario == "mandate" {
				path = "grants?subject=" + subject + "&panel=mandates"
			}
			var boundary time.Time
			must(t, m.admin.QueryRow(m.ctx, "select clock_timestamp()+interval '4 seconds'").Scan(&boundary))
			if strings.HasPrefix(scenario, "mandate") {
				m.cmd(m.root, a.ManagementCommand{Operation: "mandate.issue", Subject: subject, Limit: &a.ManagementLimit{Owner: bu, Rights: []string{"assign"}, Role: r.ID, Scope: r.Scope, Fields: r.Fields, MaxProxyDays: 1, Until: &boundary}}, 200)
			} else {
				cmd := a.ManagementCommand{Operation: "grant.issue", Subject: subject, Source: "proxy", Role: r.ID, Scope: r.Scope, Fields: r.Fields, Until: &boundary}
				if scenario == "start" || scenario == "hidden" {
					end := boundary.Add(time.Hour)
					if scenario == "hidden" {
						end = boundary.Add(48 * time.Hour)
					}
					cmd.From, cmd.Until = &boundary, &end
				}
				m.cmd(m.root, cmd, 200)
			}
			initial := viewMgmt(t, who, path)
			check := func(v a.ManagementView, active bool) {
				t.Helper()
				want := 0
				if active {
					want = 1
				}
				switch scenario {
				case "mandate":
					state := "expired"
					if active {
						state = "active"
					}
					if len(v.Mandates) != 1 || v.Mandates[0].State != state {
						t.Fatal("委派状态", v.Mandates)
					}
				case "grant-reference", "mandate-reference":
					if v.Impact == nil || v.Impact.Grants+v.Impact.Mandates != want || len(v.Impact.References) != want {
						t.Fatal("当前引用", v.Impact)
					}
				default:
					if len(v.Accounts) != 1 || v.Accounts[0].ID != subject || v.Accounts[0].ActiveGrants == nil || *v.Accounts[0].ActiveGrants != want {
						t.Fatal("可见的生效份数", want, v.Accounts)
					}
				}
			}
			check(initial, scenario != "start" && scenario != "hidden")
			acrossManagementWindow326(t, m, who, path, boundary, scenario == "hidden", initial)
			check(viewMgmt(t, who, path), scenario == "start")
		})
	}
}

// The session is touched after the read model has been built. Observe that
// exact wait in PostgreSQL before advancing past the effective boundary.
func acrossManagementWindow326(t *testing.T, m *managementFixture, who *browser, path string, boundary time.Time, hidden bool, initial a.ManagementView) {
	t.Helper()
	tx, err := m.admin.Begin(m.ctx)
	must(t, err)
	defer tx.Rollback(m.ctx)
	_, err = tx.Exec(m.ctx, "SELECT session_id FROM access.session WHERE instance_id=$1 AND principal_id=$2 FOR UPDATE", m.instance, who.subject)
	must(t, err)
	type result struct {
		status int
		data   planBody
		err    error
	}
	done := make(chan result, 1)
	go func() {
		status, data, e := who.response("GET", "/api/v1/access/"+path, nil, "")
		done <- result{status, data, e}
	}()
	waitForBlockedTransaction(t, m.fixture, tx.Conn().PgConn().PID())
	var waiting bool
	must(t, tx.QueryRow(m.ctx, "SELECT clock_timestamp()<$1::timestamptz AND EXISTS (SELECT FROM pg_stat_activity WHERE pg_backend_pid()=ANY(pg_blocking_pids(pid)) AND query ILIKE '%FROM access.session%FOR UPDATE%')", boundary).Scan(&waiting))
	if !waiting {
		t.Fatal("未在有效期改变前等候会话行")
	}
	_, err = tx.Exec(m.ctx, "SELECT pg_sleep_until($1::timestamptz)", boundary)
	must(t, err)
	must(t, tx.Commit(m.ctx))
	got := <-done
	must(t, got.err)
	if hidden {
		var view a.ManagementView
		raw, e := json.Marshal(got.data)
		must(t, e)
		must(t, json.Unmarshal(raw, &view))
		if got.status != 200 || !reflect.DeepEqual(initial, view) {
			t.Fatal("不可见授权不应影响名单或状态", got.status)
		}
	} else if got.status != 409 || got.data["code"] != "ACCESS_CONFLICT" || got.data["accounts"] != nil || got.data["mandates"] != nil || got.data["impact"] != nil {
		t.Fatal("不可按已过期状态答复", got.status, got.data["code"])
	}
}

// Observe the failure before the HTTP handler maps it to a generic response.
// Keep command data, database messages and the authorization result out of logs.
type targetPreview326 struct {
	a.Management
	t *testing.T
}

func (p targetPreview326) PreviewManagement(ctx context.Context, c a.Credentials, in a.ManagementCommand) (a.ManagementPreview, error) {
	start := time.Now()
	v, err := p.Management.PreviewManagement(ctx, c, in)
	if err != nil {
		elapsed, cause := time.Since(start), ctx.Err()
		var db *pgconn.PgError
		state := ""
		if errors.As(err, &db) {
			state = db.Code
		}
		p.t.Logf("preview service elapsed=%v error=%T deadline=%t canceled=%t noRows=%t sqlstate=%s",
			elapsed, err, cause == context.DeadlineExceeded || errors.Is(err, context.DeadlineExceeded),
			cause == context.Canceled || errors.Is(err, context.Canceled), errors.Is(err, pgx.ErrNoRows), state)
	}
	return v, err
}

func TestTargetDiagnosis326(t *testing.T) {
	x := setupDatedAssignment(t, "2026-11-01", "查阅权限示例")
	m := newQueryManager(x.h.f, x.bu)
	m.runtime.Management = targetPreview326{m.runtime.Management, t}
	preview := func(purpose string, cmd a.ManagementCommand, want string) {
		t.Helper()
		cmd.Instance = m.instance
		cmd.Request = f.NewID()
		prior := m.scalar("select count(*) from access.grant_revision")
		start := time.Now()
		status, result, err := m.root.response("POST", "/api/v1/access/preview", cmd, "")
		t.Logf("preview target=%s op=%s scheduled=%t elapsed=%v status=%d transport=%T",
			purpose, cmd.Operation, cmd.From != nil, time.Since(start), status, err)
		if m.scalar("select count(*) from access.grant_revision") != prior {
			t.Error("预览改变了授权修订数")
		}
		if err != nil || status != 200 {
			t.Fatalf("预览未成功，期望 200，实际 %d，错误类型 %T", status, err)
		}
		raw, err := json.Marshal(result)
		must(t, err)
		if !strings.Contains(string(raw), want) {
			t.Fatal("预览缺少预期提示", want)
		}
	}
	for _, purpose := range []string{"directory", "employment"} {
		target := x.person
		if purpose == "employment" {
			target = x.hire["assignment"].(string)
		}
		path := "grants?subject=" + m.account + "&panel=diagnosis&source=" + purpose
		found := viewMgmt(t, m.root, path+"&q=权限示例")
		if len(found.Inquiry) != 1 || found.Inquiry[0].ID != target || found.Diagnosis != "" {
			t.Fatal("目标检索错误", found.Inquiry)
		}
		path += "&record=" + target
		verify := func(want string) {
			t.Helper()
			view := viewMgmt(t, m.root, path)
			if !strings.Contains(view.Diagnosis, want) || len(view.Inquiry) != 1 || len(view.Grants) != 0 {
				t.Fatal(want, view.Diagnosis)
			}
		}
		verify("缺少相应的有效业务职责")
		role := m.role(purpose, "enterprise", m.enterprise)
		cmd := a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Source: "duty", Role: role.ID, Scope: role.Scope, Fields: role.Fields, QueryTarget: target, TargetVersion: found.Inquiry[0].Version}
		scheduled := cmd
		starts := time.Now().Add(time.Hour)
		scheduled.From = &starts
		preview(purpose, scheduled, "生效时的任职和职责范围尚未确认")
		preview(purpose, cmd, "新增查阅权限")
		verify("缺少相应的有效业务职责")
		id := m.grant(role, target, "duty", nil)
		verify("已取得此项查阅权限")
		preview(purpose, a.ManagementCommand{Operation: "grant.revoke", Subject: m.account, ID: id, Revision: 1}, "失去查阅权限")
		verify("已取得此项查阅权限")
		m.revoke(id)
		verify("缺少相应的有效业务职责")
		end := time.Now().Add(time.Hour)
		proxy := m.grant(role, target, "proxy", &end)
		verify("已取得此项查阅权限")
		m.revoke(proxy)
		verify("代理已撤回")
		if purpose == "directory" {
			m.exec("SELECT access.import_query_grant($1,$2,$3,'migration','directory.read',ARRAY['name','number'],ARRAY[$4::uuid],NULL,NULL,NULL,NULL,true,NULL,NULL,NULL)", m.instance, m.account, f.NewID(), target)
			verify("明确的拒绝")
			preview(purpose, cmd, "仍不能查阅")
		}
	}
}

// Hold the real staffing lock after the management grant list has been
// read. The reply must not mix that state with a newer assignment decision.
func TestGrantDetailWindow326(t *testing.T) {
	x := setupDatedAssignment(t, "2026-11-01", "合成限时代理甲")
	db := x.h.f
	m := newQueryManager(db, x.bu)
	role := m.role("employment", "enterprise", m.enterprise)
	target := x.hire["assignment"].(string)
	found := viewMgmt(t, m.root, "grants?subject="+m.account+"&panel=diagnosis&source=employment&record="+target)
	if len(found.Inquiry) != 1 || found.Inquiry[0].ID != target {
		t.Fatal("未定位任职", found.Inquiry)
	}
	key, err := json.Marshal([]string{"staffing.hire.person", db.instance, x.person})
	must(t, err)
	sum := sha256.Sum256(key)
	for _, stage := range []string{"detail", "preview"} {
		var duty string
		if stage == "preview" {
			duty = m.grant(role, target, "duty", nil)
		}
		for _, state := range []string{"expired", "active"} {
			t.Run(stage+"/"+state, func(t *testing.T) {
				var boundary time.Time
				must(t, db.admin.QueryRow(db.ctx, "select clock_timestamp()+interval '3 seconds'").Scan(&boundary))
				in := a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Source: "proxy", Role: role.ID, Scope: role.Scope, Fields: role.Fields, QueryTarget: target, TargetVersion: found.Inquiry[0].Version, Until: &boundary}
				if state == "active" {
					end := boundary.Add(time.Hour)
					in.From, in.Until = &boundary, &end
				}
				id := m.cmd(m.root, in, 200)["target"].(string)
				path := "grants?subject=" + m.account + "&panel=grants&record=" + id
				method, url, body := "GET", "/api/v1/access/"+path, any(nil)
				if duty != "" {
					method, url, body = "POST", "/api/v1/access/preview", a.ManagementCommand{Instance: m.instance, Request: f.NewID(), Operation: "grant.revoke", Subject: m.account, ID: duty, Revision: 1}
				}
				snapshot := func() int {
					return db.scalar("SELECT (SELECT count(*) FROM access.management_receipt)+(SELECT count(*) FROM access.grant_revision)")
				}
				before := snapshot()
				blocker, err := db.admin.Begin(db.ctx)
				must(t, err)
				defer blocker.Rollback(db.ctx)
				_, err = blocker.Exec(db.ctx, "select pg_advisory_xact_lock($1)", int64(binary.BigEndian.Uint64(sum[:8])))
				must(t, err)
				type result struct {
					status int
					data   planBody
					err    error
				}
				done := make(chan result, 1)
				go func() {
					status, data, err := m.root.response(method, url, body, "")
					done <- result{status, data, err}
				}()
				waitForBlockedTransaction(t, db, blocker.Conn().PgConn().PID())
				var remaining bool
				must(t, blocker.QueryRow(db.ctx, "select clock_timestamp()<$1::timestamptz", boundary).Scan(&remaining))
				if !remaining {
					t.Fatal("等待人员锁之前已越过代理有效期边界")
				}
				_, err = blocker.Exec(db.ctx, "select pg_sleep_until($1::timestamptz)", boundary)
				must(t, err)
				must(t, blocker.Commit(db.ctx))
				got := <-done
				must(t, got.err)
				if got.status != 409 || got.data["code"] != "ACCESS_CONFLICT" || got.data["grants"] != nil || got.data["changes"] != nil || snapshot() != before {
					t.Fatal("越过代理有效期边界须重新读取", got.status, got.data)
				}
				if duty != "" {
					raw, err := json.Marshal(m.root.call(method, url, body, "", 200))
					must(t, err)
					same := state == "active"
					if strings.Contains(string(raw), "仍有另一份") != same || strings.Contains(string(raw), "仍可查阅") != same || strings.Contains(string(raw), "失去查阅权限") == same || snapshot() != before {
						t.Fatal("重取后接替范围、实际读权或预览零写不符", string(raw))
					}
					t.Logf("预览跨越 %s，旧查询返回 409，重取后代理 %s，授权和管理回执均无新增", boundary, state)
					return
				}
				for _, grant := range viewMgmt(t, m.root, path).Grants {
					if grant.ID != id {
						continue
					}
					message := strings.Join(grant.Diagnosis, " ")
					want := map[string]string{"expired": "代理已到期", "active": "已取得此项查阅权限"}[state]
					if grant.State != state || !strings.Contains(message, want) {
						t.Fatal("重取后状态和诊断不一致", grant)
					}
					if state == "active" {
						m.revoke(id)
					}
					t.Logf("等待跨越 %s，旧查询返回 409，重取后 %s %s", boundary, state, want)
					return
				}
				t.Fatal("重取后缺少原授权")
			})
		}
	}
	// A grant on a single employment and a management mandate both use
	// the selected day's role. An expired command must leave no assignment.
	department := m.role("employment", "department", x.dep)
	rows, err := m.runtime.Management.QueryTargets(db.ctx, resultCredentials(t, m.root), m.account, department.ID, "", "", "", 1)
	must(t, err)
	if len(rows.Rows) != 1 || rows.Rows[0].ID != target {
		t.Fatal("部门任职候选未定位", rows)
	}
	for _, op := range []string{"grant.issue", "mandate.issue"} {
		t.Run(op, func(t *testing.T) {
			cmd := a.ManagementCommand{Instance: db.instance, Request: f.NewID(), Operation: op, Subject: m.account}
			prepare := func(end time.Time) {
				if op == "grant.issue" {
					cmd.Source, cmd.Role, cmd.Scope, cmd.Fields = "proxy", department.ID, department.Scope, department.Fields
					cmd.QueryTarget, cmd.TargetVersion, cmd.Until = target, rows.Rows[0].Version, &end
				} else {
					cmd.Limit = &a.ManagementLimit{Owner: m.owner, Role: department.ID, Scope: department.Scope, Fields: department.Fields, Rights: []string{"assign"}, MaxProxyDays: 1, Until: &end}
				}
			}
			snapshot := func() [5]int {
				return [5]int{db.scalar("select count(*) from access.grant_revision"), db.scalar("select count(*) from access.management_mandate"), db.scalar("select count(*) from access.management_receipt"), db.scalar("select count(*) from access.security_event"), db.scalar("select policy_no from access.policy_guard where principal_id=$1", m.account)}
			}
			before := snapshot()
			tx, e := db.admin.Begin(db.ctx)
			must(t, e)
			defer tx.Rollback(db.ctx)
			_, e = tx.Exec(db.ctx, "SELECT session_id FROM access.session WHERE instance_id=$1 AND principal_id=$2 FOR UPDATE", db.instance, m.root.subject)
			must(t, e)
			var end time.Time
			must(t, tx.QueryRow(db.ctx, "select clock_timestamp()+interval '4 seconds'").Scan(&end))
			prepare(end)
			type outcome struct {
				status int
				body   planBody
				err    error
			}
			done := make(chan outcome, 1)
			go func() {
				status, body, e := m.root.response("POST", "/api/v1/access/commands", cmd, "")
				done <- outcome{status, body, e}
			}()
			waitForBlockedTransaction(t, db, tx.Conn().PgConn().PID())
			var waiting bool
			must(t, tx.QueryRow(db.ctx, "SELECT clock_timestamp()<$1::timestamptz AND EXISTS(SELECT FROM pg_stat_activity WHERE pg_backend_pid()=ANY(pg_blocking_pids(pid)) AND query ILIKE '%FROM access.session%FOR UPDATE%')", end).Scan(&waiting))
			if !waiting {
				t.Fatal("未在到期前进入会话更新")
			}
			_, e = tx.Exec(db.ctx, "select pg_sleep_until($1::timestamptz)", end)
			must(t, e)
			must(t, tx.Commit(db.ctx))
			got := <-done
			must(t, got.err)
			if got.status != 409 || got.body["code"] != "ACCESS_CONFLICT" || got.body["target"] != nil || snapshot() != before {
				t.Fatal("到期后仍落账或交付", got.status, before, snapshot())
			}
			m.root.call("GET", "/api/v1/access/submissions/"+cmd.Request, nil, "", 404)
			prepare(time.Now().Add(time.Hour))
			issued := m.cmd(m.root, cmd, 200)
			if m.cmd(m.root, cmd, 200)["target"] != issued["target"] || db.scalar("select count(*) from access.management_receipt where request_id=$1", cmd.Request) != 1 {
				t.Fatal("复办重复落账")
			}
		})
	}
}

// Compare an actual preview and the explanation for the same original.
// A revoke preview must never supply a grant revision or a management receipt.
func previewCoverage326(t *testing.T, m *managementFixture, subject, grant string, covered bool, labels ...string) string {
	t.Helper()
	cmd := a.ManagementCommand{Instance: m.instance, Request: f.NewID(), Operation: "grant.revoke", Subject: subject, ID: grant, Revision: 1}
	before := m.scalar("select count(*) from access.grant_revision")
	raw, err := json.Marshal(m.root.call("POST", "/api/v1/access/preview", cmd, "", 200))
	must(t, err)
	got := string(raw)
	if strings.Contains(got, "仍有另一份") != covered || strings.Contains(got, "未找到可完整接替") == covered ||
		m.scalar("select count(*) from access.grant_revision") != before ||
		m.scalar("select count(*) from access.management_receipt where request_id=$1", cmd.Request) != 0 {
		t.Fatal("撤销预览与预期接替或原账不符", got)
	}
	for _, label := range labels {
		if !strings.Contains(got, label) {
			t.Fatal("缺少业务范围", label, got)
		}
	}
	view := viewMgmt(t, m.root, "grants?subject="+subject+"&panel=grants&record="+grant)
	for _, g := range view.Grants {
		if g.ID == grant {
			if strings.Contains(strings.Join(g.Diagnosis, " "), "另有完整许可") != covered {
				t.Fatal("明细的同范围许可与预览不符", g.Diagnosis)
			}
			return got
		}
	}
	t.Fatal("未查到该份授予")
	return ""
}

// Reading the original management receipt is passive even though issuing
// or resolving a command from the same signed-in browser is active.
func TestManagementReceiptWindow326(t *testing.T) {
	m := managed(t)
	pwd := f.NewID()
	operator := m.create("original326", m.instance, pwd)
	subject := m.create("receipt326", m.instance, pwd)
	var enterprise string
	for _, target := range viewMgmt(t, m.root, "roles").Targets {
		if target.Kind == "enterprise" {
			enterprise = target.ID
		}
	}
	role := m.cmd(m.root, firstRole(a.Definition{TargetKind: "enterprise", TargetID: enterprise}, "department.read", "code", ""), 200)["target"].(string)
	var d a.Definition
	for _, r := range viewMgmt(t, m.root, "roles?object="+role).Versions {
		if r.ID == role {
			d = r
		}
	}
	mandate := m.cmd(m.root, a.ManagementCommand{Operation: "mandate.issue", Subject: operator, Limit: &a.ManagementLimit{Owner: m.instance, Rights: []string{"assign"}, Role: role, Scope: d.Scope, Fields: d.Fields, MaxProxyDays: 1}}, 200)["target"].(string)
	clerk := m.login("original326", pwd)
	cmd := a.ManagementCommand{Operation: "grant.issue", Subject: subject, Role: role, Scope: d.Scope, Fields: d.Fields, Source: "duty", Request: f.NewID()}
	original := m.cmd(clerk, cmd, 200)
	path := "/api/v1/access/submissions/" + cmd.Request
	readTimes := func() (v [2]time.Time) {
		t.Helper()
		must(t, m.admin.QueryRow(m.ctx, "SELECT last_seen_at,idle_expires_at FROM access.session WHERE instance_id=$1 AND principal_id=$2", m.instance, operator).Scan(&v[0], &v[1]))
		return v
	}
	for _, method := range []string{"GET", "HEAD"} {
		before := readTimes()
		got := clerk.call(method, path, nil, "", 200)
		if method == "GET" && !reflect.DeepEqual(got, original) || method == "HEAD" && len(got) != 0 {
			t.Fatal("按号查回结果不符", method)
		}
		if readTimes() != before {
			t.Error("被动查回改变了活动时刻或闲置截止", method)
		}
	}
	m.root.call("GET", path, nil, "", 404)
	before := readTimes()
	if !reflect.DeepEqual(original, m.cmd(clerk, cmd, 200)) || m.scalar("SELECT count(*) FROM access.grant_assignment WHERE principal_id=$1", subject) != 1 {
		t.Fatal("同号重送必须返回同一份授予")
	}
	after := readTimes()
	if !after[0].After(before[0]) || !after[1].After(before[1]) {
		t.Fatal("主动重送未记录活动")
	}
	// Fail the final activity update in this disposable instance. A passive
	// lookup still works. The active paths must not return the loaded receipt.
	cmd.Instance = m.instance
	creds := resultCredentials(t, clerk)
	m.exec("ALTER TABLE access.session ADD CONSTRAINT test_receipt_finish CHECK(false) NOT VALID")
	clerk.call("GET", path, nil, "", 200)
	for _, operation := range []string{"resubmit", "resolve"} {
		var v a.ManagementResult
		var err error
		if operation == "resubmit" {
			v, err = m.runtime.Management.Manage(m.ctx, creds, cmd)
		} else {
			v, err = m.runtime.Management.ResolveManagement(m.ctx, creds, cmd.Request)
		}
		if err == nil || !strings.Contains(err.Error(), "test_receipt_finish") || !reflect.DeepEqual(v, a.ManagementResult{}) {
			t.Error("活动更新失败不应返回已载入的回执", operation, err)
		}
	}
	m.exec("ALTER TABLE access.session DROP CONSTRAINT test_receipt_finish")
	// Delay this one lookup after authentication, on its own disposable DB.
	tx, e := m.admin.Begin(m.ctx)
	must(t, e)
	defer tx.Rollback(m.ctx)
	_, e = tx.Exec(m.ctx, "LOCK TABLE access.management_receipt IN ACCESS EXCLUSIVE MODE")
	must(t, e)
	var deadline time.Time
	must(t, m.admin.QueryRow(m.ctx, "UPDATE access.session SET idle_expires_at=clock_timestamp()+interval '3 seconds' WHERE instance_id=$1 AND principal_id=$2 RETURNING idle_expires_at", m.instance, operator).Scan(&deadline))
	before = readTimes()
	type receipt struct {
		status int
		data   planBody
		err    error
	}
	done := make(chan receipt, 1)
	go func() {
		status, data, err := clerk.response("GET", path, nil, "")
		done <- receipt{status, data, err}
	}()
	waitForBlockedTransaction(t, m.fixture, tx.Conn().PgConn().PID())
	var waiting bool
	must(t, tx.QueryRow(m.ctx, "SELECT clock_timestamp()<$1::timestamptz AND EXISTS(SELECT FROM pg_stat_activity WHERE pg_backend_pid()=ANY(pg_blocking_pids(pid)) AND query ILIKE '%FROM access.management_receipt%')", deadline).Scan(&waiting))
	if !waiting {
		t.Fatal("原号查询未在闲置到期前进入等待")
	}
	_, e = tx.Exec(m.ctx, "select pg_sleep_until($1::timestamptz)", deadline)
	must(t, e)
	must(t, tx.Commit(m.ctx))
	got := <-done
	must(t, got.err)
	if got.status != 401 || got.data["target"] != nil || readTimes() != before {
		t.Fatal("过期后不能返回管理回执或续期", got.status)
	}
	clerk = m.login("original326", pwd)
	clerk.call("GET", path, nil, "", 200)
	m.cmd(m.root, a.ManagementCommand{Operation: "mandate.revoke", Subject: operator, ID: mandate}, 200)
	clerk.call("GET", path, nil, "", 403)
	clerk.call("HEAD", path, nil, "", 403)
	creds = resultCredentials(t, clerk)
	value, err := m.runtime.Management.ManagementResult(m.ctx, creds, cmd.Request)
	checkNoResult(t, value, err, nil)
	value, err = m.runtime.Management.ResolveManagement(m.ctx, creds, cmd.Request)
	checkNoResult(t, value, err, nil)
	value, err = m.runtime.Management.Manage(m.ctx, creds, cmd)
	checkNoResult(t, value, err, nil)
}

func TestBasePayDiagnosis326(t *testing.T) {
	const day = "2026-11-01"
	x := setupDatedAssignment(t, day, "基本工资查阅示例")
	policy := x.h.b.call("GET", "/api/v1/assignment-policies", nil, "", 200)
	x.h.b.call("POST", "/api/v1/assignment-policies", planBody{"expectedVersion": policy["version"], "row": planBody{"id": f.NewID(), "category": "Employee", "purpose": "secondary", "mode": "JobOnly", "from": day}}, f.NewID(), 200)
	m := newQueryManager(x.h.f, x.bu)
	main := x.hire["assignment"].(string)
	other := x.h.b.call("POST", "/api/v1/departments", departmentCreateBody("SECOND", x.bu), f.NewID(), 201)["departmentId"].(string)
	path := "/api/v1/assignments/" + main
	term := x.h.b.call("GET", path+"?businessAt="+day, nil, "", 200)
	side := x.h.b.call("POST", path+"/additional-assignments", planBody{"expectedSourceVersion": term["sourceVersion"], "from": "2026-11-02", "parallel": false, "job": x.job, "department": other, "notice": "跨部门兼岗"}, f.NewID(), 200)["assignment"].(string)
	grants := "grants?subject=" + m.account
	check := func(post string, amount, history bool, why string) {
		t.Helper()
		status := 404
		if amount {
			status = 200
		}
		m.clerk.call("GET", "/api/v1/compensation/assignments/"+post+"/base-pay/context?businessAt=2026-11-02", nil, "", status)
		realHistory, err := x.h.f.runtime.Compensation.PayHistoryAccess(x.h.f.ctx, resultCredentials(t, m.clerk), post)
		must(t, err)
		if realHistory != history {
			t.Fatalf("历史权限=%v，应为 %v", realHistory, history)
		}
		for _, purpose := range []string{"basepay", "basepay-history"} {
			want := amount
			if purpose == "basepay-history" {
				want = history
			}
			query := grants + "&panel=diagnosis&source=" + purpose
			v := viewMgmt(t, m.root, query+"&record="+post)
			if len(v.Inquiry) != 1 || v.Inquiry[0].ID != post || len(v.Grants) != 0 || strings.Contains(v.Diagnosis, "已取得此项查阅权限") != want || (!want && !strings.Contains(v.Diagnosis, why)) {
				t.Fatalf("%s 权限核对不符，预期 %v %s，实际 %s", purpose, want, why, v.Diagnosis)
			}
			m.clerk.call("GET", "/api/v1/access/"+query+"&record="+post, nil, "", 403)
		}
	}
	search := viewMgmt(t, m.root, grants+"&panel=diagnosis&source=basepay-history&q=工资查阅示例")
	if len(search.Inquiry) != 2 || search.Diagnosis != "" {
		t.Fatal("主兼岗搜索错漏")
	}
	emp := m.role("employment", "enterprise", m.enterprise)
	current := m.role("basepay", "department", x.dep)
	pay := m.grant(current, main, "duty", nil)
	check(main, false, false, "任职查阅未通过")
	employment := m.grant(emp, main, "duty", nil)
	m.grant(emp, side, "duty", nil)
	check(main, true, false, "历史查阅未通过")
	check(side, false, false, "金额查阅未通过")
	add := func(action string, deny bool, until *time.Time) {
		id := f.NewID()
		_, e := m.admin.Exec(m.ctx, "SELECT access.import_query_grant($1,$2,$3,'migration',$4,ARRAY['amount'],NULL,NULL,NULL,$5,NULL,$6,NULL,NULL,$7)", m.instance, m.account, id, action, main, deny, until)
		if !deny {
			must(t, e)
			return
		}
		var constraint *pgconn.PgError
		if !errors.As(e, &constraint) || constraint.Code != "23514" || constraint.ConstraintName != "pay_scope_predicate" || m.scalar("SELECT count(*) FROM access.grant_assignment WHERE grant_id=$1", id) != 0 {
			t.Fatal("非法的定向拒绝应在入库时整笔拦截", e)
		}
	}
	add("basepay.history", false, nil)
	check(main, true, true, "")
	cmd := a.ManagementCommand{Instance: m.instance, Request: f.NewID(), Operation: "grant.revoke", Subject: m.account, ID: pay, Revision: 1}
	raw, err := json.Marshal(m.root.call("POST", "/api/v1/access/preview", cmd, "", 200))
	must(t, err)
	if strings.Count(string(raw), "失去查阅权限") != 2 || !strings.Contains(string(raw), "基本工资历史") {
		t.Fatalf("预览须同时说明金额和历史 %s", raw)
	}
	check(main, true, true, "")
	for _, policy := range [][2]string{{"fields", current.Fields}, {"scope", current.Scope}} {
		impact := viewMgmt(t, m.root, "roles?object="+policy[1]+"&panel=references&state=impact").Impact
		if impact == nil || impact.Token == "" || impact.Grants != 1 {
			t.Fatal("金额查阅职责的引用不符", policy[0], impact)
		}
		disable := a.ManagementCommand{Instance: m.instance, Request: f.NewID(), Operation: "version.disable", Version: &a.Definition{Kind: policy[0]}, ID: policy[1], Revision: 1, ImpactToken: impact.Token}
		result, e := json.Marshal(m.root.call("POST", "/api/v1/access/preview", disable, "", 200))
		must(t, e)
		text := string(result)
		if strings.Count(text, "失去查阅权限") != 2 || !strings.Contains(text, "基本工资历史") || !strings.Contains(text, "基本工资金额") || strings.Contains(text, "缺少可核对的具体对象") {
			t.Fatalf("停用 %s 须预览同岗金额及历史查阅的变化 %s", policy[0], result)
		}
		check(main, true, true, "")
	}
	m.revoke(pay)
	check(main, false, false, "金额查阅未通过")
	until := time.Now().Add(-time.Second)
	add("basepay.read", false, &until)
	check(main, false, false, "金额查阅未通过")
	end := time.Now().Add(time.Hour)
	proxy := m.grant(current, main, "proxy", &end)
	check(main, true, true, "")
	// The storage contract rejects a directed amount denial. Check
	// the rejection here and the kernel's deny priority separately.
	add("basepay.read", true, nil)
	check(main, true, true, "")
	m.revoke(proxy)
	otherPay := m.role("basepay.history", "enterprise", m.enterprise)
	otherGrant := m.grant(otherPay, side, "duty", nil)
	check(main, false, false, "代理已撤回")
	check(side, true, true, "")
	m.revoke(otherGrant)
	// The selected clerk still has the history rule. Wait at the
	// administrator's final session update while amount access ends.
	waitExpiry := func(role a.Definition, post string, continuous bool) {
		t.Helper()
		var boundary time.Time
		must(t, m.admin.QueryRow(m.ctx, "SELECT clock_timestamp()+interval '4 seconds'").Scan(&boundary))
		m.grant(role, post, "proxy", &boundary)
		tx, e := m.admin.Begin(m.ctx)
		must(t, e)
		defer tx.Rollback(m.ctx)
		_, e = tx.Exec(m.ctx, "SELECT session_id FROM access.session WHERE instance_id=$1 AND principal_id=$2 FOR UPDATE", m.instance, m.root.subject)
		must(t, e)
		type receipt struct {
			status int
			data   planBody
			err    error
		}
		done := make(chan receipt, 1)
		go func() {
			status, data, err := m.root.response("GET", "/api/v1/access/"+grants+"&panel=diagnosis&source=basepay-history&record="+main, nil, "")
			done <- receipt{status, data, err}
		}()
		waitForBlockedTransaction(t, m.fixture, tx.Conn().PgConn().PID())
		var waiting bool
		must(t, tx.QueryRow(m.ctx, "SELECT clock_timestamp()<$1::timestamptz AND EXISTS(SELECT FROM pg_stat_activity WHERE pg_backend_pid()=ANY(pg_blocking_pids(pid)) AND query ILIKE '%FROM access.session%FOR UPDATE%')", boundary).Scan(&waiting))
		if !waiting {
			t.Fatal("金额权限到期前未等到最终会话更新")
		}
		_, e = tx.Exec(m.ctx, "SELECT pg_sleep_until($1::timestamptz)", boundary)
		must(t, e)
		must(t, tx.Commit(m.ctx))
		got := <-done
		must(t, got.err)
		if continuous {
			if got.status != 200 || !strings.Contains(got.data["diagnosis"].(string), "已取得此项查阅权限") {
				t.Fatalf("始终有权，诊断不应失效 %d %v", got.status, got.data["code"])
			}
			return
		}
		if got.status != 403 || got.data["code"] != "ACCESS_DENIED" || got.data["inquiry"] != nil || got.data["diagnosis"] != nil {
			t.Fatal("金额权限到期后不应交付旧历史查阅结论", got.status, got.data["code"])
		}
	}
	waitExpiry(current, main, false)
	check(main, false, false, "代理已到期")
	both := m.grant(otherPay, main, "duty", nil)
	waitExpiry(otherPay, side, true)
	waitExpiry(current, main, true)
	check(main, true, true, "")
	detail := viewMgmt(t, m.root, grants+"&record="+both)
	found := false
	for _, g := range detail.Grants {
		if g.ID == both {
			if !strings.Contains(strings.Join(g.Diagnosis, " "), "基本工资历史") {
				t.Fatal("缺少历史查阅依据", g.Diagnosis)
			}
			found = true
		} else if len(g.Diagnosis) != 0 {
			t.Fatal("其他授予不应带出诊断")
		}
	}
	if !found {
		t.Fatal("未定位所选授予")
	}
	m.revoke(employment)
	check(main, false, false, "任职查阅未通过")

	// An ended secondary assignment no longer has a current department.
	// Complete directed grants still cover its published historical segment.
	m.grant(otherPay, side, "duty", nil)
	oldPath := "/api/v1/assignments/" + side
	oldHead := x.h.b.call("GET", oldPath+"?businessAt=2026-11-05", nil, "", 200)
	x.h.b.call("POST", oldPath+"/end", planBody{"expectedSourceVersion": oldHead["sourceVersion"], "date": "2026-11-05", "meaning": "last-active", "notice": "兼岗结束"}, f.NewID(), 200)
	check(side, true, true, "")
	ended := viewMgmt(t, m.root, grants+"&panel=diagnosis&source=basepay-history&record="+side)
	if ended.Inquiry[0].DepartmentName != "" || ended.Inquiry[0].Last != "2026-11-05" {
		t.Fatal("离岗后沿用原部门")
	}
}

func TestInquiryPages326(t *testing.T) {
	x := jointPayrollNamed(t, "合成人员0000")
	for i := 1; i <= 21; i++ {
		x.hire326(i)
	}
	m := newQueryManager(x.f, x.sample.bu)
	path := "grants?subject=" + m.account + "&panel=diagnosis&source=basepay-history&q=合成人员"
	first := viewMgmt(t, m.root, path)
	second := viewMgmt(t, m.root, path+"&page=1")
	if len(first.Inquiry) != 20 || len(second.Inquiry) != 2 || first.Total != 22 || second.Total != 22 || second.Page != 1 {
		t.Fatalf("查询跨页人数 %d %d %d %d", len(first.Inquiry), len(second.Inquiry), first.Total, second.Total)
	}
	seen := map[string]bool{}
	for _, row := range append(first.Inquiry, second.Inquiry...) {
		if row.ID == "" || seen[row.ID] {
			t.Fatal("翻页重复或缺失任职")
		}
		seen[row.ID] = true
	}
	selected := second.Inquiry[0].ID
	single := viewMgmt(t, m.root, path+"&page=1&record="+selected)
	if len(single.Inquiry) != 1 || single.Inquiry[0].ID != selected || !strings.Contains(single.Diagnosis, "任职查阅未通过") {
		t.Fatal("第二页查阅的任职不符")
	}
	if !reflect.DeepEqual(second.Inquiry, viewMgmt(t, m.root, path+"&page=1").Inquiry) || !reflect.DeepEqual(first.Inquiry, viewMgmt(t, m.root, path).Inquiry) {
		t.Fatal("返回后结果顺序变化")
	}
}

// A duty is not evidence that payroll, enrollment and tax originals
// were supplied. Inspect the real grants used by the new employer.
func checkStatutoryDiagnosis326(m *managementFixture, subject, taxRead string, contributions []string, paySubject, balance, group string) {
	t := m.t
	t.Helper()
	check := func(account, id, action string, expected ...string) a.ManagedGrant {
		t.Helper()
		view := viewMgmt(t, m.root, "grants?subject="+account+"&panel=grants&record="+id)
		for _, g := range view.Grants {
			if g.ID != id {
				continue
			}
			note := strings.Join(g.Diagnosis, " ")
			if g.Subject != account || g.State != "active" || !slices.Contains(g.Actions, action) || !strings.Contains(note, "无法确认具体办理结果") || strings.Contains(note, "已取得此项查阅权限") {
				t.Fatalf("授予明细不得把角色当作办理结论 %s %s", action, note)
			}
			for _, word := range expected {
				if !strings.Contains(note, word) {
					t.Fatalf("%s 明细未提示核对%s", action, word)
				}
			}
			return g
		}
		t.Fatalf("未返回所选授予 %s", action)
		return a.ManagedGrant{}
	}
	check(subject, taxRead, "tax.read", "扣缴主体", "所得月份", "税账", "扣缴登记", "原件")
	if len(contributions) != 2 || contributions[0] == contributions[1] {
		t.Fatal("应分别登记社保和住房公积金账户")
	}
	for _, id := range contributions {
		check(subject, id, "contribution.read", "经办账户", "参缴月", "凭据", "个人缴费依据", "单位承担金额")
	}
	seen := check(paySubject, balance, "payroll.accumulator.read", "支付主体", "薪资组", "所属月", "归组分摊", "累计查阅")
	if seen.Attribution == nil || len(seen.Attribution.Groups) != 1 || seen.Attribution.Groups[0].ID != group {
		t.Fatal("明细未对应指定薪资组")
	}
}

// Hold the interval between loading the fixture and the first automatic
// statistics run open for the duration of the two real directory requests.
func TestFreshQueryRules327(t *testing.T) {
	tr := new(trace326)
	db := freshWithProbe(t, "2020-01-01", false, tr)
	rule := bootstrap.FirstHireRuleInput{Version: "T02-employee-1", From: "2026-11-01"}
	must(t, bootstrap.Initialize(db.ctx, db.admin, bootstrap.InitInput{
		Instance: db.instance, EnterpriseCode: "LOCAL", EnterpriseName: "本地验证企业", Login: "admin", Password: db.password,
		PersonnelProfile: "registrar", PersonalProfileFixture: true, HireIdentityFixture: true, EmploymentFixture: true, FirstHireRule: &rule,
	}))
	admin := db.login("admin", db.password)
	reader := db.login("reader", db.readPassword)
	for _, tc := range []struct {
		client        *browser
		want, targets int
	}{{reader, 403, 0}, {admin, 200, 3}} {
		tr.bindings.Store(nil)
		tc.client.call("POST", "/api/v1/personnel/directory/query", planBody{"page": 1, "pageSize": 20}, "", tc.want)
		checkGrantRead327(t, db, tr, tc.client.subject, tc.targets)
	}
}

// Measure the actual binding query and parameters as the application role,
// including empty probes. The same query follows version locking in payroll.
func checkGrantRead327(t *testing.T, db *fixture, tr *trace326, subject string, minTargets int) {
	t.Helper()
	q := tr.bindings.Load()
	if q == nil || len(q.Args) != 2 || q.Args[0] != db.instance || q.Args[1] != subject {
		t.Fatal("没有取得本人的查阅授权查询")
	}
	ctx := db.ctx
	tx, err := db.runtime.Pool.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	var grants, targets int
	must(t, tx.QueryRow(ctx, `SELECT count(*), count(t.grant_id) FILTER (WHERE a.principal_id=$2)
 FROM access.grant_assignment a LEFT JOIN access.query_target t USING(instance_id,grant_id)
 WHERE a.instance_id=$1`, q.Args...).Scan(&grants, &targets))
	if grants <= targets || targets < minTargets || minTargets == 0 && targets != 0 {
		t.Fatalf("缺少无关授权或查阅目标分布不符，总数 %d，查阅 %d", grants, targets)
	}
	_, err = tx.Exec(ctx, "PREPARE bindings327(uuid,uuid) AS "+q.SQL)
	must(t, err)
	for _, mode := range []string{"force_custom_plan", "force_generic_plan"} {
		_, err = tx.Exec(ctx, "SET LOCAL plan_cache_mode="+mode)
		must(t, err)
		for _, table := range []string{"grant_assignment", "grant_revision"} {
			rows, err := tx.Query(ctx, "EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) EXECUTE bindings327($1,$2)", pgx.QueryExecModeSimpleProtocol, q.Args[0], q.Args[1])
			must(t, err)
			n := visits326(t, rows, table)
			t.Logf("bindings table=%s mode=%s visits=%.0f grants=%d targets=%d", table, mode, n, grants, targets)
			// Allow alternatives that scan this whole fixture a few times.
			// Before statistics, 280 grants triggered 78,400 assignment scans.
			if n > 16*float64(grants) || (targets > 0 && n == 0) {
				t.Errorf("查阅授权访问异常 %s %s %.0f，授权总数 %d", table, mode, n, grants)
			}
		}
	}
	_, err = tx.Exec(ctx, "DEALLOCATE bindings327")
	must(t, err)
}
