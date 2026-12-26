package postgres

import (
	"context"
	"errors"
	"time"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

// Match proposed regular payments from completed tasks. A formal payment
// or a later adjustment must never stand in for an absent proposal.
type comparableMonth struct {
	members  map[string]p.RosterPerson
	complete bool
}

func (s *Store) comparableMonth(ctx context.Context, u *unit, scope p.GroupRunScope, month, detail string) (out comparableMonth, err error) {
	versions, e := s.rosterVersions(ctx, u, scope)
	if e != nil {
		return out, e
	}
	head := headVersion(versions)
	if head.Revision == "" || head.Archived {
		return out, nil
	}
	original, e := s.checkOriginal(ctx, u, scope, month, head)
	if e != nil {
		return out, e
	}
	if len(original.visible) == 0 {
		return out, nil
	}
	task, e := s.taskHead(ctx, u, head.Revision)
	if e != nil {
		return out, e
	}
	if task.State != "DONE" {
		return out, nil
	}
	ledger := p.GroupRoster{GroupRunScope: scope, Month: month, Revision: head.Revision, Members: original.visible}
	if e = s.groupOutcomes(original.raw.ctx, u, &ledger, detail, false, original.raw); e != nil {
		return out, e
	}
	out.complete = original.complete()
	out.members = map[string]p.RosterPerson{}
	for _, m := range ledger.Members {
		if m.Outcome == nil {
			return out, missing()
		}
		if m.Outcome.State == "CALCULATED" && m.Outcome.Amounts == nil {
			out.complete = false
			continue
		}
		out.members[m.Person] = m
	}
	return out, nil
}

func groupVariances(old, now comparableMonth, threshold int64) map[string]p.GroupVariance {
	rows := map[string]p.GroupVariance{}
	both := old.complete && now.complete
	for id, current := range now.members {
		previous, present := old.members[id]
		entry := p.GroupVariance{Current: current.Outcome}
		switch {
		case !present:
			if !both {
				continue
			}
			entry.Kind = "ADDED"
		case current.Outcome.State == "INCOMPLETE" || previous.Outcome.State == "INCOMPLETE":
			entry.Kind = "INCOMPLETE"
		default:
			delta := current.Outcome.Amounts.Net - previous.Outcome.Amounts.Net
			if delta < threshold && delta > -threshold {
				continue
			}
			entry.Kind, entry.Net = "DIFFERENCE", &delta
		}
		if present {
			entry.Previous = previous.Outcome
		}
		rows[id] = entry
	}
	if both {
		for id, m := range old.members {
			if _, present := now.members[id]; !present {
				rows[id] = p.GroupVariance{Kind: "REMOVED", Previous: m.Outcome}
			}
		}
	}
	return rows
}

func (s *Store) groupVariance(ctx context.Context, u *unit, q p.GroupRunQuery, out *p.GroupRoster) error {
	threshold, e := f.CNYCents(q.Threshold)
	if e != nil {
		return invalid("请填写非负的实发差额，最多两位小数")
	}
	at, e := time.Parse("2006-01", out.Month)
	if e != nil {
		return missing()
	}
	previous := at.AddDate(0, -1, 0).Format("2006-01")
	out.PreviousMonth = previous
	before := q.GroupRunScope
	e = u.tx.QueryRow(ctx, "SELECT id::text FROM payroll.pay_period WHERE instance_id=$1 AND month=$2", s.Instance, previous+"-01").Scan(&before.Period)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	// Serialize with replacements in both periods, always earlier first.
	for _, key := range []p.GroupRunScope{before, q.GroupRunScope} {
		if e = s.lockGroup(ctx, key); e != nil {
			return e
		}
	}
	left, e := s.comparableMonth(ctx, u, before, previous, q.Detail)
	if e != nil || len(left.members) == 0 {
		return e
	}
	right, e := s.comparableMonth(ctx, u, q.GroupRunScope, out.Month, q.Detail)
	if e != nil || len(right.members) == 0 {
		return e
	}
	var visible []p.RosterPerson
	for id, change := range groupVariances(left, right, threshold) {
		m, ok := right.members[id]
		if !ok {
			m = left.members[id]
		}
		m.Outcome, m.Difference = nil, nil
		if id == q.Detail && change.Previous != nil {
			change.PreviousSegments = left.members[id].Segments
		}
		m.Variance = &change
		visible = append(visible, m)
	}
	return s.rosterPage(ctx, u, out, visible)
}
