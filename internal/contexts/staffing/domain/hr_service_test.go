package domain

import (
	"testing"

	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestHRServiceAtActualTermDates(t *testing.T) {
	lifetime := f.Period{From: "2027-01-01"}
	newRow := func(from, until, area, sub string) ServiceRecord {
		r := ServiceRecord{Period: f.Period{From: from, Until: until}, ID: f.NewID(), Revision: f.NewID(), Area: area, AreaRev: f.NewID(), Subarea: sub}
		if sub != "" {
			r.SubareaRev = f.NewID()
		}
		return r
	}
	hq, east, shanghai := f.NewID(), f.NewID(), f.NewID()
	first := newRow("2027-03-01", "", hq, "")
	transfer := newRow("2027-07-01", "", east, "")
	override := newRow("2027-06-01", "2027-09-01", east, shanghai)
	base, err := DirectServiceSpans(true, lifetime, []ServiceRecord{transfer, first})
	if err != nil {
		t.Fatal(err)
	}
	term, err := DirectServiceSpans(false, lifetime, []ServiceRecord{override})
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, day, from, until string
		base, term             []ServiceSpan
		kind                   string
		want                   ServiceRecord
	}{
		{"旧库未登记", "2027-02-01", "2027-01-01", "2027-03-01", base, nil, ServiceUnregistered, ServiceRecord{}},
		{"关系直接归上层", "2027-06-30", "2027-03-01", "2027-07-01", base, nil, ServiceEmployment, first},
		{"例外前的继承", "2027-05-31", "2027-03-01", "2027-06-01", base, term, ServiceEmployment, first},
		{"任期例外不被关系中途移交切断", "2027-07-01", "2027-06-01", "2027-09-01", base, term, ServiceAssignment, override},
		{"最后适用日", "2027-08-31", "2027-06-01", "2027-09-01", base, term, ServiceAssignment, override},
		{"到期沿用当天关系", "2027-09-01", "2027-09-01", "", base, term, ServiceEmployment, transfer},
		{"到期无接收方", "2027-09-01", "2027-09-01", "", nil, term, ServiceUnregistered, ServiceRecord{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ServiceOn(tt.day, lifetime, tt.base, tt.term)
			if err != nil || got.Kind != tt.kind || got.Record != tt.want || got.From != tt.from || got.Until != tt.until {
				t.Fatalf("got %+v, err %v", got, err)
			}
		})
	}
	conflict := newRow("2027-08-01", "2027-10-01", hq, "")
	if _, err = DirectServiceSpans(false, lifetime, []ServiceRecord{override, conflict}); err == nil {
		t.Fatal("重叠的直接例外通过")
	}
	if _, err = DirectServiceSpans(true, lifetime, []ServiceRecord{first, first}); err == nil {
		t.Fatal("同一关系同日两份归属通过")
	}
}
