package postgres

import (
	"context"
	"slices"

	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// Older mapping writes could mark a trial for another purpose or a later
// plan. Recheck only complete originals, using the same dated mappings
// that payroll uses to calculate them. This read never updates the original.
func (s *Store) recheckMappingMarker(ctx context.Context, u *unit, t *p.Trial) (bool, error) {
	if len(t.Attributions) == 0 {
		return false, nil
	}
	separateBonus := slices.ContainsFunc(t.Attributions, func(a p.AttributionSegment) bool { return a.BonusGrant != "" })
	var possible bool
	err := u.tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT FROM payroll.trial t JOIN payroll.setup_receipt r ON r.instance_id=t.instance_id
		  AND r.operation='mapping' AND r.recorded_at>=t.recorded_at WHERE t.instance_id=$1 AND t.id=$2
		  AND ($4 OR EXISTS (SELECT FROM payroll.mapping m JOIN payroll.trial_earning_line l
		    ON l.instance_id=m.instance_id AND l.component_id=m.component_id
		    WHERE m.instance_id=r.instance_id AND m.revision=r.revision AND l.trial_id=t.id
		      AND (($5 AND NOT l.bonus_present) OR m.purpose<>CASE WHEN l.bonus_present THEN 'ONE_TIME_BONUS' WHEN l.allowance_present THEN 'RECURRING_ALLOWANCE' ELSE 'BASE_PAY' END)))
	) AND NOT EXISTS (
		SELECT FROM payroll.trial_attribution_segment a WHERE a.instance_id=$1 AND a.trial_id=$2
		  AND (NOT $5 OR a.bonus_grant_id IS NOT NULL)
		  AND NOT EXISTS (SELECT FROM payroll.membership_period m WHERE m.instance_id=a.instance_id
		    AND m.assignment_id=$3 AND m.purpose='REGULAR' AND m.revision=a.membership_revision
		    AND m.period @> daterange(a."from",a.until,'[)'))
	)`, s.Instance, t.ID, t.Assignment, t.Eligibility != nil, separateBonus).Scan(&possible)
	if err != nil || !possible {
		return false, err
	}
	type use struct{ component, purpose string }
	records := map[use][]p.Mapping{}
	same := func(component, purpose, revision string, span f.Period) (bool, error) {
		key := use{component, purpose}
		ms, ok := records[key]
		if !ok {
			ms, err = s.mappingRecords(ctx, u, component, purpose, false)
			if err != nil {
				return false, err
			}
			records[key] = ms
		}
		var first string
		if m := mappingAt(ms, span.From); m != nil {
			first = m.Revision
		}
		return first == revision && !slices.ContainsFunc(ms, func(m p.Mapping) bool {
			return span.From < m.From && span.Includes(m.From) && m.Revision != revision
		}), nil
	}
	for _, line := range t.Lines {
		// The prior regular wages and their attributions were already sealed.
		// Only the grant's own earning line is valued in a separate bonus run.
		if separateBonus && line.Bonus == nil {
			continue
		}
		purpose := c.BasePayPurpose
		if line.Bonus != nil {
			purpose = "ONE_TIME_BONUS"
		} else if line.Allowance != nil {
			purpose = c.AllowancePurpose
		}
		if ok, err := same(line.Component, purpose, line.Mapping.Revision, line.Period); !ok || err != nil {
			return false, err
		}
	}
	if separateBonus {
		return true, nil
	}
	for _, item := range t.Eligibility {
		if ok, err := same(item.Component, c.AllowancePurpose, item.Mapping, item.Period); !ok || err != nil {
			return false, err
		}
	}
	return true, nil
}
