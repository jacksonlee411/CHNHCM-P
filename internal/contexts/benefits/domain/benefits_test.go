package domain

import (
	"errors"
	"testing"

	"chnhcm.local/chnhcm/internal/foundation"
)

func TestEnrollmentChangeKeepsCostAndDateBoundaries(t *testing.T) {
	enrollment := testEnrollment()
	other := enrollment
	other.ID = foundation.NewID()
	other.Revision = foundation.NewID()
	other.Effective = foundation.Period{From: "2027-07-01"}
	if err := other.ValidateChange(nil, []Enrollment{enrollment}, EnrollmentCosts{}); err != nil {
		t.Fatalf("adjacent participation: %v", err)
	}
	other.Effective.From = "2027-06-30"
	requireFault(t, other.ValidateChange(nil, []Enrollment{enrollment}, EnrollmentCosts{}), "BENEFIT_ENROLLMENT_OVERLAP")
	other.Option = foundation.NewID()
	if err := other.ValidateChange(nil, []Enrollment{enrollment}, EnrollmentCosts{}); err != nil {
		t.Fatalf("different benefit option: %v", err)
	}

	next := enrollment
	next.Revision = foundation.NewID()
	next.Previous = enrollment.Revision
	next.Effective.Until = "2027-06-16"
	costs := EnrollmentCosts{EverConfirmed: true, CurrentDays: []string{"2027-06-16"}}
	requireFault(t, next.ValidateChange(&enrollment, nil, costs), "BENEFIT_ENROLLMENT_COST_DATE")
	costs.CurrentDays = nil
	if err := next.ValidateChange(&enrollment, nil, costs); err != nil {
		t.Fatalf("date withdrawn from current costs: %v", err)
	}

	next.Effective = enrollment.Effective
	next.Deleted = true
	requireFault(t, next.ValidateChange(&enrollment, nil, costs), "BENEFIT_ENROLLMENT_COST_HISTORY")
	if err := next.ValidateChange(&enrollment, nil, EnrollmentCosts{}); err != nil {
		t.Fatalf("delete participation that never confirmed costs: %v", err)
	}
	if enrollment.Deleted || enrollment.Effective.Until != "2027-07-01" {
		t.Fatalf("original participation was changed: %+v", enrollment)
	}
}

func TestPersonalCostRetainsAssignmentAndImmutableAmounts(t *testing.T) {
	enrollment := testEnrollment()
	assignment := AssignmentBasis{
		ID: foundation.NewID(), Person: enrollment.Person, Source: foundation.NewID(), Active: true,
		Effective: foundation.Period{From: "2027-06-16", Until: "2027-06-30"},
	}
	unitOnly, err := ParseCostShares("0", "80.00")
	if err != nil {
		t.Fatal(err)
	}
	_, err = ParseCostShares("", "80.00")
	requireFault(t, err, "BENEFIT_COST_AMOUNT")
	_, err = ParseCostShares("120.001", "80.00")
	requireFault(t, err, "BENEFIT_COST_AMOUNT")
	first := Cost{
		ID: foundation.NewID(), Revision: foundation.NewID(),
		Key:                CostKey{Enrollment: enrollment.ID, Month: "2027-06", Purpose: PersonalDeductionPurpose},
		EnrollmentRevision: enrollment.Revision, Person: enrollment.Person, Option: enrollment.Option,
		Assignment: assignment.ID, AssignmentSource: assignment.Source,
		BusinessAt: "2027-06-16", Status: CostConfirmed, Shares: &unitOnly,
	}
	if err := first.ValidateConfirmation(nil, enrollment, assignment); err != nil {
		t.Fatalf("start day is included: %v", err)
	}
	if cents, applies := first.PersonalDeduction(); applies || cents != 0 || first.Shares.EmployerCents != 8000 {
		t.Fatalf("employer-only amount: %d %v %+v", cents, applies, first.Shares)
	}
	end := first
	end.BusinessAt = "2027-06-30"
	requireFault(t, end.ValidateConfirmation(nil, enrollment, assignment), "BENEFIT_COST_ASSIGNMENT")
	deleted := enrollment
	deleted.Deleted = true
	requireFault(t, first.ValidateConfirmation(nil, deleted, assignment), "BENEFIT_COST_ENROLLMENT")
	otherPersonAssignment := assignment
	otherPersonAssignment.Person = foundation.NewID()
	requireFault(t, first.ValidateConfirmation(nil, enrollment, otherPersonAssignment), "BENEFIT_COST_ASSIGNMENT")

	first.Shares = &CostShares{PersonalCents: 12000, EmployerCents: 8000}
	duplicate := first
	duplicate.ID, duplicate.Revision = foundation.NewID(), foundation.NewID()
	requireFault(t, duplicate.ValidateConfirmation(&first, enrollment, assignment), "BENEFIT_COST_CHANGED")

	corrected := first
	corrected.Revision, corrected.Previous = foundation.NewID(), first.Revision
	corrected.Shares = &CostShares{PersonalCents: 14000, EmployerCents: 8000}
	if err := corrected.ValidateConfirmation(&first, enrollment, assignment); err != nil {
		t.Fatalf("same-source correction: %v", err)
	}
	for _, version := range []struct {
		cost Cost
		want int64
	}{{first, 12000}, {corrected, 14000}} {
		if cents, applies := version.cost.PersonalDeduction(); cents != version.want || !applies {
			t.Fatalf("revision %s: got %d %v, want %d true", version.cost.Revision, cents, applies, version.want)
		}
	}
	otherAssignment := assignment
	otherAssignment.ID = foundation.NewID()
	moved := corrected
	moved.Assignment = otherAssignment.ID
	requireFault(t, moved.ValidateConfirmation(&first, enrollment, otherAssignment), "BENEFIT_COST_ASSIGNMENT_FIXED")

	_, err = corrected.Withdraw(first.Revision, foundation.NewID())
	requireFault(t, err, "BENEFIT_COST_CHANGED")
	withdrawn, err := corrected.Withdraw(corrected.Revision, foundation.NewID())
	if err != nil {
		t.Fatal(err)
	}
	if withdrawn.Status != CostWithdrawn || withdrawn.ID != first.ID || withdrawn.Key != first.Key ||
		withdrawn.Previous != corrected.Revision || withdrawn.AssignmentSource != corrected.AssignmentSource || withdrawn.Shares != nil {
		t.Fatalf("withdrawal did not retain the original identity and predecessor: %+v", withdrawn)
	}
	if cents, applies := withdrawn.PersonalDeduction(); applies || cents != 0 || corrected.Shares.PersonalCents != 14000 {
		t.Fatalf("withdrawal or original amounts: %d %v %+v", cents, applies, corrected.Shares)
	}
	requireFault(t, duplicate.ValidateConfirmation(&withdrawn, enrollment, assignment), "BENEFIT_COST_CHANGED")
}

func testEnrollment() Enrollment {
	return Enrollment{
		ID: foundation.NewID(), Revision: foundation.NewID(), Person: foundation.NewID(), Option: foundation.NewID(),
		Effective: foundation.Period{From: "2027-06-01", Until: "2027-07-01"},
	}
}

func requireFault(t *testing.T, err error, code string) {
	t.Helper()
	var fault *foundation.Fault
	if !errors.As(err, &fault) || fault.Code != code {
		t.Fatalf("got %v, want %s", err, code)
	}
}
