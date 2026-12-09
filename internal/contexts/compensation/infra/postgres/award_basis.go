package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/compensation/domain"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	cfg "chnhcm.local/chnhcm/internal/contexts/configuration/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

type awardAdoption struct {
	service        *st.HRServiceFact
	FullTimeAmount string                 `json:"fullTimeAmount,omitempty"`
	FullTimeFactor string                 `json:"fullTimeFactor,omitempty"`
	Currency       string                 `json:"currency"`
	Frequency      string                 `json:"frequency"`
	Unit           string                 `json:"unit"`
	Precision      int                    `json:"precision"`
	Day            string                 `json:"businessAt"`
	Term           st.PayAssignment       `json:"term"`
	Basis          c.PayBasis             `json:"basis"`
	Sources        map[string]c.Reference `json:"sources"`
}
type awardVisibility struct {
	plans, rates         []string
	grade, rateReference bool
	service              bool
}

func (u *unit) awardVisibility(ctx context.Context, a *awardAdoption, history bool) (v awardVisibility, err error) {
	b := a.Basis
	plan, err := u.sourceRead(ctx, u.sourceFact("compplan", b.PlanID, a.Day, b.PlanSource, b.PlanRecord, b.PlanRevision), history)
	if err != nil {
		return v, err
	}
	rate, err := u.sourceRead(ctx, u.sourceFact("graderate", b.RateID, a.Day, b.RateSource, b.RateRecord, b.RateRevision), history)
	if err != nil {
		return v, err
	}
	ref := a.Sources["grade"]
	grade, err := u.sourceRead(ctx, u.sourceFact("grade", a.Term.Grade, ref.BusinessAt, ref.SourceVersion, ref.RecordID, ref.Revision), history)
	if err != nil {
		return v, err
	}
	reference, err := u.decision(ctx, "graderate.reference", nil)
	if err != nil {
		return v, err
	}
	serviceVisible := false
	if a.service != nil && has(plan.ReadFields, "scope") {
		serviceVisible, err = u.mayReadServiceOriginal(ctx, a.Term, a.Day, history)
	}
	return awardVisibility{service: serviceVisible, plans: plan.ReadFields, rates: rate.ReadFields, grade: grade.Allowed && has(grade.ReadFields, "name"), rateReference: reference.Allowed && has(reference.ReadFields, "gradeId")}, err
}

func (v awardVisibility) canChoose(frequency string) bool {
	return has(v.plans, "components") && has(v.plans, "rates") && has(v.plans, "scope") && v.grade &&
		((frequency == "MONTH" && has(v.rates, "minimum") && has(v.rates, "maximum")) || (frequency == "YEAR" && has(v.rates, "amount")))
}
func (a awardAdoption) measure() c.PayMeasure {
	return c.PayMeasure{Currency: a.Currency, Frequency: a.Frequency, Unit: a.Unit}
}

func (v awardVisibility) project(adoption *awardAdoption) *c.PayBasis {
	b := adoption.Basis
	if v.service {
		original := c.AwardServiceOriginal(*adoption.service)
		b.HRService = &original
	}
	b.PayMeasure = adoption.measure()
	if len(v.plans) == 0 && len(v.rates) == 0 {
		return nil
	}
	if !has(v.plans, "name") {
		b.PlanName = ""
	}
	if !has(v.plans, "code") {
		b.PlanCode = ""
	}
	if len(v.plans) == 0 {
		b.PlanID, b.PlanRecord, b.PlanRevision, b.PlanSource = "", "", "", ""
	}
	if !has(v.plans, "scope") {
		b.ScopeVersion = ""
	}
	if !has(v.plans, "components") {
		b.ComponentID, b.ComponentName = "", ""
	}
	if !has(v.plans, "amount") || !has(v.plans, "components") {
		b.Allowances = nil
	}
	if !has(v.plans, "rates") || len(v.rates) == 0 {
		b.RateID, b.RateRecord, b.RateRevision, b.RateSource, b.Minimum, b.Guidance, b.Maximum = "", "", "", "", "", "", ""
	}
	if !has(v.rates, "amount") || !has(v.plans, "rates") {
		b.Fixed = ""
	}
	if b.Fixed == "" || !v.rateReference || !has(v.plans, "components") || !has(v.plans, "amount") || !has(v.plans, "percentage") {
		b.Targets = nil
	}
	if !has(v.rates, "minimum") {
		b.Minimum = ""
	}
	if !has(v.rates, "maximum") {
		b.Maximum = ""
	}
	if !has(v.rates, "guidance") {
		b.Guidance = ""
	}
	if !v.grade {
		b.Grade = ""
	}
	b.Token = ""
	return &b
}

func (s *Store) resolveAward(ctx context.Context, u *unit, term st.PayAssignment, day, id string, write bool) (*awardAdoption, error) {
	return s.awardBasisAt(ctx, u, term, day, id, write, nil, nil)
}

// next collects the first future boundary of the sources actually consulted, including
// an inactive source's next start. The write path only resolves its decision day.
func (s *Store) awardBasisAt(ctx context.Context, u *unit, term st.PayAssignment, day, id string, write bool, next *policyWindow, pending *bool) (*awardAdoption, error) {
	if !term.Active || term.Grade == "" {
		return nil, nil
	}
	plan, e := s.loadPlan(ctx, u, id, write)
	if e != nil {
		return nil, e
	}
	pi := plan.Records.ApplicableAt(day)
	if next != nil {
		cutPeriod(&next.Period, plan.Records.NextBoundary(day))
	}
	if pi < 0 {
		return nil, nil
	}
	pr := plan.Records[pi]
	basic, rateID, ok := d.AwardBasic(pr.Data.Components, term.Grade)
	if !ok {
		return nil, nil
	}
	policy, e := s.Scopes.ReadPlanScope(ctx, u.enterprise.ID, id, pr.Data.ScopeVersion)
	if e != nil {
		return nil, e
	}
	values, service, e := s.planFactsAt(ctx, policy, term, day)
	if e != nil {
		return nil, e
	}
	if service != nil && next != nil {
		allowed, e := u.mayReadServiceOriginal(ctx, term, day, false)
		if e != nil {
			return nil, e
		}
		if !allowed {
			next.restricted = true
			return nil, nil
		}
		cutPeriod(&next.Period, service.Until)
	}
	used := map[string]bool{"grade": true}
	for _, m := range policy.Members {
		if values[m.Dimension] != "" {
			used[m.Dimension] = true
		}
	}
	decision := s.Scopes.Evaluate(policy, values)
	needsInfo := decision.Status == "NEEDS_INFO" && pending != nil
	if decision.Status != "ELIGIBLE" && !needsInfo {
		return nil, nil
	}
	var rr d.Record[d.RateTerms]
	rate, e := s.loadRate(ctx, u, rateID, write)
	if e != nil {
		return nil, e
	}
	if next != nil {
		r := rate.Records[rate.Records.MaintenanceIndex(day)]
		fields, e := u.recordFields(ctx, "graderate", rateID, r.Start, r.ID, r.Revision, false)
		if e != nil {
			return nil, e
		}
		next.showRate = next.showRate && has(fields.ReadFields, "effectiveDate")
	}
	if next == nil || next.showRate {
		ri := rate.Records.ApplicableAt(day)
		if next != nil {
			cutPeriod(&next.Period, rate.Records.NextBoundary(day))
		}
		if ri >= 0 && rate.Key.GradeID == term.Grade && rate.Key.Currency == basic.Currency && rate.Key.Frequency == basic.Frequency && rate.Key.Unit == basic.Unit && rate.Places == 2 {
			candidate := rate.Records[ri]
			if basic.Frequency == "MONTH" && candidate.Data.Amounts.Form == "RANGE" || basic.Frequency == "YEAR" && candidate.Data.Amounts.Form == "FIXED" {
				rr = candidate
			}
		}
		if rr.ID == "" {
			if next == nil {
				return nil, nil
			}
			next.rateUnavailable = true
		}
	}
	adoption := awardAdoption{service: service, Day: day, Term: term, Currency: basic.Currency, Frequency: basic.Frequency, Unit: basic.Unit, Precision: 2, Sources: map[string]c.Reference{}}
	for _, dim := range []string{"legalEntity", "jobFamily", "grade"} {
		if !used[dim] {
			continue
		}
		var src foundation.CatalogSource
		switch dim {
		case "legalEntity":
			src, e = s.LegalEntities.CompensationLegalEntity(ctx, u.enterprise.ID, values[dim], write)
		case "grade":
			src, e = s.Grades.CompensationGrade(ctx, u.enterprise.ID, values[dim], write)
		case "jobFamily":
			src, e = s.Grades.CompensationJobFamily(ctx, u.enterprise.ID, values[dim], write)
		}
		if e != nil {
			return nil, e
		}
		if next != nil {
			for _, seg := range src.Segments {
				cutPeriod(&next.Period, seg.From)
				cutPeriod(&next.Period, seg.Until)
			}
		}
		ix := slices.IndexFunc(src.Segments, func(seg foundation.CatalogSegment) bool { return seg.Active && seg.Includes(day) })
		if ix < 0 {
			if next != nil && dim == "grade" {
				next.restricted = true
			}
			return nil, nil
		}
		seg := src.Segments[ix]
		var g access.Decision
		var err error
		if dim == "grade" {
			g, err = u.sourceRead(ctx, u.sourceFact("grade", term.Grade, day, src.Source, seg.RecordID, seg.Revision), false)
		} else {
			g, err = u.decision(ctx, sourcePermission(dim), nil)
		}
		if err != nil {
			return nil, err
		}
		if !g.Allowed || !has(g.ReadFields, "name") || next != nil && !has(g.ReadFields, "effectiveDate") {
			if write && dim == "grade" {
				return nil, denied()
			}
			if next != nil {
				next.restricted = true
			}
			return nil, nil
		}
		adoption.Sources[dim] = c.Reference{BusinessAt: day, SourceVersion: src.Source, RecordID: seg.RecordID, Revision: seg.Revision}
		if dim == "grade" {
			adoption.Basis.Grade = seg.Name
		}
	}
	b := &adoption.Basis
	b.PlanID, b.PlanCode, b.PlanName, b.PlanRecord, b.PlanRevision, b.ScopeVersion = id, plan.Code, pr.Data.Name, pr.ID, pr.Revision, policy.Version
	b.ComponentID, b.ComponentName = basic.ID, basic.Name
	band := rr.Data.Amounts
	if rr.ID != "" {
		b.RateID, b.RateRecord, b.RateRevision = rateID, rr.ID, rr.Revision
		b.Minimum, b.Guidance, b.Maximum, b.Fixed = band.Minimum, band.Guidance, band.Maximum, band.Amount
		e = u.tx.QueryRow(ctx, `SELECT p.id::text,r.id::text FROM compensation.plan_version p,compensation.grade_rate_version r
 WHERE p.instance_id=$1 AND p.plan_id=$2 AND p.record_id=$3 AND p.revision=$4 AND p.action<>'DELETE'
 AND r.instance_id=$1 AND r.rate_id=$5 AND r.record_id=$6 AND r.revision=$7 AND r.action<>'DELETE'`, s.Instance, id, pr.ID, pr.Revision, rateID, rr.ID, rr.Revision).Scan(&b.PlanSource, &b.RateSource)
	} else {
		e = u.tx.QueryRow(ctx, `SELECT id::text FROM compensation.plan_version
 WHERE instance_id=$1 AND plan_id=$2 AND record_id=$3 AND revision=$4 AND action<>'DELETE'`, s.Instance, id, pr.ID, pr.Revision).Scan(&b.PlanSource)
	}
	if e != nil {
		return nil, e
	}
	if needsInfo {
		// An unavailable source must not reveal even that this plan was close to matching.
		v, err := u.awardVisibility(ctx, &adoption, false)
		if err != nil {
			return nil, err
		}
		if v.canChoose(adoption.Frequency) {
			view, err := s.scopeView(ctx, u, policy, false)
			if err != nil {
				return nil, err
			}
			if !view.Restricted {
				visible := true
				if slices.Contains(decision.Missing, cfg.HRServiceArea) && !v.service {
					visible, err = u.mayReadUnregisteredService(ctx, term, day)
					if err != nil {
						return nil, err
					}
				}
				*pending = *pending || visible
			}
		}
		return nil, nil
	}
	for _, row := range pr.Data.Components {
		if rr.ID != "" && (row.Nature == "BONUS" || row.Nature == "PERFORMANCE") && row.Method == "PERCENT" && row.Currency == basic.Currency && row.Frequency == "YEAR" && basic.Frequency == "YEAR" {
			amount, ok := d.TargetQuote(pr.Data.Components, row.ID, term.Grade, func(link d.RateLink) (string, bool) {
				return band.Amount, link.RateID == rateID
			})
			if ok {
				b.Targets = append(b.Targets, c.PayTarget{Name: row.Name, Percentage: row.Percent, Amount: amount})
			}
		}
		if row.Nature == "ALLOWANCE" && row.Method == "FIXED" && row.Currency == "CNY" && row.Frequency == "MONTH" {
			b.Allowances = append(b.Allowances, c.PayAllowance{Name: row.Name, Amount: row.Amount})
		}
	}
	if next != nil {
		return &adoption, nil
	}
	// Keep the complete source snapshots above. The editor token compares only the facts
	// used on this day, so changing a later source segment does not invalidate this decision.
	type chosenSource struct{ ID, Record, Revision string }
	selected := map[string]chosenSource{}
	for dim, src := range adoption.Sources {
		selected[dim] = chosenSource{values[dim], src.RecordID, src.Revision}
	}
	if service != nil {
		selected["hrService"] = chosenSource{service.SourceKind, service.Record, service.Revision}
		selected[cfg.HRServiceArea] = chosenSource{service.Area, service.AreaRecord, service.AreaRevision}
		selected[cfg.HRServiceSubarea] = chosenSource{service.Subarea, service.ChildRecord, service.ChildRevision}
	}
	raw, e := json.Marshal(struct {
		Day, Assignment, Employment string
		Basis                       c.PayBasis
		Sources                     map[string]chosenSource
	}{day, term.Assignment, term.Employment, *b, selected})
	if e != nil {
		return nil, e
	}
	sum := sha256.Sum256(raw)
	b.Token = hex.EncodeToString(sum[:])
	return &adoption, nil
}

const activePlanIDsAt = `SELECT p.plan_id::text
 FROM compensation.plan_period p
 JOIN compensation.plan h ON (h.instance_id,h.id)=(p.instance_id,p.plan_id)
 WHERE p.instance_id=$1 AND h.enterprise_id=$2 AND p.active AND p.valid_period @> $3::date
 ORDER BY h.id`

func (s *Store) awardCandidates(ctx context.Context, u *unit, term st.PayAssignment, day, action, requestedPlan string, rights access.BasePayRights, pending *bool) ([]c.PayBasis, error) {
	out := []c.PayBasis{}
	if !term.Active || term.Grade == "" || !rights.MayWrite(action, true, awardCandidateFields(action)...) {
		return out, nil
	}
	rows, e := u.tx.Query(ctx, activePlanIDsAt, s.Instance, u.enterprise.ID, day)
	if e != nil {
		return nil, e
	}
	var ids []string
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return nil, e
		}
		if rights.Write(action, id, true, awardCandidateFields(action)...) {
			ids = append(ids, id)
		}
	}
	rows.Close()
	if e = rows.Err(); e != nil {
		return nil, e
	}
	ranks, e := s.recommendationRanks(ctx, u, day)
	if e != nil {
		return nil, e
	}
	for _, id := range ids {
		var missing *bool
		if requestedPlan == "" || id == requestedPlan {
			missing = pending
		}
		adopt, e := s.awardBasisAt(ctx, u, term, day, id, false, nil, missing)
		if e != nil {
			return nil, e
		}
		if adopt == nil {
			continue
		}
		v, err := u.awardVisibility(ctx, adopt, false)
		if err != nil {
			return nil, err
		}
		if v.canChoose(adopt.Frequency) {
			b := v.project(adopt)
			b.RecommendationRank = ranks[id]
			b.Token = adopt.Basis.Token
			out = append(out, *b)
		}
	}
	slices.SortFunc(out, func(a, b c.PayBasis) int {
		if diff := compareRank(a.RecommendationRank, b.RecommendationRank); diff != 0 {
			return diff
		}
		if diff := strings.Compare(a.PlanCode, b.PlanCode); diff != 0 {
			return diff
		}
		return strings.Compare(a.PlanID, b.PlanID)
	})
	return out, nil
}
