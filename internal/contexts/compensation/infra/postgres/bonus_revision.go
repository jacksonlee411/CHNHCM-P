package postgres

import (
	d "chnhcm.local/chnhcm/internal/contexts/compensation/domain"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	pay "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
	"github.com/jackc/pgx/v5"
	"strings"
	"time"
)

// The original decision, allocation, roster and payroll consumption retain their IDs.
func (s *Store) reviseBonusGrant(ctx context.Context, u *unit, cycle c.BonusCycle, line c.BonusLine, in c.BonusCommand, preview *pay.BonusStatementResult) (out c.BonusReceipt, err error) {
	if line.CurrentGrant == nil || line.State != "GRANTED" || line.Version != in.ExpectedRoster || line.Allocation != in.ExpectedAllocation {
		return out, d.Conflict()
	}
	previous := line.CurrentGrant.BonusGrant
	if _, _, err = s.awardTerm(ctx, u, previous.Assignment, cycle.Effective, false); err != nil {
		return out, err
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" || len([]rune(reason)) > 500 {
		return out, d.Invalid("reason", "请填写奖金撤改依据")
	}
	next := previous
	next.Revision = f.NewID()
	next.Version = max(1, previous.Version) + 1
	state := "GRANTED"
	if in.Action == "WITHDRAW" {
		if in.Amount != 0 || in.Selected != "" && in.Selected != previous.Assignment {
			return out, d.Invalid("amount", "撤回沿用原发薪任职并撤去全额")
		}
		next.Cents, next.Withdrawn, state = 0, true, "WITHDRAWN"
	} else {
		if in.Amount < 0 || in.Amount > cycle.Cap || !f.ValidID(in.Selected) {
			return out, d.Invalid("amount", "请核对最终奖金及发薪任职")
		}
		next.Cents, next.Assignment = in.Amount, in.Selected
		if next.Cents == previous.Cents && next.Assignment == previous.Assignment {
			return out, d.Invalid("lineId", "没有修改内容")
		}
		if next.Assignment != previous.Assignment {
			if line.Participant != "" && next.Assignment != line.Participant {
				return out, d.Invalid("assignmentId", "按任职参与的奖金应沿原任职办理")
			}
			post, _, e := s.awardTerm(ctx, u, next.Assignment, cycle.Effective, false)
			if e != nil {
				return out, e
			}
			if post.Person != line.Person || !post.Active || post.Cancelled {
				return out, d.Invalid("assignmentId", "授予日须为该员工有效的发薪任职")
			}
			rules, e := s.bonusRules(ctx, u, cycle.BonusPolicy)
			if e != nil {
				return out, e
			}
			decision, e := s.planDecisionAt(ctx, rules.scope, post, cycle.Effective)
			if e != nil {
				return out, e
			}
			if decision.Status != "ELIGIBLE" {
				return out, d.Invalid("assignmentId", "新承接任职不满足奖金制度")
			}
		}
	}
	if next.Cents > line.Amount {
		if err = s.checkBonusAmount(ctx, u, cycle, line, line.Pool, next.Cents); err != nil {
			return out, err
		}
	}
	if err = u.lock(ctx, bonusMonthLock(s.Instance, cycle.Effective)); err != nil {
		return out, err
	}
	impact, err := s.BonusImpact(ctx, line.Grant, false)
	if err != nil {
		return out, err
	}
	scopeSize := 0
	if impact.Status == "UNCONSUMED" {
		if preview != nil {
			return out, f.Fail(409, "BONUS_UNCONSUMED", "未消费的授予请直接维护，单发时按实际授予核对")
		}
	} else {
		// A known pending instruction may be checked under the payment lock,
		// but never take an upstream lock after doing so.
		pending := impact.Status == "IN_FLIGHT"
		if !pending {
			if s.CheckBonus == nil {
				return out, d.Conflict()
			}
			result, e := s.CheckBonus(ctx, u.guard, u.credentials, u.enterprise.ID, u.today, previous, next, preview != nil, func(n int, check func(context.Context) error) { scopeSize, u.verifyBonus = n, check })
			if cause := u.guard.ValidateUse(); cause != nil {
				return out, cause
			}
			if e != nil {
				return out, e
			}
			if preview != nil {
				*preview = result
				return out, nil
			}
			if scopeSize < 1 {
				return out, d.Conflict()
			}
		}
		locked, e := s.BonusImpact(ctx, line.Grant, true)
		if e != nil {
			return out, e
		}
		if e := u.guard.ValidateUse(); e != nil {
			return out, e
		}
		if locked.Status == "IN_FLIGHT" {
			return out, f.Fail(409, "BONUS_PAYMENT_PENDING", "原工资付款尚在途，请先按原请求查明到账结果")
		}
		if pending || locked.Status != impact.Status {
			return out, d.Conflict()
		}
	}
	version := line.Allocation + 1
	_, err = u.tx.Exec(ctx, `INSERT INTO compensation.bonus_allocation(instance_id,line_id,version,roster_version,state,cents,reason,operator_id,department_pool)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,nullif($9,'')::uuid)`, s.Instance, line.ID, version, line.Version, state, next.Cents, reason, u.guard.Principal().ID, line.Pool)
	if err != nil {
		return out, err
	}
	_, err = u.tx.Exec(ctx, `SELECT compensation.insert_bonus_revised_grant($1,$2,$3,$4,$5,$6,$7)`, s.Instance, next.ID, next.Revision, next.Version, line.ID, version, next)
	if err != nil {
		return out, err
	}
	_, err = u.tx.Exec(ctx, "INSERT INTO compensation.bonus_revision_outbox(instance_id,revision_id,bonus_scope_size) VALUES($1,$2,$3)", s.Instance, next.Revision, scopeSize)
	return c.BonusReceipt{Cycle: cycle.ID, Line: line.ID, Version: line.Version, Grant: next.ID, Revision: next.Revision, Action: in.Action}, err
}

func bonusMonthLock(instance, day string) string {
	return "compensation/bonus-period/" + instance + "/" + day[:7]
}

func (s *Store) bonusChanges(ctx context.Context, u *unit, cycle c.BonusCycle, line *c.BonusLine) error {
	if line.CurrentGrant.Version < 2 {
		return nil
	}
	err := s.readBonusBasis(ctx, u, cycle, line.Basis, true)
	if bonusBasisHidden(err) {
		return nil
	}
	if err != nil {
		return err
	}
	rows, err := u.tx.Query(ctx, `SELECT changes.fact,a.reason,a.recorded_at FROM (
 SELECT compensation.bonus_original_grant(g) AS fact,g.instance_id,g.line_id,g.allocation_version FROM compensation.bonus_grant g WHERE g.instance_id=$1 AND g.id=$2
 UNION ALL SELECT compensation.bonus_revised_grant(r),r.instance_id,r.line_id,r.allocation_version FROM compensation.bonus_grant_revision r WHERE r.instance_id=$1 AND r.grant_id=$2
 ) changes JOIN compensation.bonus_allocation a ON (a.instance_id,a.line_id,a.version)=(changes.instance_id,changes.line_id,changes.allocation_version)
 ORDER BY a.version`, s.Instance, line.Grant)
	if err != nil {
		return err
	}
	changes, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (v c.GrantChange, err error) {
		var at time.Time
		err = r.Scan(&v.Grant, &v.Reason, &at)
		v.RecordedAt = at.UTC().Format(time.RFC3339Nano)
		return
	})
	if err != nil {
		return err
	}
	for _, v := range changes {
		post, rights, allowed, e := s.ordinaryPayAccess(ctx, u, v.Grant.Assignment, cycle.Effective, false)
		if e == nil && !allowed {
			continue
		}
		if e != nil {
			return e
		}
		if rights.CanRead("history") {
			v.Grant.RecordNumber = post.RecordNumber
			line.Changes = append(line.Changes, v)
		}
	}
	return nil
}

func (s *Store) bonusPayAssignments(ctx context.Context, u *unit, cycle c.BonusCycle, line c.BonusLine) (out []c.BonusPayAssignment, err error) {
	rules, err := s.bonusRules(ctx, u, cycle.BonusPolicy)
	if err != nil {
		return nil, err
	}
	posts, err := s.Assignments.PayPersonPosts(ctx, u.enterprise.ID, u.guard.Principal().ID, line.Person, cycle.Effective, u.today)
	if err != nil {
		return nil, err
	}
	for _, post := range posts {
		if !post.Active || post.Cancelled || line.Participant != "" && line.Participant != post.Assignment {
			continue
		}
		_, _, allowed, e := s.ordinaryPayAccess(ctx, u, post.Assignment, cycle.Effective, false)
		if e == nil && !allowed {
			continue
		}
		if e != nil {
			return nil, e
		}
		decision, e := s.planDecisionAt(ctx, rules.scope, post, cycle.Effective)
		if e != nil {
			return nil, e
		}
		if decision.Status == "ELIGIBLE" {
			out = append(out, c.BonusPayAssignment{Assignment: post.Assignment, Number: post.RecordNumber})
		}
	}
	return
}

// BonusStatement verifies the same eligibility and budget as a real correction
// but stops before recording an allocation, revision, event or command receipt.
func (s *Store) BonusStatement(ctx context.Context, cred f.Credentials, id string, in c.BonusCommand) (out pay.BonusStatementResult, err error) {
	if in.Action != "CORRECT" && in.Action != "WITHDRAW" {
		return out, d.Conflict()
	}
	err = s.withActivity(ctx, cred, true, false, func(ctx context.Context, u *unit) error {
		for _, action := range []string{"read", "grant", "performance"} {
			if e := u.requireBonus(ctx, action); e != nil {
				return e
			}
		}
		if e := u.lock(ctx, "bonus/cycle/"+s.Instance+"/"+id); e != nil {
			return e
		}
		cycle, e := s.bonusCycle(ctx, u, id)
		if e != nil {
			return e
		}
		line, e := s.bonusLine(ctx, u, id, in.Line)
		if e != nil {
			return e
		}
		if e = s.readBonusBasis(ctx, u, cycle, line.Basis, true); e != nil {
			return e
		}
		_, e = s.reviseBonusGrant(ctx, u, cycle, line, in, &out)
		return e
	})
	if err != nil {
		return pay.BonusStatementResult{}, err
	}
	return
}
