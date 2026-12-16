package postgres

import (
	"context"

	"slices"
	"strings"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func (s *Store) RegularWorkspace(ctx context.Context, cred f.Credentials) (map[string]p.Capability, error) {
	return s.regularWorkspace(ctx, cred, "read")
}

// RegularWorkspaceEntry shares the destination grants but only validates
// the current session. Looking up a catalogue entry cannot renew it.
func (s *Store) RegularWorkspaceEntry(ctx context.Context, cred f.Credentials) (map[string]p.Capability, error) {
	return s.regularWorkspace(ctx, cred, "refresh")
}

func (s *Store) regularWorkspace(ctx context.Context, cred f.Credentials, action string) (map[string]p.Capability, error) {
	out := map[string]p.Capability{}
	err := s.within(ctx, cred, action, func(ctx context.Context, u *unit) error {
		out["payroll.read"] = p.Capability{Allowed: u.access.Read}
		out["payroll.run"] = p.Capability{Allowed: u.access.Run}
		for _, action := range []string{"seal", "reverse", "accumulator.read", "accumulator.configure", "accumulator.opening", "accumulator.correct"} {
			key := "payroll." + action
			ok, e := u.statutoryPermission(ctx, key)
			if e != nil {
				return e
			}
			for _, g := range u.guard.Grants() {
				if ok || g.Action != key || g.Attribution == nil {
					continue
				}
				scope := g.Attribution
				for _, group := range scope.Groups {
					facts := []a.PayrollAttribution{{Payer: scope.Payer.ID, Definition: scope.Definition.ID, Group: group.ID}}
					if strings.HasPrefix(action, "accumulator.") {
						op := strings.TrimPrefix(action, "accumulator.")
						if op == "read" {
							op = ""
						}
						ok, e = u.balancePermit(ctx, "", op, facts)
					} else {
						ok, e = u.permitsAttributions(ctx, "read", "", facts)
						if ok && e == nil {
							ok, e = u.permitsAttributions(ctx, action, "", facts)
						}
					}
					if e != nil {
						return e
					}
					if ok {
						break
					}
				}
			}
			out[key] = p.Capability{Allowed: ok}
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
	err = s.within(ctx, cred, "read", func(ctx context.Context, u *unit) error {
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
	return committedResult(out, err)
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
	rows, e := u.tx.Query(ctx, `SELECT id::text,revision::text FROM payroll.income_proposal p WHERE instance_id=$1 AND assignment_id=$2 AND period_id=$3 AND person_id=$4 AND planned_date=$5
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
	dirs, e := s.AttributionDirectory(ctx, q.Day, q.Payer, false)
	if e != nil {
		return nil, e
	}
	var out []p.RegularChoice
	permitted := map[string]bool{}
	for _, d := range dirs {
		if permitted[d.Payer.ID] {
			continue
		}
		ok, err := u.balancePermit(ctx, "", "", []a.PayrollAttribution{{Payer: d.Payer.ID, Definition: d.Definition.ID, Group: d.Group.ID}})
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
	rows, e := u.tx.Query(ctx, `SELECT DISTINCT person_id::text FROM payroll.membership_period
 WHERE instance_id=$1 AND purpose='REGULAR' AND period && daterange($2::date,$3::date,'[)') AND ($4::text='' OR person_id=nullif($4,'')::uuid) ORDER BY 1`, s.Instance, span.From, span.Until, q.Person)
	if e != nil {
		return nil, e
	}
	people, e := pgx.CollectRows(rows, pgx.RowTo[string])
	if e != nil {
		return nil, e
	}
	for _, person := range people {
		scope, err := s.currentOpeningScope(ctx, u, person, q.Payer, month, "")
		if IsResultHidden(err) || unavailablePlan(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		err = scope.permit(ctx, u, "opening")
		if err != nil && !IsResultHidden(err) {
			return nil, err
		}
		caps := choiceAction("opening", err == nil)
		for _, post := range scope.assignments() {
			if !slices.ContainsFunc(scope, func(v openingShare) bool { return v.assignment == post && v.Payer == q.Payer }) {
				continue
			}
			label, e := s.inputAssignmentName(ctx, u, post, q.Day)
			if e != nil {
				return nil, e
			}
			item := p.RegularChoice{Kind: q.Purpose, ID: post, Assignment: post, Person: person, Payer: q.Payer, Label: label, Capabilities: caps}
			if q.Purpose == "person" {
				item.ID = person
				item.Assignment = ""
			}
			out = append(out, item)
			if q.Purpose == "person" {
				break
			}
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
