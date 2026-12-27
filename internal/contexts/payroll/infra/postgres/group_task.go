package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"

	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type currentTask struct {
	p.GroupTask
	actor, revision string
	replacing       bool
}

func (v currentTask) projection(u *unit, canRun bool) p.GroupTask {
	r := v.GroupTask
	r.CanCheck = canRun && v.canCheckChanges()
	r.CanPause = canRun && v.State == "RUNNING"
	r.CanResume = canRun && v.State == "PAUSED"
	r.CanAdvance = r.CanPause && v.actor == u.subject
	if !r.CanPause && !r.CanResume && !(canRun && v.State == "DONE") {
		r.Step = ""
	}
	return r
}
func validTask(in p.GroupTaskCommand) bool {
	if in.RetryPerson != "" && (in.Action != "changes" || !f.ValidID(in.RetryPerson)) {
		return false
	}
	if !validGroupScope(in.GroupRunScope) || !f.ValidID(in.Revision) {
		return false
	}
	switch in.Action {
	case "start", "changes":
		if in.Action == "changes" {
			if !f.ValidID(in.Task) || !f.ValidID(in.Step) || len(in.Proof) != 64 {
				return false
			}
		} else if in.Task != "" || in.Step != "" || in.Proof != "" {
			return false
		}
		seen := map[string]bool{}
		for _, v := range in.Selections {
			if seen[v.Person] || !f.ValidID(v.Person) || !f.ValidID(v.Proposal) || !f.ValidID(v.Revision) || !f.ValidID(v.Assessment) || !f.ValidID(v.Member) {
				return false
			}
			seen[v.Person] = true
		}
		return true
	case "advance", "pause", "resume":
		return in.Proof == "" && f.ValidID(in.Task) && f.ValidID(in.Step) && len(in.Selections) == 0
	default:
		return false
	}
}
func staleTask() error { return conflict("核算任务已变化，请重新查看本批进度") }

// A claim is for the next segment only. Advancement consumes and replaces
// it in the same transaction as all outcomes and the response receipt.
func (s *Store) ChangeTask(ctx context.Context, cred f.Credentials, key string, in p.GroupTaskCommand) (out p.GroupTask, err error) {
	if !validTask(in) || !f.ValidID(key) {
		return out, invalid("请选择名单版和核算操作")
	}
	data, _ := json.Marshal(in)
	hash := sha256.Sum256(data)
	q := in.GroupRunScope
	err = s.within(ctx, cred, "run", func(ctx context.Context, u *unit) error {
		if e := dbtx.Lock(ctx, "payroll/group-request/"+s.Instance+"/"+u.subject+"/"+key); e != nil {
			return e
		}
		if e := s.lockGroup(ctx, q); e != nil {
			return e
		}
		var saved []byte
		var revision string
		receiptErr := u.tx.QueryRow(ctx, `SELECT t.revision::text,r.payload,r.task_id::text,r.step::text,r.state,r.waiting,r.processing,r.incomplete,r.calculated
 FROM payroll.group_task_receipt r JOIN payroll.group_task t ON (t.instance_id,t.id)=(r.instance_id,r.task_id)
 WHERE r.instance_id=$1 AND r.subject_id=$2 AND r.request_id=$3`, s.Instance, u.subject, key).Scan(&revision, &saved, &out.Task, &out.Step, &out.State, &out.Waiting, &out.Processing, &out.Incomplete, &out.Calculated)
		if receiptErr != nil && !errors.Is(receiptErr, pgx.ErrNoRows) {
			return receiptErr
		}
		if receiptErr == nil && !bytes.Equal(hash[:], saved) {
			return conflict("该请求号已用于其他核算操作")
		}
		month, e := s.periodMonth(ctx, u, q.Period)
		if e != nil {
			return e
		}
		versions, e := s.rosterVersions(ctx, u, q)
		if e != nil {
			return e
		}
		if receiptErr == nil {
			for _, v := range versions {
				if v.Revision != revision {
					continue
				}
				original, e := s.checkOriginal(ctx, u, q, month, v)
				if e != nil {
					return e
				}
				allowed, e := s.taskRights(u, original)
				if e != nil {
					return e
				}
				if !allowed {
					return forbidden()
				}
				return nil
			}
			return missing()
		}
		if reader, ok := s.Purposes.(org.PayrollQualifications); ok {
			ctx = reader.PayrollQualificationReads(ctx)
		}
		live, e := s.liveRoster(ctx, u, q, month)
		if e != nil {
			return e
		}
		allowed, e := s.taskRights(u, live)
		if e != nil {
			return e
		}
		if !allowed {
			return forbidden()
		}
		head := headVersion(versions)
		if head.Seal != "" || head.Revision != in.Revision || !bytes.Equal(head.digest, live.digest) {
			return conflict("应算人员或计薪归属已变化，请核实名单版")
		}
		current, e := s.taskHead(ctx, u, head.Revision)
		if e != nil {
			return e
		}
		next := f.NewID()
		if in.Action == "start" || in.Action == "changes" {
			var delta groupDelta
			if in.Action == "changes" {
				if !current.canCheckChanges() || current.Task != in.Task || current.Step != in.Step {
					return staleTask()
				}
				delta, e = s.changedGroup(live.raw.ctx, u, head.Revision, q.Period, month, live.raw)
				if e != nil {
					return e
				}
				if !delta.includeTaxRetry(in.RetryPerson) {
					return staleTask()
				}
				if current.State == "DONE" && len(delta.prior) != head.people || delta.proof != in.Proof || len(delta.reasons) == 0 && current.State == "DONE" {
					return conflict("影响范围已变化或没有需重算的人员，请重新核对")
				}
				if current.State == "PAUSED" {
					if e = s.stopGroupTask(ctx, u, head.Revision); e != nil {
						return e
					}
				}
			} else if current.Task != "" {
				return staleTask()
			}
			current = currentTask{GroupTask: p.GroupTask{Task: f.NewID(), State: "RUNNING"}, actor: u.subject, revision: head.Revision}
			if e = s.submitGroupTask(ctx, u, head, current, next, q.Period, in.Selections, in.Action == "changes"); e != nil {
				return e
			}
			if in.Action == "changes" {
				if e = s.applyChanges(ctx, u, current, delta); e != nil {
					return e
				}
			} else if e = s.carryAttempts(live.raw.ctx, u, head, current, q.Period, month, live.raw); e != nil {
				return e
			}
		} else {
			if current.Task != in.Task || current.Step != in.Step {
				return staleTask()
			}
			switch in.Action {
			case "pause":
				if current.State != "RUNNING" {
					return staleTask()
				}
				if e = s.releaseGroupItems(ctx, u, current); e != nil {
					return e
				}
				current.State = "PAUSED"
			case "resume":
				if current.State != "PAUSED" {
					return staleTask()
				}
				current.State = "RUNNING"
				current.actor = u.subject
			case "advance":
				if current.State != "RUNNING" || current.actor != u.subject {
					return staleTask()
				}
				if e = s.workSegment(live.raw.ctx, u, current, live.raw, q.Period, month); e != nil {
					return e
				}
			}
		}
		if current.State == "RUNNING" {
			count, e := s.claimGroupItems(ctx, u, current.Task, next)
			if e != nil {
				return e
			}
			if count == 0 {
				current.State = "DONE"
			}
		}
		prior := in.Step
		if prior == "" || in.Action == "changes" {
			prior = next
		}
		tag, e := u.tx.Exec(ctx, `UPDATE payroll.group_task SET state=$5,step=$6,actor=$7 WHERE instance_id=$1 AND id=$2 AND revision=$3 AND step=$4`, s.Instance, current.Task, head.Revision, prior, current.State, next, current.actor)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return staleTask()
		}
		actual, e := s.taskHead(ctx, u, head.Revision)
		if e != nil {
			return e
		}
		if actual.Task != current.Task || actual.Step != next || actual.Waiting+actual.Processing+actual.Incomplete+actual.Calculated != len(live.raw.members) || actual.State == "DONE" && (actual.Waiting != 0 || actual.Processing != 0) {
			return missing()
		}
		out = actual.GroupTask
		_, e = u.tx.Exec(ctx, `INSERT INTO payroll.group_task_receipt(instance_id,subject_id,request_id,action,payload,task_id,step,state,waiting,processing,incomplete,calculated)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, s.Instance, u.subject, key, in.Action, hash[:], out.Task, out.Step, out.State, out.Waiting, out.Processing, out.Incomplete, out.Calculated)
		return e
	})
	return committedResult(out, err)
}

// A census does not require salary history. Processing does, including
// every secondary assignment. Use the transaction's already-locked M04
// population and the same X03 salary rules as the individual calculation.
func (s *Store) taskRights(u *unit, r checkedRoster) (bool, error) {
	if !r.run {
		return false, nil
	}
	ctx := r.raw.ctx
	if e := payerCheckAccess(ctx, u); e != nil {
		if localCode(e) == "M10_FORBIDDEN" {
			return false, nil
		}
		return false, e
	}
	for _, m := range r.raw.members {
		last := ""
		for _, seg := range m.Segments {
			if seg.Assignment == last {
				continue
			}
			last = seg.Assignment
			term, ok := r.raw.terms[last]
			if !ok || term.Person != m.Person {
				return false, missing()
			}
			_, rights, e := s.checkedPayRights(ctx, u, last, term)
			if e == errSalaryReadDenied {
				return false, nil
			}
			if e != nil {
				return false, e
			}
			if !rights.CanRead("history") {
				return false, u.guard.UseError()
			}
		}
	}
	return true, nil
}

// A source may change again between submission and calculation. Pausing
// keeps the completed replacements and lets a user inspect a fresh scope.
// Replacing the unfinished instruction invalidates its previous step.
func (v currentTask) canCheckChanges() bool {
	return v.State == "DONE" || v.State == "PAUSED" && v.replacing
}
