package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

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
             area_id,area_source,area_record,area_revision,subarea_id,subarea_source,subarea_record,subarea_revision)
            VALUES ($1,$2,$3,$4,$5,$6,$7,$8,daterange($9::date,$10::date,'[)'),$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21)`,
			s.Instance, line, version, row.purpose, row.day, a.Employment, a.Assignment, a.SourceKind, a.From, optional(a.Until), optional(a.Publication), optional(a.Record), optional(a.Revision),
			optional(a.Area), optional(a.AreaSource), optional(a.AreaRecord), optional(a.AreaRevision), optional(a.Subarea), optional(a.ChildSource), optional(a.ChildRecord), optional(a.ChildRevision))
		if err != nil {
			return err
		}
	}
	return nil
}
