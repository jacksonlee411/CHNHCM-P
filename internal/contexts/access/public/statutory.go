package public

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"chnhcm.local/chnhcm/internal/foundation"
)

// OptionalText distinguishes omission from an explicit null or empty value.
type OptionalText string

func (s *OptionalText) UnmarshalJSON(data []byte) error {
	var v string
	if err := json.Unmarshal(data, &v); err != nil || v == "" {
		return errors.New("expected nonempty text")
	}
	*s = OptionalText(v)
	return nil
}

// StatutoryFact is supplied by the owning domain from the original, its
// original period, or a separately validated proposal, never from HTTP.
type StatutoryFact struct {
	InstanceID, EnterpriseID, ScopeKind, ScopeID, PersonID string
	RecordID, Revision, SourceVersion, BusinessAt          string
	Period                                                 foundation.Period
}

func StatutoryEntry(ctx context.Context, guard Guard, enterpriseID, action string) (bool, error) {
	if guard == nil || !foundation.ValidID(enterpriseID) || !slices.Contains([]string{"tax.read", "tax.setup.read", "contribution.read", "contribution.setup.read"}, action) {
		return false, nil
	}
	d, err := guard.Decide(ctx, Intent{Kind: "statutory-entry", EnterpriseID: enterpriseID, Action: action})
	return d.Allowed, err
}

func StatutoryAccess(ctx context.Context, guard Guard, action string, fact StatutoryFact, changedFields []string) (Decision, error) {
	if guard == nil || !fact.Valid(guard.Principal().InstanceID) {
		return Decision{}, nil
	}
	return guard.Decide(ctx, Intent{Kind: "statutory", EnterpriseID: fact.EnterpriseID, Action: action, Statutory: &fact, Fields: slices.Clone(changedFields)})
}

func (f StatutoryFact) Valid(instance string) bool {
	if !foundation.ValidID(instance) || f.InstanceID != instance || !foundation.ValidID(f.EnterpriseID) || !foundation.ValidID(f.ScopeID) ||
		!foundation.ValidID(f.SourceVersion) || !foundation.ValidDate(f.BusinessAt) || !f.Period.Valid() {
		return false
	}
	if (f.RecordID != "" || f.Revision != "") && (!foundation.ValidID(f.RecordID) || !foundation.ValidID(f.Revision)) {
		return false
	}
	switch f.ScopeKind {
	case "tax_principal", "contribution_principal":
		return f.PersonID == ""
	case "tax_withholding", "contribution_account":
		return foundation.ValidID(f.PersonID)
	}
	return false
}
