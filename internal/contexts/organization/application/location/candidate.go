package location

import (
	geo "chnhcm.local/chnhcm/internal/contexts/organization/application/geoarea"
	"chnhcm.local/chnhcm/internal/contexts/organization/domain/dated"
	d "chnhcm.local/chnhcm/internal/contexts/organization/domain/location"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"context"
	"reflect"
	"slices"
)

func fault(code, field, message string) error {
	status := 409
	if code == "M02_INVALID_INPUT" || code == "M02_FORBIDDEN_INPUT" {
		status = 400
	}
	return &foundation.Fault{Status: status, Code: code, Field: field, Message: message}
}
func localCandidate(ctx context.Context, cmd org.LocationCommand, t d.Timeline, enterpriseStart string, kernel dated.Kernel[d.Data, d.Patch]) (dated.WorkingCandidate[d.Data, d.Patch], []d.Item, error) {
	defer foundation.BeginStage(ctx, "location.candidate")()
	var work dated.WorkingCandidate[d.Data, d.Patch]
	if cmd.Action == "CREATE" {
		reason := cmd.Create.OperationReason
		if reason == "" {
			reason = "NEW_LOCATION"
		}
		w, e := kernel.PrepareCreate(ctx, t.First, cmd.Create.EffectiveDate, enterpriseStart, reason, d.Data{Name: cmd.Create.Name, CountryID: cmd.Create.CountryRegionID, AreaID: cmd.Create.GeoAreaID, AddressLine: cmd.Create.AddressLine, PostalCode: cmd.Create.PostalCode})
		return w, nil, e
	}
	item := d.Item{ID: "candidate", RecordID: cmd.RecordID}
	patch := func(v org.LocationChangesInput) *d.Patch {
		if v == nil {
			return nil
		}
		p := d.Patch(v)
		return &p
	}
	var err error
	switch cmd.Action {
	case "ADD", "DEACTIVATE", "REACTIVATE", dated.StopSelection:
		item.Action = "ADD"
		item.RecordID = foundation.NewID()
		item.Date = cmd.Add.EffectiveDate
		item.Type = cmd.Add.OperationType
		item.Reason = cmd.Add.OperationReason
		item.Changes = patch(cmd.Add.Changes)
		transition := cmd.Action
		switch cmd.Action {
		case "ADD":
			if item.Reason == "" {
				item.Reason = "OTHER_DATA_ADJUSTMENT"
			}
		case "DEACTIVATE":
			if item.Reason == dated.StopSelection {
				return work, nil, fault("M02_FORBIDDEN_INPUT", "action", "请使用停止选用动作")
			}
			if item.Reason == "" {
				item.Reason = "LOCATION_CLOSURE"
			}
		case "REACTIVATE":
			if item.Reason == "" {
				item.Reason = "LOCATION_RESUMPTION"
			}
		case dated.StopSelection:
			item.Type = "DEACTIVATE"
			item.Reason = dated.StopSelection
		}
		if cmd.Action == "ADD" {
			// Missing CHANGE fields mean copied defaults; the kernel still validates
			// the position and lifecycle before eliminating an unchanged addition.
			if item.Changes == nil {
				empty := d.Patch{}
				item.Changes = &empty
			}
			err = kernel.ValidateAdditionPosition(t.Records, cmd.Add.AnchorRecordID, enterpriseStart, item.Date)
		} else {
			err = kernel.ValidateLifecycleAppend(t.Records, cmd.Add.AnchorRecordID, transition, enterpriseStart, item.Date)
		}
	case "CORRECT":
		item.Action = "UPDATE"
		item.ExpectedRevision = cmd.Correct.ExpectedRecordRevision
		item.Date = cmd.Correct.NewEffectiveDate
		item.Changes = patch(cmd.Correct.Changes)
		if cmd.Correct.Classification != nil {
			return work, nil, fault("M02_FORBIDDEN_INPUT", "classification", "资料更正不改变记录的动作")
		}
		if item.Date != "" {
			err = kernel.ValidateCorrectionDate(t.Records, item.RecordID, enterpriseStart, item.Date)
		}
	case "REDATE":
		item.Action = "REDATE"
		item.ExpectedRevision = cmd.Redate.ExpectedRecordRevision
		item.Date = cmd.Redate.NewEffectiveDate
		err = kernel.ValidateCorrectionDate(t.Records, item.RecordID, enterpriseStart, item.Date)
	case "DELETE":
		item.Action = "DELETE"
		item.ExpectedRevision = cmd.Delete.ExpectedRecordRevision
	default:
		return work, nil, fault("M02_FORBIDDEN_INPUT", "action", "此目录不支持该维护动作")
	}
	if err != nil {
		return work, nil, err
	}
	items := []d.Item{item}
	if cmd.Action == "DELETE" {
		index := slices.IndexFunc(t.Records, func(r d.Record) bool { return r.ID == cmd.RecordID })
		if index >= 0 && t.Records[index].Type == "DEACTIVATE" && t.Records[index].Reason != dated.StopSelection {
			for _, next := range t.Records[index+1:] {
				if next.Type == "REACTIVATE" {
					items = append(items, d.Item{ID: "successor", Action: "UPDATE", RecordID: next.ID, ExpectedRevision: next.Revision, Type: "CHANGE", Reason: "OTHER_DATA_ADJUSTMENT"})
					break
				}
			}
		}
	}
	work, err = kernel.Prepare(ctx, t.Records, t.First, enterpriseStart, items)
	return work, items, err
}

func candidate(ctx context.Context, u Unit, t d.Timeline, cmd org.LocationCommand) (d.Candidate, error) {
	work, _, e := localCandidate(ctx, cmd, t, u.EnterpriseScope().ValidFrom, d.Kernel)
	if e != nil {
		return d.Candidate{}, e
	}
	if e = authorizeDataChanges(ctx, u, t.Records, work.Records, cmd); e != nil {
		return d.Candidate{}, e
	}
	requests := []geo.ReferenceRequest{}
	indexes := []int{}
	for i := range work.Records {
		r := &work.Records[i]
		if r.Revision == "" {
			switch {
			case r.Reason == dated.StopSelection:
				r.TypeLabel = "停止选用"
			case r.Type == "DEACTIVATE":
				r.TypeLabel = "关闭运营"
			case r.Type == "REACTIVATE":
				r.TypeLabel = "重开运营"
			}
		}
		var prev *d.Record
		if i > 0 {
			prev = &work.Records[i-1]
		}
		// Reclassifying the following opening after deleting a mistaken closure
		// preserves the independent address captured by that opening.
		if cmd.Action == "DELETE" && r.Type == "CHANGE" {
			continue
		}
		if d.NeedsAdoption(t.Records, *r, prev) {
			area := ""
			if r.Data.AreaID != nil {
				area = *r.Data.AreaID
			}
			requests = append(requests, geo.ReferenceRequest{CountryID: r.Data.CountryID, AreaID: area, Date: r.Date})
			indexes = append(indexes, i)
		}
	}
	adopted, e := geo.ResolveAddresses(ctx, u.References(), requests)
	if e != nil {
		return d.Candidate{}, e
	}
	for j, i := range indexes {
		work.Records[i].Data.Adoption = adopted[j]
	}
	// Copy the final predecessor evidence for a new unchanged CHANGE after all
	// earlier new references have been captured. Existing successors stay intact.
	for i := range work.Records {
		r := &work.Records[i]
		exists := slices.ContainsFunc(t.Records, func(old d.Record) bool { return old.ID == r.ID })
		if i > 0 && (r.Type == "DEACTIVATE" || !exists && r.Type == "CHANGE" && !slices.Contains(indexes, i)) {
			r.Data.Adoption = (d.Policy{}).Clone(work.Records[i-1].Data).Adoption
		}
	}
	c, e := d.Kernel.Finalize(ctx, work)
	if e != nil {
		return c, e
	}
	for _, r := range c.Records {
		if e = d.ValidateAdoption(r.Data); e != nil {
			return c, e
		}
	}
	if e = authorizeDataChanges(ctx, u, t.Records, c.Records, cmd); e != nil {
		return c, e
	}

	return c, nil
}

func authorizeDataChanges(ctx context.Context, u Unit, before, after []d.Record, cmd org.LocationCommand) error {
	implicit := []string{}
	published := make(map[string]d.Record, len(after))
	for _, r := range after {
		published[r.ID] = r
	}
	for _, old := range before {
		r, exists := published[old.ID]
		if !exists {
			if cmd.Action != "DELETE" || old.ID != cmd.RecordID {
				continue
			}
			// The selected record disappears. Check the actual fields restored
			// at its original business date against the deleting operator's grant.
			replacement := d.Kernel.FactAt(after, old.Date)
			if replacement == nil {
				continue
			}
			r = *replacement
		}
		oldValues := []any{old.Data.Name, old.Data.CountryID, old.Data.AreaID, old.Data.AddressLine, old.Data.PostalCode}
		newValues := []any{r.Data.Name, r.Data.CountryID, r.Data.AreaID, r.Data.AddressLine, r.Data.PostalCode}
		for i, f := range dataFields {
			if !reflect.DeepEqual(oldValues[i], newValues[i]) {
				implicit = append(implicit, f)
			}
		}
	}
	if len(implicit) > 0 {
		slices.Sort(implicit)
		_, e := require(ctx, u, action(cmd), slices.Compact(implicit))
		return e
	}
	return nil
}
