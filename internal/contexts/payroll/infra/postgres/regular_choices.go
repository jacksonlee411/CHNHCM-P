package postgres

import (
	"context"
	"slices"
	"strconv"

	identity "chnhcm.local/chnhcm/internal/contexts/personnel/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"strings"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

// RegularWorkspaceEntry checks only the declared flags for navigation and
// passive refresh. Neither lookup extends the idle deadline.
func (s *Store) RegularWorkspaceEntry(ctx context.Context, cred f.Credentials) (map[string]p.Capability, error) {
	out := map[string]p.Capability{}
	err := s.within(ctx, cred, "workspace", func(ctx context.Context, u *unit) error {
		out["payroll.read"] = p.Capability{Allowed: u.access.Read}
		out["payroll.run"] = p.Capability{Allowed: u.access.Run}
		for _, action := range []string{"seal", "reverse", "accumulator.read", "accumulator.configure", "accumulator.opening", "accumulator.correct"} {
			key := "payroll." + action
			decision, e := u.guard.Decide(ctx, a.Intent{Kind: "payroll-workspace", Action: key, EnterpriseID: u.enterprise})
			if e != nil {
				return rightsFailure(e)
			}
			out[key] = p.Capability{Allowed: decision.Allowed}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func choiceAction(key string, allowed bool) map[string]p.Capability {
	return map[string]p.Capability{key: {Allowed: allowed}}
}

func (s *Store) RegularChoices(ctx context.Context, cred f.Credentials, q p.RegularBrowse) (out p.RegularPage[p.RegularChoice], err error) {
	if !f.ValidDate(q.Day) {
		return out, invalid("请核对办理日期")
	}
	action := "read"
	switch q.Purpose {
	case "payer", "person", "assignment", "definition":
		action = "choices"
	}
	if q.Passive && !slices.Contains([]string{"trial", "additional", "proposal", "assessment"}, q.Purpose) {
		return out, invalid("办理选项不支持被动重核")
	}
	err = s.withSession(ctx, cred, action, q.Passive, func(ctx context.Context, u *unit) error {
		var items []p.RegularChoice
		var e error
		switch q.Purpose {
		case "payer", "person", "assignment", "definition":
			if q.Period != "" || q.Proposal != "" || q.Revision != "" || q.Assignment != "" {
				return invalid("请核对累计查询范围")
			}
			items, e = s.balanceChoices(ctx, u, q)
		case "forecastProposal":
			if !f.ValidID(q.Assignment) || !f.ValidID(q.Period) || q.Person != "" || q.Payer != "" || q.Proposal != "" || q.Revision != "" || q.Search != "" || q.Page < 0 || q.Page > 1000000 {
				return invalid("请核对预测清单的任职、工资期及拟发日")
			}
			items, e = s.forecastChoices(ctx, u, q)
		case "trial", "additional", "proposal", "assessment":
			if !f.ValidID(q.Assignment) || !f.ValidID(q.Period) || q.Payer != "" || q.Purpose == "assessment" && (!f.ValidID(q.Proposal) || !f.ValidID(q.Revision)) || q.Purpose != "assessment" && (q.Proposal != "" || q.Revision != "") {
				return invalid("请核对任职、工资期和拟发清单")
			}
			items, e = s.issueChoices(ctx, u, q)
		default:
			return invalid("请核对工资办理用途")
		}
		if e != nil {
			return e
		}
		search := strings.ToLower(strings.TrimSpace(q.Search))
		if search != "" {
			items = slices.DeleteFunc(items, func(v p.RegularChoice) bool {
				return !strings.Contains(strings.ToLower(v.Label+" "+v.Code+" "+v.ID+" "+v.Revision), search)
			})
		}
		out = pageOf(items, q.Page)
		return nil
	})
	return readOriginalResult(out, err)
}

// No selector is allowed to return a partial set of the participating posts.
func (s *Store) issueChoices(ctx context.Context, u *unit, q p.RegularBrowse) ([]p.RegularChoice, error) {
	term, _, e := s.assignmentRights(ctx, u, q.Assignment, false)
	if e != nil {
		return nil, e
	}
	if q.Person != "" && q.Person != term.Person {
		return nil, missing()
	}
	month, e := s.periodMonth(ctx, u, q.Period)
	if e != nil {
		return nil, e
	}
	members, e := s.settlementMembers(ctx, u, term.Person, p.PayPeriod{ID: q.Period, Month: month}, false)
	if e != nil {
		return nil, e
	}
	if !slices.Contains(members, q.Assignment) || s.BalancePosts == nil {
		return nil, missing()
	}
	spans, e := s.BalancePosts.StatutoryPeriods(ctx, term.Person, monthPeriod(month))
	if e != nil {
		return nil, e
	}
	if len(spans) == 0 {
		return nil, missing()
	}
	for _, span := range spans {
		if span.Person != term.Person || !slices.Contains(members, span.Assignment) {
			return nil, missing()
		}
	}
	for _, post := range members {
		if e = s.requirePeriodRun(ctx, u, post, month); e != nil {
			return nil, e
		}
	}
	base := p.RegularChoice{Kind: q.Purpose, Assignment: q.Assignment, Person: term.Person, Period: q.Period, Source: q.Period}
	var out []p.RegularChoice
	if q.Purpose != "trial" && q.Purpose != "additional" {
		return s.prepareChoices(ctx, u, q, base, month, members)
	}
	head, e := s.settlementHead(ctx, u, base.Person, q.Period)
	if e != nil {
		return nil, e
	}
	if e = s.authorizeSettlement(ctx, u, head, true, true); e != nil {
		return nil, e
	}
	if head.BonusOnly {
		return nil, nil
	}
	first := head.ID == "" || head.GrossCents == 0
	if first && q.Purpose == "additional" {
		return nil, nil
	}
	adopted := map[string]string{}
	for _, post := range members {
		rows, e := u.tx.Query(ctx, `SELECT payroll.trial_original_result(instance_id,id),status,period_id::text FROM payroll.trial t
 WHERE instance_id=$1 AND assignment_id=$2 AND period_id=$3 AND status='READY'
 AND NOT EXISTS(SELECT FROM payroll.candidate_trial ct JOIN payroll.candidate_original c USING(instance_id,candidate_id)
 WHERE ct.instance_id=t.instance_id AND ct.trial_id=t.id AND c.bonus_only)
 ORDER BY recorded_at DESC,id`, s.Instance, post, q.Period)
		if e != nil {
			return nil, e
		}
		originals, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) (p.Trial, error) {
			var v p.Trial
			return v, r.Scan(&v, &v.Status, &v.PeriodID)
		})
		if e != nil {
			return nil, e
		}
		count := len(out)
		for _, v := range originals {
			if v.Person != term.Person || v.Assignment != post || !supportedDecisions(v) {
				continue
			}
			if e = s.requireOriginal(ctx, u, v, true); IsResultHidden(e) {
				continue
			} else if e != nil {
				return nil, e
			}

			sources, ok, err := s.trialEligible(ctx, u, v)
			if err != nil {
				return nil, err
			}
			if !ok || first && slices.ContainsFunc(sources, func(row incomeSource) bool { return row.Kind == "add" }) {
				continue
			}
			if post == q.Assignment {
				for _, row := range sources {
					if row.Kind == "add" {
						adopted[row.ID] = row.Revision
					}
				}
			}
			item := base
			item.Assignment, item.ID = post, v.ID
			item.Label, e = s.inputAssignmentName(ctx, u, post, q.Day)
			if e != nil {
				return nil, e
			}
			item.Capabilities = choiceAction("propose", true)
			out = append(out, item)
		}
		if len(out) == count {
			return nil, nil
		}
	}
	if q.Purpose == "additional" {
		out = nil
		inputs, e := s.currentOnceInputs(ctx, u, q.Assignment, q.Period)
		if e != nil {
			return nil, e
		}
		for _, record := range inputs {
			if adopted[record.ID] != record.Revision || record.Directive != "ADD" || record.Value == nil || record.Value.Amount == "" || record.Value.Units != "" || record.Value.Rate != "" {
				continue
			}
			record.scope, e = s.inputAttributions(ctx, u, record.Revision)
			if e != nil {
				return nil, e
			}
			v, e := s.authorizeInput(ctx, u, "read", nil, record, nil)
			if IsResultHidden(e) {
				continue
			}
			if e != nil {
				return nil, e
			}
			if v.Target.Assignment != q.Assignment || v.Directive != "ADD" || v.Value == nil || v.Value.Amount != record.Value.Amount {
				continue
			}
			item := base
			var used bool
			e = u.tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM payroll.income_member m JOIN payroll.regular_seal r USING(instance_id,proposal_id)
 WHERE m.instance_id=$1 AND m.kind='add' AND m.source_id=$2 AND NOT EXISTS(SELECT FROM payroll.regular_reversal x WHERE x.instance_id=r.instance_id AND x.original_id=r.result_id))`, s.Instance, v.ID).Scan(&used)
			if e != nil {
				return nil, e
			}
			if used {
				continue
			}
			item.ID, item.Revision, item.Label = v.ID, v.Revision, v.Target.BusinessAt
			item.Capabilities = choiceAction("propose", true)
			out = append(out, item)
		}
	}
	return out, nil
}

func (s *Store) prepareChoices(ctx context.Context, u *unit, q p.RegularBrowse, base p.RegularChoice, month string, members []string) ([]p.RegularChoice, error) {
	head, e := s.settlementHead(ctx, u, base.Person, q.Period)
	if e != nil {
		return nil, e
	}
	if e = s.requirePreparation(ctx, u, month, head, members, nil, false); e != nil {
		return nil, e
	}
	return s.assessedProposals(ctx, u, q, base, members, head)
}
func (s *Store) assessedProposals(ctx context.Context, u *unit, q p.RegularBrowse, base p.RegularChoice, members []string, head p.Settlement) ([]p.RegularChoice, error) {
	rows, e := u.tx.Query(ctx, `SELECT id::text,revision::text FROM payroll.income_proposal p WHERE instance_id=$1 AND assignment_id=$2 AND period_id=$3 AND person_id=$4 AND planned_date=$5
 AND NOT EXISTS (SELECT FROM payroll.group_attempt a WHERE a.instance_id=p.instance_id AND a.proposal_id=p.id AND a.generated)
 AND previous_result IS NOT DISTINCT FROM nullif($6,'')::uuid AND ($7::text='' OR (id,revision)=(nullif($7,'')::uuid,nullif($8,'')::uuid)) ORDER BY planned_order,id`, s.Instance, q.Assignment, q.Period, base.Person, q.Day, head.ID, q.Proposal, q.Revision)
	if e != nil {
		return nil, e
	}
	ids, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) ([2]string, error) { var v [2]string; return v, r.Scan(&v[0], &v[1]) })
	if e != nil {
		return nil, e
	}
	var out []p.RegularChoice
	for _, pair := range ids {
		v, e := s.proposalRead(ctx, u, q.Assignment, pair[0], pair[1])
		if IsResultHidden(e) {
			continue
		}
		if e != nil {
			return nil, e
		}
		item := base
		plan, err := s.proposal(ctx, v.ID, v.Revision)
		if err != nil {
			return nil, err
		}
		if err = s.checkOriginalPayers(ctx, u, plan.Original); err != nil {
			return nil, err
		}
		eligible := len(plan.Original) == len(members)
		for _, trial := range plan.Original {
			if !eligible || !slices.Contains(members, trial.Assignment) {
				eligible = false
				break
			}
			_, eligible, err = s.trialEligible(ctx, u, trial)
			if err != nil {
				return nil, err
			}
		}
		if !eligible {
			continue
		}
		item.Proposal, item.ProposalRevision = v.ID, v.Revision
		item.Label = v.PlannedDate
		item.Capabilities = choiceAction("prepare", true)
		if q.Purpose == "proposal" {
			item.ID, item.Revision = v.ID, v.Revision
			out = append(out, item)
			continue
		}
		if s.RegularTax == nil {
			return nil, notRegular()
		}
		tax, e := s.RegularTax(ctx, u.guard)
		if e != nil {
			return nil, e
		}
		refs, e := tax.ProposalAssessments(ctx, v.ID, v.Revision, q.Assignment)
		if e != nil {
			return nil, e
		}
		for _, ref := range refs {
			eligible, err := tax.PayrollAssessmentEligible(ctx, ref.ID)
			if IsResultHidden(err) || unavailablePlan(err) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if !eligible {
				continue
			}
			item.ID, item.Member = ref.ID, ref.Member
			out = append(out, item)
		}
	}
	return out, nil
}

func (s *Store) balanceChoices(ctx context.Context, u *unit, q p.RegularBrowse) ([]p.RegularChoice, error) {
	if q.Purpose != "payer" && !f.ValidID(q.Payer) || q.Purpose == "assignment" && !f.ValidID(q.Person) {
		return nil, invalid("请选择薪资责任主体和人员")
	}
	reader, ok := u.guard.(a.CandidateReader)
	if !ok {
		return nil, notRegular()
	}
	dirs, e := s.attributionDirectory(ctx, monthPeriod(q.Day[:7]).From, monthPeriod(q.Day[:7]).Until, q.Payer, false)
	if e != nil {
		return nil, e
	}
	var out []p.RegularChoice
	permitted := map[string]bool{}
	for _, d := range dirs {
		if permitted[d.Payer.ID] {
			continue
		}
		fact := a.PayrollAttribution{Payer: d.Payer.ID, Definition: d.Definition.ID, Group: d.Group.ID}
		var ok bool
		err := reader.ReadCandidate(ctx, func(inner context.Context, g a.Guard) (bool, error) {
			tx, err := dbtx.Require(inner)
			if err != nil {
				return false, err
			}
			trial := *u
			trial.tx, trial.guard = tx, g
			ok, err = s.balancePayer(inner, &trial, q, fact)
			return ok, err
		})
		if err != nil {
			return nil, err
		}
		if ok {
			permitted[d.Payer.ID] = true
			if q.Purpose == "payer" {
				out = append(out, p.RegularChoice{Kind: q.Purpose, ID: d.Payer.ID, Payer: d.Payer.ID, Label: d.Payer.Name, Code: d.Payer.Code, Revision: d.Payer.Revision})
			}
		}
	}
	if q.Purpose == "payer" {
		return out, nil
	}
	if !permitted[q.Payer] {
		return nil, missing()
	}
	if q.Purpose == "definition" {
		rows, e := u.tx.Query(ctx, `SELECT revision::text FROM payroll.balance_definition d WHERE instance_id=$1 AND period @> $2::date AND operation<>'delete'
 AND NOT EXISTS(SELECT FROM payroll.balance_definition x WHERE x.instance_id=d.instance_id AND x.previous=d.revision) ORDER BY code,id`, s.Instance, q.Day)
		if e != nil {
			return nil, e
		}
		revs, e := pgx.CollectRows(rows, pgx.RowTo[string])
		if e != nil {
			return nil, e
		}
		for _, rev := range revs {
			v, err := s.visibleDefinition(ctx, u, "", rev)
			if IsResultHidden(err) {
				continue
			}
			if err != nil {
				return nil, err
			}
			out = append(out, p.RegularChoice{Kind: q.Purpose, ID: v.ID, Revision: v.Revision, Label: v.Name, Code: v.Code, Payer: q.Payer})
		}
		return out, nil
	}
	month := q.Day[:7]
	span := monthPeriod(month)
	// Reconcile the latest revision at every effective date before trusting
	// the inner join in membership_period. A missing original is not an empty list.
	rows, e := u.tx.Query(ctx, `WITH current AS (
 SELECT DISTINCT ON (assignment_id,effective_date) instance_id,assignment_id,person_id,revision,effective_date
 FROM payroll.membership_revision WHERE instance_id=$1 AND purpose='REGULAR'
 ORDER BY assignment_id,effective_date,ordinal DESC
 ), terms AS (SELECT *,lead(effective_date) OVER(PARTITION BY assignment_id ORDER BY effective_date) AS until FROM current)
 SELECT t.person_id::text,array_agg(DISTINCT t.assignment_id::text ORDER BY t.assignment_id::text),
 bool_and(m.revision IS NOT NULL),
 CASE WHEN count(*)=1 AND bool_and(t.effective_date<=$2::date AND (t.until IS NULL OR t.until>=$3::date))
 THEN min(t.revision::text) ELSE '' END FROM terms t LEFT JOIN payroll.membership_original m USING(instance_id,revision)
 WHERE daterange(t.effective_date,t.until,'[)') && daterange($2::date,$3::date,'[)') AND ($4::text='' OR t.person_id=nullif($4,'')::uuid)
 GROUP BY t.person_id ORDER BY 1`, s.Instance, span.From, span.Until, q.Person)
	if e != nil {
		return nil, e
	}
	type candidate struct {
		person        string
		assignments   []string
		complete      bool
		monthRevision string
		posts         []st.StatutoryPeriod
	}
	people, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) (candidate, error) {
		var c candidate
		err := r.Scan(&c.person, &c.assignments, &c.complete, &c.monthRevision)
		return c, err
	})
	if e != nil {
		return nil, e
	}
	var name identity.CandidateName
	if s.BalancePosts == nil || s.CandidateDirectory == nil {
		return nil, notRegular()
	}
	// The entire roster must be sound before the first optional lookup.
	var roster []st.StatutoryEntry
	if batch, ok := s.BalancePosts.(st.StatutoryRoster); ok && len(people) > 0 {
		ids := make([]string, 0, len(people))
		for _, c := range people {
			if !c.complete {
				break
			}
			ids = append(ids, c.person)
		}
		ctx, roster, e = batch.PayPopulation(ctx, ids, span, u.today)
		if e != nil {
			return nil, rightsFailure(e)
		}
		if len(roster) != len(ids) {
			return nil, missing()
		}
	} else if reader, ok := s.Assignments.(st.IndividualPayReader); ok {
		ctx = reader.IndividualPayReads(ctx, span, u.today, "")
	}
	// Use a single read shape for the entire roster. Otherwise the
	// second shape might never retain its relation locks if all of
	// those employees are outside the allowed pay groups.
	direct := true
	for i := range people {
		c := &people[i]
		if !c.complete {
			return nil, missing()
		}
		var posts []st.StatutoryPeriod
		var err error
		if roster != nil {
			posts, err = roster[i].Periods, roster[i].Err
		} else {
			posts, err = s.BalancePosts.StatutoryPeriods(ctx, c.person, span)
		}
		if err != nil {
			return nil, rightsFailure(err)
		}
		c.posts = posts
		if len(posts) != 1 || len(c.assignments) != 1 || c.monthRevision == "" || posts[0].Assignment != c.assignments[0] {
			direct = false
		}
		var excluded []string
		for _, id := range c.assignments {
			if !slices.ContainsFunc(posts, func(p st.StatutoryPeriod) bool { return p.Assignment == id }) {
				excluded = append(excluded, id)
			}
		}
		if len(excluded) > 0 {
			verify, ok := s.BalancePosts.(st.InactiveAssignments)
			if !ok {
				return nil, notRegular()
			}
			confirmed, err := verify.ConfirmInactiveAssignments(ctx, c.person, span, excluded)
			if err != nil {
				return nil, rightsFailure(err)
			}
			if !confirmed {
				return nil, missing()
			}
		}
	}
	// The parent holds payroll/config across all candidates. A group
	// projection is independent of the assignment's access decision.
	u.choiceGroups = make(map[choiceGroupKey][]groupWindow)
	people = slices.DeleteFunc(people, func(c candidate) bool { return len(c.posts) == 0 })
	var items []p.RegularChoice
	read := func(inner context.Context, g a.Guard, i int) (bool, error) {
		tx, err := dbtx.Require(inner)
		if err != nil {
			return false, err
		}
		c := people[i]
		trial := *u
		trial.tx, trial.guard = tx, g
		if direct {
			trial.choiceRevision = c.monthRevision
			if roster != nil {
				s.followChoiceJob(&trial, c.posts[0].Assignment, c.posts[0].Period)
			}
		}
		items, err = s.balancePerson(inner, &trial, q, c.person, span, c.posts)
		return len(items) > 0, err
	}
	publish := func(index int) error {
		person, posts := people[index].person, people[index].posts
		var err error
		// The child has been released and all permits retained. Authenticate
		// the directory on the outer transaction, never on a discarded reader.
		if name == nil {
			name, err = s.CandidateDirectory(ctx, u.cred)
			if err != nil {
				return rightsFailure(err)
			}
		}
		summary, show, err := name(person)
		if err != nil {
			return rightsFailure(err)
		}
		for i := range items {
			item := &items[i]
			item.Label = "任职 " + item.Assignment
			if show {
				role := "主岗"
				for _, post := range posts {
					if post.Assignment == item.Assignment && post.RecordNumber != 0 {
						role = "兼岗 " + strconv.Itoa(post.RecordNumber)
					}
				}
				item.Label = strings.TrimSpace(summary.Name+" "+summary.Number) + " · " + role
			}
			if q.Purpose == "person" {
				item.ID = person
				item.Assignment = ""
			}
		}
		out = append(out, items...)
		return nil
	}
	if rr, ok := reader.(a.RosterCandidateReader); ok {
		u.choiceShares = &choiceShareReader{parent: u.tx}
		if err := rr.ReadRosterCandidates(ctx, len(people), read, publish); err != nil {
			return nil, err
		}
		return out, nil
	}
	for index := range people {
		if err := reader.ReadCandidate(ctx, func(inner context.Context, g a.Guard) (bool, error) {
			return read(inner, g, index)
		}); err != nil {
			return nil, err
		}
		if len(items) > 0 {
			if err := publish(index); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// A member grant and a group accumulator grant may meet at an actual
// assignment. A definition is global and keeps its original access check.
func (s *Store) balancePayer(ctx context.Context, u *unit, q p.RegularBrowse, fact a.PayrollAttribution) (bool, error) {
	facts := []a.PayrollAttribution{fact}
	ok, err := u.balancePermit(ctx, "", "", facts)
	if ok || err != nil || q.Purpose == "definition" {
		return ok, err
	}
	if ok, err = u.permitsAttributions(ctx, "accumulator.read", "", facts); err != nil || !ok {
		return false, err
	}
	span := monthPeriod(q.Day[:7])
	rows, err := u.tx.Query(ctx, `SELECT DISTINCT m.assignment_id::text FROM payroll.membership_period m
 JOIN payroll.membership_share a USING(instance_id,revision)
 JOIN payroll.group_period g ON (g.instance_id,g.group_id)=(a.instance_id,a.group_id)
 WHERE m.instance_id=$1 AND m.purpose='REGULAR'
 AND g.group_id=$2 AND g.employer_id=$3 AND g.definition_id=$4 AND m.period && g.period
 AND m.period * g.period && daterange($5::date,$6::date,'[)') ORDER BY 1`, s.Instance, fact.Group, fact.Payer, fact.Definition, span.From, span.Until)
	if err != nil {
		return false, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return false, err
	}
	for _, id := range ids {
		if ok, err = u.permitsAttributions(ctx, "read", id, facts); err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}

func (s *Store) balancePerson(ctx context.Context, u *unit, q p.RegularBrowse, person string, span f.Period, posts []st.StatutoryPeriod) ([]p.RegularChoice, error) {
	scope, err := s.openingShares(ctx, u, person, q.Payer, span, posts)
	if err == st.PayAssignmentDenied {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if ok, e := scope.allowed(ctx, u, ""); e != nil || !ok {
		return nil, e
	}
	opening, err := scope.allowed(ctx, u, "opening")
	if err != nil {
		return nil, err
	}
	caps := choiceAction("opening", opening)
	var out []p.RegularChoice
	for _, post := range scope.assignments() {
		if !slices.ContainsFunc(scope, func(v openingShare) bool { return v.assignment == post && v.Payer == q.Payer }) {
			continue
		}
		item := p.RegularChoice{Kind: q.Purpose, ID: post, Assignment: post, Person: person, Payer: q.Payer, Capabilities: caps}
		out = append(out, item)
		if q.Purpose == "person" {
			break
		}
	}
	return out, nil
}

func (s *Store) trialEligible(ctx context.Context, u *unit, v p.Trial) ([]incomeSource, bool, error) {
	if err := s.checkOriginalPayers(ctx, u, []p.Trial{v}); err != nil {
		return nil, false, err
	}
	if v.Status != "READY" {
		return nil, false, nil
	}
	if err := s.currentStatus(ctx, u, v.Assignment, &v); err != nil {
		_, err = settlementActionAvailable(err)
		return nil, false, err
	}
	if v.Status != "READY" {
		return nil, false, nil
	}
	rows, err := s.trialIncomeSources(ctx, u, v)
	ok, err := settlementActionAvailable(err)
	return rows, ok, err
}
