package postgres

import (
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"context"
	"errors"
	"math/big"
	"slices"

	"time"

	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

const noTrialInput = "工资期内没有有效工资输入"

func (s *Store) Run(ctx context.Context, cred f.Credentials, id, periodID, key string) (out p.Trial, err error) {
	if !f.ValidID(periodID) || !f.ValidID(key) {
		return out, invalid("请选择工资期并使用有效申请号")
	}
	var issue error
	err = s.within(ctx, cred, "run", func(ctx context.Context, u *unit) error {
		if err := s.trialRequestLock(ctx, u, key); err != nil {
			return err
		}
		var used bool
		if err := u.tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM payroll.trial_batch WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3)", s.Instance, u.subject, key).Scan(&used); err != nil {
			return err
		}
		if used {
			return conflict("同一申请号已用于多岗试算")
		}
		var e error
		out, issue, e = s.runInUnit(ctx, u, id, periodID, key)
		if e != nil || issue != nil {
			return e
		}
		return s.projectPayrollTrial(ctx, u, &out)
	})
	if err == nil {
		err = issue
	}
	return committedResult(out, err)
}
func (s *Store) trialRequestLock(ctx context.Context, u *unit, key string) error {
	_, e := u.tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "payroll/request/"+s.Instance+"/"+u.subject+"/"+key)
	return e
}
func (s *Store) runInUnit(ctx context.Context, u *unit, id, periodID, key string) (out p.Trial, issue, err error) {
	return s.calculate(ctx, u, id, periodID, key, true)
}
func (s *Store) calculate(ctx context.Context, u *unit, id, periodID, key string, persist bool) (out p.Trial, issue, err error) {
	return s.calculateTrial(ctx, u, id, periodID, key, persist, false)
}

// A seal holder verifies the adopted data without running the inbox or writing a trial.
func (s *Store) calculateTrial(ctx context.Context, u *unit, id, periodID, key string, persist, verifyOnly bool) (out p.Trial, issue, err error) {
	if persist && verifyOnly {
		return out, nil, forbidden()
	}
	err = func() error {
		e := u.tx.QueryRow(ctx, "SELECT payroll.trial_original_result(instance_id,id),status,period_id::text FROM payroll.trial WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3", s.Instance, u.subject, key).Scan(&out, &out.Status, &out.PeriodID)
		if e == nil {
			_, rights, err := s.assignmentRights(ctx, u, out.Assignment, true)
			if err != nil {
				return err
			}
			// Cancellation owns the same assignment lock. Only the immutable
			// original can be reused from before the wait.
			if err := u.tx.QueryRow(ctx, "SELECT status FROM payroll.trial WHERE instance_id=$1 AND id=$2", s.Instance, out.ID).Scan(&out.Status); err != nil {
				return err
			}
			if err := s.requireOriginal(ctx, u, out, true); err != nil {
				return err
			}
			if err := s.authorizeResult(ctx, u, rights.CanRead("history"), out); err != nil {
				return err
			}
			if out.Assignment != id || out.PeriodID != periodID {
				return conflict("同一试算申请号已用于其他人员或工资期")
			}
			e = s.currentStatus(ctx, u, out.Assignment, &out)
			projectEligibility(&out, rights.CanRead("history"))
			return e
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		term, rights, e := s.assignmentRights(ctx, u, id, true)
		if e != nil {
			return e
		}
		var month string
		e = u.tx.QueryRow(ctx, "SELECT to_char(month,'YYYY-MM') FROM payroll.pay_period WHERE instance_id=$1 AND id=$2", s.Instance, periodID).Scan(&month)
		if errors.Is(e, pgx.ErrNoRows) {
			return missing()
		}
		if e != nil {
			return e
		}
		if verifyOnly {
			ok, err := s.periodPermit(ctx, u, "read", id, monthPeriod(month))
			if err != nil {
				return err
			}
			if !ok || !rights.CanRead("history") {
				return forbidden()
			}
		} else {
			if e = s.requirePeriodRun(ctx, u, id, month); e != nil {
				return e
			}
			issue, e = s.syncInputs(ctx, u, id, term.Person, nil)
			if e != nil || issue != nil {
				return e
			}
		}
		head, e := s.Feed.DeliveryHead(ctx, id)
		if e != nil {
			return e
		}
		_, adopted, e := s.progress(ctx, u, id)
		if e != nil {
			return e
		}
		if adopted != head {
			if verifyOnly {
				return notRegular()
			}
			full, e := u.permits(ctx, "read", id, "")
			if e != nil {
				return e
			}
			if !full || !rights.CanRead("history") && adopted+1 < head {
				issue = conflict("工资核算所需的基本工资依据尚未齐备，请联系薪酬核算员")
				return nil
			}
			var reason string
			if e := u.tx.QueryRow(ctx, "SELECT issue FROM payroll.inbox WHERE instance_id=$1 AND source_id=$2 AND version=$3", s.Instance, id, adopted+1).Scan(&reason); e != nil {
				return e
			}
			issue = conflict(reason)
			return nil
		}
		out = p.Trial{Submission: key, PeriodID: periodID, TrialRef: p.TrialRef{ID: f.NewID(), Status: "READY", Month: month}, Assignment: id, Person: term.Person, Watermark: adopted, Lines: []p.Line{}, Item: "BASIC", Rule: d.Rule}
		period := monthPeriod(month)
		live, e := s.Assignments.PayAssignment(ctx, u.enterprise, u.subject, id, max(term.From, period.From), u.today, true)
		if e != nil {
			return e
		}
		out.AssignmentSource = live.Source
		if live.Cancelled {
			return invalid("所选任职已撤销")
		}
		if live.From > period.From {
			period.From = live.From
		}
		if live.Until != "" {
			period.Until = min(period.Until, live.Until)
		}
		if !period.Valid() {
			return invalid("工资期内没有有效任职")
		}
		rows, e := u.tx.Query(ctx, `SELECT lower(i.period * daterange($3,$4,'[)'))::text,upper(i.period * daterange($3,$4,'[)'))::text,
    payroll.received_delivery_value(b.instance_id,b.delivery_id),a.id::text,coalesce(i.part_index,-1) FROM payroll.input i JOIN payroll.adoption a USING(instance_id,source_id,version)
    JOIN payroll.inbox b USING(instance_id,source_id,version) WHERE i.instance_id=$1 AND i.assignment_id=$2 AND i.period && daterange($3,$4,'[)') ORDER BY lower(i.period),i.part_index IS NOT NULL,i.source_id,i.part_index`, s.Instance, id, period.From, period.Until)
		if e != nil {
			return e
		}
		type input struct {
			from, until string
			event       c.Delivery
			adoption    string
			index       int
		}
		inputs, e := pgx.CollectRows(rows, func(row pgx.CollectableRow) (v input, err error) {
			err = row.Scan(&v.from, &v.until, &v.event, &v.adoption, &v.index)
			return
		})
		if e != nil {
			return e
		}
		active, e := s.activeWindows(ctx, u, id, period)
		if e != nil {
			return e
		}
		processing := map[string]p.Definition{}
		selectionDay := endOfMonth(month)
		var members []memberWindow
		for _, w := range active {
			resolved, e := s.memberWindows(ctx, u, id, periodID, w)
			if e != nil {
				return e
			}
			for i := range resolved {
				m := &resolved[i]
				legal, e := s.payerForAssignment(ctx, u, live, m.basis.Group.Employer, m.span)
				if e != nil {
					return e
				}
				m.basis.Legal = legal
				id := m.basis.Group.Definition
				def, found := processing[id]
				if !found {
					def, e = s.resolveDefinition(ctx, u, id, selectionDay)
					if e != nil {
						return e
					}
					processing[id] = def
				}
				m.basis.Processing = &def
				out.Attributions = append(out.Attributions, memberSegment(m.span, &m.basis))
			}
			members = append(members, resolved...)
		}
		allowanceWindows := []f.Period{}
		for _, member := range members {
			if member.selection() != baseEligibility {
				allowanceWindows = append(allowanceWindows, member.span)
			}
		}
		out.AllowanceWindows = &allowanceWindows
		streams, e := s.Feed.AllowanceStreams(ctx, id)
		if e != nil {
			return e
		}
		adoptedRules, e := s.adoptedSourceRules(ctx, u, id, p.PayPeriod{ID: periodID, Month: month}, members)
		if e != nil {
			return e
		}
		paidAllowanceWindows := func(event c.Delivery) []f.Period {
			var paid []f.Period
			for _, part := range allowancePeriods(event, id, period) {
				event.Effective = &part.Quote
				paid = append(paid, ordinarySourcePeriods(c.PeriodDelivery{Period: part.Period, Delivery: event}, members, adoptedRules)...)
			}
			return paid
		}
		for _, stream := range streams {
			head, e := s.Feed.AllowanceHead(ctx, stream)
			if e != nil {
				return e
			}
			event, e := s.Feed.AllowanceEvent(ctx, stream, head)
			if e != nil {
				return e
			}
			_, adopted, e := s.progress(ctx, u, stream)
			if e != nil {
				return e
			}
			windows := paidAllowanceWindows(event)
			if len(windows) > 0 {
				overlap, e := s.overlapDuring(ctx, stream, id, windows)
				if e != nil {
					return e
				}
				if overlap {
					issue = conflict("按人和按任职待遇期间重叠，请核对原待遇截止日")
					return nil
				}
			}
			if len(windows) == 0 && adopted == head {
				continue
			}
			if adopted != head {
				var prior c.Delivery
				if adopted > 0 {
					prior, e = s.Feed.AllowanceEvent(ctx, stream, adopted)
					if e != nil {
						return e
					}
				}
				if len(windows) > 0 || len(paidAllowanceWindows(prior)) > 0 {
					issue = conflict("个人待遇尚有未连续采用的来源或缺少工资项目对应")
					return nil
				}
				continue
			}
			if out.AllowanceVersions == nil {
				out.AllowanceVersions = map[string]int64{}
			}
			out.AllowanceVersions[stream] = adopted
		}
		// Observe the shared month slot in lock order. Only non-daily base pay
		// and earnings using confirmed time depend on the absence head.
		absenceHead, e := s.worktimeHead(ctx, u, id, month, "absence")
		if e != nil {
			return e
		}
		absence := absenceHead.Publication
		var deductions []int
		deductibleBase := false
		var missingDeductionMapping string
		for _, v := range inputs {
			q := v.event.Effective
			var benefit *p.AllowanceBasis
			var sourceIssue string
			if v.index >= 0 {
				if v.index >= len(v.event.Parts) {
					return conflict("待遇采用与原下发分段不符")
				}
				part := v.event.Parts[v.index]
				q = &part.Quote
				if !slices.ContainsFunc(members, func(m memberWindow) bool {
					return m.span.Overlaps(part.Period) && m.allows(part.Quote.Component)
				}) {
					continue
				}
				sourceIssue = part.Issue
				benefit = &p.AllowanceBasis{Source: v.event.Source, Name: q.ComponentName, Mode: part.Mode, Entitlement: part.Entitlement, Month: month, PlanRevision: q.PlanRevision, PlanSource: part.PlanSource, ScopeVersion: part.ScopeVersion, AssignmentSource: part.TermSource}
			}
			if q == nil {
				return conflict("采用缺少有效金额原件")
			}
			ms, e := s.mappingRecords(ctx, u, q.Component, v.event.Purpose, false)
			if e != nil {
				return e
			}
			hiddenSalary := benefit == nil && !rights.CanRead("history") && v.event.Version != head
			for _, span := range mappingPeriods(f.Period{From: v.from, Until: v.until}, ms) {
				m := mappingAt(ms, span.From)
				mappingProblem := mappingIssue(q, m)
				var firstGap string
				for _, member := range members {
					if benefit != nil && !member.allows(q.Component) {
						continue
					}
					window := member.span
					part := f.Period{From: max(span.From, window.From), Until: min(span.Until, window.Until)}
					if !part.Valid() {
						continue
					}
					line := p.Line{Allowance: benefit, Member: &member.basis, Period: part, Award: q.ID,
						Revision: q.Revision, Delivery: v.event.ID, Version: v.event.Version, Adoption: v.adoption,
						Component: q.Component, Currency: q.Currency, Unit: q.Unit, Frequency: q.Frequency,
						Amount: q.Amount, Applied: q.Applied}
					// An excluded ordinary earning still has its own absence deduction.
					// Observe the salary even at zero, but require a mapping only if
					// the ordinary earning or a paid absence date needs that mapping.
					deductible := benefit == nil && deductsAbsence(q.Frequency)
					deductibleBase = deductibleBase || deductible
					issueFrom := part.From
					if len(adoptedRules) > 0 && (sourceIssue != "" || mappingProblem != "") {
						delivery := v.event
						delivery.Effective = q
						selected := ordinarySourcePeriods(c.PeriodDelivery{Period: part, Delivery: delivery}, []memberWindow{member}, adoptedRules)
						if len(selected) == 0 {
							if deductible && absenceDays(absenceHead, member, part) > 0 {
								// A reader of the absence may still lack the salary history.
								if hiddenSalary {
									missingDeductionMapping = payrollSourcesPending
								} else if missingDeductionMapping == "" {
									missingDeductionMapping = mappingProblem
								}
							}
							out.Lines = append(out.Lines, line)
							continue
						}
						// STOP or a targeted override may hide the start of this
						// mapping period. Keep valuation on the original period.
						issueFrom = selected[0].From
					}
					if sourceIssue != "" {
						issue = conflict(sourceIssue)
						return nil
					}
					if mappingProblem != "" {
						if hiddenSalary {
							return invalid(payrollSourcesPending)
						}
						// Parallel calendars can resume in a different order
						// from the recorded shares of the same salary.
						if firstGap == "" || issueFrom < firstGap {
							firstGap = issueFrom
						}
						continue
					}
					line.Mapping = *m
					if q.Frequency == "DAY" {
						// Obtain the confirmed quantity once the calculation has kept this slice.
						out.Lines = append(out.Lines, line)
						continue
					}
					cal := member.basis.Calendar
					count := coveredDays(cal.Days, part)
					exact, e := d.Portion(q.Amount, m.Factor, count, cal.Denominator)
					if e != nil {
						return e
					}
					share, _ := new(big.Rat).SetString(member.basis.Percent)
					exact.Mul(exact, share).Quo(exact, big.NewRat(100, 1))
					line.Covered, line.Exact, line.DisplayAmount = count, exact.RatString(), exact.FloatString(2)
					out.Lines = append(out.Lines, line)
					if !deductible {
						continue
					}
					if count := absenceDays(absenceHead, member, part); count > 0 {
						deduction, err := d.Portion(q.Amount, m.Factor, count, cal.Denominator)
						if err != nil {
							return err
						}
						deduction.Mul(deduction, share).Quo(deduction, big.NewRat(-100, 1))
						deductions = append(deductions, len(out.Lines))
						line.ResultItem = "ABSENCE"
						line.Exact = deduction.RatString()
						line.DisplayAmount = deduction.FloatString(2)
						line.Covered = count
						out.Lines = append(out.Lines, line)
					}
				}
				if firstGap != "" {
					return invalid(firstGap + " · " + mappingProblem)
				}
			}
		}
		// An earlier business issue may commit M09 receipts for recovery.
		// Wait until all such exits have passed before adopting any time.
		if deductibleBase {
			_, pending, err := s.confirmedAbsence(ctx, u, id, month)
			if err != nil {
				return err
			}
			if pending != "" {
				issue = conflict(pending)
				return nil
			}
			if missingDeductionMapping != "" {
				message, err := s.timeIssue(ctx, u, id, month, "absence", absenceHead.Revision, missingDeductionMapping)
				if err != nil {
					return err
				}
				return invalid(message)
			}
			out.AbsenceRevision = absenceHead.Revision
		}
		if len(deductions) > 0 {
			basis, err := s.adoptTime(ctx, u, absence)
			if err != nil {
				return err
			}
			for _, i := range deductions {
				out.Lines[i].Time = basis
			}
		}
		grants, e := s.Feed.BonusGrants(ctx, id, period)
		if e != nil {
			return e
		}
		bonus, e := s.bonusLines(ctx, u, grants, members)
		if e != nil {
			return e
		}
		out.Lines = append(out.Lines, bonus...)
		configured, e := s.appendConfiguredEarnings(ctx, u, &out, period, members, absenceHead)
		if e != nil {
			return e
		}
		if !deductibleBase && usesConfirmedTime(&out) {
			_, pending, err := s.confirmedAbsence(ctx, u, id, month)
			if err != nil {
				return err
			}
			if pending != "" {
				return conflict(pending)
			}
			out.AbsenceRevision = absenceHead.Revision
		}
		if e = s.appendBenefitDeductions(ctx, u, &out, members, persist); e != nil {
			return e
		}

		if len(out.Lines) == 0 && !configured {
			return invalid(noTrialInput)
		}
		if len(out.Lines) == 0 {
			useFirstTrialMember(&out, &members[0].basis)
		}
		originals, e := s.Feed.PeriodDeliveries(ctx, period, id)
		if e != nil {
			return e
		}
		out.Eligibility, e = s.elementDecisions(ctx, u, period, members, originals)
		if e != nil {
			return e
		}
		if e := s.authorizeResult(ctx, u, rights.CanRead("history"), out); e != nil {
			return e
		}
		if e = s.finishTrial(ctx, u, &out, persist); e != nil {
			return e
		}
		if persist {
			if e = s.saveTrialPayers(ctx, u, out, members); e != nil {
				return e
			}
		}
		projectEligibility(&out, rights.CanRead("history"))
		return nil
	}()
	return
}

func useFirstTrialMember(out *p.Trial, first *p.MemberBasis) {
	out.Calendar, out.CalendarID, out.CalendarName = first.Calendar.Calendar, first.Calendar.ID, first.Group.Name
	out.Allocation, out.Employer = first.Membership, first.Group.Employer
	out.Rule = first.Processing.Rule
}

func (s *Store) finishTrial(ctx context.Context, u *unit, out *p.Trial, persist bool) error {
	var e error
	if len(out.Lines) > 0 {
		useFirstTrialMember(out, out.Lines[0].Member)
	}
	if out.CalculationDigest != "" {
		if err := assignConfiguredDisplayAmounts(out); err != nil {
			return err
		}
	}
	out.Gross, out.Item, e = replayGross(*out)
	if e != nil {
		return e
	}
	if !persist {
		return nil
	}
	if _, e = u.tx.Exec(ctx, insertTrial, s.Instance, out.ID, u.subject, out.Submission, out.Assignment, out.PeriodID, out); e != nil || out.CalculationDigest == "" {
		return e
	}
	_, e = u.tx.Exec(ctx, `INSERT INTO payroll.trial_configuration (instance_id,trial_id,digest) VALUES ($1,$2,$3)`, s.Instance, out.ID, out.CalculationDigest)
	if e != nil {
		return e
	}
	return s.storeCalculationDecisions(ctx, u, *out)
}

func (s *Store) RunBatch(ctx context.Context, cred f.Credentials, in p.TrialBatch, key string) (out []p.Trial, err error) {
	if !f.ValidID(in.Period) || !f.ValidID(key) || len(in.Assignments) < 2 || len(in.Assignments) > 100 {
		return nil, invalid("请选择同一人员本期的任职")
	}
	for _, id := range in.Assignments {
		if !f.ValidID(id) {
			return nil, invalid("请选择有效的任职")
		}
	}
	ids := slices.Sorted(slices.Values(in.Assignments))
	if len(slices.Compact(slices.Clone(ids))) != len(ids) {
		return nil, invalid("每份任职只能提交一次")
	}
	err = s.within(ctx, cred, "run", func(ctx context.Context, u *unit) error {
		if e := s.trialRequestLock(ctx, u, key); e != nil {
			return e
		}
		var savedPeriod string
		var savedIDs, trials []string
		e := u.tx.QueryRow(ctx, "SELECT period_id::text,assignments::text[],trials::text[] FROM payroll.trial_batch WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3", s.Instance, u.subject, key).Scan(&savedPeriod, &savedIDs, &trials)
		checking := ids
		replay := e == nil
		if replay {
			checking = savedIDs
		} else if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		var month string
		if !replay {
			var used bool
			if e = u.tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM payroll.trial WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3)", s.Instance, u.subject, key).Scan(&used); e != nil {
				return e
			}
			if used {
				return conflict("同一申请号已用于单岗试算")
			}

			month, e = s.periodMonth(ctx, u, in.Period)
			if e != nil {
				return e
			}
			// Reject a mixed set before taking any payroll term or M04
			// person lock. A replay is scoped exclusively by its saved set.
			if s.PayPeople == nil {
				return errors.New("payroll requires the staffing person matcher")
			}
			same, err := s.PayPeople.SamePayPerson(ctx, ids)
			if err != nil {
				return err
			}
			if !same {
				return forbidden()
			}
		}
		var person string
		rights := map[string]bool{}
		for _, id := range checking {
			term, r, e := s.assignmentRights(ctx, u, id, true)
			if hidden(e) {
				return forbidden()
			}
			if e != nil {
				return e
			}
			if person != "" && person != term.Person {
				return forbidden()
			}
			person = term.Person
			rights[id] = r.CanRead("history")
		}
		if replay {
			out, e = s.readBatchTrials(ctx, u, savedIDs, trials, rights)
			if hidden(e) {
				return forbidden()
			}
			if e != nil {
				return e
			}
			if savedPeriod != in.Period || !slices.Equal(ids, savedIDs) {
				return conflict("同一申请号的内容已变化")
			}
			return nil
		}
		for _, id := range ids {
			if e = s.requirePeriodRun(ctx, u, id, month); e != nil {
				return e
			}
		}
		posts, e := s.periodCandidates(ctx, u, p.PayPeriod{ID: in.Period, Month: month}, person, false)
		if e != nil {
			return e
		}
		if !slices.Equal(ids, contributingAssignments(posts)) {
			return conflict("本次所需任职已变化，请重读办理范围")
		}
		for _, id := range ids {
			v, issue, e := s.runInUnit(ctx, u, id, in.Period, f.NewID())
			if e != nil {
				return e
			}
			if issue != nil {
				return issue
			}
			if e = s.projectPayrollTrial(ctx, u, &v); e != nil {
				return e
			}
			out = append(out, v)
			trials = append(trials, v.ID)
		}
		if e = s.recheckCostAssignments(ctx, u); e != nil {
			return e
		}
		_, e = u.tx.Exec(ctx, "INSERT INTO payroll.trial_batch(instance_id,subject_id,request_id,period_id,assignments,trials) VALUES($1,$2,$3,$4,$5,$6)", s.Instance, u.subject, key, in.Period, ids, trials)
		return e
	})
	if err != nil {
		return nil, err
	}
	return committedResult(out, err)
}

// A shared allowance stream can contain several decisions and posts.
// Carry only the source restrictions to the response projection, not to the
// original used for persistence, replay or comparison.
type allowanceDecisionKey struct{ assignment, source, revision string }

// Without access to historical compensation, each result must still be
// covered by the current facts. Check new trials and receipts identically.
func (s *Store) authorizeResult(ctx context.Context, u *unit, history bool, trial p.Trial) error {
	if history {
		return nil
	}
	for _, decision := range trial.CalculationDecisions {
		if err := s.authorizeCurrentCalculation(ctx, decision.Definition, decision.Period, decision.ProgramRevision, decision.Input, decision.InputRevision); err != nil {
			return err
		}
	}
	head, err := s.Feed.DeliveryHead(ctx, trial.Assignment)
	if err != nil {
		return err
	}
	var event c.Delivery
	if head > 0 {
		event, err = s.Feed.DeliveryAt(ctx, trial.Assignment, head)
		if err != nil {
			return err
		}
	}
	var currentBonuses map[string]string
	for _, line := range trial.Lines {
		if line.Benefit != nil {
			costs, err := s.benefitCosts(ctx, u, trial.Assignment, trial.Month)
			if err != nil {
				return err
			}
			if !slices.ContainsFunc(costs, func(cost p.BenefitDeduction) bool {
				return cost.Cost == line.Benefit.Cost && cost.SourceRevision == line.Benefit.SourceRevision
			}) {
				return missing()
			}
			continue
		}
		if line.Calculation != nil {
			if line.Member == nil {
				return missing()
			}
			trace := line.Calculation
			if e := s.authorizeCurrentCalculation(ctx, line.Member.Group.Definition, line.Period, trace.ProgramRevision, inputInstance(trace), trace.InputRevision); e != nil {
				return e
			}
			if line.Adoption == "" {
				continue
			}
		}
		if line.Bonus != nil {
			if currentBonuses == nil {
				grants, e := s.Feed.BonusGrants(ctx, trial.Assignment, monthPeriod(trial.Month))
				if e != nil {
					return e
				}
				currentBonuses = map[string]string{}
				for _, g := range grants {
					currentBonuses[g.ID] = g.Revision
				}
			}
			rev, exists := currentBonuses[line.Bonus.ID]
			if !exists || rev != line.Bonus.Revision {
				return missing()
			}
			if line.Bonus.Assignment != trial.Assignment {
				return missing()
			}
			continue
		}
		if line.Allowance != nil {
			n, e := s.Feed.AllowanceHead(ctx, line.Allowance.Source)
			if e != nil {
				return e
			}
			current, e := s.Feed.AllowanceEvent(ctx, line.Allowance.Source, n)
			if e != nil {
				return e
			}
			if !matchesCurrentAllowance(line, allowancePeriods(current, trial.Assignment, line.Period)) {
				return missing()
			}
			if !canShowAllowanceDecision(history, line.Revision, current.Original.Revision) {
				if u.restrictedAllowances == nil {
					u.restrictedAllowances = make(map[allowanceDecisionKey]bool)
				}
				u.restrictedAllowances[allowanceDecisionKey{trial.Assignment, line.Allowance.Source, line.Revision}] = true
			}
			continue
		}
		if event.Action == "WITHDRAW" || line.Version != head || line.Revision != event.Original.Revision {
			return missing()
		}
	}
	return nil
}

func matchesCurrentAllowance(line p.Line, observed []c.AllowancePart) bool {
	var matching []f.Period
	var boundaries []string
	for _, part := range observed {
		if part.Quote.Revision == line.Revision && part.Quote.PlanRevision == line.Allowance.PlanRevision && part.Quote.Amount == line.Amount {
			matching = append(matching, part.Period)
			boundaries = append(boundaries, part.Period.From, part.Period.Until)
		}
	}
	for _, span := range line.Period.Split(boundaries) {
		if !slices.ContainsFunc(matching, func(part f.Period) bool { return part.Includes(span.From) }) {
			return false
		}
	}
	return true
}
func monthPeriod(month string) f.Period {
	start, _ := time.Parse("2006-01", month)
	return f.Period{From: start.Format(time.DateOnly), Until: start.AddDate(0, 1, 0).Format(time.DateOnly)}
}
func (s *Store) currentStatus(ctx context.Context, u *unit, id string, v *p.Trial) error {
	if v.Status != "READY" && v.Status != "STALE" {
		return nil
	}
	// A bonus-only settlement also carries a new original for a post
	// receiving no grant. Its regular wage still belongs to the sealed run.
	var separate bool
	if err := u.tx.QueryRow(ctx, `SELECT coalesce(bool_and(o.bonus_only),false)
FROM payroll.candidate_trial ct JOIN payroll.candidate_original o USING(instance_id,candidate_id)
WHERE ct.instance_id=$1 AND ct.trial_id=$2`, s.Instance, v.ID).Scan(&separate); err != nil {
		return err
	}
	if v.Status == "READY" {
		return s.checkTrialSources(ctx, u, id, v, separate)
	}
	ok, err := s.recheckMappingMarker(ctx, u, v, separate)
	if err != nil || !ok {
		return err
	}
	checked := *v
	checked.Status = "READY"
	if err := s.checkTrialSources(ctx, u, id, &checked, separate); err != nil {
		if hidden(err) {
			return nil
		}
		return err
	}
	v.Status = checked.Status
	return nil
}

func absenceDays(head WorktimeObservation, member memberWindow, span f.Period) int {
	if head.Publication == nil {
		return 0
	}
	count := 0
	for _, day := range head.Publication.Dates {
		if span.Includes(day) && member.span.Includes(day) && slices.Contains(member.basis.Calendar.Days, day) {
			count++
		}
	}
	return count
}

func usesConfirmedTime(v *p.Trial) bool {
	return v.AttendanceRevision != "" || slices.ContainsFunc(v.Lines, func(line p.Line) bool { return line.Time != nil })
}

// Annual quotes are paid in monthly instalments. Daily quotes use
// reconciled attendance instead of a separate absence deduction.
func deductsAbsence(frequency string) bool {
	return frequency == "MONTH" || frequency == "YEAR"
}

func baseWithAbsence(event c.Delivery) bool {
	return event.Purpose == c.BasePayPurpose && event.Effective != nil && deductsAbsence(event.Effective.Frequency)
}

// A first absence can change a monthly deduction even when the original
// trial had no time line. Earlier trials also recorded unrelated heads.
func (s *Store) trialUsesAbsence(ctx context.Context, v *p.Trial) (bool, error) {
	if usesConfirmedTime(v) || slices.ContainsFunc(v.Lines, func(line p.Line) bool {
		return line.Delivery != "" && line.Allowance == nil && line.Bonus == nil && deductsAbsence(line.Frequency)
	}) {
		return true, nil
	}
	if v.Watermark == 0 || v.CalculationDigest == "" {
		return false, nil
	}
	// A configured replacement may have suppressed the base line itself.
	// The independent absence deduction still uses the adopted salary.
	sources, err := s.Feed.PeriodDeliveries(ctx, monthPeriod(v.Month), v.Assignment)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(sources, func(source c.PeriodDelivery) bool {
		return baseWithAbsence(source.Delivery) && slices.ContainsFunc(v.Attributions, func(part p.AttributionSegment) bool {
			return part.BonusGrant == "" && part.Period.Overlaps(source.Period)
		})
	}), nil
}

func (s *Store) checkTrialSources(ctx context.Context, u *unit, id string, v *p.Trial, separate bool) error {
	if !separate {
		configuredChanged, err := s.calculationChanged(ctx, u, *v)
		if err != nil || configuredChanged {
			if configuredChanged {
				v.Status = "STALE"
			}
			return err
		}
		changed, err := s.unassignedEligibilityChanged(ctx, u, v)
		if err != nil {
			return err
		}
		if changed {
			v.Status = "STALE"
			return nil
		}
	}
	grants, err := s.Feed.BonusGrants(ctx, id, monthPeriod(v.Month))
	if err != nil {
		return err
	}
	adoptedBonuses := bonusRevisions(v.Lines)
	for _, g := range grants {
		revision, found := adoptedBonuses[g.ID]
		delete(adoptedBonuses, g.ID)
		include, err := s.payableBonus(ctx, u, g)
		if err != nil {
			return err
		}
		if !include && !found {
			continue
		}
		if !found || revision != g.Revision {
			v.Status = "STALE"
			return nil
		}
	}
	if len(adoptedBonuses) > 0 {
		v.Status = "STALE"
		return nil
	}
	if !separate {
		absence, err := s.worktimeHead(ctx, u, id, v.Month, "absence")
		if err != nil {
			return err
		}
		if absence.Revision != v.AbsenceRevision {
			depends, err := s.trialUsesAbsence(ctx, v)
			if err != nil {
				return err
			}
			if depends {
				v.Status = "STALE"
				return nil
			}
		}
		if v.AttendanceRevision != "" {
			current, pending, err := s.currentAttendance(ctx, u, id, v.Month, absence)
			if err != nil {
				return err
			}
			if pending != "" || current == nil || current.Revision != v.AttendanceRevision {
				v.Status = "STALE"
				return nil
			}
		}
		benefitsChanged, err := s.benefitSourcesChanged(ctx, u, *v)
		if err != nil || benefitsChanged {
			if benefitsChanged {
				v.Status = "STALE"
			}
			return err
		}
	}
	// Regular trials use every active segment, including days without earnings.
	// A separate bonus deliberately carries the sealed regular wage unchanged.
	parts := v.Attributions
	if separate {
		parts = slices.DeleteFunc(slices.Clone(parts), func(part p.AttributionSegment) bool { return part.BonusGrant == "" })
	}
	if len(parts) > 0 {
		var changed bool
		err := u.tx.QueryRow(ctx, `SELECT EXISTS (
 SELECT FROM jsonb_array_elements($2::jsonb) a WHERE NOT EXISTS (
  SELECT FROM payroll.group_period g
  JOIN payroll.pay_definition original ON original.instance_id=g.instance_id AND original.id=(a->>'definitionId')::uuid AND original.revision=(a->>'definitionRevision')::uuid
  JOIN payroll.definition_period d ON d.instance_id=original.instance_id AND d.id=original.id AND d.period @> $3::date AND d.rule_version=original.rule_version
  JOIN payroll.member_calendar c ON c.instance_id=g.instance_id AND c.group_id=g.group_id AND c.period_id=$4 AND c.run_type='REGULAR'
  JOIN LATERAL (SELECT r.revision,r.deleted FROM payroll.calendar_revision r WHERE r.instance_id=c.instance_id AND r.calendar_id=c.id ORDER BY r.ordinal DESC LIMIT 1) cal ON NOT cal.deleted
  WHERE g.instance_id=$1 AND g.group_id=(a->>'groupId')::uuid AND g.revision=(a->>'groupRevision')::uuid
    AND (a->>'calendarRevision' IS NULL OR cal.revision=(a->>'calendarRevision')::uuid)
    AND g.period @> daterange((a->>'from')::date,(a->>'until')::date,'[)')))`, s.Instance, parts, endOfMonth(v.Month), v.PeriodID).Scan(&changed)
		if err != nil {
			return err
		}
		if changed {
			v.Status = "STALE"
			return nil
		}
	}
	checked := map[string]bool{}
	for _, line := range v.Lines {
		if separate && line.Bonus == nil {
			continue
		}
		if line.Member == nil || line.Member.Processing == nil {
			continue
		}
		frozen := line.Member.Processing
		if checked[frozen.ID] {
			continue
		}
		checked[frozen.ID] = true
		current, e := s.resolveDefinition(ctx, u, frozen.ID, endOfMonth(v.Month))
		if e != nil {
			return e
		}
		if current.Rule != frozen.Rule {
			v.Status = "STALE"
			return nil
		}
	}
	if separate {
		for _, day := range bonusDays(*v) {
			if v.AssignmentSource == "" || !f.ValidDate(day) {
				v.Status = "STALE"
				return nil
			}
			changed, e := s.Assignments.PayCoverageChanged(ctx, u.enterprise, u.subject, id, v.AssignmentSource, u.today, dayPeriod(day))
			if e != nil {
				return e
			}
			if changed {
				v.Status = "STALE"
				break
			}
		}
		return nil
	}
	if v.AssignmentSource != "" {
		changed, e := s.Assignments.PayCoverageChanged(ctx, u.enterprise, u.subject, id, v.AssignmentSource, u.today, monthPeriod(v.Month))
		if e != nil {
			return e
		}
		if changed {
			v.Status = "STALE"
			return nil
		}
	}
	head, e := s.Feed.DeliveryHead(ctx, id)
	if e != nil {
		return e
	}
	for n := head; n > v.Watermark; n-- {
		change, e := s.Feed.DeliveryAt(ctx, id, n)
		if e != nil {
			return e
		}
		if change.Period.Overlaps(monthPeriod(v.Month)) {
			v.Status = "STALE"
			break
		}
	}
	if v.Status == "READY" {
		return s.allowanceStatus(ctx, u, id, v)
	}
	return nil
}
func (s *Store) ReadTrial(ctx context.Context, cred f.Credentials, key string, lookup p.TrialLookup) (out p.Trial, err error) {
	return s.readTrial(ctx, cred, key, lookup, false)
}

func (s *Store) readTrial(ctx context.Context, cred f.Credentials, key string, lookup p.TrialLookup, replay bool) (out p.Trial, err error) {
	if !f.ValidID(key) {
		return out, missing()
	}
	cancel := lookup == p.CancelTrial
	action := "read"
	if lookup == p.RefreshTrialActions {
		action = "refresh"
	}
	if cancel {
		action = "run"
	}
	err = s.within(ctx, cred, action, func(ctx context.Context, u *unit) error {
		var id string
		filter := "instance_id=$1 AND id=$2"
		args := []any{s.Instance, key}
		if lookup == p.TrialByRequest {
			filter = "instance_id=$1 AND request_id=$2 AND subject_id=$3"
			args = append(args, u.subject)
		}
		e := u.tx.QueryRow(ctx, "SELECT assignment_id::text FROM payroll.trial WHERE "+filter, args...).Scan(&id)
		if errors.Is(e, pgx.ErrNoRows) {
			return missing()
		}
		if e != nil {
			return e
		}
		_, r, e := s.assignmentRights(ctx, u, id, true)
		if e != nil {
			return e
		}
		e = u.tx.QueryRow(ctx, "SELECT payroll.trial_original_result(instance_id,id),status,period_id::text FROM payroll.trial WHERE "+filter, args...).Scan(&out, &out.Status, &out.PeriodID)
		if e != nil {
			return e
		}
		if e := s.requireOriginal(ctx, u, out, cancel); e != nil {
			return e
		}
		if e := s.authorizeResult(ctx, u, r.CanRead("history"), out); e != nil {
			return e
		}
		if (lookup == p.TrialWithActions || lookup == p.RefreshTrialActions) && out.Status != "CANCELLED" {
			out.CanCancel, e = s.originalPermit(ctx, u, "run", out)
			if e != nil {
				return e
			}
		}
		if out.CanCancel || cancel {
			var adopted bool
			// Both cancellation and confirmation own the assignment lock.
			e = u.tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM payroll.income_trial t
 JOIN payroll.regular_seal r ON (r.instance_id,r.proposal_id)=(t.instance_id,t.proposal_id)
 WHERE t.instance_id=$1 AND t.trial_id=$2 AND NOT EXISTS(
 SELECT FROM payroll.regular_reversal x WHERE x.instance_id=r.instance_id AND x.original_id=r.result_id))`, s.Instance, out.ID).Scan(&adopted)
			if e != nil {
				return e
			}
			if adopted {
				out.CanCancel = false
				if cancel {
					return conflict("试算已用于正式工资，不能取消")
				}
			}
		}
		if cancel {
			if _, e = u.tx.Exec(ctx, "UPDATE payroll.trial SET status='CANCELLED' WHERE instance_id=$1 AND id=$2 AND status<>'CANCELLED'", s.Instance, out.ID); e != nil {
				return e
			}
			out.Status = "CANCELLED"
		}
		if e = s.currentStatus(ctx, u, id, &out); e != nil {
			return e
		}
		if replay {
			if e = s.verifyConfiguredOriginal(ctx, u, out); e != nil {
				return e
			}
			if e = s.verifyBenefitOriginals(ctx, out); e != nil {
				return e
			}
			out.Gross, out.Item, e = replayGross(out)
			if e != nil {
				return e
			}
		}
		projectEligibility(&out, r.CanRead("history"))
		return s.projectPayrollTrial(ctx, u, &out)
	})
	return committedResult(out, err)
}
func (s *Store) TrialReceipt(ctx context.Context, cred f.Credentials, key string) (p.Trial, error) {
	return s.ReadTrial(ctx, cred, key, p.TrialByRequest)
}

func (s *Store) activeWindows(ctx context.Context, u *unit, id string, period f.Period) ([]f.Period, error) {
	return st.ActivePayPeriods(ctx, s.Assignments, u.enterprise, u.subject, id, u.today, period)
}

func (s *Store) readBatchTrials(ctx context.Context, u *unit, ids, trials []string, rights map[string]bool) (out []p.Trial, err error) {
	if len(ids) != len(trials) {
		return nil, missing()
	}
	for i, trial := range trials {
		var v p.Trial
		if e := u.tx.QueryRow(ctx, "SELECT payroll.trial_original_result(instance_id,id),status,period_id::text FROM payroll.trial WHERE instance_id=$1 AND id=$2", s.Instance, trial).Scan(&v, &v.Status, &v.PeriodID); e != nil {
			return nil, e
		}
		if _, seen := rights[ids[i]]; !seen || v.Assignment != ids[i] {
			return nil, missing()
		}
		if e := s.requireOriginal(ctx, u, v, u.action == "run"); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	// A later post may have lost its original read or run grant. Visit
	// current sources only after the whole receipt has passed those checks.
	// Batch order is the sorted assignment order saved by RunBatch.
	for _, v := range out {
		if _, err := s.worktimeHead(ctx, u, v.Assignment, v.Month, "absence"); err != nil {
			return nil, err
		}
	}
	for i := range out {
		v := &out[i]
		if err := s.authorizeResult(ctx, u, rights[v.Assignment], *v); err != nil {
			return nil, err
		}
		if err := s.currentStatus(ctx, u, v.Assignment, v); err != nil {
			return nil, err
		}
		projectEligibility(v, rights[v.Assignment])
		if err := s.projectPayrollTrial(ctx, u, v); err != nil {
			return nil, err
		}
	}
	return out, nil
}
func (s *Store) BatchReceipt(ctx context.Context, cred f.Credentials, key string) (out []p.Trial, err error) {
	if !f.ValidID(key) {
		return nil, missing()
	}
	err = s.within(ctx, cred, "read", func(ctx context.Context, u *unit) error {
		var ids, trials []string
		e := u.tx.QueryRow(ctx, "SELECT assignments::text[],trials::text[] FROM payroll.trial_batch WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3", s.Instance, u.subject, key).Scan(&ids, &trials)
		if errors.Is(e, pgx.ErrNoRows) {
			return missing()
		}
		if e != nil {
			return e
		}
		rights := map[string]bool{}
		for _, id := range ids {
			_, r, e := s.assignmentRights(ctx, u, id, true)
			if e != nil {
				return e
			}
			rights[id] = r.CanRead("history")
		}
		out, e = s.readBatchTrials(ctx, u, ids, trials, rights)
		return e
	})
	return committedResult(out, err)
}
