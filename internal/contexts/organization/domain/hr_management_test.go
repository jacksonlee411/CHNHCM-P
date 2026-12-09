package domain

import (
	"slices"
	"testing"

	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestHRManagementTimelineAndOriginals(t *testing.T) {
	create := HRManagementChange{Action: "create", Name: "华东", Day: "1900-01-01"}
	old, first, e := ChangeHRManagement(nil, create)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, err := ChangeHRManagement(old, HRManagementChange{Action: "add", Day: "2030-01-01", Name: "华东"}); err == nil {
		t.Fatal("无变化不应发布新记录")
	}
	closed, stop, e := ChangeHRManagement(old, HRManagementChange{Action: "deactivate", Day: "2027-03-01"})
	if e != nil {
		t.Fatal(e)
	}
	if len(old) != 1 || old[0].Until != "" || closed[0].LastDay != "2027-02-28" || stop.Active {
		t.Fatal("新发布更改了原件或有效末日有误")
	}
	want := []f.Period{{From: "2027-03-01"}}
	if got := HRManagementLost(old, closed); !slices.Equal(got, want) {
		t.Fatalf("失效期间 %v", got)
	}
	restored, deleted, e := ChangeHRManagement(closed, HRManagementChange{Action: "delete", RecordID: stop.RecordID, Revision: stop.Revision})
	if e != nil || !slices.Equal(restored, old) || deleted.Revision != stop.Revision {
		t.Fatalf("删除误停 %v %v", restored, e)
	}
	corrected, revision, e := ChangeHRManagement(restored, HRManagementChange{Action: "correct", RecordID: first.RecordID, Revision: first.Revision, Name: "华东服务", Day: "1900-01-02"})
	if e != nil || revision.RecordID != first.RecordID || revision.Revision == first.Revision || old[0].Name != "华东" {
		t.Fatalf("更正未保存原修订 %v", e)
	}
	want = []f.Period{{From: "1900-01-01", Until: "1900-01-02"}}
	if got := HRManagementLost(old, corrected); !slices.Equal(got, want) {
		t.Fatalf("更正失去的期间 %v", got)
	}
	if _, _, e = ChangeHRManagement(corrected, HRManagementChange{Action: "delete", RecordID: first.RecordID, Revision: first.Revision}); e == nil {
		t.Fatal("旧修订不能删除新的记录")
	}
	if _, _, e = ChangeHRManagement(closed, HRManagementChange{Action: "reactivate", Day: "2027-03-01"}); e == nil {
		t.Fatal("不应有两个同日记录")
	}
}
