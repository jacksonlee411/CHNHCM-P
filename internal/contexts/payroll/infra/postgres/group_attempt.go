package postgres

import (
	"context"
	"slices"

	contrib "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
)

// The user may choose an independently evaluated income proposal. Check the
// entire matching pair at execution as well as at selection. It remains an
// individual original. This path neither creates nor confirms a candidate.
func (s *Store) adoptEvaluated(ctx context.Context, u *unit, v *groupAttempt, head p.Settlement, day string) error {
	w, b := v.item, u.segment
	in := w.input
	plan, e := s.proposal(ctx, in.Proposal, in.Revision)
	if e != nil {
		return e
	}
	if plan.Person != w.Person || plan.Period != b.period || plan.PlannedDate != day ||
		!slices.ContainsFunc(w.Segments, func(seg p.RosterSegment) bool { return seg.Assignment == plan.Assignment }) {
		return missing()
	}
	if _, e = s.proposalRead(ctx, u, plan.Assignment, in.Proposal, in.Revision); e != nil {
		return e
	}
	c := regularCandidate{proposal: in.Proposal, revision: in.Revision, assessment: in.Assessment, member: in.Member, contribution: plan.Contribution}
	r, e := s.regularBasis(ctx, u, plan.Assignment, w.Person, b.period, head, c, true)
	if e != nil {
		switch {
		case e == noGroupObligation || contrib.IsAdoptionChanged(e):
			v.issue = "CONTRIBUTION"
		case tax.IsAdoptionChanged(e):
			v.issue = "TAX"
		case IsIncomeSourceChanged(e), localCode(e) == "M10_CONFLICT":
			v.issue = "INCOME"
		default:
			return e
		}
		return nil
	}
	if e = s.authorizeSettlement(ctx, u, r.Settlement, true, true); e != nil {
		return e
	}
	v.result = c
	v.terms = groupPaymentTerms{assignment: plan.Assignment, order: plan.Order}
	return nil
}

// Store only the adopted identifiers. Carry the claim through the update
// and count both the attempts and adoptions. A missing or stale item rolls
// back all source writes and releases no new claim.
func (s *Store) applyAttempts(ctx context.Context, u *unit, task currentTask, attempts []groupAttempt) error {
	if len(attempts) == 0 || len(attempts) != task.Processing {
		return staleTask()
	}
	var retained []bool
	var ids, people, issues, proposals, revisions, assessments, members []string
	for _, v := range attempts {
		ids = append(ids, v.id)
		people = append(people, v.item.Person)
		issues = append(issues, v.issue)
		proposals = append(proposals, v.result.proposal)
		revisions = append(revisions, v.result.revision)
		assessments = append(assessments, v.result.assessment)
		members = append(members, v.result.member)
		retained = append(retained, v.retained)
	}
	tag, e := u.tx.Exec(ctx, `WITH data AS MATERIALIZED (
 SELECT * FROM unnest($5::uuid[],$6::uuid[],$7::text[],$8::text[],$9::text[],$10::text[],$11::text[],$12::bool[]) AS d(attempt,person,issue,proposal,revision,assessment,member,retained)
 ), advanced AS (
 UPDATE payroll.group_task_item i SET step=NULL,state=CASE WHEN d.issue='' THEN 'CALCULATED' ELSE 'INCOMPLETE' END
 FROM data d WHERE i.instance_id=$1 AND i.task_id=$2 AND i.person_id=d.person AND i.step=$3 AND i.state='PROCESSING'
 RETURNING i.instance_id,i.task_id,i.revision,i.person_id,i.selected_proposal
 ), attempts AS (
 INSERT INTO payroll.group_attempt(instance_id,task_id,person_id,attempt,subject_id,issue,proposal_id,proposal_revision,tax_revision,tax_member,generated)
 SELECT a.instance_id,a.task_id,a.person_id,d.attempt,$4,d.issue,nullif(d.proposal,'')::uuid,nullif(d.revision,'')::uuid,nullif(d.assessment,'')::uuid,nullif(d.member,'')::uuid,
 d.issue='' AND a.selected_proposal IS NULL AND NOT d.retained FROM data d JOIN advanced a ON a.person_id=d.person
 RETURNING instance_id,person_id,attempt)
 INSERT INTO payroll.group_adoption(instance_id,revision,person_id,attempt)
 SELECT a.instance_id,a.revision,a.person_id,r.attempt FROM advanced a JOIN attempts r USING(instance_id,person_id)
 ON CONFLICT(instance_id,revision,person_id) DO UPDATE SET attempt=excluded.attempt`, s.Instance, task.Task, task.Step, u.subject, ids, people, issues, proposals, revisions, assessments, members, retained)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != int64(len(attempts)) {
		return staleTask()
	}
	return nil
}
