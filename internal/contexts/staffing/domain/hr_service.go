package domain

import (
	"cmp"
	"slices"

	"chnhcm.local/chnhcm/internal/foundation"
)

// ServiceRecord is a direct M04 instruction. Relationships keep start dates;
// each change supersedes its predecessor from that day. Term overrides have a
// fixed exclusive end. The catalog revisions belong to the original adoption.
type ServiceRecord struct {
	foundation.Period
	ID, Revision        string
	Area, Subarea       string
	AreaRev, SubareaRev string
}

// ServiceSpan identifies the record responsible for these dates. A gap is a
// first-class result so a caller can advance to the next scheduled change.
type ServiceSpan struct {
	foundation.Period
	Kind   string
	Record ServiceRecord
}

const (
	ServiceUnregistered = "unregistered"
	ServiceEmployment   = "employment"
	ServiceAssignment   = "assignment"
)

// DirectServiceSpans interprets the current records for one owner. A later
// exit may truncate an earlier open arrangement without changing its original.
func DirectServiceSpans(employment bool, lifetime foundation.Period, records []ServiceRecord) ([]ServiceSpan, error) {
	if !lifetime.Valid() {
		return nil, foundation.Fail(422, "HR_SERVICE_TERM", "请核对工作关系或任期的起止日期")
	}
	rows := slices.Clone(records)
	slices.SortFunc(rows, func(a, b ServiceRecord) int { return cmp.Compare(a.From, b.From) })
	result := make([]ServiceSpan, 0, len(rows))
	for i, record := range rows {
		if !record.Period.Valid() || employment != (record.Until == "") ||
			!foundation.ValidID(record.ID) || !foundation.ValidID(record.Revision) ||
			!foundation.ValidID(record.Area) || !foundation.ValidID(record.AreaRev) ||
			(record.Subarea == "") != (record.SubareaRev == "") ||
			record.Subarea != "" && (!foundation.ValidID(record.Subarea) || !foundation.ValidID(record.SubareaRev)) {
			return nil, foundation.Fail(422, "HR_SERVICE_RECORD", "请核对归属原件、目录修订及适用期间")
		}
		if i > 0 && (rows[i-1].From == record.From || !employment && rows[i-1].Until > record.From) {
			return nil, foundation.Fail(409, "HR_SERVICE_OVERLAP", "该期间已经安排了服务归属")
		}
		span := ServiceSpan{Period: record.Period, Kind: ServiceAssignment, Record: record}
		if employment {
			span.Kind = ServiceEmployment
			if i+1 < len(rows) {
				span.Until = rows[i+1].From
			}
		}
		if span.Overlaps(lifetime) {
			span.From = max(span.From, lifetime.From)
			span.Until = firstServiceEnd(span.Until, lifetime.Until)
			result = append(result, span)
		}
	}
	return result, nil
}

func firstServiceEnd(a, b string) string {
	if a == "" || b != "" && b < a {
		return b
	}
	return a
}

// serviceDay takes one layer in effective order. A gap ends at the next
// direct record and starts when the preceding direct record ceased to apply.
func serviceDay(day string, lifetime foundation.Period, spans []ServiceSpan) ServiceSpan {
	gap := ServiceSpan{Period: lifetime, Kind: ServiceUnregistered}
	for _, span := range spans {
		if span.From > day {
			gap.Until = firstServiceEnd(gap.Until, span.From)
			break
		}
		if span.Includes(day) {
			span.From = max(span.From, lifetime.From)
			span.Until = firstServiceEnd(span.Until, lifetime.Until)
			return span
		}
		gap.From = max(gap.From, span.Until)
	}
	return gap
}

// ServiceOn returns the entire uninterrupted interval for the selected
// original. Changes to the relationship inside an active override do not split
// the override. Once it expires, the then-effective relationship wins.
func ServiceOn(day string, lifetime foundation.Period, base, overrides []ServiceSpan) (ServiceSpan, error) {
	if !foundation.ValidDate(day) || !lifetime.Valid() || !lifetime.Includes(day) {
		return ServiceSpan{}, foundation.Fail(422, "HR_SERVICE_DATE", "所选日期在工作关系或任期以外")
	}
	exception := serviceDay(day, lifetime, overrides)
	if exception.Kind == ServiceAssignment {
		return exception, nil
	}
	return serviceDay(day, exception.Period, base), nil
}
