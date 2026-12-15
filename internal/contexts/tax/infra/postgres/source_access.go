package postgres

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

// Restrict an indefinite personal source to its tax year for the M04
// census. Never treat a person's future posts as earlier employment.
func yearPeriod(v f.Period) (f.Period, error) {
	if !v.Valid() {
		return v, pending()
	}
	year, _ := strconv.Atoi(v.From[:4])
	if year >= 9999 {
		return v, pending()
	}
	end := fmt.Sprintf("%04d-01-01", year+1)
	if v.Until == "" || v.Until > end {
		v.Until = end
	}
	return v, nil
}

func (op *Operator) owner(ctx context.Context, scope string) (string, error) {
	if !f.ValidID(scope) {
		return "", denied()
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return "", err
	}
	var owner string
	err = tx.QueryRow(ctx, `SELECT authority_id::text FROM tax.withholding_scope WHERE instance_id=$1 AND id=$2`, op.Instance, scope).Scan(&owner)
	return owner, originalError(err)
}

func (op *Operator) priorAccess(ctx context.Context, orig p.Source, verb string) error {
	action := actionFor(orig.Kind, verb)
	if err := op.permit(ctx, orig, orig.Revision, action); err != nil {
		return err
	}
	if orig.Action == "delete" {
		if !f.ValidID(orig.Previous) {
			return denied()
		}
		before, err := op.Source(ctx, orig.Kind, orig.ID, orig.Previous)
		if err != nil {
			return err
		}
		if before.Action == "delete" || before.Scope != orig.Scope || before.Person != orig.Person || before.Period != orig.Period {
			return denied()
		}
		return op.priorAccess(ctx, before, verb)
	}
	if setup(orig.Kind) {
		uses, err := op.principal(ctx, orig.Revision)
		if err != nil {
			return err
		}
		if len(uses) == 0 {
			return pending()
		}
		for _, use := range uses {
			orig.Period = use.Period
			if err = op.permit(ctx, orig, use.PurposeVersion, action); err != nil {
				return err
			}
		}
		return nil
	}
	if _, err := op.directory.People.StatutoryPerson(ctx, orig.Person); err != nil {
		return err
	}
	spans, err := op.sourceSlices(ctx, orig.Revision)
	if err != nil {
		return err
	}
	for _, span := range spans {
		if !span.Valid() || span.Employer != orig.Authority || !span.Overlaps(orig.Period) {
			return denied()
		}
		v := orig
		v.Period = span.Period
		if err = op.permit(ctx, v, span.Source, action); err != nil {
			return err
		}
	}
	return nil
}

func (op *Operator) authorize(ctx context.Context, kind string, in p.SourceCommand, old *p.Source) (p.SourceAuthority, error) {
	var result p.SourceAuthority
	if old != nil {
		if old.Kind != kind {
			return result, denied()
		}
		if err := op.priorAccess(ctx, *old, in.Action); err != nil {
			return result, err
		}
		if in.Action == "delete" || old.Revision != in.Expected {
			return p.SourceAuthority{Authority: old.Authority, Scope: old.Scope, Person: old.Person}, nil
		}
	}
	v := p.Source{Kind: kind, SourceValue: in.SourceValue}
	action := actionFor(kind, in.Action)
	if setup(kind) {
		if v.Person != "" || !f.ValidID(v.PurposeVersion) || !f.ValidID(v.Authority) {
			return result, pending()
		}
		if err := op.permit(ctx, v, v.PurposeVersion, action); err != nil {
			return result, err
		}
		uses, err := op.principalUses(ctx, v.Authority, v.Period, v.PurposeVersion)
		if err != nil {
			return result, err
		}
		for _, use := range uses {
			v.Period = use.Period
			if err = op.permit(ctx, v, use.PurposeVersion, action); err != nil {
				return result, err
			}
		}
		return p.SourceAuthority{Authority: v.Authority, Purposes: uses}, nil
	}
	if err := op.permit(ctx, v, v.Scope, action); err != nil {
		return result, err
	}
	owner, err := op.owner(ctx, v.Scope)
	if err != nil {
		return result, err
	}
	if v.Authority != "" && owner != v.Authority {
		return result, pending()
	}
	if _, err = op.directory.People.StatutoryPerson(ctx, v.Person); err != nil {
		return result, err
	}
	window, err := yearPeriod(v.Period)
	if err != nil {
		return result, err
	}
	spans, err := op.employment(ctx, v.Person, owner, window)
	if err != nil {
		return result, err
	}
	result = p.SourceAuthority{Authority: owner, Person: v.Person, Scope: v.Scope, Assignments: spans}
	for _, span := range spans {
		v.Period = span.Period
		if err = op.permit(ctx, v, span.Source, action); err != nil {
			return result, err
		}
		if v.Identity != nil && span.Assignment == v.Identity.Assignment {
			if result.AssignmentSource != "" && result.AssignmentSource != span.Source {
				return result, pending()
			}
			result.AssignmentSource = span.Source
		}
	}
	if v.Identity != nil && result.AssignmentSource == "" {
		return result, pending()
	}
	return result, nil
}

func (op *Operator) original(ctx context.Context, kind, id, revision string) (p.Source, error) {
	v, err := op.Source(ctx, kind, id, revision)
	if err != nil {
		return p.Source{}, err
	}
	if err = op.priorAccess(ctx, v, ""); err != nil {
		return p.Source{}, err
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return p.Source{}, err
	}
	var replaced bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM tax.source_record WHERE instance_id=$1 AND previous=$2)`, op.Instance, v.Revision).Scan(&replaced)
	if err != nil {
		return p.Source{}, err
	}
	if !replaced && v.Action != "delete" {
		for _, verb := range []string{"correct", "delete"} {
			e := op.priorAccess(ctx, v, verb)
			if e != nil && !unavailable(e) {
				return p.Source{}, e
			}
			v.Capabilities[verb] = p.Capability{Allowed: e == nil}
		}
	}
	return v, nil
}

func (op *Operator) OriginalSource(ctx context.Context, kind, id, revision string) (p.Source, error) {
	v, err := op.original(ctx, kind, id, revision)
	if unavailable(err) {
		return p.Source{}, denied()
	}
	return v, err
}

func (op *Operator) Change(ctx context.Context, kind, key string, in p.SourceCommand) (p.Source, error) {
	if !slices.Contains([]string{"policy", "registration", "deduction", "opening", "identity"}, kind) {
		return p.Source{}, pending()
	}
	v, err := op.Maintain(ctx, op.authorize, op.guard.Principal().ID, key, kind, in)
	if err != nil {
		return p.Source{}, err
	}
	return op.OriginalSource(ctx, kind, v.ID, v.Revision)
}
