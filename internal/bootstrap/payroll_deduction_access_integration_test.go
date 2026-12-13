//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"maps"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	b "chnhcm.local/chnhcm/internal/contexts/benefits/public"
	payrollpg "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

// Observe the real M10 decision before letting the same transaction proceed
// to its ordinary commit check or a calculation conflict and rollback.
type deductionDeadline321 struct {
	a.Guard
	observed     func(a.PayrollOriginFact, a.Decision)
	beforeCommit func()
}

func (g deductionDeadline321) Decide(ctx context.Context, in a.Intent) (a.Decision, error) {
	d, err := g.Guard.Decide(ctx, in)
	if err == nil && in.Action == a.DeductionRead && in.PayrollOrigin != nil {
		g.observed(*in.PayrollOrigin, d)
	}
	return d, err
}

func (g deductionDeadline321) RecordSessionActivity(ctx context.Context) error {
	g.beforeCommit()
	return g.Guard.RecordSessionActivity(ctx)
}

func TestPayrollDeductionAccess321(t *testing.T) {
	const detailed = "个人扣费业务日有多份实际发薪归属，请核对其承接"
	const month, day = "2027-04", "2027-04-20"
	x := newPayrollNamed(t, "MONTH", "321 工资个人扣费读权到期")
	x.award("FIRST", "2027-04-01", "8000", nil)
	x.mapping(1, "")
	x.permitPayroll()
	group := x.payGroup("321-PERSONAL", "CALENDAR", 10)
	other := x.payGroup("321-SPLIT", "CALENDAR", 11)
	period := x.memberCalendar(group, month, "", "", "")["periodId"].(string)
	x.memberCalendar(other, month, "", "", "")
	member := x.membership(group, "2026-11-01", "实际发薪归属", "")
	m := newQueryManager(x.f, x.sample.bu)
	role := func(name string, fields ...string) string {
		t.Helper()
		return m.cmd(m.root, a.ManagementCommand{Operation: "role.add",
			Version:   &a.Definition{Kind: "role", Name: name, EffectiveOn: "1900-01-01", Actions: []string{a.DeductionRead}},
			NewScope:  &a.Definition{Kind: "scope", Name: name + "范围", TargetKind: a.PayrollSourceScope, TargetID: x.id},
			NewFields: &a.Definition{Kind: "fields", Name: name + "字段", Read: fields},
		}, 200)["target"].(string)
	}
	grant := func(id string, until *time.Time) string {
		t.Helper()
		return m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: x.b.subject, Role: id, ConfigID: id, Source: "duty", Until: until}, 200)["target"].(string)
	}
	personal := role("工资持续读个人", a.DeductionAmountField)
	long := grant(personal, nil)
	cost := newPayCost321(x, x.sample.person, x.id, day)
	first := cost.confirm(12000)
	old := x.run(period, f.NewID())
	second := cost.confirm(14000)
	current := x.run(period, f.NewID())
	before := costRows321(x)
	if before != [5]int{2, 0, 2, 2, 0} || old["id"] == current["id"] || first.ID != second.ID || second.Previous != first.Revision {
		t.Fatal("应有两份工资、接收及采用", before)
	}

	check := func(trial planBody, id string, row b.PersonalCost, amount string, visible bool) planBody {
		t.Helper()
		if trial["id"] != id || trial["gross"] != "8000.00" {
			t.Fatal("工资原号或应计不符", trial["id"], trial["gross"])
		}
		var source planBody
		count := 0
		for _, raw := range trial["lines"].([]any) {
			line := raw.(planBody)
			if line["resultItem"] != "BENEFIT_DEDUCTION" {
				continue
			}
			count++
			for _, key := range []string{"employerCents", "employerAmount", "sourceAudit", "recordedAt"} {
				if _, exists := line[key]; exists {
					t.Fatal("工资行意外包含单位或经办字段", key)
				}
			}
			if line["displayAmount"] != amount {
				t.Fatal("个人扣费金额变化", line)
			}
			if !visible {
				if line["benefit"] != nil || line["adoptionId"] != nil || line["componentId"] != nil {
					t.Fatal("失权后仍暴露费用来源", line)
				}
				continue
			}
			source, _ = line["benefit"].(planBody)
			adoption, _ := line["adoptionId"].(string)
			receipt, _ := source["sourceReceiptId"].(string)
			want := planBody{"costId": row.ID, "sourceRevision": row.Revision, "enrollmentId": row.Enrollment,
				"enrollmentRevision": row.EnrollmentSource, "assignmentId": x.id, "assignmentSource": row.AssignmentSource,
				"personId": x.sample.person, "month": month, "businessAt": day, "purpose": a.PersonalDeduction,
				"personalCents": float64(*row.PersonalCents), "adoptionId": adoption, "sourceReceiptId": receipt}
			if !f.ValidID(adoption) || !f.ValidID(receipt) || !maps.Equal(source, want) {
				t.Fatal("个人来源不符或附带未采用字段", source)
			}
		}
		if count != 1 {
			t.Fatal("个人扣费行数", count)
		}
		return source
	}
	oldID, currentID := old["id"].(string), current["id"].(string)
	prior := check(old, oldID, first, "-120.00", true)
	latest := check(current, currentID, second, "-140.00", true)
	if prior["sourceReceiptId"] == latest["sourceReceiptId"] || prior["adoptionId"] == latest["adoptionId"] {
		t.Fatal("两版费用共用了同一接收或采用")
	}
	t.Log("工资、费用、修订、接收、采用", oldID, currentID, first.ID, first.Revision, second.Revision, prior["sourceReceiptId"], latest["sourceReceiptId"], prior["adoptionId"], latest["adoptionId"])
	read := func(visible bool) {
		t.Helper()
		path := payrollAPI + "/trials/"
		left := check(x.b.call("GET", path+oldID+"/replay", nil, "", 200), oldID, first, "-120.00", visible)
		right := check(x.b.call("GET", path+currentID, nil, "", 200), currentID, second, "-140.00", visible)
		if visible && (left["adoptionId"] != prior["adoptionId"] || right["adoptionId"] != latest["adoptionId"] ||
			left["sourceReceiptId"] != prior["sourceReceiptId"] || right["sourceReceiptId"] != latest["sourceReceiptId"]) {
			t.Fatal("读取改变原采用或接收")
		}
	}
	server, err := url.Parse(x.f.server.URL)
	must(t, err)
	cred := a.Credentials{Token: x.b.client.Jar.Cookies(server)[0].Value}
	audited := []string{a.DeductionAmountField, a.EmployerAmountField, "sourceAudit"}
	across := func(name string, row b.PersonalCost, run func(*payrollpg.Store) error, wantStatus int) {
		t.Helper()
		id := role(name, audited...)
		end := time.Now().Add(4 * time.Second)
		grant(id, &end)
		store := *x.f.runtime.Payroll.(*payrollpg.Store)
		original := store.Guard
		var fields []string
		var waited bool
		store.Guard = func(ctx context.Context, tx pgx.Tx, c a.Credentials) (a.Guard, error) {
			g, err := original(ctx, tx, c)
			must(t, err)
			// A separate M13 decision proves both unused fields really were
			// granted at the read and no longer cover a commit at the deadline.
			observer, err := original(ctx, tx, c)
			must(t, err)
			wait := func() {
				if fields == nil || !time.Now().Before(end) {
					t.Fatal("未在到期前完成工资个人扣费读取")
				}
				time.Sleep(time.Until(end))
				waited = true
				assertBenefitFailure(t, observer.ValidateUse(), "ACCESS_DENIED")
			}
			return deductionDeadline321{Guard: g, observed: func(fact a.PayrollOriginFact, d a.Decision) {
				want := a.PayrollOriginFact{Target: a.PayrollOriginTarget{InstanceID: x.f.instance, EnterpriseID: m.enterprise,
					AssignmentID: x.id, AssignmentRevision: row.AssignmentSource, PersonID: x.sample.person, Month: month, Kind: "deduction"},
					RecordID: row.ID, Revision: row.Revision, BusinessAt: day, EnrollmentID: row.Enrollment, EnrollmentRevision: row.EnrollmentSource, Purpose: a.PersonalDeduction}
				if fact != want || !d.Allowed {
					t.Fatal("读权未命中确切原件", fact, d)
				}
				// The workbench checks the same fact for the total and the detail.
				if fields != nil {
					if !slices.Equal(fields, d.ReadFields) {
						t.Fatal("同一费用的两次判定不一致", fields, d.ReadFields)
					}
					return
				}
				fields = slices.Clone(d.ReadFields)
				control, err := a.BenefitCostRead(observer.Bind(ctx), observer, fact)
				must(t, err)
				if !slices.Equal(control.ReadFields, audited) || !time.Now().Before(end) {
					t.Fatal("临时双额及经办读未生效", control)
				}
				// The conflicting write will roll back without session activity.
				// Let its grant expire just after the source decision instead.
				if c.Write {
					wait()
				}
			}, beforeCommit: wait}, nil
		}
		err := run(&store)
		t.Log(name, "到期前工资实用字段", fields, "返回结果", err)
		var fault *f.Fault
		switch wantStatus {
		case 200:
			must(t, err)
		case 409:
			if !errors.As(err, &fault) || fault.Status != 409 || fault.Code != "M10_CONFLICT" || fault.Message != detailed {
				t.Fatal("持续获权应返回具体冲突", err)
			}
		case 403:
			if !errors.As(err, &fault) || fault.Status != 403 || fault.Code != "ACCESS_DENIED" ||
				strings.Contains(fault.Message, "个人扣费") || fault.Field != "" {
				t.Fatalf("到期应拒绝且不返回具体原因 %+v", fault)
			}
		default:
			t.Fatal("未知期望状态", wantStatus)
		}
		if !waited || !slices.Equal(fields, []string{a.DeductionAmountField}) {
			t.Fatal("工资应只采用个人金额", fields)
		}
	}
	across("工资原行临时双额", second, func(s *payrollpg.Store) error {
		v, err := s.ReadTrial(t.Context(), cred, currentID, p.OriginalTrial)
		if err == nil && (v.ID != currentID || v.Gross != "8000.00" || !slices.ContainsFunc(v.Lines, func(l p.Line) bool {
			return l.Benefit != nil && l.Benefit.Adoption == latest["adoptionId"] && l.DisplayAmount == "-140.00"
		})) {
			t.Fatal("到期后丢失工资或获权原件", v.ID)
		}
		return err
	}, 200)
	read(true)
	x.b.call("POST", x.term+"/membership", planBody{"from": "2027-04-16", "correct": true, "expectedVersion": member["revision"],
		"shares": []planBody{{"groupId": group["id"], "percent": "60"}, {"groupId": other["id"], "percent": "40"}}}, f.NewID(), 200)
	across("工资提示临时双额", second, func(s *payrollpg.Store) error {
		v, err := s.Desk(t.Context(), cred, p.DeskQuery{Period: period, Assignment: x.id, Page: 1, Size: 20})
		if err == nil && (len(v.Terms) != 1 || v.Terms[0].Issue != detailed || v.Terms[0].CanRun) {
			t.Fatal("获权时应显示具体冲突", v.Terms)
		}
		return err
	}, 200)
	issue := func(want string) {
		t.Helper()
		desk := x.b.call("GET", payrollAPI+"/workbench?period="+period+"&assignment="+x.id, nil, "", 200)
		term := desk["terms"].([]any)[0].(planBody)
		conflict := x.b.call("POST", x.term+"/trials", planBody{"periodId": period}, f.NewID(), 409)
		if term["issue"] != want || term["canRun"] != false || conflict["message"] != want {
			t.Fatal("工作台和试算提示不符", term["issue"], conflict["message"])
		}
	}
	issue(detailed)
	write := cred
	write.Write, write.CSRF = true, x.b.csrf
	runConflict := func(s *payrollpg.Store) error {
		_, err := s.Run(t.Context(), write, x.id, period, f.NewID())
		return err
	}
	across("冲突仍有个人读", second, runConflict, 409)
	m.cmd(m.root, a.ManagementCommand{Operation: "grant.revoke", Subject: x.b.subject, ID: long, Revision: 1}, 200)
	across("原件个人读一并到期", first, func(s *payrollpg.Store) error {
		_, err := s.ReplayTrial(t.Context(), cred, oldID)
		return err
	}, 403)
	across("冲突个人读一并到期", second, runConflict, 403)
	read(false)
	issue("计薪依据待核")
	grant(personal, nil)
	read(true)
	issue(detailed)
	if after := costRows321(x); after != before {
		t.Fatal("读取、冲突或授权变化留下额外写入", before, after)
	}
	t.Log("工资、批次、费用接收、采用、候选", before, "个人读到期后裁剪，恢复后按原号查回")
}
