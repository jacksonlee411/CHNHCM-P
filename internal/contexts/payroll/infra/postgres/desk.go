package postgres

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"math/big"
	"slices"
	"strings"
	"time"

	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

// within holds the shared payroll configuration lock until the request
// finishes. Keep only complete, read-only period projections on this
// exact workbench unit. Historical trials have a distinct unit and tx.
type deskPeriodsKey struct{}
type deskPeriods struct {
	owner       *unit
	tx          pgx.Tx
	memberships map[choiceGroupKey][]membershipWindow
	groups      map[choiceGroupKey][]groupWindow
}

func withDeskPeriods(ctx context.Context, u *unit) context.Context {
	return context.WithValue(ctx, deskPeriodsKey{}, &deskPeriods{owner: u, tx: u.tx, memberships: make(map[choiceGroupKey][]membershipWindow), groups: make(map[choiceGroupKey][]groupWindow)})
}
func lockedDeskPeriods(ctx context.Context, u *unit) *deskPeriods {
	v, _ := ctx.Value(deskPeriodsKey{}).(*deskPeriods)
	if v == nil || v.owner != u || v.tx != u.tx {
		return nil
	}
	return v
}

func (s *Store) Desk(ctx context.Context, cred f.Credentials, q p.DeskQuery) (out p.Desk, err error) {
	if !slices.Contains([]string{"", "primary", "secondary"}, q.Primary) || q.Page < 1 || q.Page > 1000000 || !slices.Contains([]int{20, 50, 100}, q.Size) ||
		!slices.Contains([]string{"", "name", "-name", "number", "-number"}, q.Sort) ||
		q.Assignment != "" && !f.ValidID(q.Assignment) || q.Period != "" && !f.ValidID(q.Period) {
		return out, invalid("请核对工资期、任职和查询条件")
	}
	out = p.Desk{DefaultDate: f.DefaultEffectiveDate, Terms: []p.Term{}, Page: 1}
	action := "read"
	if q.Passive {
		action = "refresh"
	}
	err = s.within(ctx, cred, action, func(ctx context.Context, u *unit) error {
		out.Access = u.access
		rows, e := u.tx.Query(ctx, "SELECT id::text,to_char(month,'YYYY-MM') FROM payroll.pay_period WHERE instance_id=$1 ORDER BY month DESC", s.Instance)
		if e != nil {
			return e
		}
		out.Calendars, e = pgx.CollectRows(rows, pgx.RowToStructByPos[p.PayPeriod])
		if e != nil {
			return e
		}
		if len(out.Calendars) == 0 && q.Period == "" {
			return nil
		}
		ix := 0
		if q.Period != "" {
			ix = slices.IndexFunc(out.Calendars, func(v p.PayPeriod) bool { return v.ID == q.Period })
			if ix < 0 {
				return missing()
			}
		}
		calendar := out.Calendars[ix]
		out.Period = calendar.ID
		span := monthPeriod(calendar.Month)
		if reader, ok := s.Assignments.(st.DeskPayReader); ok {
			ctx = reader.DeskPayReads(ctx, u.enterprise, u.subject, u.today)
			ctx = withDeskPeriods(ctx, u)
		}
		posts, e := s.deskPosts(ctx, u, calendar, q.Assignment)
		if e != nil {
			return e
		}
		var persons []string
		candidates := map[string]deskCandidate{}
		for _, id := range slices.Sorted(maps.Keys(posts)) {
			candidate, visible, e := s.deskRow(ctx, u, id, calendar, span, posts[id])
			row := candidate.term
			if e != nil {
				return e
			}
			if visible {
				candidates[id] = candidate
				out.Terms = append(out.Terms, row)
				persons = append(persons, row.Person)
			}
		}
		// A person's aggregate is available only when every contributing post is
		// visible and has a current candidate for this period. Compute it before
		// projecting a single row, search, or pagination.
		grouped := map[string][]string{}
		for id, post := range posts {
			if post.current {
				grouped[post.person] = append(grouped[post.person], id)
			}
		}
		sums := map[string]string{}
		batchMembers := map[string][]string{}
		for who, ids := range grouped {
			allowed := len(ids) > 1
			total := new(big.Rat)
			for _, id := range ids {
				item, ok := candidates[id]
				if !ok || item.masked {
					allowed = false
					total = nil
					break
				}
				facts := item.term
				if e := s.fillDeskRow(ctx, u, &facts, item, calendar, false); e != nil {
					return e
				}
				allowed = allowed && facts.CanRun
				if total == nil || facts.Issue != "" || facts.Latest == nil || facts.Latest.Status != "READY" {
					total = nil
					if !allowed {
						break
					}
					continue
				}
				amount, ok := new(big.Rat).SetString(facts.Latest.Gross)
				if !ok {
					return invalid("试算金额无法读取")
				}
				total.Add(total, amount)
			}
			if allowed {
				batchMembers[who] = slices.Sorted(slices.Values(ids))
			}
			if total != nil {
				sums[who] = total.FloatString(2)
			}
		}
		if q.Assignment != "" {
			out.Terms = slices.DeleteFunc(out.Terms, func(v p.Term) bool { return v.Assignment != q.Assignment })
			if len(out.Terms) == 0 {
				return missing()
			}
		}
		labels, keyword, e := s.People(ctx, cred, persons, q.Ref)
		if e != nil && (q.Ref != "" || !hidden(e)) {
			return e
		}
		out.Searchable = e == nil
		out.Keyword = keyword
		type identity struct{ name, number string }
		names := map[string]identity{}
		for _, v := range labels {
			names[v.ID] = identity{v.Name, v.Number}
		}
		for i, row := range out.Terms {
			if posts[row.Assignment].current {
				out.Terms[i].CombinedGross = sums[row.Person]
				if q.Assignment != "" {
					out.Terms[i].RunMembers = batchMembers[row.Person]
				}
			}
			out.Terms[i].Name = names[row.Person].name
			out.Terms[i].Number = names[row.Person].number
		}
		out.ShowHistory = slices.ContainsFunc(out.Terms, func(row p.Term) bool { return row.History })
		if q.Primary != "" {
			out.Terms = slices.DeleteFunc(out.Terms, func(row p.Term) bool { return row.Primary != (q.Primary == "primary") })
		}
		if q.Ref != "" {
			out.Terms = slices.DeleteFunc(out.Terms, func(row p.Term) bool { _, ok := names[row.Person]; return !ok })
		}
		slices.SortFunc(out.Terms, func(a, b p.Term) int {
			order := cmp.Compare(a.Number, b.Number)
			if strings.TrimPrefix(q.Sort, "-") == "name" {
				order = cmp.Compare(a.Name, b.Name)
			}
			if strings.HasPrefix(q.Sort, "-") {
				order = -order
			}
			return cmp.Or(order, cmp.Compare(a.Person, b.Person), cmp.Compare(a.RecordNumber, b.RecordNumber), cmp.Compare(a.Assignment, b.Assignment))
		})
		out.Total = len(out.Terms)
		out.Page = min(q.Page, max(1, (out.Total+q.Size-1)/q.Size))
		offset := (out.Page - 1) * q.Size
		out.Terms = out.Terms[offset:min(offset+q.Size, out.Total)]
		for i := range out.Terms {
			if err := s.fillDeskRow(ctx, u, &out.Terms[i], candidates[out.Terms[i].Assignment], calendar, q.Assignment != ""); err != nil {
				return err
			}
			// A readable current amount can contribute to the aggregate above
			// without exposing the trial bookmark or its recording time.
			if !out.Terms[i].History {
				out.Terms[i].Latest = nil
			}
		}
		return nil
	})
	return committedResult(out, err)
}

// Limit a historical bookmark to its own originals. A change in the
// person's current cost assignments cannot affect access to those originals.
// Historical trials add browseable rows, never current contributors.
// An unrelated old post cannot acquire a dependency in the current payroll.
func (s *Store) deskPopulation(ctx context.Context, u *unit, calendar p.PayPeriod, selection c.DeliverySelection) (map[string]periodCandidate, error) {
	posts, err := s.selectPeriodCandidates(ctx, u, calendar, selection, false)
	if err != nil {
		return nil, err
	}
	all := maps.Clone(posts)
	if err = s.includeTrialOwners(ctx, u, calendar.ID, selection.Person, all); err != nil {
		return nil, err
	}
	return all, nil
}

func (s *Store) deskRow(ctx context.Context, u *unit, id string, calendar p.PayPeriod, span f.Period, post periodCandidate) (row deskCandidate, visible bool, err error) {
	if !post.historyOnly {
		return s.candidate(ctx, u, id, calendar, span, post, post.history)
	}
	visible, err = optionalHistory(ctx, u, func(ctx context.Context, child *unit) error {
		child.worktime = maps.Clone(u.worktime)
		child.benefits = maps.Clone(u.benefits)
		var ok bool
		var e error
		row, ok, e = s.candidate(ctx, child, id, calendar, span, post, true)
		if e != nil {
			return e
		}
		if !ok {
			return forbidden()
		}
		return nil
	})
	return
}

func (s *Store) deskPosts(ctx context.Context, u *unit, calendar p.PayPeriod, id string) (map[string]periodCandidate, error) {
	if id == "" {
		return s.deskPopulation(ctx, u, calendar, c.DeliverySelection{WholePeriod: true})
	}
	term, rights, err := s.assignmentRights(ctx, u, id, false)
	if hidden(err) {
		return nil, missing()
	}
	if err != nil {
		return nil, err
	}
	allowed, err := s.periodPermit(ctx, u, "read", id, monthPeriod(calendar.Month))
	if err != nil {
		return nil, err
	}
	if allowed {
		return s.deskPopulation(ctx, u, calendar, c.DeliverySelection{Person: term.Person})
	}
	if !rights.CanRead("history") {
		return nil, missing()
	}
	// candidate checks the actual original groups before any status read.
	return map[string]periodCandidate{id: {person: term.Person, history: true, historyOnly: true}}, nil
}

type deskCandidate struct {
	coverage   f.Period
	active     []f.Period
	term       p.Term
	inputs     []c.PeriodDelivery
	head       int64
	masked     bool
	configured bool
	hasProgram bool
	current    bool
}

// Determine row membership before counting or paginating. A visible historical
// trial keeps its row even after cancellation of the employment or pay award.
func (s *Store) candidate(ctx context.Context, u *unit, id string, calendar p.PayPeriod, span f.Period, post periodCandidate, hasTrial bool) (candidate deskCandidate, visible bool, err error) {
	if post.denied {
		return candidate, false, nil
	}
	term, rights, e := s.assignmentRights(ctx, u, id, false)
	if e == st.PayAssignmentDenied || e == errSalaryReadDenied {
		return candidate, false, nil
	}
	if e == st.PayAssignmentAbsent {
		return candidate, false, rightsFailure(e)
	}
	if e != nil {
		return candidate, false, e
	}
	candidate.term = p.Term{Assignment: id, Person: term.Person, RecordNumber: term.RecordNumber, Primary: term.RecordNumber == 0, History: rights.CanRead("history")}
	general, e := u.permits(ctx, "read", id, "")
	if e != nil {
		return candidate, false, e
	}
	candidate.term.PeriodOnly = !general
	current := general
	if !current && !term.Cancelled && (post.current || len(post.deliveries) > 0) {
		current, e = s.periodPermit(ctx, u, "read", id, span)
		if e != nil {
			return candidate, false, e
		}
	}
	if !current {
		if !hasTrial || !rights.CanRead("history") {
			return candidate, false, nil
		}
		trials, e := s.periodTrials(ctx, u, id, calendar, trialList{originalsOnly: true})
		candidate.masked = true
		return candidate, len(trials) > 0, e
	}
	if post.current {
		candidate.term.RunAllowed, e = s.periodPermit(ctx, u, "run", id, span)
		if e != nil {
			return candidate, false, e
		}
	}
	candidate.term.CanAssign, e = u.permits(ctx, "assign", id, "")
	if e != nil {
		return candidate, false, e
	}
	visible = hasTrial && rights.CanRead("history")
	span.From = max(span.From, term.From)
	if term.Until != "" {
		span.Until = min(span.Until, term.Until)
	}
	if term.Cancelled || !span.Valid() || len(post.active) == 0 {
		return candidate, visible, nil
	}
	candidate.coverage = span
	candidate.active = post.active
	candidate.configured = post.configured || post.benefit || post.deduction
	candidate.hasProgram = post.hasProgram
	candidate.current = post.current
	if post.blocked {
		candidate.term.Issue = "本岗计薪依据已变化，请核对后重新试算"
		candidate.term.RunAllowed = false
		return candidate, true, nil
	}
	candidate.head, e = s.Feed.DeliveryHead(ctx, id)
	if e != nil {
		return candidate, false, e
	}
	for _, input := range post.deliveries {
		for _, w := range post.active {
			if !input.Period.Overlaps(w) {
				continue
			}
			part := f.Period{From: max(input.Period.From, w.From), Until: w.Until}
			if input.Period.Until != "" {
				part.Until = min(part.Until, input.Period.Until)
			}
			segment := input
			segment.Period = part
			// Allowances come from the effective parts of the latest publication.
			// A later withdrawal can leave this entire part in force.
			if !rights.CanRead("history") && input.Delivery.Purpose == c.BasePayPurpose && input.Delivery.Version != candidate.head {
				if post.hasProgram {
					excluded, members, err := s.ordinarySourcesExcluded(ctx, u, id, calendar, []c.PeriodDelivery{segment}, []f.Period{part}, true)
					if err != nil {
						return candidate, false, err
					}
					if excluded {
						head, err := s.worktimeHead(ctx, u, id, calendar.Month, "absence")
						if err != nil {
							return candidate, false, err
						}
						required, err := s.needsSalaryDeduction(ctx, u, head, post.active, []c.PeriodDelivery{segment}, members)
						if err != nil {
							return candidate, false, err
						}
						if !required {
							continue
						}
					}
					// An ordinary segment or an independent deduction still needs
					// the unavailable salary. Never project that segment as a source.
					candidate.term.Issue = payrollSourcesPending
				}
				candidate.masked = true
				continue
			}
			candidate.inputs = append(candidate.inputs, segment)
		}
	}
	// A readable award explains an exclusion even when this post contributes
	// nothing to the current payroll. Only contributors get person actions.
	return candidate, visible || len(candidate.inputs) > 0 || candidate.current && candidate.configured, nil
}

func (s *Store) fillDeskRow(ctx context.Context, u *unit, row *p.Term, candidate deskCandidate, calendar p.PayPeriod, detail bool) error {
	if row.History || candidate.current && !candidate.masked {
		trials, e := s.periodTrials(ctx, u, row.Assignment, calendar, trialList{all: detail && row.History, currentOnly: !row.History, originalsOnly: candidate.masked && !candidate.current})
		if e != nil {
			return e
		}
		if len(trials) > 0 {
			row.Latest = &trials[0]
			if detail && row.History {
				row.Trials = trials
			}
		}
	}
	if row.Issue != "" || len(candidate.inputs) == 0 && !candidate.configured {
		return nil
	}
	hasEligibleInput := candidate.configured
	needsAbsence := false
	for _, input := range candidate.inputs {
		needsAbsence = needsAbsence || baseWithAbsence(input.Delivery)
		spans := []f.Period{input.Period}
		if input.Delivery.Purpose == c.AllowancePurpose || candidate.hasProgram && input.Delivery.Purpose == c.BasePayPurpose {
			members, err := s.memberWindows(ctx, u, row.Assignment, calendar.ID, input.Period)
			if err != nil {
				var fault *f.Fault
				if !errors.As(err, &fault) || fault.Status >= 500 {
					return err
				}
				row.Issue = fault.Message
				continue
			}
			var rules map[adoptedSourceScope][]adoptedSourceRule
			if candidate.hasProgram {
				rules, err = s.adoptedSourceRules(ctx, u, row.Assignment, calendar, members)
				if err != nil {
					return err
				}
			}
			if len(rules) > 0 && input.Delivery.Effective != nil {
				spans = ordinarySourcePeriods(input, members, rules)
			} else if input.Delivery.Purpose == c.AllowancePurpose {
				spans = allowancePayPeriods(input.Period, members, input.Delivery.Effective.Component)
			}
		}
		// The first pending ordinary window for this source is the
		// date a clerk can act on, even if a later window is also blocked.
		issueReported := false
		for _, span := range spans {
			segment := input
			segment.Period = span
			source, err := s.inputSource(ctx, u, segment, row.PeriodOnly)
			if err != nil {
				return err
			}
			if input.Delivery.Purpose == c.AllowancePurpose {
				source.Stream, source.Name = input.Delivery.Source, input.Delivery.Effective.ComponentName
				if input.Issue != "" {
					source.Issue = input.Issue
				} else if source.Issue == "" && source.Frequency == "DAY" {
					source.Issue, err = s.deskAttendanceIssue(ctx, u, row.Assignment, calendar.Month, segment, candidate.coverage)
					if err != nil {
						return err
					}
				}
			}
			hasEligibleInput = true
			needsAbsence = needsAbsence || source.Frequency == "DAY"
			if !issueReported && source.Issue != "" {
				issueReported = true
				row.Issue = source.Issue
			}
			if detail {
				if input.Delivery.Purpose == c.AllowancePurpose && !canShowAllowanceDecision(row.History, input.Delivery.Effective.Revision, input.Delivery.Original.Revision) {
					continue
				}
				if source.Frequency == "DAY" {
					head, err := s.worktimeHead(ctx, u, row.Assignment, calendar.Month, "attendance")
					if err != nil {
						return err
					}
					allowed, err := s.readTimeAmounts(ctx, u, row.Assignment, calendar.Month, "attendance", head.Revision)
					if err != nil {
						return err
					}
					if !allowed {
						continue
					}
				}
				row.Sources = append(row.Sources, source)
			}
		}
	}
	// Automatic adoption must process pending predecessors in order, including
	// sources outside this period. Only expose the blocker with current history rights.
	_, adopted, e := s.progress(ctx, u, row.Assignment)
	if e != nil {
		return e
	}
	for version := adopted + 1; version <= candidate.head; version++ {
		event, e := s.Feed.DeliveryAt(ctx, row.Assignment, version)
		if e != nil {
			return e
		}
		if event.Effective == nil {
			continue
		}
		source, e := s.periodSource(ctx, u, event, event.Period, false)
		if e != nil {
			return e
		}
		if source.Issue == "" {
			continue
		}
		row.Issue = source.Issue
		if row.PeriodOnly || !row.History && version != candidate.head {
			row.Issue = "工资核算依据尚未齐备，请联系薪酬核算员"
		} else if detail && !slices.ContainsFunc(row.Sources, func(v p.Source) bool { return v.Version == version && v.From == source.From && v.Issue != "" }) {
			row.Blocker = &source
		}
		break
	}
	if row.Issue == "" {
		var windows []memberWindow
		for _, window := range candidate.active {
			parts, e := s.memberWindows(ctx, u, row.Assignment, calendar.ID, window)
			if e != nil {
				var fault *f.Fault
				if !errors.As(e, &fault) || fault.Status >= 500 {
					return e
				}
				row.Issue = fault.Message
				break
			}
			windows = append(windows, parts...)
		}
		if row.Issue == "" && needsAbsence {
			var head WorktimeObservation
			head, row.Issue, e = s.confirmedAbsence(ctx, u, row.Assignment, calendar.Month)
			if e != nil {
				return e
			}
			if row.Issue == "" && candidate.hasProgram && head.Publication != nil && len(head.Publication.Dates) > 0 {
				row.Issue, e = s.deskDeductionIssue(ctx, u, head, candidate.inputs, windows)
				if e != nil {
					return e
				}
			}
		}
		if candidate.configured && row.Issue == "" {
			row.Issue, e = s.configuredPrerequisiteIssue(ctx, u, row.Assignment, calendar, candidate.coverage, windows)
			if e != nil {
				return e
			}
		}
		if row.Issue == "" {
			row.Issue, e = s.benefitIssue(ctx, u, row.Assignment, calendar.Month, windows)
			if e != nil {
				return e
			}
		}
		if detail && row.History && row.Issue == "" {
			row.Eligibility, e = s.elementDecisions(ctx, u, monthPeriod(calendar.Month), windows, candidate.inputs)
			if e != nil {
				return e
			}
		}
	}
	if !hasEligibleInput && row.Issue == "" {
		row.Issue = noTrialInput
	}
	row.CanRun = row.RunAllowed && !candidate.masked && row.Issue == ""
	return nil
}

// Ordinary source filtering can hide a salary segment that still funds a
// deduction. Check only the mappings covering dates payable by this calendar.
func (s *Store) deskDeductionIssue(ctx context.Context, u *unit, head WorktimeObservation, inputs []c.PeriodDelivery, members []memberWindow) (string, error) {
	for _, input := range inputs {
		if !baseWithAbsence(input.Delivery) {
			continue
		}
		q := input.Delivery.Effective
		ms, err := s.mappings(ctx, u, q.Component)
		if err != nil {
			return "", err
		}
		for _, part := range mappingPeriods(input.Period, ms) {
			problem := mappingIssue(q, mappingAt(ms, part.From))
			if problem != "" && slices.ContainsFunc(members, func(m memberWindow) bool {
				return absenceDays(head, m, part) > 0
			}) {
				return s.timeIssue(ctx, u, head.Publication.Assignment, head.Publication.Month, "absence", head.Revision, problem)
			}
		}
	}
	return "", nil
}

func allowancePayPeriods(span f.Period, members []memberWindow, component string) []f.Period {
	var cuts []string
	for _, m := range members {
		cuts = append(cuts, m.span.From, m.span.Until)
	}
	var payable []f.Period
	for _, period := range span.Split(cuts) {
		if slices.ContainsFunc(members, func(m memberWindow) bool {
			return m.span.Includes(period.From) && m.allows(component)
		}) {
			payable = append(payable, period)
		}
	}
	return payable
}

func (s *Store) deskAttendanceIssue(ctx context.Context, u *unit, id, month string, input c.PeriodDelivery, coverage f.Period) (string, error) {
	absence, err := s.worktimeHead(ctx, u, id, month, "absence")
	if err != nil {
		return "", err
	}
	fact, pending, err := s.currentAttendance(ctx, u, id, month, absence)
	if err != nil || fact == nil {
		return pending, err
	}
	mappings, err := s.mappingRecords(ctx, u, input.Delivery.Effective.Component, input.Delivery.Purpose, false)
	if err != nil {
		return "", err
	}
	var cuts []string
	for _, m := range mappings {
		cuts = append(cuts, m.From)
	}
	for _, part := range input.Period.Split(cuts) {
		if _, issue := attendanceDays(fact, part, coverage); issue != "" {
			return s.timeIssue(ctx, u, id, month, "attendance", fact.Revision, issue)
		}
	}
	return "", nil
}

func (s *Store) inputSource(ctx context.Context, u *unit, input c.PeriodDelivery, periodOnly bool) (p.Source, error) {
	source, err := s.periodSource(ctx, u, input.Delivery, input.Period, periodOnly)
	if err == nil && input.Bonus != nil {
		basis := bonusBasis(*input.Bonus)
		source.Bonus, source.Name = &basis, basis.Name
	}
	return source, err
}

func (s *Store) periodSource(ctx context.Context, u *unit, event c.Delivery, span f.Period, periodOnly bool) (p.Source, error) {
	quote := event.Effective
	ms, e := s.mappingRecords(ctx, u, quote.Component, event.Purpose, false)
	if e != nil {
		return p.Source{}, e
	}
	originalFrom := event.From
	event.Period = span
	used, issue := applicableMappings(event, ms)
	current := mappingAt(ms, span.From)
	if periodOnly {
		ms = used
		if ms == nil {
			ms = []p.Mapping{}
		}
	}
	return p.Source{OriginalFrom: originalFrom, Component: quote.Component, Purpose: event.Purpose, Period: span, Version: event.Version, ID: event.ID, Award: quote.ID, Revision: quote.Revision, Amount: quote.Amount, Frequency: quote.Frequency, Action: event.Action, Issue: issue, Mappings: ms, Mapping: current}, nil
}

type trialList struct {
	all, currentOnly, originalsOnly bool
}

func (s *Store) periodTrials(ctx context.Context, u *unit, id string, calendar p.PayPeriod, list trialList) ([]p.TrialSummary, error) {
	sql := `SELECT id::text,status,payroll.trial_original_result(instance_id,id),recorded_at FROM payroll.trial
 WHERE instance_id=$1 AND period_id=$2 AND assignment_id=$3 ORDER BY save_order DESC NULLS LAST,recorded_at DESC,id DESC`
	general, e := u.permits(ctx, "read", id, "")
	if e != nil {
		return nil, e
	}
	if !list.all && general {
		sql += " LIMIT 1"
	}
	rows, e := u.tx.Query(ctx, sql, s.Instance, calendar.ID, id)
	if e != nil {
		return nil, e
	}
	type entry struct {
		trial    p.Trial
		recorded time.Time
	}
	entries, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) (v entry, err error) {
		var id, status string
		err = r.Scan(&id, &status, &v.trial, &v.recorded)
		v.trial.ID, v.trial.Status, v.trial.Month = id, status, calendar.Month
		return
	})
	if e != nil {
		return nil, e
	}
	out := make([]p.TrialSummary, 0, len(entries))
	for _, v := range entries {
		if !general {
			ok, e := s.originalPermit(ctx, u, "read", v.trial)
			if e != nil {
				return nil, e
			}
			if !ok {
				continue
			}
		}
		if !list.originalsOnly {
			if e = s.currentStatus(ctx, u, id, &v.trial); e != nil {
				return nil, e
			}
		}
		if list.currentOnly {
			if v.trial.Status != "READY" {
				return out, nil
			}
			if err := s.authorizeResult(ctx, u, false, v.trial); hidden(err) {
				return out, nil
			} else if err != nil {
				return nil, err
			}
		}
		out = append(out, p.TrialSummary{TrialRef: v.trial.TrialRef, Gross: v.trial.Gross, RecordedAt: v.recorded.UTC().Format(time.RFC3339Nano)})
		if !list.all {
			break
		}
	}
	return out, nil
}
