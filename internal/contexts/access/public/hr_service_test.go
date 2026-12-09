package public

import (
	"context"
	"slices"
	"testing"

	"chnhcm.local/chnhcm/internal/foundation"
)

// This guard records exactly which decisions the composite operation requires.
type serviceChangeGuard struct {
	Guard
	instance, deny string
	calls          []string
}

func (g *serviceChangeGuard) Principal() Principal { return Principal{InstanceID: g.instance} }
func (g *serviceChangeGuard) Decide(_ context.Context, in Intent) (Decision, error) {
	g.calls = append(g.calls, in.Action)
	return Decision{Allowed: in.Action != g.deny, ReadFields: []string{HRServiceAssignmentField}}, nil
}

func TestRequireHRServiceChange319(t *testing.T) {
	id := foundation.NewID
	o := HRServiceObject{InstanceID: id(), EnterpriseID: id(), PersonID: id(), EmployerID: id(), EmploymentID: id(), AssignmentID: id(), Revision: id()}
	empty := HRServicePoint{Unregistered: true}
	east := HRServicePoint{AreaID: id(), Revision: id()}
	shanghai := HRServicePoint{AreaID: east.AreaID, SubareaID: id(), Revision: id()}
	for _, tc := range []struct {
		op            string
		before, after HRServicePoint
		deny          string
		ok            bool
		calls         []string
	}{
		{"first", empty, east, "", true, []string{HRServiceObjectRegister, "hrservice.assign"}},
		{"first", east, shanghai, "", false, nil},
		{"first", HRServicePoint{}, east, "", false, nil},
		{"first", empty, east, HRServiceObjectRegister, false, []string{HRServiceObjectRegister}},
		{"first", empty, east, "hrservice.assign", false, []string{HRServiceObjectRegister, "hrservice.assign"}},
		{"transfer", east, shanghai, "", true, []string{HRServiceObjectTransfer, "hrservice.transfer.out", "hrservice.transfer.in"}},
		{"correct", east, shanghai, HRServiceObjectCorrect, false, []string{HRServiceObjectCorrect}},
		{"correct", east, shanghai, "", true, []string{HRServiceObjectCorrect, "hrservice.transfer.out", "hrservice.transfer.in"}},
		{"correct", east, empty, "", true, []string{HRServiceObjectCorrect, "hrservice.transfer.out"}},
		{"correct", empty, shanghai, "", true, []string{HRServiceObjectCorrect, "hrservice.assign"}},
		{"correct", empty, shanghai, "hrservice.assign", false, []string{HRServiceObjectCorrect, "hrservice.assign"}},
		{"correct", empty, empty, "", false, nil},
		{"transfer", east, shanghai, "hrservice.transfer.out", false, []string{HRServiceObjectTransfer, "hrservice.transfer.out"}},
		{"transfer", east, empty, "", false, nil},
		{"end-exception", shanghai, east, "hrservice.transfer.in", false, []string{HRServiceObjectTransfer, "hrservice.transfer.out", "hrservice.transfer.in"}},
		{"end-exception", shanghai, empty, "", true, []string{HRServiceObjectTransfer, "hrservice.transfer.out"}},
	} {
		g := &serviceChangeGuard{instance: o.InstanceID, deny: tc.deny}
		err := RequireHRServiceChange(t.Context(), g, tc.op, "2027-01-01", o, tc.before, tc.after)
		if (err == nil) != tc.ok || !slices.Equal(g.calls, tc.calls) {
			t.Errorf("%s denied %q: got %v, %v; want allowed %v, %v", tc.op, tc.deny, err, g.calls, tc.ok, tc.calls)
		}
	}

	o.AssignmentID = ""
	for _, tc := range []struct {
		op    string
		after HRServicePoint
		deny  string
		ok    bool
	}{{"delete-entry", empty, "", true}, {"delete-entry", east, "hrservice.transfer.in", false},
		{"delete-entry", empty, "hrservice.transfer.out", false}, {"end-exception", empty, "", false}} {
		g := &serviceChangeGuard{instance: o.InstanceID, deny: tc.deny}
		err := RequireHRServiceChange(t.Context(), g, tc.op, "2027-01-01", o, shanghai, tc.after)
		if (err == nil) != tc.ok {
			t.Errorf("relationship %s: %v", tc.op, err)
		}
	}
}
