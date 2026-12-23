//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	contribdb "chnhcm.local/chnhcm/internal/contexts/contribution/infra/postgres"
	c "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type statutoryAction327 = func(context.Context, a.Guard, *taxdb.Operator) error

// These two clerks act on the same real assignments, first before either
// worker has a personal source, then using the same application contents.
type statutoryAll327 struct {
	home, side         *payrollCase
	transfer           *regularTransfer326
	manager            *managementFixture
	social             *contribdb.Store
	personal, operator *browser
	account, day       string
	with               func(*browser, statutoryAction327) error
}

func (s *statutoryAll327) run(fn statutoryAction327) error { return s.with(s.operator, fn) }

func (s *statutoryAll327) grant(kind, target, action, read, write string) {
	scope := a.Definition{TargetKind: kind, TargetID: target, StatutoryAt: a.OptionalText(s.day)}
	firstIssue(s.manager, s.account, firstRole(scope, action, read, write), nil)
}

func (s *statutoryAll327) facts() [4]int {
	db := s.home.f
	return [4]int{db.scalar("SELECT count(*) FROM contribution.source_record"), db.scalar("SELECT count(*) FROM contribution.command_receipt"), db.scalar("SELECT count(*) FROM tax.source_record"), db.scalar("SELECT count(*) FROM tax.command_receipt")}
}

func (s *statutoryAll327) reject(b *browser, label, code string, fn statutoryAction327) {
	t := s.home.t
	t.Helper()
	before, activity := s.facts(), sessionTimes326(b)
	err := s.with(b, fn)
	var fault *f.Fault
	if !errors.As(err, &fault) || before != s.facts() || activity != sessionTimes326(b) {
		t.Fatal(label, "越权或资料不符仍办结、写入或续期", err)
	}
	status := map[string]int{"CONTRIBUTION_INPUT": 400, "CONTRIBUTION_CHANGED": 409, "CONTRIBUTION_UNAVAILABLE": 404, "M11_PENDING": 409, "M11_ACCESS": 403, "M11_NO_EMPLOYMENT": 409}[code]
	if status == 0 || fault.Status != status || fault.Code != code {
		t.Errorf("%s 应为 %d %s，实际 %d %s", label, status, code, fault.Status, fault.Code)
	}
	t.Log("直办被拒且四表及活动不变", label, fault.Status, fault.Code)
}

func (s *statutoryAll327) source(x *payrollCase) string {
	period := f.Period{From: s.day, Until: "2025-09-01"}
	if x == s.transfer.former {
		period = f.Period{From: "2025-07-01", Until: s.day}
	}
	var source string
	must(s.home.t, s.run(func(ctx context.Context, _ a.Guard, _ *taxdb.Operator) error {
		rows, e := s.social.Posts.StatutoryPeriods(ctx, x.sample.person, period)
		if e != nil {
			return e
		}
		for _, row := range rows {
			if row.Assignment == x.id && row.Person == x.sample.person && row.Employer == x.sample.entity {
				source = row.Source
			}
		}
		return nil
	}))
	if !f.ValidID(source) {
		s.home.t.Fatal("缺对应任职原件")
	}
	return source
}

func (s *statutoryAll327) choices(account string, taxRole bool) {
	t := s.home.t
	other := s.transfer.other
	if other.sample.entity == s.home.sample.entity || s.transfer.newPeer.sample.entity != s.home.sample.entity || s.personal.subject == s.operator.subject {
		t.Fatal("经办或任职对照不成立")
	}
	personalVersions := map[string]string{}
	postVersions := map[string]string{}
	for _, x := range []*payrollCase{s.home, s.side, s.transfer.newPeer} {
		postVersions[x.id] = s.source(x)
		must(t, s.run(func(ctx context.Context, _ a.Guard, _ *taxdb.Operator) error {
			person, e := s.social.People.StatutoryPerson(ctx, x.sample.person)
			if e != nil {
				return e
			}
			if person.ID != x.sample.person || !f.ValidID(person.SourceVersion) {
				t.Fatal("人员来源不符")
			}
			personalVersions[person.ID] = person.SourceVersion
			return nil
		}))
	}
	for _, b := range []*browser{s.personal, s.operator} {
		s.hidden(b, account, s.transfer.other, taxRole)
		if b == s.personal {
			s.hidden(b, account, s.transfer.newPeer, taxRole)
		}
		expected := []*payrollCase{s.home}
		if b == s.operator {
			expected = append(expected, s.transfer.newPeer)
		}
		for _, worker := range append([]*payrollCase{nil}, expected...) {
			purpose, person := "person", ""

			if worker != nil {
				purpose, person = "assignment", worker.sample.person

			}
			must(t, s.with(b, func(ctx context.Context, g a.Guard, op *taxdb.Operator) error {
				var ids []string
				check := func(id, who, accountID, version string, allowed bool) {
					if accountID != account || !f.ValidID(version) || !slices.ContainsFunc(expected, func(x *payrollCase) bool { return x.sample.person == who }) {
						t.Fatal("候选越权或缺版本", purpose, who)
					}
					if worker == nil {
						if who != id || personalVersions[who] != version {
							t.Fatal("人员号不符")
						}
					} else if who != person || id == s.transfer.former.id || id == other.id || version != postVersions[id] {
						t.Fatal("任职或来源不符", who, id)
					}
					if (worker == nil || worker.id == id) && !allowed {
						t.Fatal("未授首建", taxRole, purpose, id)
					}
					ids = append(ids, id)
				}
				if taxRole {
					page, e := op.Choices(ctx, tax.Browse{BusinessAt: s.day, Account: account, Page: 1, Purpose: purpose, Person: person})
					if e != nil {
						return e
					}
					if page.HasMore {
						t.Fatal("个税候选越界")
					}
					for _, v := range page.Items {
						check(v.ID, v.Person, v.Account, v.SourceVersion, v.Capabilities["create"].Allowed)
					}
				} else {
					page, e := s.social.Choices(ctx, g, c.Browse{BusinessAt: s.day, Account: account, Page: 1, Purpose: purpose, Person: person})
					if e != nil {
						return e
					}
					if page.HasMore {
						t.Fatal("参缴候选越界")
					}
					for _, v := range page.Items {
						check(v.ID, v.Person, v.Account, v.SourceVersion, v.Capabilities["create"].Allowed)
					}
				}
				var want []string
				if worker == nil {
					for _, x := range expected {
						want = append(want, x.sample.person)
					}
				} else {
					want = []string{worker.id}
					if worker == s.home {
						want = append(want, s.side.id)
					}
				}
				slices.Sort(want)
				slices.Sort(ids)
				if !slices.Equal(ids, want) {
					t.Fatal("候选范围错误", taxRole, purpose, want, ids)
				}
				t.Log("全部经办、个税、候选类别及件数", b == s.operator, taxRole, purpose, len(ids))
				return nil
			}))
		}
	}
}

// Listing only permitted workers does not establish that a caller
// who already has a person ID cannot list that worker's assignments.
func (s *statutoryAll327) hidden(b *browser, account string, x *payrollCase, taxRole bool) {
	t := s.home.t
	query := func(ctx context.Context, g a.Guard, op *taxdb.Operator) error {
		if taxRole {
			page, e := op.Choices(ctx, tax.Browse{Purpose: "assignment", Person: x.sample.person, Account: account, BusinessAt: s.day, Page: 1})
			if len(page.Items) != 0 || page.HasMore {
				t.Fatal("直接查到其他人扣缴任职")
			}
			return e
		}
		page, e := s.social.Choices(ctx, g, c.Browse{Purpose: "assignment", Person: x.sample.person, Account: account, BusinessAt: s.day, Page: 1})
		if len(page.Items) != 0 || page.HasMore {
			t.Fatal("直接查到其他人或其他户参缴任职")
		}
		return e
	}
	if !taxRole && (b == s.personal || x == s.home) {
		s.reject(b, "指定人以外或其他户任职", "CONTRIBUTION_UNAVAILABLE", query)
	} else {
		must(t, s.with(b, query))
	}
}

func (s *statutoryAll327) noHousing(cmd c.SourceCommand) {
	s.hidden(s.operator, cmd.Enrollment.Account, s.home, false)
	cmd.RequestID = f.NewID()
	s.reject(s.operator, "社保全员越户登记公积金", "CONTRIBUTION_UNAVAILABLE", func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
		got, err := s.social.Maintain(ctx, g, "enrollment", cmd)
		if !reflect.DeepEqual(got, c.Source{}) {
			s.home.t.Fatal("公积金首办未按账户隔离")
		}
		return err
	})
}

func (s *statutoryAll327) enroll(v c.SourceValue) {
	t := s.home.t
	account := v.Enrollment.Account
	s.grant("contribution_account_all", account, "contribution.read", "contributionBasis contributionEmployerAmount", "")
	s.grant("contribution_account_all", account, "contribution.enroll", "", "contributionBasis")
	s.choices(account, false)
	peer, other, former := s.transfer.newPeer, s.transfer.other, s.transfer.former
	makeInput := func(x *payrollCase) c.EnrollmentInput {
		e := *v.Enrollment
		e.Person, e.Assignment, e.AssignmentSource = x.sample.person, x.id, s.source(x)
		if x != former {
			e.IncomeYear, e.Declared = 2024, new(int64(1000000))
		}
		return e
	}
	var result c.Source
	issue := func(e c.EnrollmentInput) statutoryAction327 {
		key := f.NewID()
		return func(ctx context.Context, g a.Guard, _ *taxdb.Operator) error {
			val := v
			val.Enrollment = &e
			var err error
			result, err = s.social.Maintain(ctx, g, "enrollment", c.SourceCommand{RequestID: key, Action: "create", SourceValue: val})
			if err != nil && !reflect.DeepEqual(result, c.Source{}) {
				t.Fatal("参缴拒绝泄露原件")
			}
			return err
		}
	}
	b := makeInput(peer)
	s.reject(s.personal, "参缴指定甲代乙", "CONTRIBUTION_UNAVAILABLE", issue(b))
	s.reject(s.personal, "参缴指定甲代丙", "CONTRIBUTION_UNAVAILABLE", issue(makeInput(other)))
	s.reject(s.operator, "参缴丙不在本单位", "CONTRIBUTION_CHANGED", issue(makeInput(other)))
	s.reject(s.operator, "参缴甲前任职", "CONTRIBUTION_CHANGED", issue(makeInput(former)))
	changed := *v.Enrollment
	changed.AssignmentSource = f.NewID()
	s.reject(s.operator, "参缴任职错版", "CONTRIBUTION_CHANGED", issue(changed))
	changed = *v.Enrollment
	changed.Person = ""
	s.reject(s.operator, "参缴缺人员", "CONTRIBUTION_INPUT", issue(changed))
	create := issue(b)
	after := s.facts()
	after[0]++
	after[1]++
	must(t, s.run(create))
	first := result
	must(t, s.run(create))
	if s.facts() != after || result.ID != first.ID || result.Revision != first.Revision || !f.ValidID(result.Revision) ||
		result.Subject != s.account || result.Period != v.Period || result.Enrollment == nil || result.Enrollment.Person != b.Person || result.Enrollment.Assignment != b.Assignment || result.Enrollment.AssignmentSource != b.AssignmentSource || result.Enrollment.Account != account {
		t.Fatal("参缴乙登记不符或重复")
	}
	t.Log("新单位全员经办乙养老首办，同料重送仍一笔", result.Revision)
}

func (s *statutoryAll327) identify(v tax.SourceValue) tax.Source {
	t := s.home.t
	s.grant("tax_withholding_all", v.Scope, "tax.read", "taxBasis", "")
	s.grant("tax_withholding_all", v.Scope, "tax.identity", "", "taxBasis")
	s.choices(v.Scope, true)
	peer, other, former := s.transfer.newPeer, s.transfer.other, s.transfer.former
	makeInput := func(x *payrollCase) tax.SourceValue {
		val, identity := v, *v.Identity
		val.Person, identity.Assignment = x.sample.person, x.id
		if x != s.home {
			identity.HousingAverage2024, identity.HousingProof2024 = nil, ""
		}
		val.Identity = &identity
		return val
	}
	var result tax.Source
	issue := func(val tax.SourceValue) statutoryAction327 {
		key := f.NewID()
		return func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
			var err error
			result, err = op.Change(ctx, "identity", key, tax.SourceCommand{Action: "create", SourceValue: val})
			if err != nil && !reflect.DeepEqual(result, tax.Source{}) {
				t.Fatal("税收身份拒绝泄露原件")
			}
			return err
		}
	}
	b := makeInput(peer)
	s.reject(s.personal, "个税指定甲代乙", "M11_ACCESS", issue(b))
	s.reject(s.personal, "个税指定甲代丙", "M11_ACCESS", issue(makeInput(other)))
	s.reject(s.operator, "个税丙不在本单位", "M11_NO_EMPLOYMENT", issue(makeInput(other)))
	prior := makeInput(s.home)
	prior.Identity.Assignment = former.id
	s.reject(s.operator, "个税甲前任职", "M11_PENDING", issue(prior))
	stale := makeInput(s.home)
	stale.Identity.Registration = f.NewID()
	s.reject(s.operator, "个税登记错版", "M11_PENDING", issue(stale))
	invalid := makeInput(s.home)
	invalid.Person = ""
	s.reject(s.operator, "个税缺人员", "M11_ACCESS", issue(invalid))
	var peerRow tax.Source
	for _, val := range []tax.SourceValue{b, v} {
		create := issue(val)
		after := s.facts()
		after[2]++
		after[3]++
		must(t, s.run(create))
		first := result
		must(t, s.run(create))
		if s.facts() != after || result.ID != first.ID || result.Revision != first.Revision || !f.ValidID(result.Revision) ||
			result.Subject != s.account || result.Period != val.Period || result.Scope != v.Scope || result.Person != val.Person || result.Identity == nil || result.Identity.Assignment != val.Identity.Assignment || result.Identity.Registration != val.Identity.Registration {
			t.Fatal("税收身份不符或重复")
		}
		if val.Person == peer.sample.person {
			peerRow = result
		}
		jobs := []*payrollCase{peer}
		if val.Person == s.home.sample.person {
			jobs = []*payrollCase{s.home, s.side}
		}
		db := s.home.f
		if db.scalar("SELECT count(*) FROM tax.source_assignment_use WHERE instance_id=$1 AND revision=$2", db.instance, result.Revision) != len(jobs) {
			t.Fatal("身份未保留完整任职")
		}
		for _, job := range jobs {
			if db.scalar("SELECT count(*) FROM tax.source_assignment_use WHERE instance_id=$1 AND revision=$2 AND assignment_id=$3 AND source_id=$4 AND employer_id=$5 AND period=daterange($6::date,$7::date)", db.instance, result.Revision, job.id, s.source(job), s.home.sample.entity, val.From, val.Until) != 1 {
				t.Fatal("税收身份原任职、期间或版本错误", job.id)
			}
		}
		t.Log("新单位全员经办税收身份首办，同料重送仍一笔", result.Person, result.Revision)
	}
	s.handover(v.Scope, true)
	s.deletedIdentity(peerRow)
	return result
}

func reversalFacts327(h *fixture) [7]int {
	var n [7]int
	must(h.t, h.admin.QueryRow(h.ctx, `SELECT (SELECT count(*) FROM payroll.regular_reversal),
    (SELECT count(*) FROM tax.promise_release),(SELECT count(*) FROM tax.commitment),(SELECT count(*) FROM tax.settlement_outbox),
    (SELECT count(*) FROM contribution.deduction),(SELECT count(*) FROM contribution.regular_adoption),(SELECT count(*) FROM contribution.settlement_outbox)`).Scan(&n[0], &n[1], &n[2], &n[3], &n[4], &n[5], &n[6]))
	return n
}

// Delay only after the real guard has selected its original projection.
// All decisions and rechecks use the database clock and issued grants.
type passingGuard327 struct {
	a.Guard
	after func([]a.Grant)
	count int
}

func (g *passingGuard327) Grants() []a.Grant {
	g.count++
	out := g.Guard.Grants()
	if g.count == 1 {
		g.after(out)
	}
	return out
}

func (s *statutoryAll327) handover(account string, isTax bool) {
	t, m, db := s.home.t, s.manager, s.home.f
	t.Helper()
	action, kind, fields := "contribution.read", "contribution_account", "contributionBasis"
	operations := []string{"choices", "sources", "assignment"}
	if isTax {
		action, kind, fields = "tax.read", "tax_withholding", "taxBasis"
		operations = operations[:2]
	}
	owner, peer := s.home.sample.person, s.transfer.newPeer.sample.person
	publish := func(target, person string) string {
		d := a.Definition{TargetKind: target, TargetID: account, StatutoryAt: a.OptionalText(s.day), StatutoryPersonID: a.OptionalText(person)}
		return m.cmd(m.root, firstRole(d, action, fields, ""), 200)["target"].(string)
	}
	from, to := publish(kind, owner), publish(kind+"_all", "")
	before := s.facts()
	for _, operation := range operations {
		name, pass := "switch-"+kind+"-"+operation, f.NewID()
		subject := m.create(name, db.instance, pass)
		clerk := m.login(name, pass)
		var cutoff time.Time
		must(t, db.admin.QueryRow(db.ctx, "SELECT clock_timestamp()+interval '5 seconds'").Scan(&cutoff))
		m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: subject, Role: from, ConfigID: from, Source: "duty", Until: &cutoff}, 200)
		m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: subject, Role: to, ConfigID: to, Source: "duty", From: &cutoff}, 200)
		for _, fresh := range []bool{false, true} {
			must(t, s.with(clerk, func(ctx context.Context, guard a.Guard, _ *taxdb.Operator) error {
				tx, e := dbtx.Require(ctx)
				if e != nil {
					return e
				}
				g := &passingGuard327{Guard: guard, after: func(rows []a.Grant) {
					want := owner
					if fresh {
						want = ""
					}
					if !slices.ContainsFunc(rows, func(r a.Grant) bool {
						return r.Action == action && r.StatutoryTargetID == account && r.StatutoryPersonID == want
					}) {
						t.Fatal("首份授权范围不符", operation, fresh)
					}
					if !fresh {
						_, err := tx.Exec(ctx, "SELECT pg_sleep_until($1::timestamptz)", cutoff)
						must(t, err)
					}
				}}
				listRead := &listRead327{Tx: tx}
				if operation == "sources" {
					ctx = dbtx.With(ctx, listRead)
				}
				var got []string
				want := []string{owner}
				if fresh {
					want = append(want, peer)
				}
				if isTax {
					svc, e := db.runtime.Payroll.(*paydb.Store).RegularTax(ctx, g)
					if e != nil {
						return e
					}
					op := svc.(*taxdb.Operator)
					q := tax.Browse{Purpose: "person", BusinessAt: s.day, Account: account, Page: 1}
					if operation == "choices" {
						list, e := op.Choices(ctx, q)
						if e != nil {
							return e
						}
						for _, r := range list.Items {
							got = append(got, r.Person)
						}
					} else {
						list, e := op.Sources(ctx, "identity", q)
						if e != nil {
							return e
						}
						for _, r := range list.Items {
							got = append(got, r.Person)
						}
					}
				} else {
					store := s.social.WithGuard(g)
					q := c.Browse{Purpose: "person", BusinessAt: s.day, Account: account, Page: 1}
					switch operation {
					case "assignment":
						v, e := store.AssignmentPerson(ctx, g, s.transfer.newPeer.id, s.day)
						if e != nil {
							return e
						}
						want = want[1:]
						if v != "" {
							got = append(got, v)
						}
					case "choices":
						list, e := store.Choices(ctx, g, q)
						if e != nil {
							return e
						}
						for _, r := range list.Items {
							got = append(got, r.Person)
						}
					case "sources":
						list, e := store.Sources(ctx, g, "enrollment", q)
						if e != nil {
							return e
						}
						for _, r := range list.Items {
							got = append(got, r.Enrollment.Person)
						}
					}
				}
				slices.Sort(want)
				slices.Sort(got)
				if !slices.Equal(got, want) || g.count != 1 {
					t.Fatal("指定接替全员时人数、首份清单次数", kind, operation, fresh, len(got), len(want), g.count)
				}
				if operation == "sources" {
					listRead.check(t, ctx, kind, len(got))
				}
				t.Log("指定转全员，入口、下次请求、人数、取单", kind, operation, fresh, len(got), g.count)
				return guard.ValidateUse()
			}))
		}
	}
	if before != s.facts() {
		t.Fatal("只读接替新增税费原件")
	}
}

// Measure only the query producing the restricted list of original
// revisions. Keep the per-record access checks on their real transaction.
type listRead327 struct {
	pgx.Tx
	requests []pgx.TraceQueryStartData
}

func (s *listRead327) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if strings.Contains(sql, ".source_record r") && (strings.Contains(sql, "unnest(") || strings.Contains(sql, "contribution.agency_account a")) {
		s.requests = append(s.requests, pgx.TraceQueryStartData{SQL: sql, Args: slices.Clone(args)})
	}
	return s.Tx.Query(ctx, sql, args...)
}

func (s *listRead327) plans(t *testing.T, ctx context.Context, kind string) []taxRead327 {
	t.Helper()
	if len(s.requests) != 1 {
		t.Fatal("原件列表预筛语句次数", kind, len(s.requests))
	}
	query := s.requests[0]
	s.requests = nil
	rows, e := s.Tx.Query(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+query.SQL, query.Args...)
	must(t, e)
	return []taxRead327{taxPlan327(t, rows), taxPrepared327(t, ctx, s.Tx, query)}
}

func (s *listRead327) history(t *testing.T, ctx context.Context, kind string, history bool, size int) {
	t.Helper()
	for _, plan := range s.plans(t, ctx, kind) {
		t.Log("原件关联、含历史、可见件数、读量", kind, history, size, plan.total, plan.scans)
	}
}

func (s *listRead327) check(t *testing.T, ctx context.Context, kind string, size int) {
	t.Helper()
	for _, plan := range s.plans(t, ctx, kind) {
		t.Log("原件列表预筛、人数、次数、读取", kind, size, len(s.requests), plan.total, plan.scans)
		// The case has two identities, seven enrollment revisions, and
		// no successor yet. Bound the head and successor lookups together.
		limit := 4
		if kind == "contribution_account" {
			limit = size
			if body := plan.total["enrollment"]; body < float64(size) || body > 7 {
				t.Error("参缴登记重复扫描或漏读", body, size)
			}
		}
		if reads := plan.total["source_record"]; reads < float64(size) || reads > float64(limit) {
			t.Error("原件列表读量超出范围", kind, reads, size, limit)
		}
	}
}

func (s *statutoryAll327) deletedIdentity(old tax.Source) {
	t := s.home.t
	key := f.NewID()
	var removed string
	cmd := tax.SourceCommand{Action: "delete", ID: old.ID, Expected: old.Revision}
	s.reject(s.operator, "缺少乙税收身份更正权限", "M11_ACCESS", func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
		_, err := op.Change(ctx, "identity", key, cmd)
		return err
	})
	target := a.Definition{TargetKind: "tax_withholding", TargetID: old.Scope, StatutoryAt: a.OptionalText(s.day), StatutoryPersonID: a.OptionalText(old.Person)}
	firstIssue(s.manager, s.account, firstRole(target, "tax.correct", "", "taxBasis"), nil)
	before := s.facts()
	for range 2 {
		must(t, s.run(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
			item, err := op.Change(ctx, "identity", key, cmd)
			if err != nil {
				return err
			}
			if !f.ValidID(item.Revision) || item.Previous != old.Revision || item.Action != "delete" || item.ID != old.ID || removed != "" && removed != item.Revision {
				t.Fatal("身份删除记录或原号重送不符")
			}
			removed = item.Revision
			return nil
		}))
	}
	before[2]++
	before[3]++
	if before != s.facts() {
		t.Fatal("重复删除身份")
	}
	must(t, s.run(func(ctx context.Context, _ a.Guard, op *taxdb.Operator) error {
		q := tax.Browse{BusinessAt: s.day, Person: old.Person, Account: old.Scope, Assignment: old.Identity.Assignment, Page: 1}
		for _, test := range []struct {
			assignment string
			history    bool
			want       int
		}{{q.Assignment, false, 0}, {s.home.id, true, 0}, {q.Assignment, true, 2}} {
			q.Assignment, q.History = test.assignment, test.history
			tx, err := dbtx.Require(ctx)
			if err != nil {
				return err
			}
			measure := &listRead327{Tx: tx}
			answer, err := op.Sources(dbtx.With(ctx, measure), "identity", q)
			if err != nil {
				return err
			}
			measure.history(t, ctx, "identity", q.History, len(answer.Items))
			if len(answer.Items) != test.want || test.want == 2 && (answer.Items[0].Revision != removed || answer.Items[1].Revision != old.Revision || answer.Items[0].Action != "delete") {
				t.Fatal("删除后按岗查看身份历史不符", test.history, len(answer.Items), test.want)
			}
		}
		t.Log("未采用身份删除、原号重送，当前及异岗零件，本岗含删除及原版两件")
		return nil
	}))
}

func (s *statutoryAll327) agencyList(row c.Source) {
	t, m, db := s.home.t, s.manager, s.home.f
	sponsor, employer := row.Authority, row.Account.Employer
	if sponsor == employer || row.Account.Name == "" || row.Account.Code == "" {
		t.Fatal("缺少独立参缴主体或账户名称、代码")
	}
	for _, operation := range []string{"sources", "id", "name", "code"} {
		pass, login := f.NewID(), "agency-list-"+operation
		subject := m.create(login, db.instance, pass)
		user := m.login(login, pass)
		if operation != "sources" {
			personal := a.Definition{TargetKind: "contribution_account", TargetID: row.ID, StatutoryAt: a.OptionalText(s.day), StatutoryPersonID: a.OptionalText(s.home.sample.person)}
			firstIssue(m, subject, firstRole(personal, "contribution.read", "contributionBasis", ""), nil)
		}
		issue := func(target string, from *time.Time) {
			def := a.Definition{TargetKind: "contribution_principal", TargetID: target, StatutoryAt: a.OptionalText(s.day)}
			role := m.cmd(m.root, firstRole(def, "contribution.setup.read", "contributionSetup", ""), 200)["target"].(string)
			m.cmd(m.root, a.ManagementCommand{Operation: "grant.issue", Subject: subject, Role: role, ConfigID: role, Source: "duty", From: from}, 200)
		}
		issue(sponsor, nil)
		var start time.Time
		must(t, db.admin.QueryRow(db.ctx, "SELECT clock_timestamp()+interval '5 seconds'").Scan(&start))
		issue(employer, &start)
		for _, fresh := range []bool{false, true} {
			must(t, s.with(user, func(ctx context.Context, guard a.Guard, _ *taxdb.Operator) error {
				tx, e := dbtx.Require(ctx)
				if e != nil {
					return e
				}
				g := &passingGuard327{Guard: guard, after: func(rows []a.Grant) {
					has := func(owner string) bool {
						return slices.ContainsFunc(rows, func(g a.Grant) bool { return g.Action == "contribution.setup.read" && g.StatutoryTargetID == owner })
					}
					if !has(sponsor) || has(employer) != fresh {
						t.Fatal("首份用人单位授权不符", fresh)
					}
					if !fresh {
						_, e := tx.Exec(ctx, "SELECT pg_sleep_until($1::timestamptz)", start)
						must(t, e)
					}
				}}
				store := s.social.WithGuard(g)
				if operation != "sources" {
					q := c.Browse{Purpose: "account", BusinessAt: s.day, Page: 1, Account: row.ID, Search: row.ID}
					if operation == "name" {
						q.Search = row.Account.Name
					}
					if operation == "code" {
						q.Search = row.Account.Code
					}
					page, e := store.Choices(ctx, g, q)
					if e != nil {
						return e
					}
					want := 0
					if fresh || operation == "id" {
						want = 1
					}
					if g.count != 1 || len(page.Items) != want {
						t.Errorf("用人单位后授，按号及名称、代码匹配不符 %s %t 实得 %d 预期 %d 取单 %d", operation, fresh, len(page.Items), want, g.count)
					}
					for _, item := range page.Items {
						if item.ID != row.ID || item.Revision != row.Revision || fresh && (item.Label != row.Account.Name || item.Code != row.Account.Code) || !fresh && (item.Label != "" || item.Code != "") {
							t.Error("用人单位后授，账户名称或代码投影不符", operation, fresh)
						}
					}
					t.Log("个人账户候选，用人单位后授，查询、下次、件数", operation, fresh, len(page.Items))
					return guard.ValidateUse()
				}
				measure := &listRead327{Tx: tx}
				page, e := store.Sources(dbtx.With(ctx, measure), g, "account", c.Browse{BusinessAt: s.day, Page: 1, Account: row.ID})
				if e != nil {
					return e
				}
				measure.history(t, ctx, "account", false, len(page.Items))
				if g.count != 1 || !fresh && len(page.Items) != 0 || fresh && (len(page.Items) != 1 || page.Items[0].Revision != row.Revision) {
					t.Fatal("参缴主体在先，用人单位后授时账户列表错误", fresh, len(page.Items), g.count)
				}
				t.Log("独立参缴主体，用人单位后授，下次查询、账户数", fresh, len(page.Items))
				return guard.ValidateUse()
			}))
		}
	}
}
