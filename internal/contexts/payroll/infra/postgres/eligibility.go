package postgres

import (
	"cmp"
	"context"
	"slices"
	"strings"

	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

const regularEligibility = "REGULAR"
const baseEligibility = "BASE_ONLY"
const exceptPrefix = "EXCEPT:"

type allowanceComponent struct {
	id, name string
	mappings []p.Mapping
}

// Keep the catalog consistent across employees and shares in this transaction.
func (s *Store) allowanceComponents(ctx context.Context, u *unit) ([]allowanceComponent, error) {
	if u.allowanceCatalog != nil {
		return u.allowanceCatalog, nil
	}
	all, err := s.Feed.PayComponents(ctx, u.enterprise, "")
	if err != nil {
		return nil, err
	}
	rows, err := u.tx.Query(ctx, `SELECT DISTINCT ON(m.component_id,m.effective_date) m.component_id::text,m.item,
		z.revision IS NOT NULL,m.revision::text,m.effective_date::text,m.frequency,m.factor
		FROM payroll.mapping m LEFT JOIN payroll.mapping_deletion z USING(instance_id,revision)
		WHERE m.instance_id=$1 AND m.purpose=$2 ORDER BY m.component_id,m.effective_date,m.ordinal DESC`, s.Instance, c.AllowancePurpose)
	if err != nil {
		return nil, err
	}
	mappings := map[string][]p.Mapping{}
	var id string
	var mapping p.Mapping
	_, err = pgx.ForEachRow(rows, []any{&id, &mapping.Item, &mapping.Deleted, &mapping.Revision, &mapping.From, &mapping.Frequency, &mapping.Factor}, func() error {
		if !mapping.Deleted {
			mappings[id] = append(mappings[id], mapping)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	result := []allowanceComponent{}
	for _, component := range all {
		if component.Purpose == c.AllowancePurpose {
			result = append(result, allowanceComponent{component.ID, component.Name, mappings[component.ID]})
		}
	}
	u.allowanceCatalog = result
	return result, nil
}

func (s *Store) eligibilityChoices(ctx context.Context, u *unit) ([]p.EligibilityChoice, error) {
	all, err := s.allowanceComponents(ctx, u)
	if err != nil {
		return nil, err
	}
	choices := []p.EligibilityChoice{{ID: regularEligibility, Name: "常规工资及已核给待遇"}, {ID: baseEligibility, Name: "基本工资"}}
	for _, component := range all {
		if len(component.mappings) > 0 {
			choices = append(choices, p.EligibilityChoice{ID: exceptPrefix + component.id, Name: "常规（除" + component.name + "）", From: component.mappings[0].From})
		}
	}
	return choices, nil
}

func (s *Store) validateEligibility(ctx context.Context, u *unit, choice, day string) error {
	if choice == regularEligibility || choice == baseEligibility {
		return nil
	}
	choices, err := s.eligibilityChoices(ctx, u)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(choices, func(v p.EligibilityChoice) bool { return v.ID == choice && v.From <= day }) {
		return field("eligibility", "请选择生效日适用的项目资格组")
	}
	return nil
}

func (m memberWindow) selection() string {
	return cmp.Or(m.override, m.basis.Group.Eligibility, regularEligibility)
}

func (m memberWindow) allows(component string) bool {
	selection := m.selection()
	if selection == regularEligibility {
		return true
	}
	excluded, ok := strings.CutPrefix(selection, exceptPrefix)
	return ok && f.ValidID(excluded) && excluded != component
}

func (s *Store) elementDecisions(ctx context.Context, u *unit, members []memberWindow, inputs []c.PeriodDelivery) ([]p.ElementDecision, error) {
	all, err := s.allowanceComponents(ctx, u)
	if err != nil {
		return nil, err
	}
	names := map[string]string{regularEligibility: "常规工资及已核给待遇", baseEligibility: "基本工资"}
	// A previously selected exception still identifies its component after a mapping is removed.
	for _, comp := range all {
		names[exceptPrefix+comp.id] = "常规（除" + comp.name + "）"
	}
	var out []p.ElementDecision
	for _, comp := range all {
		var cuts []string
		for _, mapping := range comp.mappings {
			cuts = append(cuts, mapping.From)
		}
		var assigned []c.PeriodDelivery
		for _, in := range inputs {
			if in.Delivery.Purpose == c.AllowancePurpose && in.Delivery.Effective != nil && in.Delivery.Effective.Component == comp.id {
				assigned = append(assigned, in)
				cuts = append(cuts, in.Period.From, in.Period.Until)
			}
		}
		if len(comp.mappings) == 0 && len(assigned) == 0 {
			continue
		}
		for _, member := range members {
			for _, span := range member.span.Split(cuts) {
				decision := p.ElementDecision{Period: span, Membership: member.basis.Membership, Group: member.basis.Group.ID, GroupRevision: member.basis.Group.Revision,
					CalendarRevision: member.basis.Calendar.Revision, Selection: member.selection(), SelectionName: names[member.selection()], Inherited: member.override == "",
					Component: comp.id, Name: comp.name, Outcome: "UNASSIGNED"}
				if mapping := mappingAt(comp.mappings, span.From); mapping != nil {
					decision.Mapping = mapping.Revision
				}
				before := len(out)
				for _, in := range assigned {
					if !in.Period.Includes(span.From) {
						continue
					}
					v := decision
					event := in.Delivery
					v.Source, v.Delivery, v.Version = event.Source, event.ID, event.Version
					v.Award, v.Revision, v.Name = event.Effective.ID, event.Effective.Revision, event.Effective.ComponentName
					v.Outcome = "EXCLUDED"
					if member.allows(comp.id) {
						v.Outcome = "INCLUDED"
					}
					out = append(out, v)
				}
				if len(out) == before && decision.Mapping != "" {
					out = append(out, decision)
				}
			}
		}
	}
	// Resolve only receipts that actually exist for these immutable delivery versions.
	type receipt struct {
		received bool
		adoption string
	}
	receipts := map[string]receipt{}
	for i := range out {
		v := &out[i]
		if v.Delivery == "" {
			continue
		}
		r, ok := receipts[v.Delivery]
		if !ok {
			err = u.tx.QueryRow(ctx, `SELECT i.delivery_id IS NOT NULL,coalesce(a.id::text,'')
				FROM (VALUES($1::uuid,$2::uuid)) original(instance_id,delivery_id)
				LEFT JOIN payroll.inbox i USING(instance_id,delivery_id)
				LEFT JOIN payroll.adoption a ON (a.instance_id,a.source_id,a.version)=(i.instance_id,i.source_id,i.version)`,
				s.Instance, v.Delivery).Scan(&r.received, &r.adoption)
			if err != nil {
				return nil, err
			}
			receipts[v.Delivery] = r
		}
		v.Received, v.Adoption = r.received, r.adoption
	}
	return out, nil
}

// Current salary readers can see permitted amounts. Historical entitlement evidence has its own read scope.
func projectEligibility(t *p.Trial, history bool) {
	if history {
		return
	}
	t.Eligibility = nil
	t.AllowanceVersions = nil
	t.AllowanceWindows = nil
	for i := range t.Lines {
		if member := t.Lines[i].Member; member != nil && strings.HasPrefix(member.Group.Eligibility, exceptPrefix) {
			member.Group.Eligibility = ""
		}
	}
}
