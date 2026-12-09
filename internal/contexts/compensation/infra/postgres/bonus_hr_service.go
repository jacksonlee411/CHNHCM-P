package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"github.com/jackc/pgx/v5"

	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	cfg "chnhcm.local/chnhcm/internal/contexts/configuration/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
)

type bonusServiceSource struct {
	purpose, day string
	fact         st.HRServiceFact
}
type bonusServiceSources []bonusServiceSource

func (sources *bonusServiceSources) evaluate(ctx context.Context, s *Store, scope cfg.Policy, term st.PayAssignment, day, purpose string) (cfg.Decision, error) {
	values, fact, err := s.planFactsAt(ctx, scope, term, day)
	if err != nil {
		return cfg.Decision{}, err
	}
	if fact != nil {
		*sources = append(*sources, bonusServiceSource{purpose, day, *fact})
	}
	return s.Scopes.Evaluate(scope, values), nil
}

// The preview identifies the records used on the evaluated days. An unrelated
// later change to a publication can leave all of those records unchanged.
func (sources bonusServiceSources) token() string {
	h := sha256.New()
	for _, row := range sources {
		a := row.fact
		fmt.Fprintln(h, row.purpose, row.day, a.Employment, a.Assignment, a.SourceKind, a.Record, a.Revision, a.Area, a.AreaRecord, a.AreaRevision, a.Subarea, a.ChildRecord, a.ChildRevision)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (s *Store) storeBonusRoster(ctx context.Context, u *unit, line string, version int, b c.BonusBasis, sources bonusServiceSources) error {
	_, err := u.tx.Exec(ctx, "SELECT compensation.insert_bonus_roster_basis($1,$2,$3,$4,$5)", s.Instance, line, version, u.guard.Principal().ID, b)
	if err != nil || len(sources) == 0 {
		return err
	}
	_, err = u.tx.Exec(ctx, "INSERT INTO compensation.bonus_roster_hr_service(instance_id,line_id,version,token) VALUES($1,$2,$3,$4)", s.Instance, line, version, b.ServiceBasisToken)
	if err != nil {
		return err
	}
	for _, row := range sources {
		a := row.fact
		_, err = u.tx.Exec(ctx, `INSERT INTO compensation.bonus_roster_hr_service_source
            (instance_id,line_id,version,purpose,business_day,employment_id,assignment_id,source_kind,period,publication,record_id,revision,
             area_id,area_source,area_record,area_revision,subarea_id,subarea_source,subarea_record,subarea_revision,area_name,subarea_name)
            VALUES ($1,$2,$3,$4,$5,$6,$7,$8,daterange($9::date,$10::date,'[)'),$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23)`,
			s.Instance, line, version, row.purpose, row.day, a.Employment, a.Assignment, a.SourceKind, a.From, optional(a.Until), optional(a.Publication), optional(a.Record), optional(a.Revision),
			optional(a.Area), optional(a.AreaSource), optional(a.AreaRecord), optional(a.AreaRevision), optional(a.Subarea), optional(a.ChildSource), optional(a.ChildRecord), optional(a.ChildRevision), optional(a.AreaName), optional(a.SubareaName))
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) rosterServiceSources(ctx context.Context, u *unit, line string, version int, b *c.BonusBasis, history bool) error {
	if b.ServiceBasisToken == "" {
		return nil
	}
	rows, err := u.tx.Query(ctx, `SELECT purpose,business_day::text,employment_id::text,assignment_id::text,source_kind,lower(period)::text,coalesce(upper(period)::text,''),
        coalesce(publication::text,''),coalesce(record_id::text,''),coalesce(revision::text,''),
        coalesce(area_id::text,''),coalesce(area_name,''),coalesce(area_source::text,''),coalesce(area_record::text,''),coalesce(area_revision::text,''),
        coalesce(subarea_id::text,''),coalesce(subarea_name,''),coalesce(subarea_source::text,''),coalesce(subarea_record::text,''),coalesce(subarea_revision::text,'')
        FROM compensation.bonus_roster_hr_service_source WHERE instance_id=$1 AND line_id=$2 AND version=$3
        ORDER BY CASE purpose WHEN 'qualification' THEN 0 ELSE 1 END,business_day,assignment_id`, s.Instance, line, version)
	if err != nil {
		return err
	}
	sources, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (bonusServiceSource, error) {
		var v bonusServiceSource
		a := &v.fact
		err := row.Scan(&v.purpose, &v.day, &a.Employment, &a.Assignment, &a.SourceKind, &a.From, &a.Until, &a.Publication, &a.Record, &a.Revision,
			&a.Area, &a.AreaName, &a.AreaSource, &a.AreaRecord, &a.AreaRevision, &a.Subarea, &a.SubareaName, &a.ChildSource, &a.ChildRecord, &a.ChildRevision)
		return v, err
	})
	if err != nil {
		return err
	}
	return s.projectBonusService(ctx, u, b, sources, history)
}

func (s *Store) projectBonusService(ctx context.Context, u *unit, b *c.BonusBasis, sources bonusServiceSources, history bool) error {
	type key struct {
		assignment string
		past       bool
	}
	type accessResult struct {
		number  int
		visible bool
	}
	checked := map[key]accessResult{}
	for _, src := range sources {
		k := key{src.fact.Assignment, history || src.day < u.today}
		result, ok := checked[k]
		if !ok {
			term, r, err := s.awardTerm(ctx, u, k.assignment, src.day, false)
			if issue, ok := fault(err); ok && (issue.Status == 403 || issue.Status == 404) {
				checked[k] = result
				continue
			}
			if err != nil {
				return err
			}
			if !k.past || r.CanRead("history") {
				result.visible, err = u.mayReadServiceOriginal(ctx, term, src.day, history)
				if err != nil {
					return err
				}
			}
			result.number = term.RecordNumber
			checked[k] = result
		}
		if result.visible {
			b.HRSources = append(b.HRSources, c.BonusServiceOriginal{Purpose: src.purpose, Day: src.day, RecordNumber: result.number, Fact: c.AwardServiceOriginal(src.fact)})
		}
	}
	return nil
}
