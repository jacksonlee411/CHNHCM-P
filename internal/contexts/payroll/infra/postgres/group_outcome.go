package postgres

import (
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"github.com/jackc/pgx/v5"
	"maps"
	"slices"
)

func groupIssue(key string) (string, error) {
	switch key {
	case "ROSTER":
		return "核对本期任职、计薪归属和成员日历", nil
	case "PREVIOUS":
		return "请从个人工资核对已有正式结果", nil
	case "WAGE":
		return "核对本期工资核定、来源和试算", nil
	case "INCOME":
		return "请核对本期试算和拟发收入", nil
	case "CONTRIBUTION":
		return "请从参缴业务核对本期义务和缴付", nil
	case "TAX":
		return "请由有权经办人核对本期扣缴资料及评估", nil
	}
	return "", missing()
}

// Return progress for the whole roster only with complete read rights.
// Per-person amounts and sources have independent original and field checks.
// An edited live roster is compared with its frozen version, never with
// results for a workforce that has not yet been frozen.
func (s *Store) groupOutcomes(ctx context.Context, u *unit, out *p.GroupRoster, detail string, canRun bool, population groupPopulation) error {
	revision := out.Revision
	if revision == "" {
		if out.Changed || out.Current == "" {
			return nil
		}
		revision = out.Current
	}
	task, e := s.taskHead(ctx, u, revision)
	if e != nil {
		return e
	}
	if task.Task == "" {
		out.CanStart = canRun && out.Revision == ""
		return nil
	}
	if len(out.Versions) > 0 {
		header := task.projection(u, canRun && out.Revision == "")
		out.Task = &header
	}
	if len(out.Members) == 0 {
		return nil
	}
	ids := make([]string, 0, len(out.Members))
	lookup := map[string]*p.RosterPerson{}
	for i := range out.Members {
		member := &out.Members[i]
		lookup[member.Person] = member
		ids = append(ids, member.Person)
	}
	// Read just the page. A newly populated attempt table can still
	// have empty statistics. Keep both lookups keyed to this person so
	// the first page cannot join every attempt to every adoption.
	rows, e := u.tx.Query(ctx, `SELECT i.person_id::text,i.state,coalesce(a.attempt::text,''),coalesce(a.issue,''),coalesce(a.proposal_id::text,''),coalesce(a.proposal_revision::text,''),coalesce(a.tax_revision::text,''),coalesce(a.tax_member::text,'')
 FROM payroll.group_task_item i
 LEFT JOIN LATERAL (
 SELECT d.attempt FROM payroll.group_adoption d
 WHERE (d.instance_id,d.revision,d.person_id)=(i.instance_id,i.revision,i.person_id)
 OFFSET 0
 ) d ON true
 LEFT JOIN LATERAL (
 SELECT a.attempt,a.issue,a.proposal_id,a.proposal_revision,a.tax_revision,a.tax_member FROM payroll.group_attempt a
 WHERE (a.instance_id,a.person_id,a.attempt)=(i.instance_id,i.person_id,d.attempt)
 OFFSET 0
 ) a ON true
 WHERE i.instance_id=$1 AND i.task_id=$2 AND i.revision=$3 AND i.person_id=ANY($4::uuid[])`, s.Instance, task.Task, revision, ids)
	if e != nil {
		return e
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var person, issue string
		v := new(p.GroupOutcome)
		if e = rows.Scan(&person, &v.State, &v.Attempt, &issue, &v.Proposal, &v.Revision, &v.Assessment, &v.Member); e != nil {
			return e
		}
		member := lookup[person]
		if member == nil || member.Outcome != nil {
			return missing()
		}
		switch v.State {
		case "CALCULATED":
			if v.Attempt == "" || issue != "" || v.Proposal == "" || v.Assessment == "" {
				return missing()
			}
		case "INCOMPLETE":
			if v.Attempt == "" || issue == "" || v.Proposal != "" {
				return missing()
			}
			v.Issue, e = groupIssue(issue)
			v.IssueKind = issue
			v.CanRetryTax = canRun && out.Task != nil && out.Task.CanCheck && issue == "TAX"
			if e != nil {
				return e
			}
		case "PROCESSING", "WAITING":
			v = &p.GroupOutcome{State: v.State}
		default:
			return missing()
		}
		member.Outcome = v
		n++
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if n != len(ids) {
		return missing()
	}
	if e = s.pageOriginals(ctx, u, out, detail, population); e != nil {
		return e
	}
	if e = s.groupDifference(ctx, u, out, detail, population); e != nil {
		return e
	}
	if e = s.personHistory(ctx, u, out, lookup[detail], population); e != nil {
		return e
	}
	if member := lookup[detail]; member != nil && member.Outcome != nil {
		member.Outcome.Diagnostics = groupSteps(member.Outcome)
	}
	for _, original := range out.Versions {
		if original.Revision != revision || original.Seal == "" {
			continue
		}
		links, e := s.originalSeals(ctx, u, rosterVersion{RunVersion: original}, out.Period, ids)
		if e != nil {
			return e
		}
		for _, row := range out.Members {
			if row.Outcome != nil && row.Outcome.Amounts != nil {
				row.Outcome.Result = links[row.Person]
			}
		}
	}
	// The page and the progress counters should refer to the same step.
	latest, e := s.taskHead(ctx, u, revision)
	if e != nil {
		return e
	}
	if latest.Task != task.Task || latest.Step != task.Step {
		return staleTask()
	}
	return nil
}

// Load only this page's immutable trials. The list itself grants neither
// history nor access to any pay amounts. Check every original and the
// current salary fields before passing the accepted references to M11.
func (s *Store) pageOriginals(ctx context.Context, u *unit, out *p.GroupRoster, detail string, population groupPopulation) error {
	var people []p.RosterPerson
	for _, m := range out.Members {
		if m.Outcome.State == "CALCULATED" {
			people = append(people, m)
		}
	}
	if len(people) == 0 {
		return nil
	}
	plans, e := s.outcomePlans(ctx, u, out.Period, people)
	if e != nil {
		return e
	}
	reader, ok := u.guard.(a.GroupCandidateReader)
	if !ok || s.RegularTax == nil || s.RegularContributions == nil {
		return missing()
	}
	var assessments []string
	e = reader.ReadGroupCandidates(ctx, len(people), func(inner context.Context, g a.Guard, index int) (bool, error) {
		m := people[index]
		plan := plans[m.Person]
		trial := *u
		tx, err := dbtx.Require(inner)
		if err != nil {
			return false, err
		}
		trial.tx, trial.guard, trial.action = tx, g, "read"
		denied := func() (bool, error) {
			*m.Outcome = p.GroupOutcome{State: "CALCULATED"}
			return false, g.UseError()
		}
		for _, v := range plan.Original {
			term, found := population.terms[v.Assignment]
			if v.Person != m.Person || v.PeriodID != out.Period || !found || term.Person != m.Person ||
				!slices.ContainsFunc(m.Segments, func(part p.RosterSegment) bool { return part.Assignment == v.Assignment }) {
				return false, missing()
			}
			_, rights, e := s.checkedPayRights(inner, &trial, v.Assignment, term)
			if e == errSalaryReadDenied {
				return denied()
			}
			if e != nil {
				return false, e
			}
			if !rights.CanRead("history") {
				return denied()
			}
			if e = s.requireOriginal(inner, &trial, v, false); e != nil {
				return false, e
			}
		}
		assessments = append(assessments, m.Outcome.Assessment)
		return true, nil
	})
	if e != nil || len(assessments) == 0 {
		return e
	}
	op, e := s.RegularTax(ctx, u.guard)
	if e != nil {
		return e
	}
	loader, ok := op.(tax.PayrollAssessmentReader)
	if !ok {
		return missing()
	}
	values, e := loader.PayrollAssessments(ctx, assessments)
	if e != nil {
		return e
	}
	for _, m := range people {
		result := m.Outcome
		if result.Assessment == "" {
			continue
		}
		plan := plans[m.Person]
		a, ok := values[result.Assessment]
		if !ok || a.ID != result.Assessment || a.Proposal != plan.ID || a.ProposalRevision != plan.Revision || a.Member != result.Member || a.Assignment != plan.Assignment {
			return missing()
		}
		result.Amounts = &p.GroupAmounts{Gross: plan.Gross, Personal: plan.Personal, Tax: a.Tax, Net: plan.Gross - plan.Personal - a.Tax}
		result.Contribution = plan.Contribution
		if m.Person == detail {
			if e = s.groupDetail(ctx, u, plan, result, a); e != nil {
				return e
			}
		}
	}
	return nil
}

func (s *Store) outcomePlans(ctx context.Context, u *unit, period string, people []p.RosterPerson) (map[string]*proposalState, error) {
	var ids []string
	for _, m := range people {
		ids = append(ids, m.Outcome.Proposal)
	}
	// Scope the preference to this page of originals. Restore the original
	// setting before checking individual rights and reading assessments.
	var plans map[string]*proposalState
	err := dbtx.IndexedRead(ctx, u.tx, func() error {
		var e error
		plans, e = s.readOutcomePlans(ctx, u.tx, period, ids)
		return e
	})
	if err != nil {
		return nil, err
	}
	for _, m := range people {
		plan := plans[m.Person]
		if plan == nil || plan.ID != m.Outcome.Proposal || plan.Revision != m.Outcome.Revision {
			return nil, missing()
		}
	}
	return plans, nil
}

// Keep the source existence check correlated too. A semi-join can
// otherwise rescan unrelated members for each proposal on the page.
func (s *Store) readOutcomePlans(ctx context.Context, tx pgx.Tx, period string, ids []string) (map[string]*proposalState, error) {
	rows, e := tx.Query(ctx, `SELECT q.person_id::text,q.id::text,q.revision::text,q.assignment_id::text,
 q.gross,q.personal,q.contribution_revision::text,q.contribution_assignment::text,
 payroll.trial_original_result(t.instance_id,t.id),t.status,t.period_id::text
 FROM payroll.income_proposal q
 JOIN LATERAL (
   SELECT instance_id,trial_id,assignment_id,position FROM payroll.income_trial AS link
   WHERE (link.instance_id,link.proposal_id)=(q.instance_id,q.id) OFFSET 0
 ) i ON true
 JOIN payroll.trial t ON (t.instance_id,t.id,t.assignment_id)=(i.instance_id,i.trial_id,i.assignment_id)
 WHERE q.instance_id=$1 AND q.period_id=$2 AND q.id=ANY($3::uuid[]) AND q.previous_result IS NULL
 AND EXISTS (
   SELECT FROM payroll.income_member m
   -- Both instance keys are non-null. Locate the proposal rather
   -- than walking the instance prefix of the member primary key.
   WHERE m.proposal_id=q.id AND m.instance_id IS NOT DISTINCT FROM q.instance_id OFFSET 0
 )
 ORDER BY q.id,i.position`, s.Instance, period, ids)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	plans := map[string]*proposalState{}
	for rows.Next() {
		var v proposalState
		var t p.Trial
		if e = rows.Scan(&v.Person, &v.ID, &v.Revision, &v.Assignment, &v.Gross, &v.Personal, &v.Contribution, &v.ContributionAssignment, &t, &t.Status, &t.PeriodID); e != nil {
			return nil, e
		}
		if plans[v.Person] == nil {
			plans[v.Person] = &v
		}
		plan := plans[v.Person]
		if plan.ID != v.ID || plan.Revision != v.Revision {
			return nil, missing()
		}
		plan.Original = append(plan.Original, t)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	return plans, nil
}

// Only on request, and only for the returned page of a fully authorized
// frozen roster. Resolve exact existing proposals in their own assignment.
// Each choice is checked as in the individual selector. A lookup never
// grants permission to prepare a settlement or write a new tax assessment.
func (s *Store) groupEvaluations(ctx context.Context, u *unit, out *p.GroupRoster) error {
	byPerson := map[string]*p.RosterPerson{}
	for i := range out.Members {
		v := &out.Members[i]
		if v.Issue == "" && (out.Impact == nil || len(v.Causes) > 0) {
			byPerson[v.Person] = v
		}
	}
	if len(byPerson) == 0 {
		return nil
	}
	rows, e := u.tx.Query(ctx, `SELECT DISTINCT person_id::text,assignment_id::text
 FROM payroll.income_proposal p WHERE instance_id=$1 AND period_id=$2 AND person_id=ANY($3::uuid[])
 AND previous_result IS NULL AND NOT EXISTS(SELECT FROM payroll.group_attempt a
 WHERE a.instance_id=p.instance_id AND a.proposal_id=p.id AND a.generated)
 ORDER BY 1,2`, s.Instance, out.Period, slices.Sorted(maps.Keys(byPerson)))
	if e != nil {
		return e
	}
	targets, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) (x [2]string, err error) { err = r.Scan(&x[0], &x[1]); return })
	if e != nil {
		return e
	}
	for _, key := range targets {
		member := byPerson[key[0]]
		if member == nil {
			return missing()
		}
		var ids []string
		day := ""
		for _, part := range member.Segments {
			if !slices.Contains(ids, part.Assignment) {
				ids = append(ids, part.Assignment)
			}
			if part.Assignment == key[1] {
				day = part.PayDate
			}
		}
		if day == "" {
			continue
		}
		head, e := s.settlementHead(ctx, u, member.Person, out.Period)
		if e != nil {
			return e
		}
		if head.ID != "" {
			continue
		}
		q := p.RegularBrowse{Assignment: key[1], Period: out.Period, Day: day, Purpose: "assessment"}
		options, e := s.assessedProposals(ctx, u, q, p.RegularChoice{Person: member.Person}, ids, head)
		if e != nil {
			return e
		}
		for _, v := range options {
			member.Evaluations = append(member.Evaluations, p.GroupSelection{Person: member.Person, Proposal: v.Proposal, Revision: v.ProposalRevision, Assessment: v.ID, Member: v.Member})
		}
	}
	return nil
}

// The roster's payroll-only guard cannot decide access to other sources.
// Preserve the prior payroll checks and use the full candidate guard for
// the requested person only. Compute net lines from the immutable originals
// before projection removes any protected source details.
func (s *Store) groupDetail(ctx context.Context, u *unit, plan *proposalState, v *p.GroupOutcome, ref tax.AssessmentRef) error {
	reader, ok := u.guard.(a.CandidateReader)
	if !ok {
		return missing()
	}
	return reader.ReadCandidate(ctx, func(inner context.Context, g a.Guard) (bool, error) {
		tx, e := dbtx.Require(inner)
		if e != nil {
			return false, e
		}
		trial := *u
		trial.tx, trial.guard, trial.action = tx, g, "read"
		amount, e := plan.personalContribution()
		if e != nil {
			return false, e
		}
		original := p.Settlement{Trials: plan.Original, Tax: p.StatutoryBasis{Assignment: ref.Assignment, Amount: ref.Tax}, Contribution: p.StatutoryBasis{Assignment: plan.ContributionAssignment, Amount: amount}}
		if e = completeBalances(&original, &p.Settlement{}); e != nil {
			return false, e
		}
		if original.NetCents != v.Amounts.Net || original.GrossCents != v.Amounts.Gross {
			return false, missing()
		}
		if e = s.projectSettlementTrials(inner, &trial, plan.Original); e != nil {
			if localCode(e) == "M10_FORBIDDEN" || e == errSalaryReadDenied {
				*v = p.GroupOutcome{State: "CALCULATED"}
				return false, g.UseError()
			}
			return false, e
		}
		v.Net, v.Trials = original.Net, plan.Original
		return true, nil
	})
}
