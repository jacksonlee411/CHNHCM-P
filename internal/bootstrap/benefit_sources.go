package bootstrap

import (
	"context"
	"net/http"
	"slices"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	b "chnhcm.local/chnhcm/internal/contexts/benefits/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

type personalCostSource struct {
	ID            string       `json:"id"`
	Revision      string       `json:"revision"`
	Previous      string       `json:"previous,omitempty"`
	Assignment    string       `json:"assignmentId"`
	Month         string       `json:"month"`
	BusinessAt    string       `json:"businessAt"`
	Status        b.CostStatus `json:"status"`
	Currency      string       `json:"currency,omitempty"`
	PersonalCents *int64       `json:"personalCents,omitempty"`
	RecordedAt    *time.Time   `json:"recordedAt,omitempty"`
}

type personalCostSourceList struct {
	Records []personalCostSource `json:"records"`
}

func (api *API) benefitSourceRoutes(mux *http.ServeMux) {
	const path = "/api/v1/benefits/assignments/{assignmentId}/personal-costs"
	mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
		v, err := api.withAssignmentSource(r, false, func(ctx context.Context, u assignmentSession) (any, error) {
			records, err := api.readPersonalCosts(ctx, u)
			return personalCostSourceList{Records: records}, err
		})
		respond(w, http.StatusOK, v, err)
	})
	mux.HandleFunc("GET "+path+"/{costId}/revisions/{revision}", func(w http.ResponseWriter, r *http.Request) {
		v, err := api.withAssignmentSource(r, false, func(ctx context.Context, u assignmentSession) (any, error) {
			return api.readPersonalCostOriginal(ctx, u, r.PathValue("costId"), r.PathValue("revision"))
		})
		respond(w, http.StatusOK, v, err)
	})
}

// Active assignments allow an authorized empty view. After a retrospective
// change to the assignment, the entry must still lead to a readable record.
func (api *API) canReadPersonalCosts(ctx context.Context, u assignmentSession, active bool) (bool, error) {
	target := u.originTarget(api.Runtime.Instance, "deduction")
	entry, err := a.PayrollOriginEntry(ctx, u.guard, a.DeductionRead, target)
	if err != nil || !entry.Allowed || active {
		return entry.Allowed, err
	}
	costs, err := api.Runtime.settlement.personalCosts.CurrentPersonalCosts(ctx, u.assignment, u.month)
	if err != nil {
		return false, err
	}
	for _, cost := range costs {
		fact, err := personalCostFact(target, cost)
		if err != nil {
			return false, err
		}
		// The link only consumes a permission on the actual assignment. Do
		// not register audit fields of a record that was never displayed.
		if !fact.Valid(api.Runtime.Instance, u.enterprise, a.DeductionRead) {
			continue
		}
		access, err := a.PayrollOriginEntry(ctx, u.guard, a.DeductionRead, fact.Target)
		if err != nil {
			return false, err
		}
		if access.Allowed {
			return true, nil
		}
	}
	return false, nil
}

func (api *API) readPersonalCosts(ctx context.Context, u assignmentSession) ([]personalCostSource, error) {
	target := u.originTarget(api.Runtime.Instance, "deduction")
	entry, err := a.PayrollOriginEntry(ctx, u.guard, a.DeductionRead, target)
	if err != nil {
		return nil, err
	}
	if !entry.Allowed {
		return nil, personalCostForbidden()
	}
	s := api.Runtime.settlement
	active, err := s.activeAssignmentMonth(ctx, u)
	if err != nil {
		return nil, err
	}
	costs, err := s.personalCosts.CurrentPersonalCosts(ctx, u.assignment, u.month)
	if err != nil {
		return nil, err
	}
	if len(costs) == 0 && len(active) == 0 {
		return nil, personalCostForbidden()
	}
	visible := make([]personalCostSource, 0, len(costs))
	for _, cost := range costs {
		v, err := s.personalCostSource(ctx, u.guard, target, cost)
		if err != nil {
			return nil, err
		}
		if v != nil {
			visible = append(visible, *v)
		}
	}
	if len(visible) == 0 && len(costs) != 0 {
		return nil, personalCostForbidden()
	}
	return visible, nil
}

func (api *API) readPersonalCostOriginal(ctx context.Context, u assignmentSession, costID, revision string) (*personalCostSource, error) {
	target := u.originTarget(api.Runtime.Instance, "deduction")
	entry, err := a.PayrollOriginEntry(ctx, u.guard, a.DeductionRead, target)
	if err != nil {
		return nil, err
	}
	if !entry.Allowed {
		return nil, personalCostForbidden()
	}
	s := api.Runtime.settlement
	cost, err := s.personalCosts.OriginalPersonalCost(ctx, u.assignment, u.month, costID, revision)
	if err != nil {
		return nil, err
	}
	v, err := s.personalCostSource(ctx, u.guard, target, cost)
	if err == nil && v == nil {
		return nil, personalCostForbidden()
	}
	return v, err
}

func personalCostForbidden() error {
	return foundation.Fail(http.StatusForbidden, "BENEFIT_SOURCE_FORBIDDEN", "当前权限不能查看此项福利费用")
}

func personalCostFact(target a.PayrollOriginTarget, cost b.PersonalCost) (a.PayrollOriginFact, error) {
	if cost.Assignment != target.AssignmentID || cost.Person != target.PersonID || cost.Month != target.Month {
		return a.PayrollOriginFact{}, foundation.Fail(http.StatusNotFound, "BENEFIT_COST_ORIGINAL", "所选福利费用原件不可用")
	}
	target.AssignmentRevision = cost.AssignmentSource
	return a.PayrollOriginFact{
		Target: target, RecordID: cost.ID, Revision: cost.Revision, BusinessAt: cost.BusinessAt,
		EnrollmentID: cost.Enrollment, EnrollmentRevision: cost.EnrollmentSource, Purpose: cost.Purpose,
	}, nil
}

func personalCostDecision(ctx context.Context, guard a.Guard, target a.PayrollOriginTarget, cost b.PersonalCost) (a.Decision, error) {
	fact, err := personalCostFact(target, cost)
	if err != nil {
		return a.Decision{}, err
	}
	return a.PayrollOriginAccess(ctx, guard, a.DeductionRead, fact, nil)
}

func (s settlementServices) personalCostSource(ctx context.Context, guard a.Guard, target a.PayrollOriginTarget, cost b.PersonalCost) (*personalCostSource, error) {
	decision, err := personalCostDecision(ctx, guard, target, cost)
	if err != nil || !decision.Allowed {
		return nil, err
	}
	out := &personalCostSource{
		ID: cost.ID, Revision: cost.Revision, Assignment: cost.Assignment,
		Month: cost.Month, BusinessAt: cost.BusinessAt, Status: cost.Status,
	}
	if cost.Status == b.CostConfirmed && cost.PersonalCents != nil && slices.Contains(decision.ReadFields, "deductionAmount") {
		cents := *cost.PersonalCents
		out.PersonalCents, out.Currency = &cents, cost.Currency
	}
	if slices.Contains(decision.ReadFields, "sourceAudit") {
		recorded := cost.RecordedAt
		out.RecordedAt = &recorded
	}
	if cost.Previous != "" {
		previous, err := s.personalCosts.OriginalPersonalCost(ctx, target.AssignmentID, target.Month, cost.ID, cost.Previous)
		if err != nil {
			return nil, err
		}
		read, err := personalCostDecision(ctx, guard, target, previous)
		if err != nil {
			return nil, err
		}
		if read.Allowed {
			out.Previous = previous.Revision
		}
	}
	return out, nil
}
