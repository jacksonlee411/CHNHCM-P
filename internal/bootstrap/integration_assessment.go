//go:build integration

package bootstrap

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	c "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	t "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// HistoricalPayrollSample describes synthetic originals for browser regression only.
type HistoricalPayrollSample struct {
	Payroll, Assignment, Employer, Candidate, Month, Gross, Personal, Previous, Actor, Period, Key string
}

// ImportAssessmentFixture is called by the temporary profile tool only.
// The operator and authority uses are resolved in the target test instance.
func (rt *Runtime) ImportAssessmentFixture(ctx context.Context, in HistoricalPayrollSample) (any, error) {
	kind, assignment, employer, candidate := in.Payroll, in.Assignment, in.Employer, in.Candidate
	single := in.Month != ""
	if !single {
		in.Month = "2027-04"
	}
	switch in.Month {
	case "2027-03", "2027-04", "2027-05", "2027-08":
	default:
		return nil, fmt.Errorf("invalid historical month")
	}
	if in.Actor == "" {
		in.Actor = "admin"
	}
	if in.Actor != "admin" && !strings.HasPrefix(in.Actor, "tax226-") && !strings.HasPrefix(in.Actor, "payroll226-") && !strings.HasPrefix(in.Actor, "sealer226-") {
		return nil, fmt.Errorf("invalid historical actor")
	}
	if !f.ValidID(assignment) || !f.ValidID(employer) || (kind != "tax" && kind != "contribution" && kind != "publication") {
		return nil, fmt.Errorf("invalid historical fixture")
	}
	login, e := rt.Access.Login(ctx, a.LoginInput{Login: in.Actor, Password: "admin1234567"}, f.NewID())
	if e != nil {
		return nil, e
	}
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/fixture?month="+in.Month, nil)
	req.SetPathValue("assignmentId", assignment)
	req.AddCookie(&http.Cookie{Name: cookieName, Value: login.Token})
	req.Header.Set("X-CSRF-Token", login.Principal.CSRF)
	req.Header.Set("X-CHNHCM-Request-ID", f.NewID())
	defer rt.Access.Logout(ctx, credentials(req))
	api := &API{Runtime: rt}
	if kind == "publication" && single {
		if !f.ValidID(in.Key) || !f.ValidID(in.Period) || !f.ValidID(candidate) {
			return nil, statutoryMissing()
		}
		return api.withAssignmentRequest(req, false, func(ctx context.Context, u assignmentSession) (any, error) {
			term, err := rt.settlement.assignmentAt(ctx, u, in.Month+"-01", false)
			if err != nil {
				return nil, err
			}
			if term.Employer != employer {
				return nil, statutoryMissing()
			}
			out, err := rt.regular.payroll.RestoreLegacyPublication(ctx, u.subject, assignment, in.Key, p.SettlementCommand{Period: in.Period, Candidate: candidate})
			if err != nil {
				return nil, err
			}
			if out.Person != term.Person || out.Month != in.Month {
				return nil, statutoryMissing()
			}
			return out, nil
		})
	}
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
		if single {
			if kind == "tax" {
				switch in.Gross {
				case "8000", "10000", "10300", "10500", "12000", "16000", "18000":
				default:
					return nil, statutoryMissing()
				}
				return rt.settlement.tax.Confirm(ctx, u.post.Person, assignment, u.month, u.subject, u.operator, f.NewID(), refs, t.Confirmation{Expected: in.Previous, Authority: employer, Region: "上海合成样本", BasisKind: "SYNTHETIC", Evidence: "切换前合成税务评估", Amount: "0", Gross: in.Gross})
			}
			if in.Personal != "0" && in.Personal != "1000" {
				return nil, statutoryMissing()
			}
			return rt.settlement.contribution.Confirm(ctx, u.post.Person, assignment, u.month, u.subject, u.operator, f.NewID(), refs, c.Confirmation{Expected: in.Previous, Authority: employer, Region: "上海合成样本", BasisKind: "SYNTHETIC", Evidence: "切换前合成缴费", Amount: in.Personal, EmployerAmount: "0"})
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
