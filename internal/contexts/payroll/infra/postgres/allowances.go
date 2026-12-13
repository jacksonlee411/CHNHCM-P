package postgres

import (
	"cmp"
	"context"
	"errors"
	"maps"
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

// Compare the business parts actually covered by this post's settlement. A new
// envelope can repeat the same parts when an allowance changes in a later month.
func (s *Store) sameSettlementBasis(ctx context.Context, original, current p.Settlement) (bool, error) {
	original.Trials = slices.Clone(original.Trials)
	current.Trials = slices.Clone(current.Trials)
	for i, before := range original.Trials {
		if i >= len(current.Trials) || before.Assignment != current.Trials[i].Assignment {
			return false, nil
		}
		if original.BonusOnly && current.BonusOnly && before.AssignmentSource != current.Trials[i].AssignmentSource {
			ok, err := s.sameBonusCoverage(ctx, before, current.Trials[i])
			if err != nil || !ok {
				return false, err
			}
			current.Trials[i].AssignmentSource = before.AssignmentSource
		}
		// Older writers also recorded an observed absence revision when
		// no earning used it. Normalize only the two comparison copies.
		if before.AbsenceRevision != current.Trials[i].AbsenceRevision {
			for _, trial := range []*p.Trial{&original.Trials[i], &current.Trials[i]} {
				used, err := s.trialUsesAbsence(ctx, trial)
				if err != nil || used {
					return false, err
				}
				trial.AbsenceRevision = ""
			}
		}
		original.Trials[i].Eligibility = settlementElementDecisions(before.Eligibility)
		current.Trials[i].Eligibility = settlementElementDecisions(current.Trials[i].Eligibility)
		if err := s.compareAllowanceReceipts(ctx, original.Trials[i], &current.Trials[i]); err != nil {
			return false, err
		}
	}
	return sameSettlementInputs(original, current), nil
}

// The catalog can add a disambiguating label or change its display order for a
// later plan. Compare the selected rules and dated decisions by their identities.
// These copies are never written back into a candidate or a sealed original.
func settlementElementDecisions(rows []p.ElementDecision) []p.ElementDecision {
	values := slices.Clone(rows)
	for i := range values {
		values[i].Name, values[i].SelectionName = "", ""
	}
	slices.SortStableFunc(values, func(a, b p.ElementDecision) int {
		return cmp.Or(cmp.Compare(a.Component, b.Component), cmp.Compare(a.From, b.From), cmp.Compare(a.Until, b.Until),
			cmp.Compare(a.Group, b.Group), cmp.Compare(a.Membership, b.Membership), cmp.Compare(a.Source, b.Source),
			cmp.Compare(a.Award, b.Award), cmp.Compare(a.Revision, b.Revision))
	})
	return values
}

// Only adjust the comparison copy. Confirmation keeps the actual original's
// delivery, adoption, lines and version even when a later receipt is equivalent.
func (s *Store) compareAllowanceReceipts(ctx context.Context, before p.Trial, after *p.Trial) error {
	var windows []f.Period
	for _, part := range before.Attributions {
		if part.BonusGrant == "" {
			windows = append(windows, part.Period)
		}
	}
	if len(windows) == 0 {
		windows = []f.Period{monthPeriod(before.Month)}
		if before.AllowanceWindows != nil {
			windows = *before.AllowanceWindows
		}
	}
	type versions struct {
		source            string
		original, current int64
	}
	matches := map[versions]bool{}
	equivalent := func(source string, original, current int64) (bool, error) {
		if source == "" || original <= 0 || current <= 0 {
			return false, nil
		}
		if original == current {
			return true, nil
		}
		key := versions{source, original, current}
		if same, ok := matches[key]; ok {
			return same, nil
		}
		old, err := s.Feed.AllowanceEvent(ctx, source, original)
		if err != nil {
			return false, err
		}
		latest, err := s.Feed.AllowanceEvent(ctx, source, current)
		if err != nil {
			return false, err
		}
		found := false
		for _, w := range windows {
			parts := allowancePeriods(old, before.Assignment, w)
			if !reflect.DeepEqual(parts, allowancePeriods(latest, before.Assignment, w)) {
				matches[key] = false
				return false, nil
			}
			found = found || len(parts) > 0
		}
		matches[key] = found
		return found, nil
	}
	after.AllowanceVersions = maps.Clone(after.AllowanceVersions)
	for source, original := range before.AllowanceVersions {
		current := after.AllowanceVersions[source]
		if original == current {
			continue
		}
		same, err := equivalent(source, original, current)
		if err != nil {
			return err
		}
		if same {
			after.AllowanceVersions[source] = original
		}
	}
	ordered := originalAllowanceOrder(before.Lines, after.Lines)
	if len(ordered) > 0 && ordered[0].Member != after.Lines[0].Member && ordered[0].Member != nil && ordered[0].Member.Processing != nil {
		// The trial header repeats the member of its first earning line.
		useFirstTrialMember(after, ordered[0].Member)
	}
	after.Lines = ordered
	for j, old := range before.Lines {
		if j >= len(after.Lines) || old.Allowance == nil {
			continue
		}
		now := &after.Lines[j]
		if now.Allowance == nil || old.Allowance.Source != now.Allowance.Source || old.Revision != now.Revision || old.Period != now.Period || old.Version == now.Version {
			continue
		}
		same, err := equivalent(old.Allowance.Source, old.Version, now.Version)
		if err != nil {
			return err
		}
		if same {
			now.Version, now.Delivery, now.Adoption = old.Version, old.Delivery, old.Adoption
		}
	}
	for j, old := range before.Eligibility {
		if j >= len(after.Eligibility) || old.Source == "" {
			continue
		}
		now := &after.Eligibility[j]
		if old.Source != now.Source || old.Revision != now.Revision || old.Outcome != now.Outcome || old.Period != now.Period {
			continue
		}
		if old.Version == now.Version {
			// An excluded allocation may have completed adoption since the trial.
			if old.Outcome == "EXCLUDED" && old.Delivery == now.Delivery {
				now.Received, now.Adoption = old.Received, old.Adoption
			}
			continue
		}
		same, err := equivalent(old.Source, old.Version, now.Version)
		if err != nil {
			return err
		}
		if same {
			now.Delivery, now.Version, now.Received, now.Adoption = old.Delivery, old.Version, old.Received, old.Adoption
		}
	}
	return nil
}

// Line numbers are local to a saved trial. Align a recalculation with those
// original numbers for comparison; neither trial's stored rows are reordered.
func originalAllowanceOrder(original, current []p.Line) []p.Line {
	aligned := slices.Clone(current)
	if len(original) != len(current) {
		return aligned
	}
	type identity struct {
		source, award, revision, component, group, membership string
		period                                                f.Period
	}
	key := func(line p.Line) identity {
		v := identity{source: line.Allowance.Source, award: line.Award, revision: line.Revision, component: line.Component, period: line.Period}
		if line.Member != nil {
			v.group, v.membership = line.Member.Group.ID, line.Member.Membership
		}
		return v
	}
	available := make(map[identity][]p.Line)
	var other []p.Line
	for _, line := range current {
		if line.Allowance == nil {
			other = append(other, line)
		} else {
			id := key(line)
			available[id] = append(available[id], line)
		}
	}
	for i, line := range original {
		if line.Allowance == nil {
			if len(other) == 0 {
				return slices.Clone(current)
			}
			aligned[i], other = other[0], other[1:]
			continue
		}
		id := key(line)
		matches := available[id]
		if len(matches) == 0 {
			return slices.Clone(current)
		}
		aligned[i], available[id] = matches[0], matches[1:]
	}
	return aligned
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

// A current publication can retain a decision made before its latest change.
// Only history readers can inspect that earlier decision and its adoption.
func canShowAllowanceDecision(history bool, revision, original string) bool {
	return history || revision == original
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
				if part.Assignment != id || !canShowAllowanceDecision(history, part.Quote.Revision, event.Original.Revision) {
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
