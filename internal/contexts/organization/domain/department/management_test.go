package department

import (
	"context"
	"errors"
	"testing"
)

func TestActualManagementAcrossBranchesAndFutureChanges(t *testing.T) {
	const (
		start  = "2026-01-01"
		adopt  = "2026-06-15"
		change = "2026-07-01"
		future = "2026-08-01"
		buC    = "10000000-0000-4000-8000-000000000003"
	)
	node := func(id, parent, bu string, mode ManagementMode) Timeline {
		r := first(id+"-early", start, "", id, parent)
		r.Data.BU, r.Data.ManagementMode, r.Data.ManagementFrom = bu, mode, adopt
		return Timeline{ID: id, Source: id + "-head", Records: []Record{r}}
	}
	root := node("root", "", testBU, ManagementDesignated)
	root.Records[0].End = change
	transfer := row("root-move", change, "", "root", "")
	transfer.Data.BU, transfer.Data.ManagementMode = otherBU, ManagementDesignated
	root.Records = append(root.Records, transfer)
	branch := node("exception", "child", buC, ManagementDesignated)
	// The separate branch starts after adoption; old facts never claim a choice it did not make.
	branch.Records[0].Date = adopt
	leaf := node("leaf", "exception", buC, ManagementInherited)
	leaf.Records[0].Date = adopt
	s := Snapshot{
		Departments: []Timeline{root, node("child", "root", testBU, ManagementInherited),
			node("grandchild", "child", testBU, ManagementInherited), branch, leaf},
		BusinessUnits: []BusinessUnit{{ID: testBU}, {ID: otherBU}, {ID: buC}},
	}
	for i := range s.BusinessUnits {
		s.BusinessUnits[i].Records = []BURecord{{Date: start, State: "active"}}
	}
	s = s.Indexed()
	deps := Discover(s, "root", nil, nil)
	ctx := context.Background()
	if err := Validate(ctx, s, deps); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ day, inherited, source string }{{"2026-06-14", testBU, "grandchild-early"}, {"2026-06-30", testBU, "root-early"}, {change, otherBU, "root-move"}} {
		got, err := ManagementOn(ctx, s, deps, tc.day)
		if err != nil || got["grandchild"].BU != tc.inherited || got["grandchild"].RecordID != tc.source {
			t.Fatalf("管理日 %s: %+v %v", tc.day, got, err)
		}
		if tc.day >= adopt && (got["leaf"].BU != buC || got["leaf"].RecordID != "exception-early") {
			t.Fatalf("指定分支未保留原归属: %+v", got)
		}
	}
	futureLeaf := row("future-exception", future, "", "leaf", "exception")
	futureLeaf.Data.ManagementMode, futureLeaf.Data.BU = ManagementDesignated, otherBU
	leaf.Records[0].End = future
	leaf.Records = append(leaf.Records, futureLeaf)
	var conflict *QualificationError
	if err := Validate(ctx, s.With(leaf), deps); !errors.As(err, &conflict) || conflict.Code != "M02_DEPARTMENT_BU_ANCESTOR_CONFLICT" || conflict.DepartmentID != "leaf" || conflict.Start != future {
		t.Fatalf("跨过独立分支的未来冲突: %+v", err)
	}
}
