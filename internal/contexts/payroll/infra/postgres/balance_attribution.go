package postgres

import (
	"context"
	"slices"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

type openingShare struct {
	assignment, source string
	p.AttributionSegment
}

type openingScope []openingShare

func (v openingScope) assignments() []string {
	var ids []string
	for _, part := range v {
		ids = append(ids, part.assignment)
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// Use the unfiltered assignment census, including active posts with no
// monetary line. A single group can span more than one membership revision.
func (s *Store) currentOpeningScope(ctx context.Context, u *unit, person, payer, month, action string) (openingScope, error) {
	if !f.ValidID(person) || !f.ValidID(payer) || !f.ValidDate(month+"-01") || s.BalancePosts == nil {
		return nil, missing()
	}
	span := monthPeriod(month)
	posts, e := s.BalancePosts.StatutoryPeriods(ctx, person, span)
	if e != nil {
		return nil, rightsFailure(e)
	}
	scope, e := s.openingShares(ctx, u, person, payer, span, posts)
	if e != nil {
		return nil, e
	}
	return scope, scope.permit(ctx, u, action)
}

func (s *Store) openingShares(ctx context.Context, u *unit, person, payer string, span f.Period, posts []st.StatutoryPeriod) (openingScope, error) {
	var scope openingScope
	for _, post := range posts {
		if post.Person != person || !post.Period.Valid() || post.From < span.From || post.Until == "" || post.Until > span.Until || !f.ValidID(post.Assignment) || post.Source == "" {
			return nil, missing()
		}
		active, e := s.activeWindows(ctx, u, post.Assignment, post.Period)
		if e != nil {
			// The balance prefix can introduce a prior-month assignment
			// that was absent from every current payroll source.
			if s.forecastAbsence(e) {
				return nil, missing()
			}
			return nil, e
		}
		if len(active) != 1 || active[0] != post.Period {
			return nil, missing()
		}
		for _, window := range active {
			parts, e := s.allocationWindows(ctx, u, post.Assignment, window)
			if e != nil {
				return nil, e
			}
			// An employer does not identify a payroll payer. Only retain
			// shares on days that actually involve the requested payer.
			for _, part := range parts {
				if !slices.ContainsFunc(parts, func(other memberWindow) bool {
					return other.basis.Group.Employer == payer && other.span.Overlaps(part.span)
				}) {
					continue
				}
				v := memberSegment(part.span, &part.basis)
				if !f.ValidID(v.Membership) || !f.ValidID(v.GroupRevision) || !f.ValidID(v.DefinitionRevision) {
					return nil, missing()
				}
				scope = append(scope, openingShare{post.Assignment, post.Source, v})
			}
		}
	}
	return scope, nil
}

func (v openingScope) permit(ctx context.Context, u *unit, action string) error {
	ok, err := v.allowed(ctx, u, action)
	if err != nil {
		return err
	}
	if !ok {
		return missing()
	}
	return nil
}

func (v openingScope) allowed(ctx context.Context, u *unit, action string) (bool, error) {
	if len(v) == 0 {
		return false, nil
	}
	facts := map[string][]a.PayrollAttribution{}
	for _, part := range v {
		facts[part.assignment] = append(facts[part.assignment], a.PayrollAttribution{Payer: part.Payer, Definition: part.Definition, Group: part.Group})
	}
	ids := v.assignments()
	// Establish wage access on every post before testing the narrower
	// accumulator duty. Its absence must not hide a later wage-read error.
	for _, act := range balanceActions(action) {
		for _, id := range ids {
			ok, e := u.permitsAttributions(ctx, act, id, facts[id])
			if e != nil || !ok {
				return false, e
			}
		}
	}
	return true, nil
}

func (s *Store) storeOpeningScope(ctx context.Context, u *unit, batch string, v openingScope) error {
	for _, part := range v {
		_, e := u.tx.Exec(ctx, `INSERT INTO payroll.balance_attribution(instance_id,batch_id,assignment_id,assignment_source,period,payer_id,definition_id,definition_revision,group_id,group_revision,membership_revision,percent)
 VALUES($1,$2,$3,$4,daterange($5::date,$6::date,'[)'),$7,$8,$9,$10,$11,$12,$13::text::numeric)`,
			s.Instance, batch, part.assignment, part.source, part.From, part.Until, part.Payer, part.Definition, part.DefinitionRevision, part.Group, part.GroupRevision, part.Membership, part.Percent)
		if e != nil {
			return e
		}
	}
	return nil
}

// Each correction is a signed difference. Its amount discloses the originals
// along the entire predecessor chain, including assignments no longer active.
func (s *Store) openingOriginals(ctx context.Context, u *unit, id, action string) error {
	rows, e := u.tx.Query(ctx, `WITH RECURSIVE chain AS (
 SELECT instance_id,id,person_id,payer_id,month,sequence,kind,previous FROM payroll.balance_batch WHERE instance_id=$1 AND id=$2 AND kind IN ('opening','correct')
 UNION ALL SELECT b.instance_id,b.id,b.person_id,b.payer_id,b.month,b.sequence,b.kind,b.previous FROM chain c JOIN payroll.balance_batch b
 ON (b.instance_id,b.id,b.person_id,b.payer_id,b.month)=(c.instance_id,c.previous,c.person_id,c.payer_id,c.month)
 WHERE b.sequence<c.sequence AND b.kind IN ('opening','correct'))
 SELECT c.kind,coalesce(v.assignment_id::text,''),coalesce(v.payer_id::text,''),coalesce(v.definition_id::text,''),coalesce(v.group_id::text,'')
 FROM chain c LEFT JOIN payroll.balance_attribution v ON (c.instance_id,c.id)=(v.instance_id,v.batch_id) ORDER BY c.sequence`, s.Instance, id)
	if e != nil {
		return e
	}
	var scope openingScope
	var v openingShare
	var kind string
	_, e = pgx.ForEachRow(rows, []any{&kind, &v.assignment, &v.Payer, &v.Definition, &v.Group}, func() error {
		if v.assignment == "" || len(scope) == 0 && kind != "opening" {
			return missing()
		}
		scope = append(scope, v)
		return nil
	})
	if e != nil {
		return e
	}
	return scope.permit(ctx, u, action)
}
