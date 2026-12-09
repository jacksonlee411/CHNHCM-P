package public

import (
	"context"
	"slices"

	"chnhcm.local/chnhcm/internal/foundation"
)

// PaySourceFact is resolved by the owner in the business transaction.
// Historical reads name the originally adopted version of the same object.
type PaySourceFact struct {
	InstanceID, EnterpriseID, Kind, ObjectID      string
	BusinessAt, SourceVersion, RecordID, Revision string
}

func IsPaySourceKind(kind string) bool {
	return kind == "compplan" || kind == "graderate" || kind == "grade"
}

func (f PaySourceFact) Valid(instance string) bool {
	return f.InstanceID == instance && foundation.ValidID(instance) && foundation.ValidID(f.EnterpriseID) &&
		IsPaySourceKind(f.Kind) && foundation.ValidID(f.ObjectID) && foundation.ValidDate(f.BusinessAt) &&
		foundation.ValidID(f.SourceVersion) && foundation.ValidID(f.RecordID) && foundation.ValidID(f.Revision)
}

func PaySourceRead(ctx context.Context, guard Guard, fact PaySourceFact, history bool) (Decision, error) {
	if !fact.Valid(guard.Principal().InstanceID) {
		return Decision{}, nil
	}
	in := Intent{Kind: "pay-source", Action: fact.Kind + ".read", EnterpriseID: fact.EnterpriseID, PaySource: &fact}
	current, err := guard.Decide(ctx, in)
	if err != nil || !current.Allowed || !history {
		return current, err
	}
	in.Action = fact.Kind + ".history.read"
	past, err := guard.Decide(ctx, in)
	if err != nil || !past.Allowed {
		return Decision{}, err
	}
	fields := slices.DeleteFunc(slices.Clone(current.ReadFields), func(s string) bool { return !slices.Contains(past.ReadFields, s) })
	return Decision{Allowed: len(fields) > 0, ReadFields: fields}, nil
}

// PaySourceEntry grants navigation only. Each row requires PaySourceRead.
func PaySourceEntry(ctx context.Context, guard Guard, enterpriseID, kind string) (bool, error) {
	if !IsPaySourceKind(kind) || !foundation.ValidID(enterpriseID) {
		return false, nil
	}
	d, err := guard.Decide(ctx, Intent{Kind: "pay-source-entry", EnterpriseID: enterpriseID, Action: kind + ".read", PermissionOnly: true})
	return d.Allowed, err
}
