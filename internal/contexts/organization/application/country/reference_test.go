package country

import (
	"context"
	"errors"
	"testing"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/organization/domain/country"
	"chnhcm.local/chnhcm/internal/foundation"
)

// Only the clock, source and granted fields are synthetic. ResolveCountries
// decides whether a reference needs history rights and which revision to adopt.
type referenceSample struct {
	access.Guard
	state         State
	read, history []string
}

func (s *referenceSample) Access() access.Guard { return s }
func (s *referenceSample) Decide(_ context.Context, in access.Intent) (access.Decision, error) {
	var fields []string
	if in.Kind == "country-catalog" {
		switch in.Action {
		case "country.read":
			fields = s.read
		case "country.history.read":
			fields = s.history
		}
	}
	return access.Decision{Allowed: len(fields) > 0, ReadFields: fields}, nil
}

func (*referenceSample) Now(context.Context) (time.Time, error) {
	return time.Date(2026, 12, 15, 9, 0, 0, 0, foundation.Shanghai), nil
}
func (s *referenceSample) LockReference(_ context.Context, kind, id string) error {
	if kind != "country" || id != s.state.Timeline.ID {
		return errors.New("unexpected reference lock")
	}
	return nil
}
func (s *referenceSample) Country(_ context.Context, id, source string) (State, error) {
	if id != s.state.Timeline.ID || source != "" && source != s.state.Timeline.Source {
		return State{}, errors.New("unexpected country source")
	}
	return s.state, nil
}

func TestCountryAdoptionChecksRecordIdentityAndHistoryFields(t *testing.T) {
	first := d.Record{ID: foundation.NewID(), Revision: foundation.NewID(), Date: "1900-01-01", State: "active", Data: d.Data{Name: "原名称"}}
	next := d.Record{ID: foundation.NewID(), Revision: foundation.NewID(), Date: "2026-12-15", State: "active", Data: d.Data{Name: "新名称"}}
	const at = "2026-12-01"
	all := []string{"name", "state", "effectiveDate"}
	for _, tc := range []struct {
		name          string
		split         bool
		read, history []string
		wantDenied    bool
	}{
		{"same record without history or code", false, all, nil, false},
		{"different record without history", true, all, nil, true},
		{"different record with history", true, all, all, false},
		{"missing historical state", true, all, []string{"name", "effectiveDate"}, true},
		{"missing historical date", true, all, []string{"name", "state"}, true},
		{"missing historical name", true, all, []string{"state", "effectiveDate"}, true},
		{"history cannot replace current read", true, nil, all, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &referenceSample{read: tc.read, history: tc.history}
			timeline := d.Timeline{ID: foundation.NewID(), First: first.Date, Source: foundation.NewID(), Records: []d.Record{first}}
			if tc.split {
				timeline.Records[0].End = next.Date
				timeline.Records = append(timeline.Records, next)
			}
			s.state.Timeline = timeline
			adopted, err := ResolveCountries(t.Context(), s, []ReferenceRequest{{CountryID: timeline.ID, Date: at}})
			if tc.wantDenied {
				var fault *foundation.Fault
				if !errors.As(err, &fault) || fault.Code != "ACCESS_DENIED" || len(adopted) != 0 {
					t.Fatalf("adopted = %+v, error = %v", adopted, err)
				}
				return
			}
			want := d.Adoption{ObjectID: timeline.ID, Date: at, SourceVersion: timeline.Source, RecordID: first.ID, Revision: first.Revision}
			if err != nil || len(adopted) != 1 || adopted[0] != want {
				t.Fatalf("adopted = %+v, error = %v, want %+v", adopted, err, want)
			}
			s.history = all
			name, err := ProjectCountry(t.Context(), s, adopted[0])
			if err != nil || name == nil || *name != first.Data.Name {
				t.Fatalf("original name = %v, error = %v", name, err)
			}
			s.history = nil
			if name, err := ProjectCountry(t.Context(), s, adopted[0]); err != nil || name != nil {
				t.Fatalf("name after withdrawal = %v, error = %v", name, err)
			}
		})
	}
}
