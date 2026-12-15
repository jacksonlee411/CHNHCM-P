package bootstrap

import (
	"context"
	"errors"
	"net/http"
	"time"

	c "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	t "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

func assessmentHidden(e error) bool {
	var fault *f.Fault
	return errors.As(e, &fault) && (fault.Status == 403 || fault.Status == 404)
}

// Resolve an empty account through its own directory. An unrelated payroll
// role cannot turn a hidden summary into an invitation to determine it again.
func (u statutorySession) assessmentPerson(ctx context.Context, kind, assignment, month string) (string, error) {
	day := month + "-01"
	if kind == "tax" {
		page, e := u.tax.Choices(ctx, t.Browse{Purpose: "assignment", Assignment: assignment, BusinessAt: day, Page: 1})
		if assessmentHidden(e) {
			return "", nil
		}
		if e != nil {
			return "", e
		}
		for _, row := range page.Items {
			if row.Assignment == assignment {
				return row.Person, nil
			}
		}
		return "", nil
	}
	seen := map[string]bool{}
	for _, grant := range u.g.Grants() {
		id := grant.StatutoryTargetID
		if grant.Action != "contribution.read" || !f.ValidID(id) || seen[id] {
			continue
		}
		seen[id] = true
		page, e := u.social.Choices(ctx, u.g, c.Browse{Purpose: "assignment", Account: id, Assignment: assignment, BusinessAt: day, Page: 1})
		if assessmentHidden(e) {
			continue
		}
		if e != nil {
			return "", e
		}
		for _, row := range page.Items {
			if row.Assignment == assignment {
				return row.Person, nil
			}
		}
	}
	return "", nil
}

func (api *API) readAssessment(ctx context.Context, u statutorySession, r *http.Request, kind string) (any, error) {
	assignment, month, ref := r.PathValue("assignmentId"), u.q.Get("month"), u.q.Get("revision")
	if !f.ValidID(assignment) || month == "" {
		return nil, badLocation()
	}
	if kind == "tax" {
		v, found, e := u.tax.AssignmentAssessment(ctx, assignment, month, ref)
		if assessmentHidden(e) {
			return nil, statutoryMissing()
		}
		if e != nil {
			return nil, e
		}
		if found {
			return map[string]any{"record": nil, "regular": v}, nil
		}
	} else {
		v, e := u.social.Assessment(ctx, u.g, c.AssessmentQuery{Month: month, Assignment: assignment, Revision: ref})
		if e == nil {
			return map[string]any{"record": nil, "regular": v}, nil
		}
		if !assessmentHidden(e) {
			return nil, e
		}
	}
	reg := api.Runtime.regular
	if ref == "" {
		person, e := u.assessmentPerson(ctx, kind, assignment, month)
		if e != nil {
			return nil, e
		}
		if person != "" {
			if kind == "tax" {
				found, e := reg.taxes.HasRegular(ctx, person, month)
				if e != nil {
					return nil, e
				}
				if found {
					return nil, statutoryMissing()
				}
				old, e := reg.taxes.Current(ctx, person, month)
				if e != nil {
					return nil, e
				}
				if old == nil {
					return map[string]any{"record": nil}, nil
				}
			} else {
				old, e := reg.contributions.Current(ctx, person, month)
				if e != nil {
					return nil, e
				}
				if old == nil {
					return map[string]any{"record": nil}, nil
				}
				found, e := reg.contributions.IsRegular(ctx, person, month, "")
				if e != nil {
					return nil, e
				}
				if found {
					return nil, statutoryMissing()
				}
			}
		}
	}

	// Historical payroll originals have a separate, pre-existing read contract.
	// Recheck the person-month under its writer lock before using that contract.
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, e
	}
	s := api.Runtime.settlement
	g, e := s.guard(ctx, tx, credentials(r))
	if e != nil {
		return nil, e
	}
	ctx = dbtx.With(g.Bind(ctx), tx)
	ent, e := s.enterprise.StaffingEnterprise(ctx, false)
	if e != nil {
		return nil, e
	}
	old := assignmentSession{assignment: assignment, month: month, enterprise: ent.ID, guard: g, subject: g.Principal().ID, operator: g.Principal().Login, today: time.Now().In(f.Shanghai).Format(time.DateOnly)}
	out, e := api.withLegacyPost(ctx, old, r, kind+".assess", "amount", ref != "", func(ctx context.Context, v assignmentSession) (any, error) {
		return api.legacyAssessment(ctx, v, kind, ref)
	})
	if assessmentHidden(e) {
		return nil, statutoryMissing()
	}
	if e != nil {
		return nil, e
	}
	return out, g.ValidateUse()
}
