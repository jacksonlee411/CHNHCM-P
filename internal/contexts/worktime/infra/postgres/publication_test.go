package postgres

import (
	"encoding/json"
	"strings"
	"testing"

	work "chnhcm.local/chnhcm/internal/contexts/worktime/public"
)

func TestConfirmationOnlyReadKeepsZeroAndRejectsWithdrawal(t *testing.T) {
	zero := 0
	ref := work.SourceRevision{Revision: "original", Days: &zero, Status: work.SourceConfirmed}
	legacy, err := confirmed(ref)
	if err != nil || legacy.Revision != ref.Revision || legacy.Days != 0 {
		t.Fatalf("explicit zero confirmation: %+v, %v", legacy, err)
	}
	body, err := json.Marshal(legacy)
	if err != nil || !strings.Contains(string(body), `"days":0`) {
		t.Fatalf("explicit zero response: %s, %v", body, err)
	}
	ref.Revision, ref.Previous, ref.Days, ref.Status = "withdrawal", "original", nil, work.SourceWithdrawn
	if _, err := confirmed(ref); err == nil {
		t.Fatal("withdrawal was exposed as a legacy confirmed quantity")
	}
}
