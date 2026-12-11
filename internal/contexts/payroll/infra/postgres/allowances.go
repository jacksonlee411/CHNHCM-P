package postgres

import (
	"context"
	"errors"
	"reflect"
	"slices"

	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

const attendanceRequired = "待补 M07 已确认出勤数量"

func allowancePeriods(event c.Delivery, id string, span f.Period) []c.AllowancePart {
	var out []c.AllowancePart
	for _, part := range event.Parts {
		if part.Assignment != id || !part.Overlaps(span) {
			continue
		}
		part.From = max(part.From, span.From)
		if part.Until == "" || span.Until != "" && span.Until < part.Until {
			part.Until = span.Until
		}
		out = append(out, part)
	}
	return out
}

func (s *Store) overlapDuring(ctx context.Context, stream, id string, windows []f.Period) (bool, error) {
	for _, w := range windows {
		overlaps, e := s.Feed.AllowanceOverlap(ctx, stream, id, w)
		if e != nil || overlaps {
			return overlaps, e
		}
	}
	return false, nil
}

// A later allowance publication carries every effective period of the stream.
// For a nonpaying item, compare the part for this post and these days before
// treating a different envelope as a change to an existing settlement.
func (s *Store) sameSettlementBasis(ctx context.Context, original, current p.Settlement) (bool, error) {
	current.Trials = slices.Clone(current.Trials)
	events := map[string]c.Delivery{}
	eventFor := func(d p.ElementDecision) (c.Delivery, error) {
		if event, ok := events[d.Delivery]; ok {
			return event, nil
		}
		event, err := s.Feed.AllowanceEvent(ctx, d.Source, d.Version)
		if err == nil {
			events[d.Delivery] = event
		}
		return event, err
	}
	for i, before := range original.Trials {
		if i >= len(current.Trials) || before.Assignment != current.Trials[i].Assignment {
			return false, nil
		}
		after := &current.Trials[i]
		if before.Eligibility == nil || after.Eligibility == nil || len(before.Eligibility) != len(after.Eligibility) {
			continue
		}
		after.Eligibility = slices.Clone(after.Eligibility)
		for j, old := range before.Eligibility {
			now := &after.Eligibility[j]
			if old.Outcome != "EXCLUDED" || now.Outcome != "EXCLUDED" || old.Source != now.Source ||
				old.Revision != now.Revision || old.Period != now.Period || old.Version == now.Version {
				continue
			}
			first, err := eventFor(old)
			if err != nil {
				return false, err
			}
			latest, err := eventFor(*now)
			if err != nil {
				return false, err
			}
			parts := allowancePeriods(first, before.Assignment, old.Period)
			if len(parts) > 0 && reflect.DeepEqual(parts, allowancePeriods(latest, after.Assignment, now.Period)) {
				now.Delivery, now.Version, now.Received, now.Adoption = old.Delivery, old.Version, old.Received, old.Adoption
			}
		}
	}
	return sameSettlementInputs(original, current), nil
}

func (s *Store) allowanceStatus(ctx context.Context, u *unit, id string, v *p.Trial) error {
	streams, e := s.Feed.AllowanceStreams(ctx, id)
	if e != nil {
		return e
	}
	defaultWindows := []f.Period{monthPeriod(v.Month)}
	if v.AllowanceWindows != nil {
		defaultWindows = *v.AllowanceWindows
	}
	// An excluded assignment still supplied the original reason for omitting
	// the item. Its delivery version is in the decision, outside the pay watermark.
	evidence := make(map[string]int64)
	for _, decision := range v.Eligibility {
		if decision.Source != "" {
			evidence[decision.Source] = decision.Version
		}
	}
	var members []memberWindow
	if len(streams) > 0 && v.Eligibility != nil {
		// Frozen attributions cover the full active period, including days before
		// the first mapping or allocation of a subsequently added component.
		rows, err := u.tx.Query(ctx, `SELECT a."from"::text,a.until::text,coalesce(m.eligibility,g.eligibility,'REGULAR')
			FROM payroll.trial_attribution_segment a JOIN payroll.membership_share m
			ON (m.instance_id,m.revision,m.group_id)=(a.instance_id,a.membership_revision,a.group_id)
			JOIN payroll.group_original g ON (g.instance_id,g.revision)=(a.instance_id,a.group_revision)
			WHERE a.instance_id=$1 AND a.trial_id=$2 AND a.bonus_grant_id IS NULL ORDER BY a.position1`, s.Instance, v.ID)
		if err != nil {
			return err
		}
		members, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (memberWindow, error) {
			var m memberWindow
			err := row.Scan(&m.span.From, &m.span.Until, &m.override)
			return m, err
		})
		if err != nil {
			return err
		}
	}
	for _, stream := range streams {
		head, e := s.Feed.AllowanceHead(ctx, stream)
		if e != nil {
			return e
		}
		current, e := s.Feed.AllowanceEvent(ctx, stream, head)
		if e != nil {
			return e
		}
		paidWindows, evidenceWindows := defaultWindows, defaultWindows
		if len(members) > 0 {
			paidWindows, evidenceWindows = nil, nil
			for _, m := range members {
				evidenceWindows = append(evidenceWindows, m.span)
				if m.allows(current.Original.Component) {
					paidWindows = append(paidWindows, m.span)
				}
			}
		}
		used := v.AllowanceVersions[stream]
		if used > 0 {
			overlap, e := s.overlapDuring(ctx, stream, id, paidWindows)
			if e != nil {
				return e
			}
			if overlap {
				v.Status = "STALE"
				return nil
			}
		}
		if version, ok := evidence[stream]; ok {
			used = version
		}
		if used == head {
			continue
		}
		var old c.Delivery
		if used > 0 {
			old, e = s.Feed.AllowanceEvent(ctx, stream, used)
			if e != nil {
				return e
			}
		}
		for _, span := range evidenceWindows {
			if !reflect.DeepEqual(allowancePeriods(old, id, span), allowancePeriods(current, id, span)) {
				v.Status = "STALE"
				return nil
			}
		}
	}
	return nil
}

// Only return sources paid through this assignment. A joint stream may carry
// other months paid through a second assignment; never project those parts here.
func (s *Store) allowanceState(ctx context.Context, u *unit, id string, history bool) ([]p.Source, error) {
	streams, e := s.Feed.AllowanceStreams(ctx, id)
	if e != nil {
		return nil, e
	}
	var out []p.Source
	for _, stream := range streams {
		head, e := s.Feed.AllowanceHead(ctx, stream)
		if e != nil {
			return nil, e
		}
		_, adopted, e := s.progress(ctx, u, stream)
		if e != nil {
			return nil, e
		}
		for version := head; version > 0; version-- {
			if !history && version != head {
				break
			}
			event, e := s.Feed.AllowanceEvent(ctx, stream, version)
			if e != nil {
				return nil, e
			}
			for _, part := range event.Parts {
				if part.Assignment != id {
					continue
				}
				projected := event
				projected.Effective = &part.Quote
				src, e := s.periodSource(ctx, u, projected, part.Period, false)
				if e != nil {
					return nil, e
				}
				src.Stream, src.Name, src.State = stream, part.Quote.ComponentName, "未接收"
				var issue string
				e = u.tx.QueryRow(ctx, `SELECT i.issue,coalesce(a.id::text,'') FROM payroll.inbox i LEFT JOIN payroll.adoption a USING(instance_id,source_id,version) WHERE i.instance_id=$1 AND i.source_id=$2 AND i.version=$3`, s.Instance, stream, version).Scan(&issue, &src.Adoption)
				if e == nil {
					src.State = "已收到"
					if issue != "" {
						src.Issue = "本待遇采用依据待补"
					}
					if src.Adoption != "" {
						src.State = "已采用"
					} else if version > adopted+1 {
						src.Issue = "等待采用前序版本"
					}
				} else if !errors.Is(e, pgx.ErrNoRows) {
					return nil, e
				}
				if part.Issue != "" {
					src.Issue = part.Issue

				}
				out = append(out, src)
			}
		}
	}
	return out, nil
}
