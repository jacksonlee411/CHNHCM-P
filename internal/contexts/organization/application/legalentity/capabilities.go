package legalentity

import (
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/contexts/organization/domain/dated"
	d "chnhcm.local/chnhcm/internal/contexts/organization/domain/legalentity"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	"context"

	"slices"
)

func intersection(a, b []string) []string {
	out := []string{}
	for _, v := range a {
		if slices.Contains(b, v) {
			out = append(out, v)
		}
	}
	return out
}
func populateCapabilities(ctx context.Context, u Unit, out *org.LegalEntityDetail, t d.Timeline, r d.Record, today string) error {
	decide := func(action string, fields []string) (access.Decision, error) {
		decision, err := u.Access().Decide(ctx, intent(u, action, fields))
		decision.WriteFields = registrationFields(decision.WriteFields)
		return decision, err
	}
	read := out.Capabilities.ReadFields
	minimum := u.EnterpriseScope().ValidFrom
	correct, e := decide("record.correct", nil)
	if e != nil {
		return e
	}
	if correct.Allowed && r.Type != "DEACTIVATE" {
		out.Capabilities.CorrectWriteFields = intersection(intersection(correct.WriteFields, read), dataFields)
	}
	correction := &org.CorrectionCapabilities{Facets: []string{}, ClassificationTypes: []string{}}
	if len(out.Capabilities.CorrectWriteFields) > 0 {
		correction.Facets = append(correction.Facets, "CORRECT")
	}
	redate, e := decide("record.redate", []string{"effectiveDate"})
	if e != nil {
		return e
	}
	if redate.Allowed && slices.Contains(read, "effectiveDate") {
		correction.Facets = append(correction.Facets, "REDATE")
		out.Capabilities.Redate = true
		correction.MinEffectiveDate, correction.MaxEffectiveDate, e = d.Kernel.CorrectionBounds(t.Records, r.ID, minimum)
		if e != nil {
			return e
		}
	}
	out.Capabilities.Correction = correction
	out.Capabilities.Correct = len(correction.Facets) > 0
	deletion, e := decide("record.delete", nil)
	if e != nil {
		return e
	}
	out.Capabilities.Delete = deletion.Allowed && r.ID != t.First
	add, e := decide("record.add", dateFields)
	if e != nil {
		return e
	}
	out.Capabilities.AddWriteFields = intersection(add.WriteFields, read)
	w, e := d.Kernel.PrepareAddition(t.Records, r.ID, minimum, today)
	if e != nil {
		return e
	}
	projectDefault := func(r d.Record) (org.LegalEntityRecord, error) {
		v := project(r, read, nil)
		e := projectCountry(ctx, u, r, read, today, &v)
		return v, e
	}
	if add.Allowed && w.Available && len(intersection(read, dateFields)) == len(dateFields) {
		defaults, e := projectDefault(w.Anchor)
		if e != nil {
			return e
		}
		out.Capabilities.Add = true
		out.AdditionContext = &org.LegalEntityAdditionContext{Available: true, AnchorRecordID: r.ID, Mode: w.Mode, MinEffectiveDate: w.Min, MaxEffectiveDate: ptr(w.Max), DefaultEffectiveDate: w.Default, Defaults: defaults}
	}
	stop, e := decide("deactivate", dateFields)
	if e != nil {
		return e
	}
	out.Capabilities.DeactivateWriteFields = intersection(stop.WriteFields, read)
	window, e := d.Kernel.PrepareLifecycleAppend(t.Records, r.ID, dated.StopSelection, minimum, today)
	if e != nil {
		return e
	}
	if stop.Allowed && window.Available && len(intersection(read, dateFields)) == len(dateFields) {
		defaults, e := projectDefault(window.Anchor)
		if e != nil {
			return e
		}
		out.LifecycleContext = &org.LegalEntityLifecycleContext{AnchorRecordID: r.ID, OperationType: "DEACTIVATE", MinEffectiveDate: window.Min, MaxEffectiveDate: ptr(window.Max), DefaultEffectiveDate: window.Default, Defaults: defaults}
		out.Capabilities.Deactivate = true
	}
	return nil
}
