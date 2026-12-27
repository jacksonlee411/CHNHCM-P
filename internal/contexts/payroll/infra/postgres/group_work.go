package postgres

import (
	"context"
	"errors"
	"slices"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	m11 "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

// Bounded unit of work. Keep the receipt and every completed employee
// in the segment atomic. The next worker must present the new step ID.
const groupSegmentSize = 20

func (s *Store) taskHead(ctx context.Context, u *unit, revision string) (v currentTask, e error) {
	v.revision = revision
	e = u.tx.QueryRow(ctx, `SELECT t.id::text,t.state,t.step::text,t.actor::text,t.mode='CHANGES' OR EXISTS(SELECT 1 FROM payroll.group_change c WHERE c.instance_id=t.instance_id AND c.task_id=t.id),
 x.waiting,x.processing,x.incomplete,x.calculated
 FROM (SELECT instance_id,id,state,step,actor,mode FROM payroll.group_task
 WHERE instance_id=$1 AND revision=$2 ORDER BY started_at DESC,id DESC LIMIT 1) t
 CROSS JOIN LATERAL (
 SELECT count(*) FILTER (WHERE state='WAITING') waiting,count(*) FILTER (WHERE state='PROCESSING') processing,
 count(*) FILTER (WHERE state='INCOMPLETE') incomplete,count(*) FILTER (WHERE state='CALCULATED') calculated
 FROM payroll.group_task_item i WHERE (i.instance_id,i.task_id)=(t.instance_id,t.id)) x`, s.Instance, revision).Scan(&v.Task, &v.State, &v.Step, &v.actor, &v.replacing, &v.Waiting, &v.Processing, &v.Incomplete, &v.Calculated)
	if errors.Is(e, pgx.ErrNoRows) {
		return currentTask{}, nil
	}
	return
}

func (s *Store) submitGroupTask(ctx context.Context, u *unit, head rosterVersion, current currentTask, next, period string, selections []p.GroupSelection, changes bool) error {
	if len(selections) > head.people {
		return invalid("请核对指定评估的人员和名单版")
	}
	_, e := u.tx.Exec(ctx, `INSERT INTO payroll.group_task(instance_id,id,run_id,revision,state,mode,actor,step,subject_id)
 VALUES($1,$2,$3,$4,'RUNNING',CASE WHEN $7 THEN 'CHANGES' ELSE 'FULL' END,$5,$6,$5)`, s.Instance, current.Task, head.Run, head.Revision, u.subject, next, changes)
	if e != nil {
		return e
	}
	tag, e := u.tx.Exec(ctx, `INSERT INTO payroll.group_task_item(instance_id,task_id,revision,person_id,state)
 SELECT instance_id,$3,revision,person_id,'WAITING' FROM payroll.group_roster_member
 WHERE instance_id=$1 AND revision=$2`, s.Instance, head.Revision, current.Task)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != int64(head.people) {
		return missing()
	}
	if len(selections) == 0 {
		return nil
	}
	if s.RegularTax == nil {
		return missing()
	}
	tax, e := s.RegularTax(ctx, u.guard)
	if e != nil {
		return e
	}
	for _, v := range selections {
		var post string
		e = u.tx.QueryRow(ctx, `SELECT p.assignment_id::text FROM payroll.income_proposal p WHERE p.instance_id=$1 AND p.id=$2 AND p.revision=$3 AND p.person_id=$4 AND p.period_id=$5
 AND EXISTS(SELECT FROM payroll.group_roster_segment m WHERE m.instance_id=$1 AND m.revision=$6 AND m.person_id=p.person_id AND m.assignment_id=p.assignment_id)`, s.Instance, v.Proposal, v.Revision, v.Person, period, head.Revision).Scan(&post)
		if errors.Is(e, pgx.ErrNoRows) {
			return missing()
		}
		if e != nil {
			return e
		}
		if _, e = s.proposalRead(ctx, u, post, v.Proposal, v.Revision); e != nil {
			return e
		}
		refs, e := tax.ProposalAssessments(ctx, v.Proposal, v.Revision, post)
		if e != nil {
			return e
		}
		if !slices.ContainsFunc(refs, func(r m11.AssessmentRef) bool { return r.ID == v.Assessment && r.Member == v.Member }) {
			return missing()
		}
		tag, e = u.tx.Exec(ctx, `UPDATE payroll.group_task_item SET selected_proposal=$4,selected_revision=$5,selected_assessment=$6,selected_member=$7
 WHERE instance_id=$1 AND task_id=$2 AND person_id=$3`, s.Instance, current.Task, v.Person, v.Proposal, v.Revision, v.Assessment, v.Member)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return missing()
		}
	}
	return nil
}

func (s *Store) releaseGroupItems(ctx context.Context, u *unit, v currentTask) error {
	tag, e := u.tx.Exec(ctx, `UPDATE payroll.group_task_item SET state='WAITING',step=NULL
 WHERE instance_id=$1 AND task_id=$2 AND step=$3 AND state='PROCESSING'`, s.Instance, v.Task, v.Step)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != int64(v.Processing) {
		return staleTask()
	}
	return nil
}

func (s *Store) stopGroupTask(ctx context.Context, u *unit, revision string) error {
	v, e := s.taskHead(ctx, u, revision)
	if e != nil {
		return e
	}
	if v.State != "RUNNING" && v.State != "PAUSED" {
		return nil
	}
	if e = s.releaseGroupItems(ctx, u, v); e != nil {
		return e
	}
	tag, e := u.tx.Exec(ctx, `UPDATE payroll.group_task SET state='STOPPED',step=$4 WHERE instance_id=$1 AND id=$2 AND step=$3`, s.Instance, v.Task, v.Step, f.NewID())
	if e != nil {
		return e
	}
	if tag.RowsAffected() != 1 {
		return staleTask()
	}
	return nil
}

func (s *Store) claimGroupItems(ctx context.Context, u *unit, task, next string) (int64, error) {
	tag, e := u.tx.Exec(ctx, `WITH claimed AS MATERIALIZED (
 SELECT person_id FROM payroll.group_task_item WHERE instance_id=$1 AND task_id=$2 AND state='WAITING' ORDER BY person_id LIMIT $4
 ) UPDATE payroll.group_task_item i SET state='PROCESSING',step=$3
 WHERE instance_id=$1 AND task_id=$2 AND state='WAITING' AND person_id IN (SELECT person_id FROM claimed)`, s.Instance, task, next, groupSegmentSize)
	return tag.RowsAffected(), e
}
