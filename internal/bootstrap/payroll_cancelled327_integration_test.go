//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestRegularCancelled327(t *testing.T) { runRegularPayrollJoint(t, jointCancelled327) }

type cancelledPayroll327 struct {
	x, side    *payrollCase
	manager    *queryManager
	taxClerk   *browser
	http       jointTaxHTTP
	proposed   p.ProposalCommand
	assessment tax.EvaluateRequest
	receipt    func(*browser, string, string, string, string, string)
	counts     func() int
}

func (s cancelledPayroll327) operator(login string, actions ...string) (*queryManager, string) {
	x := s.x
	m := *s.manager
	password := f.NewID()
	m.account = m.create(login, m.owner, password)
	m.clerk = m.login(login, password)
	for _, purpose := range []string{"employment", "basepay.history"} {
		m.grant(m.role(purpose, "enterprise", m.enterprise), x.id, "duty", nil)
	}
	enterprise := a.Definition{TargetKind: "enterprise", TargetID: m.enterprise}
	firstIssue(m.managementFixture, m.account, firstRole(enterprise, "legalentity.read", "name", ""), nil)
	firstIssue(m.managementFixture, m.account, firstRole(enterprise, "legalpurpose.check", "rule", ""), nil)
	read := m.groupDuty(m.payrollRole(login+" 查阅", "payroll.read"), nil, x.group)
	for _, action := range actions {
		m.groupDuty(m.payrollRole(login+" "+action, action), nil, x.group)
	}
	return &m, read
}

func (s cancelledPayroll327) path() string { return "payroll/assignments/" + s.x.id + "/settlement" }

func (s cancelledPayroll327) action(b *browser, action string, cmd p.SettlementCommand) p.Settlement {
	t := s.x.t
	t.Helper()
	key := f.NewID()
	url := "/api/v1/" + s.path() + "/" + action
	send := func() p.Settlement {
		t.Helper()
		data, err := json.Marshal(cmd)
		must(t, err)
		var input planBody
		must(t, json.Unmarshal(data, &input))
		got := b.call("POST", url, input, key, 200)
		data, err = json.Marshal(got)
		must(t, err)
		var out p.Settlement
		must(t, json.Unmarshal(data, &out))
		return out
	}
	row := send()
	before := s.counts()
	again := send()
	if !f.ValidID(row.ID) || !reflect.DeepEqual(row, again) || s.counts() != before {
		t.Fatal("工资重送不一致", action, row.ID)
	}
	kind := "candidate"
	if action == "confirm" {
		kind = "result"
	}
	s.receipt(b, key, action, kind, row.ID, row.ID)
	t.Log("工资办理和原号查回", action, key, row.ID, row.NetCents)
	return row
}

func (s cancelledPayroll327) proposal(dual bool, b *browser) p.SettlementCommand {
	x := s.x
	t := x.t
	t.Helper()
	request := s.proposed
	request.Trials = []string{b.call("POST", x.term+"/trials", planBody{"periodId": request.Period}, f.NewID(), 200)["id"].(string)}
	if dual {
		request.Trials = append(request.Trials, s.side.run(request.Period, f.NewID())["id"].(string))
	}
	var proposal p.Proposal
	key := f.NewID()
	s.http(b, "payroll/assignments/"+x.id+"/income-proposals", key, request, &proposal, 200)
	s.receipt(b, key, "create", "proposal", proposal.ID, proposal.Revision)
	input := s.assessment
	input.Proposal, input.Revision = proposal.ID, proposal.Revision
	key = f.NewID()
	var ref tax.AssessmentRef
	s.http(s.taxClerk, "tax/assignments/"+x.id+"/assessment?month=2025-07", key, input, &ref, 200)
	var receipt tax.Receipt
	s.http(s.taxClerk, "tax/command-receipts/"+key, "", nil, &receipt, 200)
	if !f.ValidID(ref.ID) || receipt.Original.ID != ref.ID || receipt.Assignment != x.id || receipt.Month != "2025-07" {
		t.Fatal("个税评估原号不符")
	}
	t.Log("重新试算、拟发、评估", request.Trials, proposal.ID, ref.ID)
	return p.SettlementCommand{Period: request.Period, Proposal: proposal.ID, Revision: proposal.Revision, Assessment: ref.ID, Member: ref.Member}
}

func (s cancelledPayroll327) exercise(first p.Settlement, firstTax string, approved planBody, previous candidateBasis327, recheck func() candidateBasis327) {
	x, side := s.x, s.side
	t, period := x.t, s.proposed.Period
	t.Helper()
	view := x.term + "/settlement?periodId=" + period
	var old []string
	var last p.SettlementCommand
	seen := map[string]bool{}
	mark := func(id string) {
		t.Helper()
		if !f.ValidID(id) || seen[id] {
			t.Fatal("旧件缺号或重复", id)
		}
		seen[id] = true
	}
	for i := range 3 {
		row, assessment := first, firstTax
		if i > 0 {
			command := s.proposal(true, x.b)
			last = command
			row = s.action(x.b, "prepare", command)
			assessment = command.Assessment
		}
		if row.Regular == nil || row.Period != period || row.GrossCents != 2000000 || row.NetCents != 1804650 || len(row.Trials) != 2 || row.Previous != "" {
			t.Fatal("双岗原准备不符", row.ID, row.NetCents)
		}
		mark(row.ID)
		mark(row.Regular.Proposal)
		mark(assessment)
		s.originalTax(row, assessment, previous, true)
		var posts []string
		for _, trial := range row.Trials {
			mark(trial.ID)
			posts = append(posts, trial.Assignment)
		}
		if !slices.Contains(posts, side.id) || !slices.Contains(posts, x.id) {
			t.Fatal("候选缺原岗")
		}
		old = append(old, row.ID)
		s.action(x.b, "cancel", p.SettlementCommand{Period: period, Candidate: row.ID})
		if settlementRow(x.b, view, "candidates", row.ID)["state"] != "CANCELLED" {
			t.Fatal("未取消", i)
		}
	}
	const day = "2025-07-01"
	side.award("WITHDRAW", day, "", approved)
	url := "/api/v1/assignments/" + side.id
	post := x.b.call("GET", url+"?businessAt="+day, nil, "", 200)
	x.b.call("POST", url+"/end", planBody{"date": day, "meaning": "first-inactive", "notice": "合成兼岗结束", "expectedSourceVersion": post["sourceVersion"]}, f.NewID(), 200)
	updated := recheck()
	if updated.identity == previous.identity || updated.social == previous.social {
		t.Fatal("兼岗退出后仍是原版")
	}
	x.recover()
	side.recover()
	// Keep the original dual-post operator. A fresh key must go through
	// the actual current-source checks, not replay the cancelled response.
	before := s.counts()
	stale := x.b.hiddenCall327("POST", "/api/v1/"+s.path()+"/prepare", planBody{"periodId": period, "proposalId": last.Proposal, "proposalRevision": last.Revision, "assessmentRevision": last.Assessment, "memberId": last.Member}, f.NewID())
	must(t, stale.err)
	if stale.status != 409 || stale.body["id"] != nil || s.counts() != before {
		t.Fatal("过期两岗采用应拒无新增", stale.status, stale.body["code"])
	}
	t.Log("旧拟发和原评估新号重办拒绝", stale.status, stale.body["code"])
	m, read := s.operator("current-july", "payroll.run", "payroll.seal", "payroll.accumulator.read")
	clerk := m.clerk
	command := s.proposal(false, clerk)
	main := s.action(clerk, "prepare", command)
	current := func(row p.Settlement) {
		t.Helper()
		if len(row.Trials) != 1 || row.Trials[0].Assignment != x.id || row.Previous != "" || row.Period != period || row.Person != x.sample.person || row.Regular == nil || row.Regular.Proposal != command.Proposal || row.Regular.Revision != command.Revision || row.Regular.Current.Tax != 16350 || row.GrossCents != 1200000 || row.NetCents != 1028650 {
			t.Fatal("七月主岗工资不符", row.ID, row.GrossCents, row.NetCents)
		}
		s.originalTax(row, command.Assessment, updated, false)
	}
	current(main)
	for _, id := range old {
		if settlementRow(x.b, view, "candidates", id)["state"] != "CANCELLED" {
			t.Fatal("原经办查不到旧工资")
		}
	}
	check := func(state string, original p.Settlement, slip string) {
		t.Helper()
		desk := clerk.call("GET", view, nil, "", 200)
		if strings.Contains(fmt.Sprint(desk), side.id) {
			t.Fatal("带出兼岗", state)
		}
		for _, id := range old {
			if strings.Contains(fmt.Sprint(desk), id) {
				t.Fatal("带出已取消的旧工资", state)
			}
		}
		data, err := json.Marshal(desk)
		must(t, err)
		var contents p.SettlementView
		must(t, json.Unmarshal(data, &contents))
		if contents.Month != "2025-07" || contents.CanPublish || contents.NeedsReview {
			t.Fatal("本期月份、发单权限或核实状态错误", state)
		}
		if state == "待办" {
			if len(contents.Candidates) != 1 || len(contents.Results) != 0 {
				t.Fatal("本期准备或封存数不符")
			}
			row := contents.Candidates[0]
			if row.ID != main.ID || row.State != "PENDING" || !row.CanConfirm || !row.CanCancel || row.NeedsRecalculation {
				t.Fatal("主岗准备缺失或不可办理", row.ID, row.State, row.CanConfirm, row.CanCancel, row.NeedsRecalculation)
			}
			current(row)
		} else {
			if len(contents.Candidates) != 2 || len(contents.Results) != 1 {
				t.Fatal("取消、重办及封存数不符", state)
			}
			states := map[string]string{main.ID: "CANCELLED", original.Candidate: "CONFIRMED"}
			for _, row := range contents.Candidates {
				if states[row.ID] == "" || states[row.ID] != row.State || row.CanConfirm || row.CanCancel {
					t.Fatal("主岗准备状态错误", row.ID, row.State)
				}
				delete(states, row.ID)
				current(row)
			}
			result := contents.Results[0]
			if result.ID != original.ID || result.Candidate != original.Candidate || result.State != "SEALED" || result.CanPublish {
				t.Fatal("原封存号、状态或发单分权错误", state)
			}
			current(result)
		}
		if slip == "" && len(contents.Slips) != 0 || slip != "" && (len(contents.Slips) != 1 || contents.Slips[0].ID != slip || contents.Slips[0].Result != original.ID || contents.Slips[0].Replaces != "") {
			t.Fatal("首张工资单原号、前单不符", state)
		}
		t.Log(state, "获权准备", len(contents.Candidates))
		s.compare(clerk, view, state, old, desk)
	}
	check("待办", main, "")
	cmd := p.SettlementCommand{Period: period, Candidate: main.ID}
	s.action(clerk, "cancel", cmd)
	again := s.action(clerk, "prepare", command)
	current(again)
	if again.ID == main.ID {
		t.Fatal("取消后未新办")
	}
	cmd.Candidate = again.ID
	confirmed := s.action(clerk, "confirm", cmd)
	current(confirmed)
	check("已封", confirmed, "")
	publisher, _ := s.operator("issue-july", "payroll.publish")
	link := payrollAPI + "/results/" + confirmed.ID + "/publish"
	issue := f.NewID()
	slip := publisher.clerk.call("POST", link, planBody{}, issue, 200)
	replay := publisher.clerk.call("POST", link, planBody{}, issue, 200)
	if !f.ValidID(fmt.Sprint(slip["id"])) || slip["resultId"] != confirmed.ID || slip["replaces"] != nil || slip["id"] != replay["id"] {
		t.Fatal("首张实发工资单或重送不符", slip)
	}
	check("已发", confirmed, slip["id"].(string))
	m.revoke(read)
	activity := sessionTimes326(clerk)
	for _, path := range []string{view, view + "&passive=true", view} {
		denied := clerk.hiddenCall327("GET", path, nil, "")
		must(t, denied.err)
		if (denied.status != 404 && denied.status != 403) || sessionTimes326(clerk) != activity || denied.body["results"] != nil || denied.body["candidates"] != nil || denied.body["slips"] != nil {
			t.Fatal("撤权后仍交付原工资或续期", denied.status)
		}
		for _, value := range []string{confirmed.ID, slip["id"].(string), again.ID, main.ID, x.sample.person, command.Proposal, "1028650"} {
			if strings.Contains(fmt.Sprint(denied.body), value) {
				t.Fatal("撤权后仍可读取工资明细")
			}
		}
		t.Log("撤销工资查阅后拒绝且未续期", path != view, denied.status)
	}
}

type candidateBasis327 struct{ identity, social string }

// A payroll projection deliberately omits M11 identifiers. Compare the
// immutable link to the assessment returned to the separate tax operator.
func (s cancelledPayroll327) originalTax(row p.Settlement, ref string, expected candidateBasis327, dual bool) {
	t, h := s.x.t, s.x.f
	t.Helper()
	if row.Regular.Assessment != "" || row.Tax.Revision != "" || h.scalar(`SELECT count(*) FROM payroll.regular_candidate c JOIN tax.regular_assessment r
 ON (r.instance_id,r.revision,r.proposal_id,r.proposal_revision,r.contribution_revision)=(c.instance_id,c.tax_revision,c.proposal_id,c.proposal_revision,c.contribution_revision)
 WHERE c.instance_id=$1 AND c.candidate_id=$2 AND c.proposal_id=$3 AND c.proposal_revision=$4 AND c.tax_revision=$5
 AND r.identity_revision=$6 AND c.contribution_revision=$7`, h.instance, row.Candidate, row.Regular.Proposal, row.Regular.Revision, ref, expected.identity, expected.social) != 1 {
		t.Fatal("工资端税务信息遮罩或实际采用不符", dual)
	}
	// The earlier employment in June stays in history. Count only July,
	// checking both the original identity and the actual assessment slices.
	for index, id := range []string{s.x.id, s.side.id} {
		count := h.scalar(`SELECT count(*) FROM tax.assignment_use a JOIN tax.source_assignment_use b
 ON (a.instance_id,a.assignment_id,a.source_id,a.employer_id)=(b.instance_id,b.assignment_id,b.source_id,b.employer_id)
 WHERE a.instance_id=$1 AND a.revision=$2 AND b.revision=$3 AND a.assignment_id=$4 AND a.period @> DATE '2025-07-01' AND b.period @> DATE '2025-07-01'`, h.instance, ref, expected.identity, id)
		if index == 0 || dual {
			if count != 1 {
				t.Fatal("原税收身份及评估未采用对应七月任职段", dual, index, count)
			}
		} else if count != 0 || h.scalar(`SELECT (SELECT count(*) FROM tax.assignment_use WHERE instance_id=$1 AND revision=$2 AND assignment_id=$4 AND period && daterange('2025-07-01','2025-08-01'))+
 (SELECT count(*) FROM tax.source_assignment_use WHERE instance_id=$1 AND revision=$3 AND assignment_id=$4 AND period && daterange('2025-07-01','2025-08-01'))`, h.instance, ref, expected.identity, id) != 0 {
			t.Fatal("兼岗退出后仍采用当月兼岗")
		}
	}
}
