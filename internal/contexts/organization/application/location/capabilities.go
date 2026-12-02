package location

import (
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/contexts/organization/domain/dated"
	d "chnhcm.local/chnhcm/internal/contexts/organization/domain/location"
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
func populateCapabilities(ctx context.Context, u Unit, out *org.LocationDetail, t d.Timeline, r d.Record, today string) error {
	decide := func(action string, fields []string) (access.Decision, error) {
		return u.Access().Decide(ctx, intent(u, action, fields))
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
	projectDefault := func(r d.Record) (org.LocationRecord, error) {
		v := project(r, read, nil)
		e := projectAddress(ctx, u, r, read, today, &v)
		return v, e
	}
	if add.Allowed && w.Available && len(intersection(read, dateFields)) == len(dateFields) {
		defaults, e := projectDefault(w.Anchor)
		if e != nil {
			return e
		}
		out.Capabilities.Add = true
		out.AdditionContext = &org.LocationAdditionContext{Available: true, AnchorRecordID: r.ID, Mode: w.Mode, MinEffectiveDate: w.Min, MaxEffectiveDate: ptr(w.Max), DefaultEffectiveDate: w.Default, Defaults: defaults}
	}
	for _, kind := range []string{dated.StopSelection, "DEACTIVATE", "REACTIVATE"} {
		action := "deactivate"
		if kind == "REACTIVATE" {
			action = "reactivate"
		}
		allowed, e := decide(action, dateFields)
		if e != nil {
			return e
		}
		fields := intersection(allowed.WriteFields, read)
		if kind != "REACTIVATE" {
			out.Capabilities.DeactivateWriteFields = fields
		} else {
			out.Capabilities.ReactivateWriteFields = fields
		}
		life, e := d.Kernel.PrepareLifecycleAppend(t.Records, r.ID, kind, minimum, today)
		if e != nil {
			return e
		}
		if allowed.Allowed && life.Available && len(intersection(read, dateFields)) == len(dateFields) {
			defaults, e := projectDefault(life.Anchor)
			if e != nil {
				return e
			}
			lifecycle := &org.LocationLifecycleContext{AnchorRecordID: r.ID, OperationType: kind, MinEffectiveDate: life.Min, MaxEffectiveDate: ptr(life.Max), DefaultEffectiveDate: life.Default, Defaults: defaults}
			if kind == dated.StopSelection {
				lifecycle.OperationType = "DEACTIVATE"
				out.SelectionEndContext = lifecycle
			} else {
				out.LifecycleContext = lifecycle
				out.Capabilities.Deactivate = kind == "DEACTIVATE"
				out.Capabilities.Reactivate = kind == "REACTIVATE"
			}
		}
	}
	return nil
}
