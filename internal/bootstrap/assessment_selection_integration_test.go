//go:build integration

package bootstrap_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"chnhcm.local/chnhcm/internal/bootstrap"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func checkSelectionSignal(t *testing.T, body []byte) {
	t.Helper()
	var result map[string]string
	must(t, json.Unmarshal(body, &result))
	if len(result) != 2 || result["code"] != "M11_ASSESSMENT_SELECTION" || result["message"] != "请按原件选择评估记录" {
		t.Fatal("unexpected selection result", result)
	}
}

func checkRepeatAssessment(t *testing.T, db *fixture, mux *http.Handler, clerk *browser,
	request func(*browser, string, string, any, any, int) []byte, path string, first tax.AssessmentRef, input tax.EvaluateRequest,
	propose func() p.Proposal, counts func() int) {
	t.Helper()
	get := func(extra string, status int) []byte {
		t.Helper()
		return request(clerk, path+extra, "", nil, nil, status)
	}
	original := func(id string) {
		t.Helper()
		var got struct{ Regular *struct{ Revision string } }
		must(t, json.Unmarshal(get("&revision="+id, 200), &got))
		if got.Regular == nil || got.Regular.Revision != id {
			t.Fatal("lost assessment", id)
		}
	}
	next := func() {
		t.Helper()
		proposal := propose()
		if proposal.ID == input.Proposal || proposal.Revision == input.Revision {
			t.Fatal("proposal reused")
		}
		input.Proposal, input.Revision = proposal.ID, proposal.Revision
	}
	seen := map[string]bool{first.ID: true}
	evaluate := func() tax.AssessmentRef {
		t.Helper()
		var actual, replay tax.AssessmentRef
		key := f.NewID()
		request(clerk, path, key, input, &actual, 200)
		if !f.ValidID(actual.ID) || seen[actual.ID] || actual.Tax != first.Tax || actual.Proposal != input.Proposal || actual.ProposalRevision != input.Revision || actual.Version != input.ExpectedVersion {
			t.Fatal("assessment identity", actual)
		}
		seen[actual.ID] = true
		before := counts()
		request(clerk, path, key, input, &replay, 200)
		if replay != actual || before != counts() {
			t.Fatal("replay changed assessment")
		}
		t.Log("assessment", input.Proposal, input.Revision, key, actual.ID)
		return actual
	}
	next()
	second := evaluate()
	before := counts()
	checkSelectionSignal(t, get("", 409))
	original(first.ID)
	original(second.ID)
	get("&revision=", 400)
	get("&revision="+first.ID+"&revision="+second.ID, 400)
	get("&revision="+f.NewID(), 404)
	saved := *mux
	defer func() { *mux = saved }()
	// The real guard grants both. Constrain a single original at its read boundary.
	for _, hidden := range []string{first.ID, second.ID} {
		var probe *deniedTaxOriginal
		*mux = bootstrap.RegularGuardTestMux(db.runtime, func(g a.Guard) a.Guard {
			probe = &deniedTaxOriginal{Guard: g, revision: hidden}
			return probe
		})
		if hidden == second.ID {
			get("", 404)
			if probe == nil || !probe.denied {
				t.Fatal("latest original was not checked")
			}
			original(first.ID)
		} else {
			checkSelectionSignal(t, get("", 409))
		}
		get("&revision="+hidden, 404)
	}
	private := f.Fail(409, "M11_ASSESSMENT_SELECTION", "private")
	late := f.Fail(403, "PRIVATE", "private-late")
	for _, cause := range []error{private, errors.Join(private, late), errors.Join(late, private)} {
		*mux = bootstrap.GuardFailureMux(db.runtime, cause)
		if raw := get("", 503); bytes.Contains(raw, []byte(private.Code)) || bytes.Contains(raw, []byte("private")) {
			t.Fatal("guard construction exposed", string(raw))
		}
		hits := 0
		*mux = bootstrap.RegularGuardTestMux(db.runtime, func(g a.Guard) a.Guard {
			return originalFinish{g, func() error { hits++; return cause }}
		})
		raw := get("", 503)
		if hits != 1 || bytes.Contains(raw, []byte(private.Code)) || bytes.Contains(raw, []byte("private")) {
			t.Fatal("terminal fault exposed", hits, string(raw))
		}
	}
	*mux = saved
	func() {
		defer bootstrap.AbortOriginalCommitForTest(db.runtime)()
		get("", 503)
	}()
	if counts() != before {
		t.Fatal("assessment read changed data")
	}
	next()
	before = counts()
	wrong := input
	wrong.ExpectedVersion++
	request(clerk, path, f.NewID(), wrong, nil, 409)
	wrong = input
	wrong.OpeningRevision = f.NewID()
	request(clerk, path, f.NewID(), wrong, nil, 409)
	if counts() != before {
		t.Fatal("stale selection changed data")
	}
	third := evaluate()
	repeat := evaluate()
	if third.Member == repeat.Member {
		t.Fatal("reused member on reassessment")
	}
	for id := range seen {
		original(id)
	}
	checkSelectionSignal(t, get("", 409))
}
