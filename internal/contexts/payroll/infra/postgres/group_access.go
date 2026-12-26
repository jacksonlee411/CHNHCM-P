package postgres

import (
	"cmp"
	"context"
	"slices"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type rosterChoiceKey struct{ payer, group string }

// Load possible directed assignments once for all groups without a readable
// group duty. A candidate row does not itself grant any access to a group.
func (s *Store) directedRosterChoices(ctx context.Context, u *unit, month string, needed map[rosterChoiceKey]bool) (map[rosterChoiceKey]bool, error) {
	span := monthPeriod(month)
	rows, e := u.tx.Query(ctx, groupTerms+` SELECT coalesce(employer_id::text,''),coalesce(group_id::text,''),assignment_id::text,lower(active)::text,upper(active)::text,complete
 FROM portions ORDER BY assignment_id,lower(active),position1`, s.Instance, span.From, span.Until)
	if e != nil {
		return nil, e
	}
	type entry struct {
		key  rosterChoiceKey
		id   string
		part f.Period
	}
	found, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) (v entry, err error) {
		var complete bool
		err = r.Scan(&v.key.payer, &v.key.group, &v.id, &v.part.From, &v.part.Until, &complete)
		if err == nil && !complete {
			err = missing()
		}
		return
	})
	if e != nil {
		return nil, e
	}
	reader, ok := u.guard.(a.GroupCandidateReader)
	if !ok {
		return nil, missing()
	}
	out := map[rosterChoiceKey]bool{}
	var groups [][]entry
	for len(found) > 0 {
		chunk := 1
		for chunk < len(found) && found[chunk].id == found[0].id {
			chunk++
		}
		pieces := found[:chunk]
		found = found[chunk:]
		groups = append(groups, pieces)
	}
	err := reader.ReadGroupCandidates(ctx, len(groups), func(inner context.Context, g a.Guard, index int) (bool, error) {
		pieces := groups[index]
		if !slices.ContainsFunc(pieces, func(v entry) bool { return needed[v.key] && !out[v.key] }) {
			return false, nil
		}
		id := pieces[0].id
		// Exclude a denied candidate without retaining its locks or uses.
		accepted := false
		trial := *u
		trial.guard = g
		var err error
		trial.tx, err = dbtx.Require(inner)
		if err != nil {
			return false, err
		}
		allowed, err := trial.permits(inner, "read", id, "")
		if err != nil || !allowed {
			return false, err
		}
		term, err := s.Assignments.PayAssignment(inner, u.enterprise, u.subject, id, u.today, u.today, false)
		if err == st.PayAssignmentDenied {
			return false, nil
		}
		if err != nil {
			return false, rightsFailure(err)
		}
		if term.Cancelled {
			return false, nil
		}
		for _, v := range pieces {
			if needed[v.key] && !out[v.key] && v.part.Overlaps(f.Period{From: term.From, Until: term.Until}) {
				out[v.key] = true
				accepted = true
			}
		}
		return accepted, nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) rosterChoices(ctx context.Context, u *unit, month string) ([]p.RunGroup, error) {
	span := monthPeriod(month)
	dirs, err := s.attributionDirectory(ctx, span.From, span.Until, "", false)
	if err != nil {
		return nil, err
	}
	visible := map[rosterChoiceKey]p.RunGroup{}
	denied := map[rosterChoiceKey]bool{}
	choice := func(d a.PayrollChoice) p.RunGroup {
		return p.RunGroup{Payer: d.Payer.ID, PayerName: d.Payer.Name, Group: d.Group.ID, GroupName: d.Group.Name}
	}
	for _, d := range dirs {
		k := rosterChoiceKey{d.Payer.ID, d.Group.ID}
		if _, ok := visible[k]; ok {
			continue
		}
		allowed, e := u.permitsAttributions(ctx, "read", "", []a.PayrollAttribution{{Payer: d.Payer.ID, Group: d.Group.ID, Definition: d.Definition.ID}})
		if e != nil {
			return nil, e
		}
		if allowed {
			visible[k] = choice(d)
			delete(denied, k)
		} else {
			denied[k] = true
		}
	}
	if len(denied) > 0 {
		directed, e := s.directedRosterChoices(ctx, u, month, denied)
		if e != nil {
			return nil, e
		}
		for _, d := range dirs {
			k := rosterChoiceKey{d.Payer.ID, d.Group.ID}
			if directed[k] {
				visible[k] = choice(d)
				delete(directed, k)
			}
		}
	}
	var groups []p.RunGroup
	for _, d := range dirs {
		key := rosterChoiceKey{d.Payer.ID, d.Group.ID}
		if row, ok := visible[key]; ok {
			groups = append(groups, row)
			delete(visible, key)
		}
	}
	return groups, nil
}

func (s *Store) rosterAccess(u *unit, raw groupPopulation, checkRun bool) (members []p.RosterPerson, canRun bool, err error) {
	reader, ok := u.guard.(a.GroupCandidateReader)
	if !ok {
		return nil, false, missing()
	}
	canRun = checkRun && u.access.Run && len(raw.members) > 0
	err = reader.ReadGroupCandidates(raw.ctx, len(raw.members), func(inner context.Context, g a.Guard, index int) (bool, error) {
		who := raw.members[index]
		run := canRun
		canRun = false
		tx, e := dbtx.Require(inner)
		if e != nil {
			return false, e
		}
		trial := *u
		trial.guard, trial.tx = g, tx
		checked := map[string]bool{}
		for _, part := range who.Segments {
			if checked[part.Assignment] {
				continue
			}
			checked[part.Assignment] = true
			term, e := s.Assignments.PayAssignment(inner, u.enterprise, u.subject, part.Assignment, u.today, u.today, false)
			if e == st.PayAssignmentDenied {
				return false, nil
			}
			if e != nil {
				return false, rightsFailure(e)
			}
			if term.Person != who.Person || term.Assignment != part.Assignment {
				return false, missing()
			}
			// An incomplete census never reaches task authorization. The terms
			// are only for this transaction's whole-roster salary check.
			raw.terms[part.Assignment] = term
			var facts []a.PayrollAttribution
			for _, other := range who.Segments {
				if other.Assignment == part.Assignment {
					facts = append(facts, a.PayrollAttribution{Payer: other.Payer, Definition: other.Definition, Group: other.Group})
				}
			}
			allowed, e := trial.rosterPermit(inner, "read", part.Assignment, facts)
			if e != nil || !allowed {
				return false, e
			}
			if run {
				run, e = trial.rosterPermit(inner, "run", part.Assignment, facts)
				if e != nil {
					return false, e
				}
			}
		}
		if len(checked) == 0 {
			return false, nil
		}
		members = append(members, who)
		canRun = run
		return true, nil
	})
	if err != nil {
		return nil, false, err
	}
	return members, canRun, nil
}

func (u *unit) rosterPermit(ctx context.Context, action, id string, facts []a.PayrollAttribution) (bool, error) {
	// A complete dated attribution may also satisfy directed and enterprise grants.
	if slices.ContainsFunc(facts, func(f a.PayrollAttribution) bool { return f.Group == "" || f.Payer == "" || f.Definition == "" }) {
		return u.permits(ctx, action, id, "")
	}
	return u.permitsAttributions(ctx, action, id, facts)
}

func (s *Store) rosterPage(ctx context.Context, u *unit, v *p.GroupRoster, visible []p.RosterPerson) error {
	ids := make([]string, 0, len(visible))
	jobs := map[string]bool{}
	for _, row := range visible {
		ids = append(ids, row.Person)
		for _, seg := range row.Segments {
			jobs[seg.Assignment] = true
		}
	}
	v.Assignments = len(jobs)
	v.Visible = len(ids)
	for _, change := range v.Changes {
		if change.After == nil {
			ids = append(ids, change.Before.Person)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	names, _, err := s.People(ctx, u.cred, ids, "")
	if err != nil && !hidden(err) {
		return err
	}
	if err == nil {
		type identity struct{ name, number string }
		index := map[string]identity{}
		for _, name := range names {
			index[name.ID] = identity{name.Name, name.Number}
		}
		enrich := func(m *p.RosterPerson) {
			if m != nil {
				m.Name = index[m.Person].name
				m.Number = index[m.Person].number
			}
		}
		for i := range visible {
			enrich(&visible[i])
		}
		for _, c := range v.Changes {
			enrich(c.Before)
			enrich(c.After)
		}
	}
	if len(visible) == 0 {
		return nil
	}
	slices.SortFunc(visible, func(l, r p.RosterPerson) int {
		return cmp.Or(cmp.Compare(l.Number, r.Number), cmp.Compare(l.Person, r.Person))
	})
	start := min((v.Page-1)*20, len(visible))
	v.Members = visible[start:min(start+20, len(visible))]
	return nil
}
