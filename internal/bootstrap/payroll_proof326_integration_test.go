//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	c "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Alter only the projected row inside a separate read transaction. The
// booking, two previous proof chains and stored originals remain untouched.
type appliedProbe326 struct {
	pgx.Tx
	revision, variant string
	hits              int
}

func (p *appliedProbe326) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "FROM tax.applied_proof WHERE") && len(args) == 2 && args[1] == p.revision {
		switch p.variant {
		case "absent":
			sql += " AND kind<>'housing'"
		case "ceiling":
			sql = strings.Replace(sql, ",ceiling", ",ceiling+CASE WHEN kind='housing' THEN 1 ELSE 0 END", 1)
		case "proof":
			sql = strings.Replace(sql, "proof_revision::text", "CASE WHEN kind='housing' THEN revision::text ELSE proof_revision::text END", 1)
		case "account":
			sql = strings.Replace(sql, "account_id::text", "CASE WHEN kind='housing' THEN revision::text ELSE account_id::text END", 1)
		}
		p.hits++
	}
	if strings.Contains(sql, "FROM contribution.obligation_line l JOIN contribution.obligation_account") && len(args) >= 2 && args[1] == p.revision {
		expr := "e.income_year=2025"
		if p.variant == "one" {
			sql = strings.Replace(sql, expr, "CASE WHEN a.kind='housing' THEN e.income_year<>2025 ELSE e.income_year=2025 END", 1)
		}
		if p.variant == "all" {
			sql = strings.Replace(sql, expr, "e.income_year<>2025", 1)
		}
		p.hits++
	}
	return p.Tx.Query(ctx, sql, args...)
}
func recheckProofs326(t *testing.T, with jointTaxSession, result, revision, charges string) {
	t.Helper()
	for _, name := range []string{"absent", "ceiling", "proof", "account", "one", "all", "intact"} {
		err := with(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
			if name == "intact" {
				return op.CheckAdoption(ctx, result)
			}
			tx, e := dbtx.Require(ctx)
			if e != nil {
				return e
			}
			probe := &appliedProbe326{Tx: tx, variant: name, revision: revision}
			if name == "one" || name == "all" {
				probe.revision = charges
			}
			e = op.CheckAdoption(dbtx.With(ctx, probe), result)
			if e == nil || tax.IsAdoptionChanged(e) || probe.hits == 0 {
				return fmt.Errorf("原件错读 %s 查询 %d 次，核对结果 %v", name, probe.hits, e)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("复核 %s 失败 %v", name, err)
		}
	}
}

// Exercise the adopted transfer after the old departure is republished.
// The 2025 rehire is already effective. Cancelling it now must fail.
// This is the existing M12 component fixture with simulated X03/M02.
// All employment changes and contributions use real owners and storage.
func TestTransferPublication326(t *testing.T) {
	cc := newContributionCase(t)
	cc.setup(false)
	b, db := cc.h.b, cc.h.f
	const start = "2025-08-01"
	const month = "2025-08"
	period := f.Period{From: start, Until: "2025-09-01"}
	old := cc.h.create("OLD326", "CN", "legal_person")["id"].(string)
	b.call("POST", "/api/v1/legal-entities/"+old+"/purposes", planBody{"expectedVersion": "", "row": planBody{"id": f.NewID(), "role": "employer", "kind": "declaration", "basis": "原雇主", "from": "2024-01-01"}}, f.NewID(), 200)
	v := &contributor{original: map[string]c.QuoteResult{}, results: map[string]c.AllocationResult{}}
	v.person = b.call("POST", "/api/v1/persons", planBody{"submissionId": f.NewID(), "name": "调入后撤回", "primaryDocument": planBody{"kind": "passport", "number": "TEST-VACANCY326"}}, "", 200)["id"].(string)
	hire := planBody{"person": v.person, "employer": old, "bu": cc.bu, "department": cc.department, "job": cc.job, "arrival": "2024-01-01", "notice": "原聘用"}
	prior := b.call("POST", "/api/v1/hires", hire, f.NewID(), 200)
	path := "/api/v1/assignments/" + prior["assignment"].(string)
	version := func() any { return b.call("GET", path+"?businessAt=2025-07-31", nil, "", 200)["sourceVersion"] }
	left := b.call("POST", path+"/leave", planBody{"date": start, "meaning": "first-inactive", "notice": "原聘用届满", "expectedSourceVersion": version()}, f.NewID(), 200)
	hire["employer"], hire["arrival"], hire["notice"] = cc.entity, start, "跨单位调入"
	hire["rehireOf"] = planBody{"action": left["action"], "revision": left["revision"]}
	joined := b.call("POST", "/api/v1/hires", hire, f.NewID(), 200)
	v.main = joined["assignment"].(string)
	v.jobs = []string{v.main}
	v.source = b.call("GET", "/api/v1/assignments/"+v.main+"?businessAt="+start, nil, "", 200)["sourceVersion"].(string)
	cc.people = append(cc.people, v)
	declared := int64(2200000)
	command := c.DetermineRequest{Assignment: v.main, Month: month, RequestID: f.NewID()}
	for _, kind := range []string{"pension", "medical", "unemployment", "injury", "housing"} {
		scheme := "social"
		if kind == "housing" {
			scheme = "housing"
		}
		account := cc.accounts[scheme]
		reg := cc.save("enrollment", c.SourceValue{Authority: cc.entity, Period: period, Enrollment: &c.EnrollmentInput{Account: account.ID, AccountVersion: account.Revision, Person: v.person, Assignment: v.main, AssignmentSource: v.source, Kind: kind, Eligibility: "enrolled", IncomeYear: 2025, Declared: &declared}}, c.Source{})
		v.regs = append(v.regs, reg)
		command.Enrollments = append(command.Enrollments, reg.Revision)
	}
	cc.run(func(ctx context.Context) error { _, e := cc.s.Determine(ctx, cc.g, command); return e })
	proofs := make(map[string]c.Source)
	for _, l := range cc.quote(v, month).Lines {
		if l.EmployeeCents == 0 {
			continue
		}
		if l.Kind != "housing" {
			proofs[l.Kind] = cc.evidence(v, month, l.Kind, l.EmployeeCents, c.Source{})
			continue
		}
		reg := v.regs[4]
		proofs[l.Kind] = cc.save("proof", c.SourceValue{Period: period, Authority: cc.entity, Proof: &c.ProofInput{Enrollment: reg.ID, EnrollmentVersion: reg.Revision, Origin: "synthetic", Event: f.NewID(), Line: l.Kind, Version: f.NewID(), Status: "paid", BusinessDay: "2025-08-25", Amount: &l.EmployeeCents}}, c.Source{})
	}
	request := apply135(cc.quote(v, month))
	cc.run(func(ctx context.Context) error { _, e := cc.s.ReserveAndApply(ctx, request); return e })
	check := func(ctx context.Context) error { return cc.s.CheckAdoption(ctx, request.Result) }
	cc.run(check)
	// A posting-only correction before departure must not sever the
	// predecessor named by the recorded rehire.
	dep := departmentCreateBody("OLDMOVE", cc.bu)
	dep["effectiveDate"] = "2024-01-01"
	other := b.call("POST", "/api/v1/departments", dep, f.NewID(), 201)["departmentId"]
	cfg := b.call("GET", "/api/v1/assignment-policies", nil, "", 200)
	b.call("POST", "/api/v1/assignment-policies", planBody{"expectedVersion": cfg["version"], "row": planBody{"id": f.NewID(), "category": "Employee", "purpose": "transfer", "mode": "JobOnly", "from": "2024-01-01"}}, f.NewID(), 200)
	b.call("POST", path+"/transfers", planBody{"expectedSourceVersion": version(), "businessDate": "2025-07-01", "department": other, "job": cc.job, "insert": true, "notice": "追补原单位调动"}, f.NewID(), 200)
	if db.scalar(`SELECT count(*) FROM staffing.assignment_head h JOIN staffing.assignment_member m USING(instance_id,assignment_id,version) WHERE m.action_id=$1 AND m.revision<>$2`, left["action"], left["revision"]) != 1 {
		t.Fatal("原离职没有随部门变更重新发布")
	}
	cc.run(check)
	rejected := b.call("POST", "/api/v1/employment-actions/"+joined["action"].(string)+"/cancel", planBody{"revision": joined["revision"], "reason": "调入未到岗"}, f.NewID(), 409)
	if rejected["code"] != "HIRE_CANCEL_UNAVAILABLE" {
		t.Fatal("已到岗后不应撤回", rejected)
	}
	cc.run(check)
	// Re-publish the current post, then cite that new version in all
	// five registrations and all four proofs. The initially booked
	// assessment and its original publication must remain verifiable.
	nextPath := "/api/v1/assignments/" + v.main
	b.call("POST", nextPath+"/transfers", planBody{"businessDate": "2025-08-11", "job": cc.job, "department": other, "notice": "调整调入后的部门", "expectedSourceVersion": v.source}, f.NewID(), 200)
	fresh := b.call("GET", nextPath+"?businessAt=2025-08-15", nil, "", 200)["sourceVersion"].(string)
	if fresh == v.source {
		t.Fatal("新单位任职应已重新发布")
	}
	for i, reg := range v.regs {
		val := reg.SourceValue
		updated := *val.Enrollment
		updated.AssignmentSource = fresh
		val.Enrollment = &updated
		v.regs[i] = cc.save("enrollment", val, reg)
	}
	for _, reg := range v.regs {
		proof, ok := proofs[reg.Enrollment.Kind]
		if !ok {
			continue
		}
		val := proof.SourceValue
		updated := *val.Proof
		updated.EnrollmentVersion = reg.Revision
		updated.Version = f.NewID()
		val.Proof = &updated
		cc.save("proof", val, proof)
	}
	if err := cc.tx(check); !c.IsAdoptionChanged(err) {
		t.Fatal("重新登记后应能核实原采用失效", err)
	}
	for _, cause := range []error{pgx.ErrNoRows, errors.New("late-original")} {
		probe := &exitProbe326{cause: cause, current: fresh, original: v.source}
		err := cc.tx(func(ctx context.Context) error {
			tx, e := dbtx.Require(ctx)
			if e != nil {
				return e
			}
			probe.Tx = tx
			return check(dbtx.With(ctx, probe))
		})
		if err == nil || c.IsAdoptionChanged(err) || !probe.hit || !probe.currentOK {
			t.Fatal("原离职证据缺失不得报已变更", cause, err)
		}
	}
}

// Probe the old declaration only after a successful current lookup.
// A failure while resolving the current assignment is a different case.
type exitProbe326 struct {
	pgx.Tx
	cause                         error
	current, original, lastSource string
	currentOK, hit                bool
}

type exitRow326 struct {
	pgx.Row
	probe *exitProbe326
}

func (r exitRow326) Scan(dest ...any) error {
	err := r.Row.Scan(dest...)
	if err == nil && len(dest) == 1 {
		if ok, valid := dest[0].(*bool); valid && *ok {
			r.probe.currentOK = true
		}
	}
	return err
}
func (p *exitProbe326) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, "r.entry_rehire_of_action::text") && len(args) == 7 {
		p.lastSource, _ = args[2].(string)
	}
	if strings.Contains(sql, "staffing.action_exit_evidence saved") {
		switch p.lastSource {
		case p.current:
			return exitRow326{p.Tx.QueryRow(ctx, sql, args...), p}
		case p.original:
			p.hit = p.currentOK
			return faultReceipt135{p.cause}
		}
	}
	return p.Tx.QueryRow(ctx, sql, args...)
}
