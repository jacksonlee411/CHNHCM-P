//go:build integration

package bootstrap_test

import (
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// All people share the payer, definition, groups and month. Counts use only
// the candidate under examination, even when a different person already settled.
func TestPayrollGroupSettlement223(t *testing.T) {
	const month = "2027-04"
	const first = "2027-04-01"
	base := newPayrollNamed(t, "MONTH", "117 合成单组")
	base.permitPayroll()
	ga := base.payGroup("117-A", "CALENDAR", 10)
	gb := base.payGroup("117-B", "CALENDAR", 10)
	period := base.memberCalendar(ga, month, "", "", "")["periodId"].(string)
	base.memberCalendar(gb, month, "", "", "")
	base.declare226(base.sample.entity, "withholding")
	base.declare226(base.sample.entity, "contribution")
	base.mapping(1, "")
	newPerson := func(name string) *payrollCase {
		x := *base
		x.sample.person = x.b.call("POST", "/api/v1/persons", planBody{"submissionId": f.NewID(), "name": name, "primaryDocument": planBody{"kind": "passport", "number": f.NewID()}}, "", 200)["id"].(string)
		x.sample.hire = x.b.call("POST", "/api/v1/hires", planBody{"person": x.sample.person, "employer": x.sample.entity, "department": x.sample.dep, "job": x.sample.job, "grade": x.grade, "arrival": first, "location": x.sample.locations[0], "notice": "117 合成任用"}, f.NewID(), 200)
		x.id = x.sample.hire["assignment"].(string)
		x.term = payrollAPI + "/assignments/" + x.id
		x.pay = "/api/v1/compensation/assignments/" + x.id + "/base-pay"
		x.f.exec("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT $1,$2,$3,unnest(ARRAY['read','history','first','adjust','correct','withdraw','use'])", x.f.instance, x.b.subject, x.id)
		return &x
	}
	split, dual, unpaid := newPerson("117 合成分摊"), newPerson("117 合成双岗"), newPerson("117 合成迟薪")
	side := dual.secondPost(first)
	base.membership(ga, first, "117 单组", "")
	split.b.call("POST", split.term+"/membership", planBody{"from": first, "basis": "117 分摊", "shares": []planBody{{"groupId": ga["id"], "percent": "60"}, {"groupId": gb["id"], "percent": "40"}}}, f.NewID(), 200)
	dual.membership(ga, first, "117 主岗归甲", "")
	side.membership(gb, first, "117 兼岗归乙", "")
	later := unpaid.membership(ga, "2027-04-16", "117 后段归甲", "")
	unpaid.membership(gb, first, "117 无金额段归乙", later["revision"].(string))
	base.award("FIRST", first, "8000", nil)
	split.award("FIRST", first, "8000", nil)
	dual.award("FIRST", first, "6000", nil)
	side.award("FIRST", first, "2000", nil)
	unpaid.award("FIRST", "2027-04-16", "8000", nil)

	m := base.newPeriodClerk()
	pub := *m
	pub.account = m.create("independent-payroll-publisher", m.owner, m.password)
	pub.clerk = base.f.login("independent-payroll-publisher", m.password)
	posts := []*payrollCase{base, split, dual, side, unpaid}
	employment := m.role("employment", "enterprise", m.enterprise)
	history := m.role("basepay.history", "enterprise", m.enterprise)
	for _, x := range posts {
		pub.grant(employment, x.id, "duty", nil)
		pub.grant(history, x.id, "duty", nil)
		if x != base {
			m.grant(employment, x.id, "duty", nil)
			m.grant(history, x.id, "duty", nil)
		}
	}
	read := m.payrollRole("整笔工资查询", "payroll.read")
	run := m.payrollRole("整笔试算", "payroll.run")
	seal := m.payrollRole("按组正式封存", "payroll.seal")
	publish := m.payrollRole("按组发布工资单", "payroll.publish")
	m.groupDuty(read, nil, ga, gb)
	pub.groupDuty(read, nil, ga, gb)
	m.groupDuty(run, nil, ga, gb)
	m.groupDuty(seal, nil, ga)
	pub.groupDuty(publish, nil, ga)
	groupName := map[string]string{ga["id"].(string): "A", gb["id"].(string): "B"}
	for _, sample := range []struct {
		name              string
		x                 *payrollCase
		gross             int
		parts, lineGroups []string
	}{
		{"单组", base, 8000, []string{"主/A/2027-04-01/2027-05-01/100"}, []string{"主/A"}},
		{"六四分摊", split, 8000, []string{"主/A/2027-04-01/2027-05-01/60", "主/B/2027-04-01/2027-05-01/40"}, []string{"主/A", "主/B"}},
		{"主兼岗", dual, 8000, []string{"主/A/2027-04-01/2027-05-01/100", "兼/B/2027-04-01/2027-05-01/100"}, []string{"主/A", "兼/B"}},
		{"无金额前段", unpaid, 4000, []string{"主/B/2027-04-01/2027-04-16/100", "主/A/2027-04-16/2027-05-01/100"}, []string{"主/A"}},
	} {
		x := sample.x
		x.assess226(month, fmt.Sprint(sample.gross), "0")
		cmd := planBody{"periodId": period}
		single := x == base
		beforePrepare := func(key string) [3]int {
			return [3]int{
				x.f.scalar("SELECT count(*) FROM payroll.settlement_candidate WHERE instance_id=$1 AND person_id=$2 AND period_id=$3", x.f.instance, x.sample.person, period),
				x.f.scalar("SELECT count(*) FROM payroll.trial h JOIN payroll.trial_original o ON (o.instance_id,o.trial_id)=(h.instance_id,h.id) WHERE h.instance_id=$1 AND o.person_id=$2 AND h.period_id=$3", x.f.instance, x.sample.person, period),
				x.f.scalar("SELECT count(*) FROM payroll.settlement_receipt WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3", x.f.instance, m.account, key),
			}
		}
		viewPath := x.term + "/settlement?periodId=" + period
		if v := m.clerk.call("GET", viewPath, nil, "", 200); v["canSeal"] != single {
			t.Fatalf("%s 准备动作 %v", sample.name, v["canSeal"])
		}
		if !single {
			key := f.NewID()
			before := beforePrepare(key)
			m.clerk.call("POST", x.term+"/settlement/prepare", cmd, key, 403)
			after := beforePrepare(key)
			if after != before {
				t.Fatalf("%s 拒绝准备前后候选/试算/回执 %v/%v", sample.name, before, after)
			}
			t.Logf("%s 拒绝准备 request=%s before=%v after=%v", sample.name, key, before, after)
		}
		preparer := x.b
		if single {
			preparer = m.clerk
			stale := preparer.call("POST", x.term+"/settlement/prepare", cmd, f.NewID(), 200)
			staleID := stale["id"].(string)
			trialID := stale["trials"].([]any)[0].(planBody)["id"].(string)
			x.b.call("POST", payrollAPI+"/trials/"+trialID+"/cancel", planBody{}, "", 200)
			row := settlementRow(preparer, viewPath, "candidates", staleID)
			if row["canConfirm"] == true || row["canCancel"] != true || row["needsRecalculation"] != true {
				t.Fatal("原试算已取消的候选只应允许取消", staleID)
			}
			target := planBody{"periodId": period, "candidateId": staleID}
			preparer.call("POST", x.term+"/settlement/confirm", target, f.NewID(), 409)
			preparer.call("POST", x.term+"/settlement/cancel", target, f.NewID(), 200)
		}
		c := preparer.call("POST", x.term+"/settlement/prepare", cmd, f.NewID(), 200)["id"].(string)
		var original p.Settlement
		must(t, x.f.admin.QueryRow(x.f.ctx, "SELECT payroll.candidate_original_result(instance_id,id) FROM payroll.settlement_candidate WHERE instance_id=$1 AND id=$2 AND person_id=$3 AND period_id=$4", x.f.instance, c, x.sample.person, period).Scan(&original))
		if original.ID != c || original.Candidate != c || original.GrossCents != int64(sample.gross*100) {
			t.Fatalf("%s 候选原件或总额不符", sample.name)
		}
		var parts, money, ids []string
		posts := map[string]string{x.id: "主", side.id: "兼"}
		for _, trial := range original.Trials {
			if trial.Person != x.sample.person || trial.PeriodID != period {
				t.Fatalf("%s 试算跨人或工资期", sample.name)
			}
			sql := "SELECT payroll.trial_original_result($1,$2) = (SELECT t FROM jsonb_array_elements(payroll.candidate_original_result($1,$3)->'trials') t WHERE t->>'id'=$2::uuid::text)"
			var same bool
			must(t, x.f.admin.QueryRow(x.f.ctx, sql, x.f.instance, trial.ID, c).Scan(&same))
			if !same {
				t.Fatalf("%s 候选原试算不一致", sample.name)
			}
			ids = append(ids, trial.ID)
			for _, seg := range trial.Attributions {
				if seg.Payer != x.sample.entity || seg.Definition != ga["definitionId"] || seg.Membership == "" || seg.DefinitionRevision == "" || seg.GroupRevision == "" {
					t.Fatalf("%s 原归属身份不完整", sample.name)
				}
				parts = append(parts, fmt.Sprintf("%s/%s/%s/%s/%s", posts[trial.Assignment], groupName[seg.Group], seg.From, seg.Until, seg.Percent))
			}
			for _, line := range trial.Lines {
				if line.Member == nil {
					t.Fatalf("%s 工资行缺归属", sample.name)
				}
				money = append(money, posts[trial.Assignment]+"/"+groupName[line.Member.Group.ID])
			}
		}
		slices.Sort(parts)
		slices.Sort(sample.parts)
		slices.Sort(money)
		slices.Sort(sample.lineGroups)
		if !slices.Equal(parts, sample.parts) || !slices.Equal(money, sample.lineGroups) {
			t.Fatalf("%s 原归属/金额行 %v %v", sample.name, parts, money)
		}

		check := func(n [2]int) {
			t.Helper()
			if got := x.settlementCounts(period, c); got != n {
				t.Fatalf("%s 按候选计数 %v 预期 %v", sample.name, got, n)
			}
		}
		confirm := maps.Clone(cmd)
		confirm["candidateId"] = c
		check([2]int{})
		candidate := func() planBody {
			return settlementRow(m.clerk, viewPath, "candidates", c)
		}
		if v := candidate(); v["canConfirm"] == true || (v["canCancel"] == true) != single {
			t.Fatalf("%s 所选候选的操作不符", sample.name)
		}
		var sealB string
		if !single {
			m.clerk.call("POST", x.term+"/settlement/confirm", confirm, f.NewID(), 403)
			cancelled := x.b.call("POST", x.term+"/settlement/prepare", cmd, f.NewID(), 200)["id"].(string)
			if x == split {
				// This old trial has no segment list. Both monetary shares cover every working day.
				cancelled = x.legacyCandidate(cancelled, func(p.AttributionSegment) bool { return true }).ID
			}
			cancel := planBody{"periodId": period, "candidateId": cancelled}
			key := f.NewID()
			m.clerk.call("POST", x.term+"/settlement/cancel", cancel, key, 403)
			if x.f.scalar("SELECT count(*) FROM payroll.candidate_cancellation WHERE instance_id=$1 AND id=$2", x.f.instance, cancelled) != 0 ||
				beforePrepare(key)[2] != 0 || settlementRow(m.clerk, viewPath, "candidates", cancelled)["state"] != "PENDING" || x.settlementCounts(period, cancelled) != [2]int{} {
				t.Fatal("拒绝取消后候选、取消记录、封存或回执不符", cancelled)
			}
			check([2]int{})
			sealB = m.groupDuty(seal, nil, gb)
			cancelKey := f.NewID()
			m.clerk.call("POST", x.term+"/settlement/cancel", cancel, cancelKey, 200)
			m.clerk.call("POST", x.term+"/settlement/cancel", cancel, cancelKey, 200)
			if x.f.scalar("SELECT count(*) FROM payroll.candidate_cancellation WHERE instance_id=$1 AND id=$2", x.f.instance, cancelled) != 1 ||
				beforePrepare(cancelKey)[2] != 1 || settlementRow(m.clerk, viewPath, "candidates", cancelled)["state"] != "CANCELLED" || x.settlementCounts(period, cancelled) != [2]int{} {
				t.Fatal("取消及重送的原件不符", cancelled)
			}
			if v := candidate(); v["canConfirm"] == true || v["canCancel"] != true || v["needsRecalculation"] == true {
				t.Fatal("补乙后旧候选应仅可取消", c)
			}
			if x == unpaid {
				partial := x.legacyCandidate(c, func(part p.AttributionSegment) bool { return part.Group == gb["id"] })
				cmd := planBody{"periodId": period, "candidateId": partial.ID}
				m.clerk.call("POST", x.term+"/settlement/cancel", cmd, f.NewID(), 404)
				m.clerk.call("POST", x.term+"/settlement/confirm", cmd, f.NewID(), 404)
				rows, _ := m.clerk.call("GET", viewPath, nil, "", 200)["candidates"].([]any)
				if slices.ContainsFunc(rows, func(row any) bool { return row.(planBody)["id"] == partial.ID }) || x.settlementCounts(period, partial.ID) != [2]int{} {
					t.Fatal("按组经办需有完整的原归属才能查到或办理候选", partial.ID)
				}
				settlementRow(x.b, viewPath, "candidates", partial.ID)
				t.Logf("旧候选=%s 仅后半月有归属及金额行，按组经办 404、(0,0)，企业经办可查原号", partial.ID)
			}
			t.Logf("%s 取消同一 candidate=%s 拒绝 request=%s 取消/回执=0/0；补权 request=%s 取消/回执=1/1，两次封存/工资单=0/0", sample.name, cancelled, key, cancelKey)
			if x == split {
				prepareKey := f.NewID()
				scoped := m.clerk.call("POST", x.term+"/settlement/prepare", cmd, prepareKey, 200)
				x.settlementDutyRace(m, period, "revoke-first", sealB, x.term+"/settlement/confirm", confirm, f.NewID(), 403)
				check([2]int{})
				totals := beforePrepare(prepareKey)
				m.clerk.call("POST", x.term+"/settlement/prepare", cmd, prepareKey, 403)
				sealB = m.groupDuty(seal, nil, gb)
				replayed := m.clerk.call("POST", x.term+"/settlement/prepare", cmd, prepareKey, 200)
				if replayed["id"] != scoped["id"] || beforePrepare(prepareKey) != totals {
					t.Fatal("补权重送准备应保留候选、试算和原请求回执", scoped["id"])
				}
			}
		}
		sealKey := f.NewID()
		sealed := x.importPriorAs(m.clerk, c, sealKey)["id"].(string)
		check([2]int{1, 0})
		if single {
			for _, actor := range []*browser{m.clerk, x.b} {
				if view := actor.call("GET", viewPath, nil, "", 200); view["canPrepareBonus"] == true {
					t.Fatal("仅封存了常规工资且无奖金变动时不应显示准备奖金单发", sealed)
				}
			}
		}
		if !single {
			m.revoke(sealB)
			m.clerk.call("POST", x.term+"/settlement/confirm", confirm, sealKey, 403)
			check([2]int{1, 0})
			if settlementRow(m.clerk, viewPath, "results", sealed)["id"] != sealed {
				t.Fatal("撤封存权后整笔仍应可读")
			}
			sealB = m.groupDuty(seal, nil, gb)
		}
		if same := m.clerk.call("POST", x.term+"/settlement/confirm", confirm, sealKey, 200); same["id"] != sealed {
			t.Fatal("补回封存权后须重送到原封存号", sealed)
		}
		var sameTrials bool
		must(t, x.f.admin.QueryRow(x.f.ctx, "SELECT (payroll.sealed_original_result($1,$2)->'trials')=(payroll.candidate_original_result($1,$3)->'trials')", x.f.instance, sealed, c).Scan(&sameTrials))
		if !sameTrials {
			t.Fatalf("%s 封存未保留候选全部原试算", sample.name)
		}
		slipPath := payrollAPI + "/results/" + sealed + "/publish"
		m.clerk.call("POST", slipPath, planBody{}, f.NewID(), 403)
		check([2]int{1, 0})
		if v := settlementRow(pub.clerk, viewPath, "results", sealed); (v["canPublish"] == true) != single {
			t.Fatalf("%s 发布动作不符", sample.name)
		}
		var publishB string
		if !single {
			pub.clerk.call("POST", slipPath, planBody{}, f.NewID(), 403)
			check([2]int{1, 0})
			if x == split {
				// Open the selected original while the B proxy is active. Its expiry
				// removes publication without removing read access or the original.
				var until time.Time
				must(t, x.f.admin.QueryRow(x.f.ctx, "SELECT clock_timestamp() + interval '6 seconds'").Scan(&until))
				proxy := pub.groupDuty(publish, &until, gb)
				if settlementRow(pub.clerk, viewPath, "results", sealed)["canPublish"] != true {
					t.Fatal("代理期内应能发布")
				}
				x.settlementDutyRace(&pub, period, "expiry", proxy, slipPath, planBody{}, f.NewID(), 403)
				pub.clerk.call("POST", slipPath, planBody{}, f.NewID(), 403)
				check([2]int{1, 0})
			}
			publishB = pub.groupDuty(publish, nil, gb)
		}
		slipKey := f.NewID()
		var issued planBody
		if x == split {
			issued = x.settlementDutyRace(&pub, period, "save-first", publishB, slipPath, planBody{}, slipKey, 200)
		} else {
			issued = pub.clerk.call("POST", slipPath, planBody{}, slipKey, 200)
		}
		slip := issued["id"]
		check([2]int{1, 1})
		if !single {
			if x != split {
				pub.revoke(publishB)
			}
			pub.clerk.call("POST", slipPath, planBody{}, slipKey, 403)
			check([2]int{1, 1})
			publishB = pub.groupDuty(publish, nil, gb)
		}
		if replay := pub.clerk.call("POST", slipPath, planBody{}, slipKey, 200); replay["id"] != slip || replay["resultId"] != sealed {
			t.Fatalf("%s 重送未返回原工资单", sample.name)
		}
		check([2]int{1, 1})
		if !single {
			m.revoke(sealB)
			pub.revoke(publishB)
		}
		t.Logf("%s person=%s period=%s candidate=%s trials=%v sealed=%s slip=%s gross=%d parts=%v lines=%v counts=(0,0)/(1,0)/(1,1)", sample.name, x.sample.person, period, c, ids, sealed, slip, sample.gross, parts, money)
	}
}

func (x *payrollCase) settlementCounts(period, candidate string) [2]int {
	x.t.Helper()
	var n [2]int
	err := x.f.admin.QueryRow(x.f.ctx, `SELECT count(r.id),count(s.id)
		FROM payroll.sealed_result r LEFT JOIN payroll.payslip s ON (s.instance_id,s.result_id)=(r.instance_id,r.id)
		WHERE r.instance_id=$1 AND r.candidate_id=$2 AND r.person_id=$3 AND r.period_id=$4`,
		x.f.instance, candidate, x.sample.person, period).Scan(&n[0], &n[1])
	must(x.t, err)
	return n
}

// Order two real HTTP transactions at the grant row or at the selected wage.
// In the expiry case publication has already used the proxy before waiting.
func (x *payrollCase) settlementDutyRace(m *queryManager, period, order, grant, path string, input planBody, key string, want int) planBody {
	x.t.Helper()
	type result struct {
		status int
		body   planBody
		err    error
	}
	start := func(b *browser, path string, in any, key string) <-chan result {
		done := make(chan result, 1)
		go func() {
			status, body, err := b.response("POST", path, in, key)
			done <- result{status, body, err}
		}()
		return done
	}
	revoke := func() <-chan result {
		cmd := a.ManagementCommand{Operation: "grant.revoke", Instance: x.f.instance, Subject: m.account, ID: grant, Revision: 1, Request: f.NewID()}
		return start(m.root, "/api/v1/access/commands", cmd, "")
	}
	lock, err := x.f.admin.Begin(x.f.ctx)
	must(x.t, err)
	defer lock.Rollback(x.f.ctx)
	var save, withdrawal <-chan result
	if order == "revoke-first" {
		_, err = lock.Exec(x.f.ctx, "SELECT grant_id FROM access.grant_assignment WHERE instance_id=$1 AND grant_id=$2 FOR UPDATE", x.f.instance, grant)
		must(x.t, err)
		withdrawal = revoke()
	} else {
		_, err = lock.Exec(x.f.ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "payroll/settle/"+x.f.instance+"/"+x.sample.person+"/"+period)
		must(x.t, err)
		save = start(m.clerk, path, input, key)
	}
	blocker := lock.Conn().PgConn().PID()
	waitForBlockedTransaction(x.t, x.f, blocker)
	var first uint32
	must(x.t, x.f.admin.QueryRow(x.f.ctx, "SELECT pid FROM pg_stat_activity WHERE datname=current_database() AND $1::int=ANY(pg_blocking_pids(pid)) LIMIT 1", blocker).Scan(&first))
	if order == "expiry" {
		waitForStoredGrantExpiry(x.t, x.f, lock, grant)
	} else {
		if order == "revoke-first" {
			save = start(m.clerk, path, input, key)
		} else {
			withdrawal = revoke()
		}
		waitForBlockedTransaction(x.t, x.f, first)
	}
	must(x.t, lock.Commit(x.f.ctx))
	if withdrawal != nil {
		got := <-withdrawal
		if got.err != nil || got.status != 200 {
			x.t.Fatalf("%s 收回职责 HTTP %d %v %v", order, got.status, got.body, got.err)
		}
	}
	got := <-save
	if got.err != nil || got.status != want {
		x.t.Fatalf("%s 保存 HTTP %d 预期 %d，%v %v", order, got.status, want, got.body, got.err)
	}
	x.t.Logf("%s grant=%s request=%s 首会话=%d HTTP=%d", order, grant, key, first, got.status)
	return got.body
}

func (m *queryManager) groupDuty(role string, until *time.Time, groups ...planBody) string {
	m.t.Helper()
	spec := &a.PayrollScope{Payer: a.ScopeValue{ID: groups[0]["employerId"].(string)}, Definition: a.ScopeValue{ID: groups[0]["definitionId"].(string)}}
	for _, group := range groups {
		spec.Groups = append(spec.Groups, a.ScopeValue{ID: group["id"].(string)})
	}
	cmd := a.ManagementCommand{Operation: "grant.issue", Subject: m.account, Source: "duty", Role: role, ConfigID: role, Attribution: spec}
	if until != nil {
		cmd.Source, cmd.Until = "proxy", until
	}
	return m.cmd(m.root, cmd, 200)["target"].(string)
}

func settlementRow(b *browser, path, collection, id string) planBody {
	b.f.t.Helper()
	rows, _ := b.call("GET", path, nil, "", 200)[collection].([]any)
	for _, raw := range rows {
		r := raw.(planBody)
		if r["id"] == id {
			return r
		}
	}
	b.f.t.Fatalf("%s 缺原号 %s", collection, id)
	return nil
}

func TestPendingSettlementMemberChange223(t *testing.T) {
	const month, day = "2027-04", "2027-04-01"
	x := newPayrollNamed(t, "MONTH", "待确认工资新增兼岗")
	side := x.secondPost(day)
	x.award("FIRST", day, "8000", nil)
	x.mapping(1, "")
	period := x.period(month, "CALENDAR")
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226(month, "8000", "0")
	m := x.newPeriodClerk()
	m.grant(m.role("employment", "enterprise", m.enterprise), side.id, "duty", nil)
	m.grant(m.role("basepay.history", "enterprise", m.enterprise), side.id, "duty", nil)
	m.groupDuty(m.payrollRole("工资原件核对", "payroll.read"), nil, x.group)
	cmd := planBody{"periodId": period}
	prefix := x.term + "/settlement/"
	view := x.term + "/settlement?periodId=" + period
	candidate := x.b.call("POST", prefix+"prepare", cmd, f.NewID(), 200)["id"].(string)
	before := settlementRow(m.clerk, view, "candidates", candidate)
	if before["needsRecalculation"] == true || before["canConfirm"] == true || before["canCancel"] == true {
		t.Fatal("只读核对人应能查看当前有效的单岗工资")
	}
	side.membership(x.group, day, "本期同组兼岗", "")
	side.award("FIRST", day, "2000", nil)
	for _, actor := range []*browser{x.b, m.clerk} {
		row := settlementRow(actor, view, "candidates", candidate)
		if row["grossCents"] != 800000.0 || len(row["trials"].([]any)) != 1 ||
			row["needsRecalculation"] != true || row["canConfirm"] == true || (row["canCancel"] == true) != (actor == x.b) {
			t.Fatal("新增有工资的任职后，原候选须保留原金额和任职，两名经办人均应看到需重新计算")
		}
	}
	x.b.call("POST", prefix+"confirm", planBody{"periodId": period, "candidateId": candidate}, f.NewID(), 409)
	if x.settlementCounts(period, candidate) != [2]int{} {
		t.Fatal("核对或拒绝确认原候选后新增了封存或工资单")
	}
}

func TestPayrollGroupCorrection223(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "合成跨组更正")
	first := x.award("FIRST", "2027-04-01", "8000", nil)
	x.mapping(1, "")
	period := x.period("2027-04", "CALENDAR")
	x.declare226(x.sample.entity, "withholding")
	x.declare226(x.sample.entity, "contribution")
	x.assess226("2027-04", "8000", "0")
	prefix := x.term + "/settlement/"
	view := x.term + "/settlement?periodId=" + period
	prepare := planBody{"periodId": period}
	confirm := func(v planBody) planBody { return planBody{"periodId": period, "candidateId": v["id"]} }
	stale := x.b.call("POST", prefix+"prepare", prepare, f.NewID(), 200)
	staleID := stale["id"].(string)
	originalTax := stale["tax"].(planBody)["revision"]
	x.historicalAssessment("/api/v1/tax/assignments/"+x.id+"/assessment?month=2027-04", planBody{
		"expectedRevision": originalTax, "authorityId": x.sample.entity, "region": "上海合成样本",
		"basisKind": "SYNTHETIC", "evidence": "更正本期税额", "amount": "125", "gross": "8000",
	}, f.NewID(), 200)
	row := settlementRow(x.b, view, "candidates", staleID)
	if row["needsRecalculation"] != true || row["canConfirm"] == true || row["canCancel"] != true ||
		row["tax"].(planBody)["revision"] != originalTax || row["netCents"] != 800000.0 {
		t.Fatal("税务依据更正后应保留原工资、提示重新计算并仅允许取消")
	}
	x.b.call("POST", prefix+"confirm", confirm(stale), f.NewID(), 409)
	if x.settlementCounts(period, staleID) != [2]int{} {
		t.Fatal("过期候选不得新增封存或工资单")
	}
	x.b.call("POST", prefix+"cancel", confirm(stale), f.NewID(), 200)
	x.assess226("2027-04", "8000", "0")
	initial := x.b.call("POST", prefix+"prepare", prepare, f.NewID(), 200)
	old := x.importPriorPublication(initial["id"].(string))
	membership := old["trials"].([]any)[0].(planBody)["attributions"].([]any)[0].(planBody)["membershipRevision"].(string)
	b := x.payGroup("NEXT-223", "CALENDAR", 10)
	x.memberCalendar(b, "2027-04", "", "", "")
	x.membership(b, "2027-04-01", "本期转乙", membership)
	corrected := x.award("CORRECT", "2027-04-01", "8200", first)
	x.assess226("2027-04", "8200", "0")
	draft := x.b.call("POST", prefix+"prepare", prepare, f.NewID(), 200)

	m := x.newPeriodClerk()
	read := m.payrollRole("更正整笔查阅", "payroll.read")
	run := m.payrollRole("更正试算", "payroll.run")
	seal := m.payrollRole("更正确认", "payroll.seal")
	pub := m.payrollRole("更正发单", "payroll.publish")
	readA := m.groupDuty(read, nil, x.group)
	m.groupDuty(read, nil, b)
	m.groupDuty(run, nil, b)
	m.groupDuty(seal, nil, b)
	draftID := draft["id"].(string)
	if row := settlementRow(m.clerk, view, "candidates", draftID); row["canConfirm"] == true || row["canCancel"] != true {
		t.Fatal("前版甲只有读权，可取消本版但不能确认更正")
	}
	m.clerk.call("POST", prefix+"confirm", confirm(draft), f.NewID(), 403)
	if x.settlementCounts(period, draftID)[0] != 0 {
		t.Fatal("缺前版试算权时新增封存")
	}
	m.groupDuty(run, nil, x.group)
	key := f.NewID()
	next := x.importPriorAs(m.clerk, draftID, key)
	if next["previous"] != old["id"] || next["grossDeltaCents"] != 20000.0 || x.settlementCounts(period, draftID)[0] != 1 {
		t.Fatal("乙组获权重送旧封存，须保留甲组前版及差额 200 元")
	}
	m.revoke(readA)
	m.clerk.call("POST", prefix+"confirm", confirm(draft), key, 404)
	if rows := m.clerk.call("GET", view, nil, "", 200)["results"]; rows != nil {
		t.Fatal("撤前版读权后不能回显更正差额", rows)
	}
	if x.settlementCounts(period, draftID)[0] != 1 {
		t.Fatal("失去读权后重送改变了原件")
	}
	m.groupDuty(read, nil, x.group)
	if again := m.clerk.call("POST", prefix+"confirm", confirm(draft), key, 200); again["id"] != next["id"] {
		t.Fatal("补回前版读权后未返回原封存")
	}

	publisher := *m
	publisher.account = m.create("correction-slip-reader", m.owner, m.password)
	publisher.clerk = x.f.login("correction-slip-reader", m.password)
	publisher.grant(m.role("employment", "enterprise", m.enterprise), x.id, "duty", nil)
	publisher.grant(m.role("basepay.history", "enterprise", m.enterprise), x.id, "duty", nil)
	readOriginal := publisher.groupDuty(read, nil, x.group)
	oldPub := publisher.groupDuty(pub, nil, x.group)
	olderPath := payrollAPI + "/results/" + old["id"].(string) + "/publish"
	older := settlementRow(publisher.clerk, view, "results", old["id"].(string))
	if older["canPublish"] == true {
		t.Fatal("看不见后继也不能首次发布已过期的封存")
	}
	publisher.clerk.call("POST", olderPath, planBody{}, f.NewID(), 409)
	if x.settlementCounts(period, initial["id"].(string))[1] != 0 {
		t.Fatal("旧封存首次发布不应新增工资单")
	}
	publisher.revoke(oldPub)
	publisher.groupDuty(read, nil, b)
	publisher.groupDuty(pub, nil, b)
	nextPath := payrollAPI + "/results/" + next["id"].(string) + "/publish"
	publishKey := f.NewID()
	slip := publisher.clerk.call("POST", nextPath, planBody{}, publishKey, 200)
	raiseAgain := x.award("CORRECT", "2027-04-01", "8400", corrected)
	x.assess226("2027-04", "8400", "0")
	last := x.b.call("POST", prefix+"prepare", prepare, f.NewID(), 200)
	x.importPriorPublication(last["id"].(string))
	again := publisher.clerk.call("POST", nextPath, planBody{}, publishKey, 200)
	if again["id"] != slip["id"] || again["resultId"] != next["id"] || x.settlementCounts(period, draftID)[1] != 1 {
		t.Fatal("有后继时重送应查回同一张已发工资单")
	}
	// A was cancelled once, then sealed. R2 in B references the A result
	// and was published. R3 in B was never published. R4's actual delta is
	// B-only, but the preceding slip is still R2, not R3.
	fourthAward := x.award("CORRECT", "2027-04-01", "8600", raiseAgain)
	x.assess226("2027-04", "8600", "0")
	fourth := x.b.call("POST", prefix+"prepare", prepare, f.NewID(), 200)
	current := x.importPriorPublication(fourth["id"].(string))
	currentID := current["id"].(string)
	currentPath := payrollAPI + "/results/" + currentID + "/publish"
	if row := settlementRow(publisher.clerk, view, "candidates", staleID); row["state"] != "CANCELLED" {
		t.Fatal("获权时须保留已取消的准备", row["state"])
	}
	publisher.revoke(readOriginal)
	if row := settlementRow(publisher.clerk, view, "results", currentID); row["canPublish"] == true || row["grossDeltaCents"] != 20000.0 {
		t.Fatal("本次差额可查，必要前单不可读时不得发布", row["grossDeltaCents"], row["canPublish"])
	}
	requireHidden := func() {
		t.Helper()
		screen := publisher.clerk.call("GET", view, nil, "", 200)
		if screen["slips"] != nil {
			t.Fatal("前单受限时回显了发单记录")
		}
		rows, _ := screen["candidates"].([]any)
		for _, row := range rows {
			if row.(planBody)["id"] == staleID {
				t.Fatal("已撤的无关甲组准备仍可见")
			}
		}
	}
	requireHidden()
	issue := f.NewID()
	publisher.clerk.call("POST", currentPath, planBody{}, issue, 404)
	if x.settlementCounts(period, fourth["id"].(string))[1] != 0 {
		t.Fatal("前单受限时产生新单")
	}
	readOriginal = publisher.groupDuty(read, nil, x.group)
	replacement := publisher.clerk.call("POST", currentPath, planBody{}, issue, 200)
	if replacement["replaces"] != slip["id"] {
		t.Fatal("必须替代实际前单")
	}
	publisher.revoke(readOriginal)
	requireHidden()
	publisher.clerk.call("POST", currentPath, planBody{}, issue, 404)
	if x.settlementCounts(period, fourth["id"].(string))[1] != 1 {
		t.Fatal("前单失权重送不得重复发单")
	}
	publisher.groupDuty(read, nil, x.group)
	if replay := publisher.clerk.call("POST", currentPath, planBody{}, issue, 200); replay["id"] != replacement["id"] {
		t.Fatal("补权后必须取原工资单")
	}
	// This new synthetic publication deliberately has inconsistent
	// evidence. No update or deletion of any original is allowed.
	x.award("CORRECT", "2027-04-01", "8800", fourthAward)
	x.assess226("2027-04", "8800", "0")
	fifth := x.b.call("POST", prefix+"prepare", prepare, f.NewID(), 200)
	x.f.exec(`CREATE FUNCTION public.mismatch326() RETURNS trigger LANGUAGE plpgsql AS $$
        BEGIN NEW.previous_result:=NEW.id; RETURN NEW; END $$`)
	x.f.exec("CREATE TRIGGER mismatch326 BEFORE INSERT ON payroll.sealed_result FOR EACH ROW EXECUTE FUNCTION public.mismatch326()")
	fifthResult, seedError := x.restoreOriginal(x.b.subject, period, fifth["id"].(string), f.NewID())
	must(t, seedError)
	x.f.exec("DROP TRIGGER mismatch326 ON payroll.sealed_result")
	x.f.exec("DROP FUNCTION public.mismatch326()")
	if body := x.b.call("GET", view, nil, "", 409); body["results"] != nil || body["slips"] != nil {
		t.Fatal("前件矛盾仍回显工资")
	}
	x.b.call("POST", payrollAPI+"/results/"+fifthResult.ID+"/publish", planBody{}, f.NewID(), 409)
	if x.settlementCounts(period, fifth["id"].(string))[1] != 0 {
		t.Fatal("前件矛盾产生工资单")
	}
	t.Logf("更正前版=%v 候选=%s 本版=%v 后继候选=%v 工资单=%v 缺甲试算 403 封存 0，补权封存 1，旧版首次发单 409 工资单 0，已发重送 1", old["id"], draftID, next["id"], last["id"], slip["id"])
}
