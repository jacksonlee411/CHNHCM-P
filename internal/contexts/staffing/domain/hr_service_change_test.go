package domain

import (
	"testing"

	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestHRServiceEarlyEndUsesEachActualReceiver(t *testing.T) {
	life := f.Period{From: "2027-01-01"}
	row := func(from, until string) ServiceRecord {
		return ServiceRecord{Period: f.Period{From: from, Until: until}, ID: f.NewID(), Revision: f.NewID(), Area: f.NewID(), AreaRev: f.NewID()}
	}
	hq, east := row("2027-03-01", ""), row("2027-05-01", "")
	override := row("2027-01-01", "2027-07-01")
	base, err := DirectServiceSpans(true, life, []ServiceRecord{hq, east})
	if err != nil {
		t.Fatal(err)
	}
	before, err := DirectServiceSpans(false, life, []ServiceRecord{override})
	if err != nil {
		t.Fatal(err)
	}
	change := ServiceChange{Operation: "end", Record: ServiceRecord{ID: override.ID}, Original: override.Revision, FirstInherited: "2027-02-01"}
	_, edited, err := ReviseService(false, life, []ServiceRecord{override}, change, f.NewID())
	if err != nil {
		t.Fatal(err)
	}
	after, err := DirectServiceSpans(false, life, edited)
	if err != nil {
		t.Fatal(err)
	}
	transitions, err := ChangedServicePeriods(life, base, base, before, after)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct{ from, until, receiver string }{
		{"2027-02-01", "2027-03-01", ""},
		{"2027-03-01", "2027-05-01", hq.ID},
		{"2027-05-01", "2027-07-01", east.ID},
	}
	if len(transitions) != len(want) {
		t.Fatalf("受影响期间为 %+v", transitions)
	}
	for i, tr := range transitions {
		if tr.From != want[i].from || tr.Until != want[i].until || tr.Before.Record.ID != override.ID || tr.After.Record.ID != want[i].receiver {
			t.Fatalf("第 %d 个受影响期间或接收方错误：%+v", i, tr)
		}
	}
	change.Operation, change.Record = "correct", override
	if _, _, err = ReviseService(false, life, []ServiceRecord{override}, change, f.NewID()); err == nil {
		t.Fatal("相同更正产生新修订")
	}
	change.Operation, change.Original = "delete", f.NewID()
	if _, _, err = ReviseService(false, life, []ServiceRecord{override}, change, f.NewID()); err == nil {
		t.Fatal("删除时接受过期原件")
	}
}
