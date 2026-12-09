package postgres

import (
	"slices"
	"testing"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestPaySourceFieldsFollowObjectAndCurrentRights(t *testing.T) {
	id := foundation.NewID
	instance, enterprise := id(), id()
	g := &guard{p: access.Principal{InstanceID: instance}, sourceEnterprise: enterprise}
	fact := access.PaySourceFact{InstanceID: instance, EnterpriseID: enterprise, Kind: "graderate", ObjectID: id(), BusinessAt: "2028-04-01", SourceVersion: id(), RecordID: id(), Revision: id()}
	grant := func(kind, scope, action string, fields ...string) access.Grant {
		return access.Grant{ScopeKind: kind, ScopeID: scope, Action: action, ReadFields: fields}
	}
	company := grant("enterprise", enterprise, "graderate.read", "minimum")
	band := grant("graderate", fact.ObjectID, "graderate.read", "minimum", "maximum")
	history := grant("graderate", fact.ObjectID, "graderate.history.read", "maximum", "guidance")
	g.grants = []access.Grant{company, band, history, grant("graderate", id(), "graderate.read", "guidance")}
	check := func(f access.PaySourceFact, past bool, want ...string) {
		t.Helper()
		got, err := access.PaySourceRead(t.Context(), g, f, past)
		if err != nil || got.Allowed != (len(want) > 0) || !slices.Equal(got.ReadFields, want) || len(got.WriteFields) > 0 {
			t.Fatalf("got %+v, %v; want %v", got, err, want)
		}
	}
	check(fact, false, "maximum", "minimum")
	check(fact, true, "maximum")
	other := fact
	other.ObjectID = id()
	check(other, false, "minimum")
	check(other, true)
	malformed := fact
	malformed.BusinessAt = "2028-02-30"
	check(malformed, false)
	malformed = fact
	malformed.InstanceID = id()
	check(malformed, false)
	malformed = fact
	malformed.EnterpriseID = id()
	check(malformed, false)
	g.grants = []access.Grant{company, history}
	check(fact, false, "minimum")
	check(fact, true)
	// Revalidate only the historical fields that were returned. An unrelated
	// current-read maximum can expire while the historical minimum stays live.
	for _, usedExpires := range []bool{false, true} {
		h := &guard{p: g.p, sourceEnterprise: enterprise}
		minimum := grant("graderate", fact.ObjectID, "graderate.read", "minimum")
		maximum := grant("graderate", fact.ObjectID, "graderate.read", "maximum")
		past := grant("graderate", fact.ObjectID, "graderate.history.read", "minimum")
		end := time.Now().Add(time.Hour)
		h.windows = []timedGrant{{permission: minimum}, {permission: maximum, until: end}, {permission: past}}
		if usedExpires {
			h.windows[0].until = end
		}
		h.selectAt(time.Now())
		d, err := access.PaySourceRead(t.Context(), h, fact, true)
		if err != nil || !slices.Equal(d.ReadFields, []string{"minimum"}) {
			t.Fatal(d, err)
		}
		h.selectAt(end)
		h.changedWindow = true
		if err := h.ValidateUse(); (err != nil) != usedExpires {
			t.Fatalf("usedExpires=%t: %v", usedExpires, err)
		}
	}
	g.grants = []access.Grant{band}
	for _, in := range []access.Intent{{Kind: "object", Action: "graderate.read", EnterpriseID: enterprise},
		{Kind: "pay-source-entry", Action: "graderate.read", EnterpriseID: enterprise},
		{Kind: "pay-source", Action: "compplan.read", EnterpriseID: enterprise, PaySource: &fact}} {
		if g.evaluate(in).Allowed {
			t.Fatalf("incomplete source request admitted: %s", in.Kind)
		}
	}
}
