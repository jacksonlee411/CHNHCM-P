package bootstrap

import (
	s "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"testing"
)

func TestGradeCreateDescriptionShape(t *testing.T) {
	const base = `{"code":"CHG1","name":"春禾职级","operationType":"CREATE"`
	for _, suffix := range []string{`}`, `,"description":""}`, `,"description":"说明"}`} {
		if err := staffingShape([]byte(base+suffix), s.Grade, "CREATE"); err != nil {
			t.Fatal(err)
		}
	}
	if err := staffingShape([]byte(base+`,"description":null}`), s.Grade, "CREATE"); err == nil {
		t.Fatal("null must not be treated as an omitted description")
	}
	clear := []byte(`{"expectedSourceVersion":"v","expectedRecordRevision":"r","changes":{"description":null}}`)
	if err := staffingShape(clear, s.Grade, "CORRECT"); err != nil {
		t.Fatal(err)
	}
}
