package postgres

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	contrib "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type payrollSegment struct {
	period, month string
	span          f.Period
	calendars     map[string]p.MemberCalendar
	definitions   map[string]p.Definition
	memberships   map[string][]membershipWindow
	ledgers       map[string]tax.EvaluationSet
	heads         map[string]p.Settlement
}
type groupItem struct {
	p.RosterPerson
	input p.GroupSelection
}
type groupAttempt struct {
	item      groupItem
	id, issue string
	result    regularCandidate
	retained  bool
	terms     groupPaymentTerms
}

// An explicitly selected proposal can use a different pay order or job.
// The independent comparison carries only these checked inputs forward.
type groupPaymentTerms struct {
	assignment string
	order      int64
}

func (s *Store) scheduled(ctx context.Context, u *unit, task currentTask, roster []p.RosterPerson) ([]groupItem, error) {
	rows, e := u.tx.Query(ctx, `SELECT person_id::text,coalesce(selected_proposal::text,''),coalesce(selected_revision::text,''),coalesce(selected_assessment::text,''),coalesce(selected_member::text,'')
 FROM payroll.group_task_item WHERE instance_id=$1 AND task_id=$2 AND revision=$3 AND state='PROCESSING' AND step=$4 ORDER BY person_id`, s.Instance, task.Task, task.revision, task.Step)
	if e != nil {
		return nil, e
	}
	work, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) (item groupItem, err error) {
		v := &item.input
		if err = r.Scan(&v.Person, &v.Proposal, &v.Revision, &v.Assessment, &v.Member); err != nil {
			return
		}
		i, found := slices.BinarySearchFunc(roster, v.Person, func(m p.RosterPerson, id string) int { return cmp.Compare(m.Person, id) })
		if !found {
			return item, staleTask()
		}
		item.RosterPerson = roster[i]
		return
	})
	if e != nil {
		return nil, e
	}
	if len(work) == 0 || len(work) != task.Processing {
		return nil, staleTask()
	}
	return work, nil
}

// Hold the same person-period locks as individual payroll, in person order.
// The statement after the waits sees the new heads. The configuration lock
// protects calendars, memberships and definitions throughout this segment.
func (s *Store) segmentInputs(ctx context.Context, u *unit, pop groupPopulation, work []groupItem, period, month string) (*payrollSegment, error) {
	return s.loadGroupInputs(ctx, u, pop, work, period, month, true)
}
func (s *Store) loadGroupInputs(ctx context.Context, u *unit, pop groupPopulation, work []groupItem, period, month string, evaluating bool) (*payrollSegment, error) {
	b := &payrollSegment{period: period, month: month, span: monthPeriod(month), calendars: pop.calendars, definitions: map[string]p.Definition{}, memberships: map[string][]membershipWindow{}}
	var keys, people []string
	posts, definitions := map[string]bool{}, map[string]bool{}
	for _, w := range work {
		people = append(people, w.Person)
		keys = append(keys, "payroll/settle/"+s.Instance+"/"+w.Person+"/"+period)
		for _, m := range w.Segments {
			posts[m.Assignment] = true
			if m.Definition != "" {
				definitions[m.Definition] = true
			}
		}
	}
	_, e := u.tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(k,0)) FROM unnest($1::text[]) WITH ORDINALITY AS item(k,n) ORDER BY n`, keys)
	if e != nil {
		return nil, e
	}
	for k := range posts {
		b.memberships[k] = nil
	}
	b.heads = make(map[string]p.Settlement)
	var batch pgx.Batch
	batch.Queue(`SELECT picked.person_id::text,payroll.sealed_original_result(picked.instance_id,picked.id)
 FROM (SELECT DISTINCT ON(person_id) instance_id,id,person_id FROM payroll.sealed_result
 WHERE instance_id=$1 AND person_id=ANY($2::uuid[]) AND period_id=$3
 ORDER BY person_id,ordinal DESC) picked`, s.Instance, people, period).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			var person string
			var head p.Settlement
			if e := rows.Scan(&person, &head); e != nil {
				return e
			}
			if head.Person != person || head.Period != period || !f.ValidID(head.ID) {
				return missing()
			}
			b.heads[person] = head
		}
		return rows.Err()
	})
	batch.Queue(`WITH active AS (
 SELECT DISTINCT ON(assignment_id,effective_date) instance_id,assignment_id,revision,effective_date
 FROM payroll.membership_revision WHERE instance_id=$1 AND purpose='REGULAR' AND assignment_id=ANY($2::uuid[])
 ORDER BY assignment_id,effective_date,ordinal DESC
 ), parts AS (
 SELECT *,daterange(effective_date,lead(effective_date) OVER(PARTITION BY assignment_id ORDER BY effective_date),'[)') * daterange($3::date,$4::date,'[)') AS span FROM active)
 SELECT assignment_id::text,revision::text,payroll.membership_original_value(instance_id,revision),lower(span)::text,upper(span)::text
 FROM parts WHERE NOT isempty(span) ORDER BY assignment_id,lower(span)`, s.Instance, slices.Sorted(maps.Keys(posts)), b.span.From, b.span.Until).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			var m membershipWindow
			var id, rev string
			if e := rows.Scan(&id, &rev, &m.m, &m.span.From, &m.span.Until); e != nil {
				return e
			}
			if m.m.Assignment != id || m.m.Revision != rev || len(m.m.Shares) == 0 {
				return missing()
			}
			b.memberships[id] = append(b.memberships[id], m)
		}
		return rows.Err()
	})
	batch.Queue("SELECT "+definitionFields+" FROM payroll.definition_period WHERE instance_id=$1 AND period @> $2::date AND id=ANY($3::uuid[])", s.Instance, endOfMonth(month), slices.Sorted(maps.Keys(definitions))).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			v, e := scanDefinition(rows)
			if e != nil {
				return e
			}
			if _, found := b.definitions[v.ID]; found {
				return missing()
			}
			b.definitions[v.ID] = v
		}
		return rows.Err()
	})
	if e = u.tx.SendBatch(ctx, &batch).Close(); e != nil {
		return nil, e
	}
	if !evaluating {
		return b, nil
	}
	if s.RegularTax == nil {
		return nil, missing()
	}
	svc, e := s.RegularTax(ctx, u.guard)
	if e != nil {
		return nil, e
	}
	op, ok := svc.(tax.PayrollEvaluator)
	if !ok {
		return nil, missing()
	}
	years := groupPaymentYears(work)
	b.ledgers = map[string]tax.EvaluationSet{}
	for _, year := range slices.Sorted(maps.Keys(years)) {
		b.ledgers[year], e = op.PayrollEvaluations(ctx, years[year], year)
		if e != nil {
			return nil, e
		}
	}
	return b, nil
}

func (b *payrollSegment) terms(id string, span f.Period) ([]membershipWindow, bool) {
	if b == nil || span.Until == "" || span.From < b.span.From || span.Until > b.span.Until {
		return nil, false
	}
	original, ok := b.memberships[id]
	var parts []membershipWindow
	for _, v := range original {
		if v.span.Overlaps(span) {
			v.span.From = max(v.span.From, span.From)
			v.span.Until = min(v.span.Until, span.Until)
			parts = append(parts, v)
		}
	}
	return parts, ok
}

func (s *Store) workSegment(ctx context.Context, u *unit, task currentTask, pop groupPopulation, period, month string) error {
	if shared, ok := s.Contributions.(contrib.PayrollOriginals); ok {
		ctx = shared.WithPayrollOriginals(ctx)
	}
	items, e := s.scheduled(ctx, u, task, pop.members)
	if e != nil {
		return e
	}
	b, e := s.segmentInputs(ctx, u, pop, items, period, month)
	if e != nil {
		return e
	}
	if e = s.checkReplacement(ctx, u, task, period, month, items); e != nil {
		return e
	}
	writer, ok := u.guard.(a.PayrollItemWriter)
	if !ok {
		return missing()
	}
	// A claim limits prefetching. It is not a promise to complete the last
	// item before the request deadline. Keep time for the final access
	// checks, set write, next claim and commit. Every accepted advancement
	// processes at least one person or rolls the entire transaction back.
	stop := time.Now().Add(5 * time.Second)
	if deadline, ok := ctx.Deadline(); ok && deadline.Add(-4*time.Second).Before(stop) {
		stop = deadline.Add(-4 * time.Second)
	}
	attempts := make([]groupAttempt, 0, len(items))
	for _, w := range items {
		if len(attempts) > 0 && time.Now().After(stop) {
			break
		}
		attempts = append(attempts, groupAttempt{})
		v := &attempts[len(attempts)-1]
		*v = groupAttempt{id: f.NewID(), item: w}
		if w.Issue != "" {
			v.issue = "ROSTER"
			continue
		}
		e = writer.RunPayrollItem(ctx, func(inner context.Context, g a.Guard) (bool, error) {
			tx, e := dbtx.Require(inner)
			if e != nil {
				return false, e
			}
			item := *u
			item.guard, item.tx, item.segment = g, tx, b
			inner = withDeskPeriods(inner, &item)
			lockedDeskPeriods(inner, &item).groups = maps.Clone(pop.groups)
			e = s.computeMember(inner, &item, v)
			if e != nil {
				return false, e
			}
			return v.issue == "", nil
		})
		if e != nil {
			return e
		}
	}
	full := task.Processing
	task.Processing = len(attempts)
	if e = s.applyAttempts(ctx, u, task, attempts); e != nil {
		return e
	}
	if e = s.rememberGroupInputs(ctx, u, period, month, attempts); e != nil {
		return e
	}
	if task.Processing == full {
		return nil
	}
	// Only unstarted claims still carry this step. Release them before
	// claiming the next segment, within this same transaction.
	task.Processing = full - len(attempts)
	return s.releaseGroupItems(ctx, u, task)
}

func (s *Store) computeMember(ctx context.Context, u *unit, v *groupAttempt) error {
	w, b := v.item, u.segment
	head := b.heads[w.Person]
	var e error
	if head.ID != "" {
		if e = s.checkSealedOriginal(ctx, u, head); e != nil {
			return e
		}
		ref, ok, e := s.retainedWage(ctx, u, w, head)
		if e != nil {
			return e
		}
		if !ok {
			v.issue = "PREVIOUS"
			return nil
		}
		v.retained = true
		v.result = ref
		return nil
	}
	posts := map[string]int{}
	payDay := ""
	for _, part := range w.Segments {
		posts[part.Assignment] = part.Record
		if payDay != "" && part.PayDate != payDay {
			return staleTask()
		}
		payDay = part.PayDate
	}
	if len(posts) == 0 || !f.ValidDate(payDay) {
		return missing()
	}
	if w.input.Proposal != "" {
		return s.adoptEvaluated(ctx, u, v, head, payDay)
	}
	ids := slices.Sorted(maps.Keys(posts))
	main, order := v.terms.assignment, v.terms.order
	if v.terms == (groupPaymentTerms{}) {
		main = slices.MinFunc(ids, func(l, r string) int { return cmp.Or(cmp.Compare(posts[l], posts[r]), cmp.Compare(l, r)) })
		order = 1
	} else if _, ok := posts[main]; !ok || order < 1 {
		return missing()
	}
	plan := proposalState{Proposal: p.Proposal{ID: f.NewID(), Revision: f.NewID(), Person: w.Person, Assignment: main, ProposalCommand: p.ProposalCommand{Period: b.period, PlannedDate: payDay, Order: order}}, Month: b.month}
	if e = s.lockPayAssignments(ctx, ids...); e != nil {
		return e
	}
	u.freshTrials = make(map[string]p.Trial, len(ids))
	for _, id := range ids {
		t, issue, err := s.runInUnit(ctx, u, id, b.period, f.NewID())
		if err != nil {
			switch localCode(err) {
			case "M10_INPUT", "M10_CONFLICT":
				v.issue = "WAGE"
				return nil
			}
			return err
		}
		if issue != nil {
			if localCode(issue) != "M10_CONFLICT" && localCode(issue) != "M10_INPUT" {
				return issue
			}
			v.issue = "WAGE"
			return nil
		}
		if t.Person != w.Person || t.Assignment != id || t.Status != "READY" {
			return missing()
		}
		plan.Trials = append(plan.Trials, t.ID)
		u.freshTrials[t.ID] = t
	}
	if s.RegularContributions == nil {
		return missing()
	}
	quoter, ok := s.RegularContributions(u.guard).(contrib.PayrollQuoter)
	if !ok {
		return missing()
	}
	ctx, e = quoter.ForIncomeProposal(ctx)
	if e != nil {
		return e
	}
	basis, quote, e := s.proposeBasis(ctx, u, &plan, head, false)
	if e != nil {
		if e == noGroupObligation || contrib.IsAdoptionChanged(e) {
			v.issue = "CONTRIBUTION"
			return nil
		}
		if localCode(e) == "M10_CONFLICT" || localCode(e) == "M10_INPUT" {
			v.issue = "INCOME"
			return nil
		}
		return e
	}
	u.freshTrials = nil
	if e = s.saveProposal(ctx, u, plan); e != nil {
		return e
	}
	op, e := s.RegularTax(ctx, u.guard)
	if e != nil {
		return e
	}
	ledger := b.ledgers[payDay[:4]]
	if ledger == nil {
		return missing()
	}
	ref, pending, e := ledger.EvaluatePayroll(ctx, op, tax.EvaluationTarget{Person: w.Person, Authority: plan.Authority, Assignment: main, PayDate: payDay, Proposal: plan.ID, Revision: plan.Revision, Request: f.NewID()})
	if e != nil {
		return e
	}
	if pending {
		v.issue = "TAX"
		return nil
	}
	if ref.Assignment != main || ref.Proposal != plan.ID || ref.ProposalRevision != plan.Revision || !f.ValidID(ref.Member) || !f.ValidID(ref.ID) {
		return missing()
	}
	// Aggregate pay can cover a deduction that the responsible job
	// cannot bear. Use the same pay-line check as individual settlement
	// before accepting this attempt. All inputs are already held here.
	o := quote.Obligation
	result := p.Settlement{Tax: p.StatutoryBasis{Assignment: ref.Assignment, Amount: ref.MonthTax}, Contribution: p.StatutoryBasis{Assignment: o.Assignment, Amount: o.AmountCents}}
	if e = issueBalances(&result, basis, head); e != nil {
		if localCode(e) == "M10_CONFLICT" {
			v.issue = "INCOME"
			return nil
		}
		return e
	}
	if result.GrossDelta != plan.Gross || result.NetDelta != plan.Gross-plan.Personal-ref.Tax {
		return missing()
	}
	v.result = regularCandidate{proposal: plan.ID, revision: plan.Revision, assessment: ref.ID, member: ref.Member, contribution: plan.Contribution}
	return nil
}

// Income year depends on the planned payment date. A December
// payroll paid in January uses the new ledger. Incomplete roster
// entries have no tax target and are reported individually.
func groupPaymentYears(work []groupItem) map[string][]string {
	years := map[string][]string{}
	for _, row := range work {
		if row.Issue != "" || len(row.Segments) == 0 {
			continue
		}
		day := row.Segments[0].PayDate
		if !f.ValidDate(day) {
			continue
		}
		years[day[:4]] = append(years[day[:4]], row.Person)
	}
	return years
}
