package postgres

import (
	"context"

	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// Resolve the actual day once per assignment. A payroll declaration may
// be renewed without changing a member, the employer or any earning.
func (s *Store) bonusDayMembers(ctx context.Context, u *unit, trial p.Trial, day string) ([]memberWindow, error) {
	span := dayPeriod(day)
	post, err := s.Assignments.PayAssignment(ctx, u.enterprise, u.subject, trial.Assignment, day, u.today, false)
	if err != nil {
		return nil, err
	}
	if !post.Active || post.Cancelled || post.Person != trial.Person || post.Assignment != trial.Assignment {
		return nil, noEvidence()
	}
	members, err := s.memberWindows(ctx, u, trial.Assignment, trial.PeriodID, span)
	if err != nil {
		return nil, err
	}
	current := map[string][]p.PayerAdoption{}
	for i := range members {
		m := &members[i]
		def, err := s.resolveDefinition(ctx, u, m.basis.Group.Definition, endOfMonth(trial.Month))
		if err != nil {
			return nil, err
		}
		m.basis.Processing = &def
		payer := m.basis.Group.Employer
		if _, ok := current[payer]; !ok {
			refs, e := s.PayrollPurpose(ctx, u.guard, payer, org.PurposeCheck{Role: "payroll", Period: span, BU: post.BU, Location: post.Location})
			if org.IsStatutoryPurposeInapplicable(e) {
				return nil, conflict("付款用途已变更，请重新核对")
			}
			if e != nil {
				return nil, e
			}
			current[payer] = payerAdoptions(refs)
			if !completePayerWindow(span, current[payer]) {
				return nil, unverifiedPayer()
			}
		}
		m.basis.Legal = current[payer]
	}
	return members, nil
}

// Retain the old wage rows and prices. A new candidate carries today's
// applicable payment evidence on a copy. An execution must match the sealed
// evidence exactly. Never rewrite a sealed trial or an unrelated regular row.
func (s *Store) checkCarriedBonuses(ctx context.Context, u *unit, trial p.Trial, day string, members []memberWindow, renew bool) error {
	valid := map[p.AttributionSegment]p.MemberBasis{}
	span := dayPeriod(day)
	for _, m := range members {
		valid[memberSegment(span, &m.basis)] = m.basis
	}
	mappings := map[string][]p.Mapping{}
	for i := range trial.Lines {
		l := &trial.Lines[i]
		if l.Bonus == nil || l.From != day {
			continue
		}
		if l.Member == nil || l.Period != span {
			return noEvidence()
		}
		current, ok := valid[memberSegment(span, l.Member)]
		if !ok && renew {
			// A calendar or effective revision can be reissued. Only replace
			// the original allocation with the same group, payer and share.
			for _, candidate := range members {
				m := candidate.basis
				if m.Group.ID == l.Member.Group.ID && m.Group.Employer == l.Member.Group.Employer && m.Percent == l.Member.Percent && m.Group.Definition == l.Member.Group.Definition {
					if ok {
						return noEvidence()
					}
					current, ok = m, true
				}
			}
		}
		if !ok || !renew && !samePayerWindow(l.Member.Legal, current.Legal) {
			return conflict("奖金发薪归属或付款用途已变更，请重新核对")
		}
		records, ok := mappings[l.Component]
		if !ok {
			var err error
			records, err = s.mappingRecords(ctx, u, l.Component, "ONE_TIME_BONUS", false)
			if err != nil {
				return err
			}
			mappings[l.Component] = records
		}
		m, issue := bonusMapping(records, day)
		if issue != "" || !renew && m.Revision != l.Mapping.Revision || m.Item != l.Mapping.Item || m.Frequency != l.Mapping.Frequency || m.Factor != l.Mapping.Factor {
			return conflict("奖金工资项目对应已变更，请重新核对")
		}
		if renew {
			l.Member = &current
			l.Mapping = *m
		}
	}
	return nil
}

func (s *Store) checkBonusSources(ctx context.Context, u *unit, v p.Settlement) error {
	for _, t := range v.Trials {
		for _, day := range bonusDays(t) {
			members, e := s.bonusDayMembers(ctx, u, t, day)
			if e != nil {
				return e
			}
			if e = s.checkCarriedBonuses(ctx, u, t, day, members, false); e != nil {
				return e
			}
		}
	}
	return nil
}

// Earlier versions could replace the trial-level employment version when
// adding a bonus. Find the last actual regular wage once for both sides,
// walking only this chain and stopping at that result.
func (s *Store) carriedEmploymentSources(ctx context.Context, u *unit, prior p.Settlement) (map[string]string, error) {
	refs := map[string]string{}
	for _, t := range prior.Trials {
		for _, l := range t.Lines {
			if l.Bonus == nil {
				refs[t.Assignment] = t.AssignmentSource
				break
			}
		}
	}
	if !prior.BonusOnly || len(refs) == 0 {
		return refs, nil
	}
	// The current, already verified result is separate. Start with its
	// predecessor. Resolve one primary key per hop before checking ownership
	// so even a short payroll history is not rescanned at each level.
	if !f.ValidID(prior.Previous) {
		return nil, noEvidence()
	}
	rows, err := u.tx.Query(ctx, `WITH RECURSIVE chain AS (
 SELECT r.previous_result,r.candidate_id,r.ordinal,coalesce(c.bonus_only,false) AS separate
 FROM (SELECT previous_result,candidate_id,ordinal,person_id,period_id FROM payroll.sealed_result WHERE instance_id=$1 AND id=$2 LIMIT 1) r
 CROSS JOIN LATERAL (SELECT bonus_only FROM payroll.candidate_original WHERE instance_id=$1 AND candidate_id=r.candidate_id LIMIT 1) c
 WHERE r.person_id=$3 AND r.period_id=$4
 UNION ALL
 SELECT r.previous_result,r.candidate_id,r.ordinal,coalesce(c.bonus_only,false)
 FROM chain h
 CROSS JOIN LATERAL (SELECT previous_result,candidate_id,ordinal,person_id,period_id FROM payroll.sealed_result WHERE instance_id=$1 AND id=h.previous_result LIMIT 1) r
 CROSS JOIN LATERAL (SELECT bonus_only FROM payroll.candidate_original WHERE instance_id=$1 AND candidate_id=r.candidate_id LIMIT 1) c
 WHERE h.separate AND r.ordinal<h.ordinal AND r.person_id=$3 AND r.period_id=$4
 )
 SELECT t.assignment_id::text,t.assignment_source::text FROM chain c
 CROSS JOIN LATERAL (SELECT trial_id FROM payroll.candidate_trial WHERE instance_id=$1 AND candidate_id=c.candidate_id ORDER BY position1) x
 CROSS JOIN LATERAL (SELECT assignment_id,assignment_source,person_id,period_id FROM payroll.trial_original WHERE instance_id=$1 AND trial_id=x.trial_id LIMIT 1) t
 WHERE NOT c.separate AND t.person_id=$3 AND t.period_id=$4`, s.Instance, prior.Previous, prior.Person, prior.Period)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sources := map[string]string{}
	for rows.Next() {
		var id, source string
		if err = rows.Scan(&id, &source); err != nil {
			return nil, err
		}
		if sources[id] != "" {
			return nil, noEvidence()
		}
		sources[id] = source
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	for id := range refs {
		if sources[id] == "" {
			return nil, noEvidence()
		}
	}
	return sources, nil
}
