//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"reflect"
	"slices"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	contribdb "chnhcm.local/chnhcm/internal/contexts/contribution/infra/postgres"
	c "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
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
	return result
}

func reversalFacts327(h *fixture) [7]int {
	var n [7]int
	must(h.t, h.admin.QueryRow(h.ctx, `SELECT (SELECT count(*) FROM payroll.regular_reversal),
    (SELECT count(*) FROM tax.promise_release),(SELECT count(*) FROM tax.commitment),(SELECT count(*) FROM tax.settlement_outbox),
    (SELECT count(*) FROM contribution.deduction),(SELECT count(*) FROM contribution.regular_adoption),(SELECT count(*) FROM contribution.settlement_outbox)`).Scan(&n[0], &n[1], &n[2], &n[3], &n[4], &n[5], &n[6]))
	return n
}
