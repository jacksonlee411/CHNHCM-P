package postgres

import (
	"context"
	"errors"
	"strings"
	"time"

	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func (s *Store) previousAward(ctx context.Context, u *unit, assignment, day string) (*awardRow, error) {
	row, err := scanAward(u.tx.QueryRow(ctx, awardSelect+`JOIN compensation.award_period p USING(instance_id,award_id,revision)
	WHERE p.instance_id=$1 AND p.assignment_id=$2 AND p.start_date<$3 ORDER BY p.start_date DESC LIMIT 1`, s.Instance, assignment, day))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &row, err
}

func (s *Store) recordComparison(ctx context.Context, u *unit, r awardRow, head string) error {
	var beforeID, beforeRev, afterID, afterRev string
	afterID, afterRev = r.ID, r.Revision
	if r.Action == "CORRECT" || r.Action == "WITHDRAW" {
		beforeID, beforeRev = r.ID, r.Previous
	}
	if r.Action == "ADJUST" || r.Action == "WITHDRAW" {
		prior, err := s.previousAward(ctx, u, r.Assignment, r.Day)
		if err != nil {
			return err
		}
		var id, revision string
		if prior != nil {
			id, revision = prior.ID, prior.Revision
		}
		if r.Action == "WITHDRAW" {
			afterID, afterRev = id, revision
		} else {
			beforeID, beforeRev = id, revision
		}
	}
	actor, err := u.guard.OperatorSnapshot(ctx)
	if err != nil {
		return err
	}
	_, err = u.tx.Exec(ctx, `INSERT INTO compensation.award_comparison(instance_id,assignment_id,award_id,revision,previous_change,before_award,before_revision,after_award,after_revision,operator_subject,operator_name,operator_login,operator_kind,operator_evidence)
	VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, s.Instance, r.Assignment, r.ID, r.Revision, optional(head), optional(beforeID), optional(beforeRev), optional(afterID), optional(afterRev), actor.SubjectID, actor.DisplayName, actor.Login, actor.Kind, actor.IdentityEvidence)
	return err
}

// Exact old same-award links survive an upgrade. A legacy adjustment or
// withdrawal has no evidence of its neighbour at the time of the operation.
const comparisonSelect = `SELECT r.award_id::text,r.revision::text,r.action,r.effective_date::text,r.recorded_at,
 coalesce(nullif(c.operator_name,''),nullif(c.operator_login,''),r.operator_id::text),
 coalesce(c.operator_name,c.operator_login,'')<>'',
 coalesce(c.previous_change::text,r.previous::text,''),c.revision IS NOT NULL,
 coalesce(b.amount::text,''),coalesce(b.currency,''),coalesce(b.frequency,''),coalesce(b.unit,''),
 coalesce(a.amount::text,''),coalesce(a.currency,''),coalesce(a.frequency,''),coalesce(a.unit,''),
 coalesce(b.reason,''),r.reason,coalesce(b.award_id::text,''),coalesce(b.revision::text,''),coalesce(a.award_id::text,''),coalesce(a.revision::text,'')
 FROM compensation.award_revision r
 LEFT JOIN compensation.award_comparison c USING(instance_id,assignment_id,award_id,revision)
 LEFT JOIN compensation.award_revision b ON (b.instance_id,b.assignment_id,b.award_id,b.revision)=(r.instance_id,r.assignment_id,
 CASE WHEN c.revision IS NULL THEN r.award_id ELSE c.before_award END,
 CASE WHEN c.revision IS NULL THEN r.previous ELSE c.before_revision END)
 LEFT JOIN compensation.award_revision a ON (a.instance_id,a.assignment_id,a.award_id,a.revision)=(r.instance_id,r.assignment_id,
 CASE WHEN c.revision IS NULL AND r.action<>'WITHDRAW' THEN r.award_id ELSE c.after_award END,
 CASE WHEN c.revision IS NULL AND r.action<>'WITHDRAW' THEN r.revision ELSE c.after_revision END) `

type payOperation struct {
	id, revision, action, day, actor, previous string
	at                                         time.Time
	identified, recorded                       bool
	before, after                              c.PayAward
	oldReason, reason                          string
}

func scanOperation(row pgx.Row) (o payOperation, err error) {
	err = row.Scan(&o.id, &o.revision, &o.action, &o.day, &o.at, &o.actor, &o.identified, &o.previous, &o.recorded,
		&o.before.Amount, &o.before.Currency, &o.before.Frequency, &o.before.Unit, &o.after.Amount, &o.after.Currency, &o.after.Frequency, &o.after.Unit, &o.oldReason, &o.reason, &o.before.ID, &o.before.Revision, &o.after.ID, &o.after.Revision)
	return
}
func historySalary(v c.PayAward, known bool) string {
	if v.Amount == "" {
		if known {
			return "尚未定薪"
		}
		return "当次比较依据未留存"
	}
	amount, frac, _ := strings.Cut(v.Amount, ".")
	for i := len(amount) - 3; i > 0; i -= 3 {
		amount = amount[:i] + "," + amount[i:]
	}
	if frac != "" {
		amount += "." + frac
	}
	unit := v.Currency + " " + v.Unit
	if v.Currency == "CNY" && v.Frequency == "MONTH" && v.Unit == "PER_MONTH" {
		unit = "元/月"
	}
	if v.Currency == "CNY" && v.Frequency == "YEAR" && v.Unit == "PER_YEAR" {
		unit = "元/年"
	}
	return amount + " " + unit
}
func (o payOperation) comparison() c.AwardComparison {
	v := c.AwardComparison{Before: historySalary(o.before, o.recorded || o.action == "FIRST"), After: historySalary(o.after, o.recorded)}
	if o.before.Revision != "" {
		v.BeforeOriginal = &c.AwardRevisionRef{ID: o.before.ID, Revision: o.before.Revision}
	}
	if o.after.Revision != "" {
		v.AfterOriginal = &c.AwardRevisionRef{ID: o.after.ID, Revision: o.after.Revision}
	}
	return v
}

var historyActions = map[string]string{"FIRST": "首次定薪", "ADJUST": "调薪", "CORRECT": "更正核定记录", "WITHDRAW": "撤去本次核定"}

func (s *Store) PayHistoryAccess(ctx context.Context, cred f.Credentials, id string) (yes bool, err error) {
	err = s.readSalary(ctx, cred, func(ctx context.Context, u *unit) error {
		yes = false
		_, rights, _, e := s.basePayTerm(ctx, u, id, u.today, false)
		if fault, ok := fault(e); ok && (fault.Status == 403 || fault.Status == 404) {
			return nil
		}
		yes = rights.CanRead("history") && rights.CanRead("read")
		return e
	})
	if err != nil {
		return false, err
	}
	return
}
func (s *Store) PayHistory(ctx context.Context, cred f.Credentials, id string) (items []f.HistoryEntry, err error) {
	err = s.readSalary(ctx, cred, func(ctx context.Context, u *unit) error {
		items = nil
		term, rights, _, e := s.basePayTerm(ctx, u, id, u.today, false)
		if e != nil {
			return e
		}
		if !rights.CanRead("history") {
			return unavailable()
		}
		rows, e := u.tx.Query(ctx, comparisonSelect+"WHERE r.instance_id=$1 AND r.assignment_id=$2 ORDER BY r.recorded_at DESC,r.revision", s.Instance, id)
		if e != nil {
			return e
		}
		ops, e := pgx.CollectRows(rows, func(row pgx.CollectableRow) (payOperation, error) { return scanOperation(row) })
		if e != nil {
			return e
		}
		for _, o := range ops {
			label := historyActions[o.action]
			actor := o.actor
			if !o.identified {
				actor = "操作者标识 " + actor
			}
			item := f.HistoryEntry{ID: o.revision, Previous: o.previous, Source: "pay", Action: label, Day: o.day, At: o.at, Operator: actor, Diffs: []f.HistoryDifference{}, Originals: []f.HistoryOriginal{{ID: o.id, Revision: o.revision, Label: label}}}
			v := o.comparison()
			if v.Before != v.After {
				item.Diffs = append(item.Diffs, f.HistoryDifference{FieldKey: "salary", Field: "个人基本工资", Before: v.Before, After: v.After})
			}
			if o.action == "CORRECT" && o.oldReason != o.reason {
				visible := true
				for _, side := range []c.AwardRevisionRef{{ID: o.before.ID, Revision: o.before.Revision}, {ID: o.id, Revision: o.revision}} {
					if side.Revision == "" {
						visible = false
						break
					}
					award := c.PayAward{ID: side.ID, Revision: side.Revision, Assignment: id, Day: o.day}
					visible, e = s.projectAwardOffer(ctx, u, term.Person, &award)
					if e != nil {
						return e
					}
					if !visible {
						break
					}
				}
				if visible {
					item.Diffs = append(item.Diffs, f.HistoryDifference{FieldKey: "reason", Field: "业务原因", Before: o.oldReason, After: o.reason})
				}
			}
			items = append(items, item)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return
}
