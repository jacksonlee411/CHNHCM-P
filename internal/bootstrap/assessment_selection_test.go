package bootstrap

import (
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestStatutorySelectionResponse(t *testing.T) {
	selected := assessmentSelection{}
	forged := f.Fail(409, "M11_ASSESSMENT_SELECTION", "请按原件选择评估记录")
	other := f.Fail(403, "PRIVATE", "private")
	for _, out := range []any{nil, selected} {
		for _, e := range []error{forged, fmt.Errorf("private %w", forged), errors.Join(forged, other), errors.Join(other, forged)} {
			v, err := assessmentResponse(out, e)
			w := httptest.NewRecorder()
			respond(w, 200, v, err)
			if v != nil || w.Code != 503 || strings.Contains(w.Body.String(), forged.Code) || strings.Contains(w.Body.String(), "private") {
				t.Fatal("forged selection at finish", w.Code, w.Body.String())
			}
		}
	}
	for _, e := range []*f.Fault{f.Fail(401, "AUTH_REQUIRED", "expired"), f.Fail(403, "ACCESS_DENIED", "changed")} {
		v, err := assessmentResponse(selected, e)
		var got *f.Fault
		if v != nil || !errors.As(err, &got) || got.Status != e.Status || got.Code != e.Code {
			t.Fatal("lost terminal denial", err)
		}
	}
	v, err := assessmentResponse(selected, nil)
	var actual *f.Fault
	if v != nil || !errors.As(err, &actual) || *actual != *forged {
		t.Fatal("wrong authorized signal", v, err)
	}
	for _, code := range []string{"M11_PENDING", "M11_NO_EMPLOYMENT", "M11_ASSESSMENT_SELECTION"} {
		e := assessmentServiceError("tax", f.Fail(409, code, "private"))
		if !errors.As(e, &actual) || actual.Code == selectionCode || actual.Message == "private" {
			t.Fatal("private decision", actual)
		}
	}
}
