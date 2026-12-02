package postgres

import (
	"context"
	"encoding/json"
	"slices"

	d "chnhcm.local/chnhcm/internal/contexts/compensation/domain"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	cfg "chnhcm.local/chnhcm/internal/contexts/configuration/public"
)

type planView struct {
	fields                                  []string
	rateFields                              []string
	rateHistoryFields                       []string
	rateReference, rateCurrent, rateHistory bool
}

func (u *unit) planView(ctx context.Context, historical bool) (v planView, err error) {
	base, err := u.requireObjectRead(ctx, planCommands)
	if err != nil {
		return v, err
	}
	v.fields = slices.Clone(base.ReadFields)
	if historical {
		history, e := u.require(ctx, "compplan.history.read", nil)
		if e != nil {
			return v, e
		}
		v.fields = slices.DeleteFunc(v.fields, func(k string) bool { return !has(history.ReadFields, k) })
	}
	if !has(v.fields, "components") || !has(v.fields, "rates") {
		return v, nil
	}
	ref, e := u.decision(ctx, "graderate.reference", nil)
	if e != nil {
		return v, e
	}
	v.rateReference = ref.Allowed && has(ref.ReadFields, "gradeId")
	read, e := u.decision(ctx, "graderate.read", nil)
	if e != nil {
		return v, e
	}
	v.rateCurrent = read.Allowed
	v.rateFields = read.ReadFields
	h, e := u.decision(ctx, "graderate.history.read", nil)
	if e != nil {
		return v, e
	}
	v.rateHistory = read.Allowed && h.Allowed
	v.rateHistoryFields = slices.DeleteFunc(slices.Clone(read.ReadFields), func(k string) bool { return !has(h.ReadFields, k) })
	return v, nil
}
func (s *Store) scopeView(ctx context.Context, u *unit, policy cfg.Policy, historical bool) (*c.PlanScope, error) {
	out := &c.PlanScope{Mode: policy.Mode, Version: policy.Version}
	for _, member := range policy.Members {
		grant, e := u.decision(ctx, sourcePermission(member.Dimension), nil)
		if e != nil {
			return nil, e
		}
		if !grant.Allowed || !has(grant.ReadFields, "name") {
			out.Restricted = true
			continue
		}
		m := c.ScopeMember{Dimension: member.Dimension, ID: member.ID, Exclude: member.Exclude, Name: member.Name}
		if has(grant.ReadFields, "code") {
			m.Code = member.Code
		}
		ha, e := u.decision(ctx, sourceHistoryPermission(member.Dimension), nil)
		if e != nil {
			return nil, e
		}
		if historical && ha.Allowed && has(ha.ReadFields, "name") {
			m.Source, m.RecordID, m.Revision = member.Source, member.Record, member.Revision
		}
		out.Members = append(out.Members, m)
	}
	return out, nil
}
func sourceHistoryPermission(dim string) string {
	switch dim {
	case "legalEntity":
		return "legalentity.history.read"
	case "jobFamily":
		return "jobfamily.history.read"
	case "grade":
		return "grade.history.read"
	}
	return ""
}

type planProjection int

const (
	planList planProjection = iota
	planMaintenance
	planDay
	planOriginal
)

func (s *Store) projectPlan(ctx context.Context, u *unit, owner string, v planView, r d.Record[d.PlanTerms], until, day string, mode planProjection) (out c.PlanRecord, err error) {
	out.ID, out.Revision = r.ID, r.Revision
	f := v.fields
	if has(f, "name") {
		out.Name = r.Data.Name
	}
	if has(f, "description") {
		out.Description = r.Data.Description
	}
	if has(f, "effectiveDate") {
		out.Start, out.Until, out.ValidThrough = r.Start, until, r.ValidThrough
		out.EndInclusive = lastApplicableDay(until, r.ValidThrough)
	}
	if has(f, "status") {
		if r.Active {
			out.Status = "ACTIVE"
		} else {
			out.Status = "INACTIVE"
		}
	}
	if has(f, "reason") {
		out.Operation, out.Reason = r.Operation, r.Reason
	}
	if has(f, "scope") {
		p, e := s.Scopes.ReadPlanScope(ctx, u.enterprise.ID, owner, r.Data.ScopeVersion)
		if e != nil {
			return out, e
		}
		out.Scope, err = s.scopeView(ctx, u, p, mode == planOriginal)
		if err != nil {
			return out, err
		}
	}
	if mode == planList || !has(f, "components") {
		return out, nil
	}
	rateRows := map[string][]c.PlanRate{}
	for _, item := range r.Data.Components {
		row := c.PlanComponent{ID: item.ID, Code: item.Code, Name: item.Name, Nature: item.Nature, Method: item.Method, Currency: item.Currency, Frequency: item.Frequency, Unit: item.Unit, Precision: item.Precision}
		if has(f, "amount") {
			row.Amount = item.Amount
		}
		if has(f, "percentage") && has(f, "amount") {
			row.BaseID, row.Percent, row.Rounding = item.BaseID, item.Percent, item.Rounding
		}
		if v.rateReference {
			for _, link := range item.Rates {
				rate, e := s.projectRateLink(ctx, u, v, link, day, until, r.ValidThrough, mode)
				if e != nil {
					return out, e
				}
				row.Rates = append(row.Rates, rate)
			}
			rateRows[item.ID] = row.Rates
		}
		out.Components = append(out.Components, row)
	}
	if !has(f, "amount") || !has(f, "percentage") {
		return out, nil
	}
	byID := map[string]d.Component{}
	for _, item := range r.Data.Components {
		byID[item.ID] = item
	}
	for i := range out.Components {
		row := &out.Components[i]
		if row.Method != "PERCENT" {
			continue
		}
		base := byID[row.BaseID]
		for n := 0; base.Method == "PERCENT" && n < len(byID); n++ {
			base = byID[base.BaseID]
		}
		quote := func(rate c.PlanRate, record *c.RateRecord, from, end string) {
			amount, ok := d.TargetQuote(r.Data.Components, row.ID, rate.GradeID, func(link d.RateLink) (string, bool) {
				if link.RateID == rate.RateID && record != nil && record.Form == "FIXED" && record.Amount != "" {
					return record.Amount, true
				}
				return "", false
			})
			if ok {
				row.Targets = append(row.Targets, c.Target{GradeID: rate.GradeID, Amount: amount, From: from, EndInclusive: end})
			}
		}
		if base.Method == "FIXED" {
			quote(c.PlanRate{}, nil, "", "")
		}
		for _, rate := range rateRows[base.ID] {
			if len(rate.Periods) == 0 {
				quote(rate, rate.Record, "", "")
			}
			for _, period := range rate.Periods {
				quote(rate, period.Record, period.From, period.EndInclusive)
			}
		}
	}
	return out, nil
}
func (s *Store) projectRateLink(ctx context.Context, u *unit, v planView, link d.RateLink, day, planUntil, declaredEnd string, mode planProjection) (out c.PlanRate, err error) {
	out = c.PlanRate{RateID: link.RateID, GradeID: link.GradeID}
	ad := link.Adopted
	planDates := has(v.fields, "effectiveDate")
	if v.rateHistory {
		out.Adopted = &c.Reference{Open: true, SourceVersion: ad.Source, RecordID: ad.Record, Revision: ad.Revision}
		if planDates && has(v.rateHistoryFields, "effectiveDate") {
			out.Adopted.BusinessAt = ad.BusinessAt
		}
		out.AdoptedHead = ad.Head
	}
	fields := v.rateFields
	if mode == planOriginal {
		fields = v.rateHistoryFields
	}
	dated := planDates && has(fields, "effectiveDate")
	visible := visibility{fields: fields}
	if !has(v.fields, "amount") {
		visible.fields = nil
		if dated {
			visible.fields = []string{"effectiveDate"}
		}
	} else if !planDates {
		visible.fields = slices.DeleteFunc(slices.Clone(fields), func(k string) bool { return k == "effectiveDate" })
	}
	if mode == planOriginal || !v.rateCurrent || !dated {
		// The saved reference identifies the grade even when its changing rate
		// periods cannot be shown. Only the historical view values this snapshot.
		var raw []byte
		var until string
		err = u.tx.QueryRow(ctx, `SELECT r.fact, coalesce(v.until_date::text,'')
			FROM compensation.grade_rate_revision r
			JOIN compensation.grade_rate_version v USING (instance_id,rate_id,record_id,revision)
			WHERE r.instance_id=$1 AND r.rate_id=$2 AND r.record_id=$3 AND r.revision=$4 AND v.id=$5`,
			s.Instance, link.RateID, ad.Record, ad.Revision, ad.Source).Scan(&raw, &until)
		if err != nil {
			return out, err
		}
		var rec d.Record[d.RateTerms]
		if err = json.Unmarshal(raw, &rec); err != nil {
			return out, err
		}
		out.Name, out.Code = rec.Data.Grade.Name, rec.Data.Grade.Code
		if mode == planOriginal && v.rateHistory {
			out.Open, out.BusinessAt = true, out.Adopted.BusinessAt
			record := visible.record(d.RateKey{GradeID: link.GradeID}, rec, until)
			out.Record = &record
		}
		return out, nil
	}

	state, err := s.loadRate(ctx, u, link.RateID, false)
	if err != nil {
		return out, err
	}
	out.Open = true
	periodAt := func(from string) c.PlanRatePeriod {
		part := c.PlanRatePeriod{From: from}
		if pos := state.Records.ApplicableAt(from); pos >= 0 {
			r := state.Records[pos]
			part.Name, part.Code = r.Data.Grade.Name, r.Data.Grade.Code
			record := visible.record(state.Key, r, state.Records.Period(pos).Until)
			part.Record = &record
		}
		return part
	}
	if mode == planDay {
		part := periodAt(day)
		out.BusinessAt, out.Name, out.Code, out.Record = day, part.Name, part.Code, part.Record
		return out, nil
	}
	for from := day; from != ""; {
		next := state.Records.NextBoundary(from)
		if planUntil != "" && (next == "" || next > planUntil) {
			next = planUntil
		}
		part := periodAt(from)
		part.EndInclusive = lastApplicableDay(next, declaredEnd)
		out.Periods = append(out.Periods, part)
		if out.Name == "" && out.Code == "" {
			out.Name, out.Code = part.Name, part.Code
		}
		if next == planUntil {
			break
		}
		from = next
	}
	return out, nil
}
