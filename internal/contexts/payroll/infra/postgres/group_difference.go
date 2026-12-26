package postgres

import (
	"context"
	"errors"
	"slices"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	"github.com/jackc/pgx/v5"
)

// The adopted attempt, not the latest task, determines the previous
// attempt. An unrelated repair can leave this person's head untouched.
// Reuse the ordinary, authorized projection on both sides. Trial line
// details are read from the existing comparison entry using these IDs.
func (s *Store) groupDifference(ctx context.Context, u *unit, out *p.GroupRoster, detail string, pop groupPopulation) error {
	if detail == "" {
		return nil
	}
	i := slices.IndexFunc(out.Members, func(m p.RosterPerson) bool { return m.Person == detail })
	if i < 0 {
		return nil
	}
	m := &out.Members[i]
	next := m.Outcome
	if next == nil || next.Attempt == "" || next.State == "CALCULATED" && next.Amounts == nil {
		return nil
	}
	var old p.GroupOutcome
	var issue, revision string
	var reasons []string
	e := u.tx.QueryRow(ctx, `SELECT t.revision::text,a.attempt::text,a.issue,coalesce(a.proposal_id::text,''),coalesce(a.proposal_revision::text,''),
 coalesce(a.tax_revision::text,''),coalesce(a.tax_member::text,''),
 ARRAY(SELECT r.family FROM payroll.group_change_cause r
 WHERE (r.instance_id,r.task_id,r.person_id)=(d.instance_id,d.task_id,d.person_id) ORDER BY r.family)
 FROM payroll.group_attempt n JOIN payroll.group_change d USING(instance_id,task_id,person_id)
 JOIN payroll.group_attempt a ON (a.instance_id,a.person_id,a.attempt)=(d.instance_id,d.person_id,d.previous_attempt)
 JOIN payroll.group_task t ON t.instance_id=a.instance_id AND t.id=a.task_id
 WHERE n.instance_id=$1 AND n.attempt=$2 AND n.person_id=$3`, s.Instance, next.Attempt, m.Person).
		Scan(&revision, &old.Attempt, &issue, &old.Proposal, &old.Revision, &old.Assessment, &old.Member, &reasons)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	if old.Attempt == next.Attempt || len(reasons) == 0 {
		return missing()
	}
	original := *m
	current := out.Revision
	if current == "" {
		current = out.Current
	}
	if revision != current {
		versions, err := s.rosterVersions(ctx, u, out.GroupRunScope)
		if err != nil {
			return err
		}
		vi := slices.IndexFunc(versions, func(v rosterVersion) bool { return v.Revision == revision })
		if vi < 0 {
			return missing()
		}
		orig, err := s.checkOriginal(ctx, u, out.GroupRunScope, out.Month, versions[vi])
		if err != nil {
			return err
		}
		j := slices.IndexFunc(orig.visible, func(v p.RosterPerson) bool { return v.Person == detail })
		if j < 0 {
			return nil
		}
		original, pop, ctx = orig.visible[j], orig.raw, orig.raw.ctx
	}
	old.State = "INCOMPLETE"
	if issue != "" {
		old.IssueKind = issue
		old.Issue, e = groupIssue(issue)
		if e != nil {
			return e
		}
	} else {
		old.State = "CALCULATED"
		prior := *out
		original.Outcome = &old
		prior.Members = []p.RosterPerson{original}
		if e = s.pageOriginals(ctx, u, &prior, detail, pop); e != nil {
			return e
		}
		if old.Amounts == nil {
			return nil
		}
	}
	change := &p.GroupDifference{Before: old, Reasons: reasons}
	if l, r := old.Amounts, next.Amounts; l != nil && r != nil {
		change.Delta = &p.GroupAmounts{Gross: r.Gross - l.Gross, Personal: r.Personal - l.Personal, Tax: r.Tax - l.Tax, Net: r.Net - l.Net}
		for _, v := range old.Trials {
			for _, t := range next.Trials {
				if v.Assignment == t.Assignment {
					change.Pairs = append(change.Pairs, p.GroupTrialPair{Assignment: t.Assignment, Previous: v.ID, Current: t.ID})
				}
			}
		}
	}
	m.Difference = change
	return nil
}
