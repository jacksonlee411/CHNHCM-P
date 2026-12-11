package postgres

import (
	"cmp"
	"context"
	"maps"
	"slices"

	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

type allowanceComponent struct {
	records   []c.AllowanceComponentPeriod
	available []f.Period
	mappings  []p.Mapping
}

type allowanceCatalog struct {
	components map[string]*allowanceComponent
	byName     map[string][]c.AllowanceComponentPeriod
}

func (a *allowanceCatalog) component(id string) *allowanceComponent {
	if a.components[id] == nil {
		a.components[id] = &allowanceComponent{}
	}
	return a.components[id]
}

// Payroll owns the mappings. M09 supplies the plan items applicable to the
// requested business dates, including their original stable IDs.
func (s *Store) allowanceComponents(ctx context.Context, u *unit, span f.Period) (*allowanceCatalog, error) {
	if cached := u.allowanceCatalogs[span]; cached != nil {
		return cached, nil
	}
	records, err := s.Feed.AllowanceComponentPeriods(ctx, u.enterprise, "", span)
	if err != nil {
		return nil, err
	}
	catalog := &allowanceCatalog{components: map[string]*allowanceComponent{}, byName: map[string][]c.AllowanceComponentPeriod{}}
	for _, r := range records {
		item := catalog.component(r.ID)
		item.records = append(item.records, r)
		// A new plan revision with the same recurring item does not interrupt
		// its availability, even when the plan edits a name or another item.
		if n := len(item.available); n > 0 && item.available[n-1].Until == r.From {
			item.available[n-1].Until = r.Until
		} else {
			item.available = append(item.available, r.Period)
		}
		catalog.byName[r.Name] = append(catalog.byName[r.Name], r)
	}
	rows, err := u.tx.Query(ctx, `SELECT DISTINCT ON(m.component_id,m.effective_date) m.component_id::text,m.item,
		z.revision IS NOT NULL,m.revision::text,m.effective_date::text,m.frequency,m.factor
		FROM payroll.mapping m LEFT JOIN payroll.mapping_deletion z USING(instance_id,revision)
		WHERE m.instance_id=$1 AND m.purpose=$2 AND ($3='' OR m.effective_date<nullif($3,'')::date)
		ORDER BY m.component_id,m.effective_date,m.ordinal DESC`, s.Instance, c.AllowancePurpose, span.Until)
	if err != nil {
		return nil, err
	}
	var id string
	var mapping p.Mapping
	_, err = pgx.ForEachRow(rows, []any{&id, &mapping.Item, &mapping.Deleted, &mapping.Revision, &mapping.From, &mapping.Frequency, &mapping.Factor}, func() error {
		if !mapping.Deleted {
			item := catalog.component(id)
			item.mappings = append(item.mappings, mapping)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if u.allowanceCatalogs == nil {
		u.allowanceCatalogs = map[f.Period]*allowanceCatalog{}
	}
	u.allowanceCatalogs[span] = catalog
	return catalog, nil
}

func (a *allowanceCatalog) label(id, day, originalName string) string {
	if item := a.components[id]; item != nil {
		for _, r := range item.records {
			if !r.Includes(day) {
				continue
			}
			name := cmp.Or(originalName, r.Name)
			for _, other := range a.byName[name] {
				if other.ID != id && other.Includes(day) {
					return name + " · " + r.PlanCode + "/" + r.Code
				}
			}
			return name
		}
	}
	return originalName
}

func (s *Store) eligibilityChoices(ctx context.Context, u *unit) ([]p.EligibilityChoice, error) {
	catalog, err := s.allowanceComponents(ctx, u, f.Period{})
	if err != nil {
		return nil, err
	}
	choices := []p.EligibilityChoice{{ID: regularEligibility, Name: "常规工资及已核给待遇"}, {ID: baseEligibility, Name: "基本工资"}}
	for _, id := range slices.Sorted(maps.Keys(catalog.components)) {
		item := catalog.components[id]
		if len(item.mappings) == 0 {
			continue
		}
		for _, record := range item.records {
			span := record.Period
			span.From = max(span.From, item.mappings[0].From)
			if span.Until != "" && span.From >= span.Until {
				continue
			}
			var cuts []string
			for _, peer := range catalog.byName[record.Name] {
				if peer.ID != id && peer.Overlaps(span) {
					cuts = append(cuts, peer.From, peer.Until)
				}
			}
			for _, w := range span.Split(cuts) {
				choice := p.EligibilityChoice{ID: exceptPrefix + id, Name: "常规（除" + catalog.label(id, w.From, "") + "）", From: w.From, Until: w.Until}
				last := &choices[len(choices)-1]
				if last.ID == choice.ID && last.Name == choice.Name && last.Until == choice.From {
					last.Until = choice.Until
				} else {
					choices = append(choices, choice)
				}
			}
		}
	}
	return choices, nil
}

type qualificationWindow struct {
	f.Period
	mapping  *p.Mapping
	assigned bool
}

// An award already issued by M09 retains its own period. An unassigned
// item requires both an applicable recurring plan item and a payroll mapping.
func (item *allowanceComponent) qualificationWindows(span f.Period, allocations []f.Period) []qualificationWindow {
	var cuts []string
	for _, mapping := range item.mappings {
		cuts = append(cuts, mapping.From)
	}
	for _, grant := range allocations {
		cuts = append(cuts, grant.From, grant.Until)
	}
	var windows []qualificationWindow
	for _, w := range span.Split(cuts) {
		mapping := mappingAt(item.mappings, w.From)
		if slices.ContainsFunc(allocations, func(a f.Period) bool { return a.Includes(w.From) }) {
			windows = append(windows, qualificationWindow{Period: w, mapping: mapping, assigned: true})
			continue
		}
		if mapping == nil {
			continue
		}
		for _, active := range item.available {
			if active.Overlaps(w) {
				covered := f.Period{From: max(w.From, active.From), Until: w.Until}
				if active.Until != "" && (covered.Until == "" || active.Until < covered.Until) {
					covered.Until = active.Until
				}
				windows = append(windows, qualificationWindow{Period: covered, mapping: mapping})
			}
		}
	}
	return windows
}

// M09 can change an unallocated plan item without publishing a personal
// delivery. Recheck its dated coverage on the trial's original pay shares.
func (s *Store) unassignedEligibilityChanged(ctx context.Context, u *unit, v *p.Trial) (bool, error) {
	if v.Eligibility == nil || len(v.Attributions) == 0 || slices.ContainsFunc(v.Attributions, func(a p.AttributionSegment) bool { return a.BonusGrant != "" }) {
		return false, nil
	}
	catalog, err := s.allowanceComponents(ctx, u, monthPeriod(v.Month))
	if err != nil {
		return false, err
	}
	type itemShare struct{ component, membership, group string }
	type basis struct {
		itemShare
		period  f.Period
		mapping string
	}
	original := map[basis]int{}
	assigned := map[itemShare][]f.Period{}
	for _, decision := range v.Eligibility {
		key := itemShare{decision.Component, decision.Membership, decision.Group}
		if decision.Outcome == "UNASSIGNED" {
			original[basis{key, decision.Period, decision.Mapping}]++
		} else {
			assigned[key] = append(assigned[key], decision.Period)
		}
	}
	current := map[basis]int{}
	for _, part := range v.Attributions {
		for id, item := range catalog.components {
			if len(item.available) == 0 || len(item.mappings) == 0 {
				continue
			}
			key := itemShare{id, part.Membership, part.Group}
			for _, w := range item.qualificationWindows(part.Period, assigned[key]) {
				if !w.assigned {
					current[basis{key, w.Period, w.mapping.Revision}]++
				}
			}
		}
	}
	return !maps.Equal(original, current), nil
}
