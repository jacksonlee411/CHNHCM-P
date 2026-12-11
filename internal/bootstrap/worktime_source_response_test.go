package bootstrap

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	work "chnhcm.local/chnhcm/internal/contexts/worktime/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestWorktimeSourceProjectionRequiresReadBeforeMissing(t *testing.T) {
	for _, status := range []work.SourceStatus{work.SourceMissing, work.SourceConfirmed, work.SourceWithdrawn} {
		response, err := projectWorktimeSource(work.SourceRevision{Status: status}, worktimeSourceRead{})
		var fault *foundation.Fault
		if response != nil || !errors.As(err, &fault) || fault.Status != 403 {
			t.Fatalf("denied %s: %+v, %v", status, response, err)
		}
	}
	response, err := projectWorktimeSource(work.SourceRevision{Status: work.SourceMissing}, worktimeSourceRead{allowed: true})
	if response != nil || err != nil {
		t.Fatalf("authorized empty read: %+v, %v", response, err)
	}
}

func TestWorktimeSourceProjectionOmitsAmountsAndExactRelatedOriginals(t *testing.T) {
	days := 2
	source := work.SourceRevision{
		Status: work.SourceConfirmed, Revision: "attendance-original", Previous: "previous-original", Version: 3,
		Kind: "attendance", Month: "2027-06", Assignment: "selected-assignment", AssignmentSource: "assignment-original",
		Person: "person-id", Unit: "DAY", Days: &days, Dates: []string{"2027-06-02", "2027-06-04"},
		Coverage:        []foundation.Period{{From: "2027-06-01", Until: "2027-07-01"}},
		AbsenceCoverage: "absence-original", Operator: "合成经办", RecordedAt: "2027-06-30T02:00:00Z",
	}
	redacted := worktimeSourceJSON(t, source, worktimeSourceRead{
		allowed: true, dates: true, previous: "another-attendance", absence: "another-absence",
	})
	want := map[string]any{
		"status": "confirmed", "revision": "attendance-original", "kind": "attendance", "month": "2027-06",
		"assignmentId": "selected-assignment",
	}
	if !reflect.DeepEqual(redacted, want) {
		t.Fatalf("restricted original: got %v, want %v", redacted, want)
	}
	quantityOnly := worktimeSourceJSON(t, source, worktimeSourceRead{allowed: true, quantity: true})
	if _, exposed := quantityOnly["dates"]; exposed || quantityOnly["days"] != float64(2) {
		t.Fatalf("quantity without date permission: %v", quantityOnly)
	}
	quantity := worktimeSourceJSON(t, source, worktimeSourceRead{allowed: true, quantity: true, dates: true})
	if quantity["days"] != float64(2) || !reflect.DeepEqual(quantity["dates"], []any{"2027-06-02", "2027-06-04"}) {
		t.Fatalf("authorized quantity and dates: %v", quantity)
	}
	if _, exposed := quantity["absenceCoverage"]; exposed {
		t.Fatalf("attendance quantity revealed the absence original: %v", quantity)
	}
	related := worktimeSourceJSON(t, source, worktimeSourceRead{
		allowed: true, previous: source.Previous, absence: source.AbsenceCoverage, operator: true, recordedAt: true,
	})
	if related["previous"] != source.Previous || related["absenceCoverage"] != source.AbsenceCoverage ||
		related["operator"] != source.Operator || related["recordedAt"] != source.RecordedAt {
		t.Fatalf("separately authorized related originals and metadata: %v", related)
	}
	if _, exposed := related["days"]; exposed {
		t.Fatalf("related original permission revealed the attendance quantity: %v", related)
	}
}

func TestWorktimeSourceProjectionKeepsConfirmedZeroAndWithdrawalDistinct(t *testing.T) {
	zero := 0
	read := worktimeSourceRead{allowed: true, quantity: true, dates: true, previous: "confirmation"}
	confirmed := work.SourceRevision{Status: work.SourceConfirmed, Revision: "confirmation", Days: &zero, Unit: "DAY"}
	response := worktimeSourceJSON(t, confirmed, read)
	if response["status"] != "confirmed" || response["days"] != float64(0) || response["unit"] != "DAY" {
		t.Fatalf("confirmed zero: %v", response)
	}
	withdrawn := work.SourceRevision{Status: work.SourceWithdrawn, Revision: "withdrawal", Previous: confirmed.Revision}
	response = worktimeSourceJSON(t, withdrawn, read)
	if response["status"] != "withdrawn" || response["revision"] != "withdrawal" || response["previous"] != confirmed.Revision {
		t.Fatalf("withdrawal: %v", response)
	}
	for _, field := range []string{"days", "unit", "dates", "absenceCoverage"} {
		if _, exposed := response[field]; exposed {
			t.Fatalf("withdrawal exposed %s: %v", field, response)
		}
	}
}

func worktimeSourceJSON(t *testing.T, source work.SourceRevision, read worktimeSourceRead) map[string]any {
	t.Helper()
	record, err := projectWorktimeSource(source, read)
	if err != nil || record == nil {
		t.Fatalf("project source: %+v, %v", record, err)
	}
	body, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	var projected map[string]any
	if err := json.Unmarshal(body, &projected); err != nil {
		t.Fatal(err)
	}
	return projected
}
