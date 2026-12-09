package postgres

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"sort"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/compensation/domain"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	cfg "chnhcm.local/chnhcm/internal/contexts/configuration/public"
)

type planView struct {
	fields        []string
	rateReference bool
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
	return u.planViewFields(ctx, v.fields)
}

func (u *unit) planViewFields(ctx context.Context, fields []string) (v planView, err error) {
	v.fields = fields
	if !has(v.fields, "components") || !has(v.fields, "rates") {
		return v, nil
	}
	ref, e := u.decision(ctx, "graderate.reference", nil)
	if e != nil {
		return v, e
	}
	v.rateReference = ref.Allowed && has(ref.ReadFields, "gradeId")
	return v, nil
}
func (s *Store) scopeView(ctx context.Context, u *unit, policy cfg.Policy, historical bool) (*c.PlanScope, error) {
	out := &c.PlanScope{Mode: policy.Mode, Version: policy.Version}
	for _, member := range policy.Members {
		var grant, ha access.Decision
		var e error
		if serviceDimension(member.Dimension) {
			allowed, err := access.HRServiceCatalogAllowed(ctx, u.guard, u.enterprise.ID, access.HRServiceCatalogRead)
			if err != nil {
				return nil, err
			}
			if !allowed {
				out.Restricted = true
				continue
			}
			m := c.ScopeMember{Group: member.Group, Dimension: member.Dimension, ID: member.ID, Exclude: member.Exclude, Code: member.Code, Name: member.Name}
			if historical {
				m.Source, m.RecordID, m.Revision = member.Source, member.Record, member.Revision
			}
			out.Members = append(out.Members, m)
			continue
		}
		if member.Dimension == "grade" {
			fact := u.sourceFact("grade", member.ID, policy.ObservedFor.From, member.Source, member.Record, member.Revision)
			grant, e = u.sourceRead(ctx, fact, false)
			if e == nil && historical {
				ha, e = u.sourceRead(ctx, fact, true)
				grant = ha
			}
		} else {
			grant, e = u.decision(ctx, sourcePermission(member.Dimension), nil)
			if e == nil && historical {
				ha, e = u.decision(ctx, sourceHistoryPermission(member.Dimension), nil)
			}
		}
		if e != nil {
			return nil, e
		}
		if !grant.Allowed || !has(grant.ReadFields, "name") {
			out.Restricted = true
			continue
		}
		m := c.ScopeMember{Group: member.Group, Dimension: member.Dimension, ID: member.ID, Exclude: member.Exclude, Name: member.Name}
		if has(grant.ReadFields, "code") {
			m.Code = member.Code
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
	rates := map[d.RateLink]c.PlanRate{}
	for _, item := range r.Data.Components {
		row := c.PlanComponent{Entitlement: item.Entitlement, ID: item.ID, Code: item.Code, Name: item.Name, Nature: item.Nature, Method: item.Method, Currency: item.Currency, Frequency: item.Frequency, Unit: item.Unit, Precision: item.Precision}
		if has(f, "amount") {
			row.Amount = item.Amount
		}
		if has(f, "percentage") && has(f, "amount") {
			if item.Basis != nil {
				b := c.BasisGroup(*item.Basis)
				row.Basis = &b
			}
			row.BaseID, row.Percent, row.Rounding = item.BaseID, item.Percent, item.Rounding
		}
		if has(f, "rates") {
			for _, link := range item.Rates {
				rate, e := s.projectRateLink(ctx, u, v, link, day, until, r.ValidThrough, mode)
				if e != nil {
					return out, e
				}
				if rate.RateID == "" {
					continue
				}
				rates[link] = rate
				row.Rates = append(row.Rates, rate)
			}
		}
		out.Components = append(out.Components, row)
	}
	if !has(f, "amount") || !has(f, "percentage") {
		return out, nil
	}
	for i := range out.Components {
		row := &out.Components[i]
		if row.Method == "PERCENT" {
			row.Targets = projectTargets(r.Data.Components, row.ID, rates)
		}
	}
	return out, nil
}

// Split a target only at changes to rates used by its own basis, including nested groups.
func projectTargets(items []d.Component, target string, rates map[d.RateLink]c.PlanRate) []c.Target {
	links := d.TargetRateLinks(items, target)
	datesByGrade := map[string]map[string]bool{}
	if len(links) == 0 {
		datesByGrade[""] = map[string]bool{"": true}
	}
	for _, link := range links {
		rate, visible := rates[link]
		if !visible {
			continue
		}
		if rate.GradeID == "" {
			continue
		}
		dates := datesByGrade[link.GradeID]
		if dates == nil {
			dates = map[string]bool{}
			datesByGrade[link.GradeID] = dates
		}
		if len(rate.Periods) == 0 {
			dates[""] = true
		}
		for _, period := range rate.Periods {
			dates[period.From] = true
		}
	}
	var targets []c.Target
	for _, grade := range slices.Sorted(maps.Keys(datesByGrade)) {
		for _, from := range slices.Sorted(maps.Keys(datesByGrade[grade])) {
			end := ""
			amount, ok := d.TargetQuote(items, target, grade, func(link d.RateLink) (string, bool) {
				rate := rates[link]
				record := rate.Record
				if len(rate.Periods) > 0 {
					index := sort.Search(len(rate.Periods), func(i int) bool { return rate.Periods[i].From > from }) - 1
					if index < 0 {
						return "", false
					}
					period := rate.Periods[index]
					if period.EndInclusive != "" && (end == "" || period.EndInclusive < end) {
						end = period.EndInclusive
					}
					record = period.Record
				}
				if record == nil || record.Form != "FIXED" || record.Amount == "" {
					return "", false
				}
				return record.Amount, true
			})
			if ok && (end == "" || from <= end) {
				targets = append(targets, c.Target{GradeID: grade, Amount: amount, From: from, EndInclusive: end})
			}
		}
	}
	return targets
}
func (s *Store) projectRateLink(ctx context.Context, u *unit, v planView, link d.RateLink, day, planUntil, declaredEnd string, mode planProjection) (out c.PlanRate, err error) {
	ad := link.Adopted
	fact := u.sourceFact("graderate", link.RateID, ad.BusinessAt, ad.Source, ad.Record, ad.Revision)
	read, e := u.sourceRead(ctx, fact, false)
	if e != nil {
		return out, e
	}
	hist, e := u.sourceRead(ctx, fact, true)
	if e != nil {
		return out, e
	}
	if !v.rateReference && (!read.Allowed || mode == planOriginal && !hist.Allowed) {
		return out, nil
	}
	out.RateID = link.RateID
	label := func(g d.GradeTerms) (string, string, error) {
		rights, e := u.sourceRead(ctx, u.sourceFact("grade", link.GradeID, g.BusinessAt, g.Source, g.Record, g.Revision), mode == planOriginal)
		if e != nil {
			return "", "", e
		}
		name, code := "", ""
		if has(rights.ReadFields, "name") {
			name = g.Name
		}
		if has(rights.ReadFields, "code") {
			code = g.Code
		}
		if name != "" || code != "" {
			out.GradeID = link.GradeID
		}
		return name, code, nil
	}
	planDates := has(v.fields, "effectiveDate")
	if hist.Allowed {
		out.Adopted = &c.Reference{Open: true, SourceVersion: ad.Source, RecordID: ad.Record, Revision: ad.Revision}
		if planDates && has(hist.ReadFields, "effectiveDate") {
			out.Adopted.BusinessAt = ad.BusinessAt
		}
		out.AdoptedHead = ad.Head
	}
	fields := read.ReadFields
	if mode == planOriginal {
		fields = hist.ReadFields
	}
	dated := planDates && has(fields, "effectiveDate")
	visible := func(fields []string) visibility {
		if !has(v.fields, "amount") {
			if planDates && has(fields, "effectiveDate") {
				return visibility{fields: []string{"effectiveDate"}}
			}
			return visibility{}
		}
		if !planDates {
			fields = slices.DeleteFunc(slices.Clone(fields), func(k string) bool { return k == "effectiveDate" })
		}
		return visibility{fields: fields}
	}
	if mode == planOriginal || !read.Allowed || !dated {
		// The saved reference identifies the grade even when its changing rate
		// periods cannot be shown. Only the historical view values this snapshot.
		var raw []byte
		var until string
		err = u.tx.QueryRow(ctx, `SELECT compensation.grade_rate_record(r), coalesce(v.until_date::text,'')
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
		out.Name, out.Code, err = label(rec.Data.Grade)
		if err != nil {
			return out, err
		}
		if mode == planOriginal && hist.Allowed {
			out.Open, out.BusinessAt = true, out.Adopted.BusinessAt
			record := visible(fields).record(d.RateKey{GradeID: link.GradeID}, rec, until)
			out.Record = &record
		}
		return out, nil
	}

	state, err := s.loadRate(ctx, u, link.RateID, false)
	if err != nil {
		return out, err
	}
	out.Open = true
	periodAt := func(from string) (c.PlanRatePeriod, error) {
		r := state.Records[state.Records.MaintenanceIndex(from)]
		g, e := u.recordFields(ctx, "graderate", link.RateID, from, r.ID, r.Revision, false)
		if e != nil {
			return c.PlanRatePeriod{}, e
		}
		part := c.PlanRatePeriod{}
		if !has(g.ReadFields, "effectiveDate") {
			return part, nil
		}
		part.From = from
		if pos := state.Records.ApplicableAt(from); pos >= 0 {
			r := state.Records[pos]
			var e error
			part.Name, part.Code, e = label(r.Data.Grade)
			if e != nil {
				return part, e
			}
			record := visible(g.ReadFields).record(state.Key, r, state.Records.Period(pos).Until)
			part.Record = &record
		}
		return part, nil
	}
	if mode == planDay {
		part, e := periodAt(day)
		if e != nil {
			return out, e
		}
		out.BusinessAt, out.Name, out.Code, out.Record = part.From, part.Name, part.Code, part.Record
		return out, nil
	}
	for from := day; from != ""; {
		next := state.Records.NextBoundary(from)
		if planUntil != "" && (next == "" || next > planUntil) {
			next = planUntil
		}
		part, e := periodAt(from)
		if e != nil {
			return out, e
		}
		if part.From == "" {
			out.Periods = nil
			return out, nil
		}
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
