//go:build integration

package bootstrap

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	c "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	t "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// ImportAssessmentFixture is called by the temporary profile tool only.
// The operator and authority uses are resolved in the target test instance.
func (rt *Runtime) ImportAssessmentFixture(ctx context.Context, kind, assignment, employer, candidate string) (any, error) {
	if !f.ValidID(assignment) || !f.ValidID(employer) || (kind != "tax" && kind != "contribution" && kind != "publication") {
		return nil, fmt.Errorf("invalid historical fixture")
	}
	login, e := rt.Access.Login(ctx, a.LoginInput{Login: "admin", Password: "admin1234567"}, f.NewID())
	if e != nil {
		return nil, e
	}
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/fixture?month=2027-04", nil)
	req.SetPathValue("assignmentId", assignment)
	req.AddCookie(&http.Cookie{Name: cookieName, Value: login.Token})
	req.Header.Set("X-CSRF-Token", login.Principal.CSRF)
	req.Header.Set("X-CHNHCM-Request-ID", f.NewID())
	defer rt.Access.Logout(ctx, credentials(req))
	api := &API{Runtime: rt}
	action := kind + ".assess"
	if kind == "publication" {
		action = "tax.assess"
	}
	return api.withPost(req, action, "amount", false, func(ctx context.Context, u assignmentSession) (any, error) {
		if u.post.Employer != employer {
			return nil, statutoryMissing()
		}
		if kind == "publication" {
			if !f.ValidID(candidate) {
				return nil, statutoryMissing()
			}
			return rt.regular.payroll.ImportHistoryFixture(ctx, candidate, assignment)
		}
		role, gross := "contribution", "8000"
		if candidate == "dual" {
			gross = "16000"
		} else if candidate != "" {
			return nil, statutoryMissing()
		}
		if kind == "tax" {
			role = "withholding"
		}
		refs, e := api.authorityRefs(ctx, req, u, employer, role)
		if e != nil {
			return nil, e
		}
		output := map[string]any{}
		var previous string
		for _, name := range []string{"first", "current"} {
			evidence := "四月首版"
			if name == "current" {
				evidence = "四月更正版"
			}
			if kind == "tax" {
				v, e := rt.settlement.tax.Confirm(ctx, u.post.Person, assignment, u.month, u.subject, u.operator, f.NewID(), refs, t.Confirmation{Expected: previous, Authority: employer, Region: "合成地区", BasisKind: "SYNTHETIC", Evidence: evidence, Amount: "0", Gross: gross})
				if e != nil {
					return nil, e
				}
				output[name], previous = v, v.Revision
			} else {
				v, e := rt.settlement.contribution.Confirm(ctx, u.post.Person, assignment, u.month, u.subject, u.operator, f.NewID(), refs, c.Confirmation{Expected: previous, Authority: employer, Region: "合成地区", BasisKind: "SYNTHETIC", Evidence: evidence, Amount: "0", EmployerAmount: "0"})
				if e != nil {
					return nil, e
				}
				output[name], previous = v, v.Revision
			}
		}
		return output, nil
	})
}
