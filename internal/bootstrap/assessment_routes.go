package bootstrap

import (
	"context"
	"errors"
	"net/http"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	c "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	t "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

// A single public business decision may be wrapped for context. A
// joined failure cannot establish absence, expiry or a negative decision.
func assessmentDecision(e error) *f.Fault {
	for ; e != nil; e = errors.Unwrap(e) {
		if v, ok := e.(*f.Fault); ok {
			return v
		}
	}
	return nil
}

// Only the producing port's canonical negative decision establishes
// absence. Private fields or a different message are not such a decision.
func assessmentHidden(kind string, e error) bool {
	v := assessmentDecision(e)
	if v == nil || v.Field != "" {
		return false
	}
	if *v == *f.Fail(404, "STATUTORY_ORIGINAL", "所选税费原件不可用") {
		return true
	}
	switch kind {
	case "tax":
		return *v == *f.Fail(403, "M11_ACCESS", "当前人员或扣缴范围不可用")
	case "contribution":
		return *v == *f.Fail(403, "CONTRIBUTION_DENIED", "当前操作不可用") || *v == *f.Fail(404, "CONTRIBUTION_UNAVAILABLE", "参缴原件不可用")
	case "legacy":
		return v.Status == 403 && (v.Code == "TIME_ORIGINAL" || v.Code == "SETTLEMENT_FORBIDDEN") || *v == *f.Fail(404, "ASSIGNMENT_UNAVAILABLE", "所选任职不可用")
	}
	return false
}

// The assignment directory is the only caller. A verified discontinuity
// is reported by the directory or paired with its public summary.
// Do not reinterpret an unrelated conflict or a second cause as that gap.
func assignmentDirectoryError(kind string, err error) error {
	gap := f.Fail(409, "ASSIGNMENT_CHANGED", "任职或原办理已更新，请重读后核对")
	if kind == "contribution" {
		if original := assessmentDecision(err); original != nil && *original == *gap {
			return gap
		}
	}
	if kind == "tax" || kind == "contribution" {
		for current := err; current != nil; current = errors.Unwrap(current) {
			if group, ok := current.(interface{ Unwrap() []error }); ok {
				pair := group.Unwrap()
				if len(pair) == 2 {
					summary := f.Fail(409, "M11_VERIFICATION", "所得原件暂时无法核实")
					if kind == "contribution" {
						summary = f.Fail(409, "CONTRIBUTION_VERIFICATION", "参缴依据暂时无法核实")
					}
					first, second := assessmentDecision(pair[0]), assessmentDecision(pair[1])
					if first != nil && second != nil && *first == *summary && *second == *gap {
						return summary
					}
				}
				break
			}
		}
	}
	return assessmentServiceError(kind, err)
}

// Only public outcomes of the selected service pass through this GET.
// Preserve a single decision, never a private wrapper or joined causes.
func assessmentServiceError(kind string, err error) error {
	if err == nil {
		return nil
	}
	if v := assessmentDecision(err); v != nil {
		switch {
		case kind == "tax" && v.Status == 400 && v.Code == "M11_REQUEST":
			return f.Fail(400, "M11_REQUEST", "请核对请求号")
		case kind == "tax" && v.Status == 409 && v.Code == "M11_PENDING":
			return f.Fail(409, "M11_PENDING", "请核对扣缴原件、账户和实际所得")
		case kind == "tax" && v.Status == 409 && v.Code == "M11_NO_EMPLOYMENT":
			return f.Fail(409, "M11_NO_EMPLOYMENT", "该期间没有本扣缴主体的任职")
		case kind == "tax" && v.Status == 503 && v.Code == "M11_VERIFICATION":
			return f.Fail(503, "M11_VERIFICATION", "所得原件暂时无法核实")
		case kind == "contribution" && v.Status == 400 && v.Code == "CONTRIBUTION_INPUT":
			return f.Fail(400, "CONTRIBUTION_INPUT", "请核对参缴原件、期间和必填字段")
		case kind == "contribution" && v.Status == 409 && v.Code == "CONTRIBUTION_CHANGED":
			return f.Fail(409, "CONTRIBUTION_CHANGED", "参缴依据、余额或前件已变化，请重新核对")
		case kind == "contribution" && v.Status == 503 && v.Code == "CONTRIBUTION_VERIFICATION":
			return f.Fail(503, "CONTRIBUTION_VERIFICATION", "参缴依据暂时无法核实")
		}
	}
	return assessmentLookupError(err, false)
}
func legacyOriginalError(err error) error {
	if v := assessmentDecision(err); v != nil && *v == *f.Fail(404, "STATUTORY_ORIGINAL", "所选税费原件不可用") {
		return statutoryMissing()
	}
	return assessmentLookupError(err, false)
}

// Keep the private cause for internal matching. Neither HTTP nor the
// public Go error string should contain any source or dependency detail.
type assessmentLookupFailure struct{ cause error }

func (assessmentLookupFailure) Error() string { return "STATUTORY_VERIFICATION" }
func (e assessmentLookupFailure) Unwrap() []error {
	return []error{f.Fail(503, "STATUTORY_VERIFICATION", "暂时无法核实税费原件"), e.cause}
}

func assessmentLookupError(err error, post bool) error {
	if err == nil {
		return nil
	}
	if v := assessmentDecision(err); v != nil {
		if v == a.ErrReadScopeChanged {
			return v
		}
		if v.Status == 401 && v.Code == "AUTH_REQUIRED" {
			return f.Fail(401, "AUTH_REQUIRED", "请登录后继续")
		}
		if post && *v == *f.Fail(404, "ASSIGNMENT_UNAVAILABLE", "所选任职不可用") {
			return f.Fail(404, "ASSIGNMENT_UNAVAILABLE", "所选任职不可用")
		}
	}
	// The domain may retain the original login error next to a public
	// 401. Its classifier requires every leaf to signal session expiry.
	var first *f.Fault
	if errors.As(taxdb.VerificationFailure(err), &first) && first.Status == 401 && first.Code == "AUTH_REQUIRED" {
		return f.Fail(401, "AUTH_REQUIRED", "请登录后继续")
	}
	return assessmentLookupFailure{err}
}

// Resolve an empty account through its own directory. An unrelated payroll
// role cannot turn a hidden summary into an invitation to determine it again.
func (u statutorySession) assessmentPerson(ctx context.Context, kind, assignment, month string) (string, error) {
	day := month + "-01"
	if kind == "tax" {
		page, e := u.tax.Choices(ctx, t.Browse{Purpose: "assignment", Assignment: assignment, BusinessAt: day, Page: 1})
		if assessmentHidden(kind, e) {
			return "", nil
		}
		if e != nil {
			return "", assignmentDirectoryError(kind, e)
		}
		for _, row := range page.Items {
			if row.Assignment == assignment {
				return row.Person, nil
			}
		}
		return "", nil
	}
	person, err := u.social.AssignmentPerson(ctx, u.g, assignment, day)
	if assessmentHidden(kind, err) {
		return "", nil
	}
	if err != nil {
		return "", assignmentDirectoryError(kind, err)
	}
	return person, nil
}

// This marker is local to a successful, authorized read. The public fault
// is constructed only after the guard and database transaction finish.
type assessmentSelection struct{}

const selectionCode = "M11_ASSESSMENT_SELECTION"

// At this boundary errors from acquiring the guard and closing the transaction
// have no domain provenance. Only the reader can return an assessment outcome.
func assessmentResponse(out any, err error) (any, error) {
	if err != nil {
		return nil, assessmentFinishError(err)
	}
	if _, ok := out.(assessmentSelection); ok {
		return nil, f.Fail(http.StatusConflict, selectionCode, "请按原件选择评估记录")
	}
	return out, nil
}

// Preserve the reader's provenance only when the transaction returned
// that exact refusal. A guard or transaction failure takes precedence.
type assessmentReadFailure struct{ cause error }

func (e *assessmentReadFailure) Error() string { return "STATUTORY_READ" }
func (e *assessmentReadFailure) Unwrap() error { return e.cause }

func (api *API) assessmentHandler(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q, err := regularQuery(r, "month revision passive")
		if q.Has("passive") && !q.Has("revision") {
			err = badLocation()
		}
		if err != nil {
			writeError(w, err)
			return
		}
		var out any
		var refusal *assessmentReadFailure
		err = api.Runtime.withStatutory(r.Context(), credentials(r), kind, r, q, func(ctx context.Context, u statutorySession) error {
			var readErr error
			out, readErr = api.readAssessment(ctx, u, r, kind)
			if readErr == nil {
				return nil
			}
			refusal = &assessmentReadFailure{readErr}
			return refusal
		})
		if refusal != nil && err == refusal {
			writeError(w, refusal.cause)
			return
		}
		out, err = assessmentResponse(out, err)
		respond(w, http.StatusOK, out, err)
	}
}

func (api *API) readAssessment(ctx context.Context, u statutorySession, r *http.Request, kind string) (any, error) {
	assignment, month, ref := r.PathValue("assignmentId"), u.q.Get("month"), u.q.Get("revision")
	if !f.ValidID(assignment) || month == "" {
		return nil, badLocation()
	}
	if kind == "tax" {
		v, found, e := u.tax.AssignmentAssessment(ctx, assignment, month, ref)
		if ref == "" && found && taxdb.IsAssessmentSelection(e) {
			return assessmentSelection{}, nil
		}
		if assessmentHidden(kind, e) {
			return nil, statutoryMissing()
		}
		if e != nil {
			return nil, assessmentServiceError(kind, e)
		}
		if found {
			return map[string]any{"record": nil, "regular": v}, nil
		}
	} else {
		v, e := u.social.Assessment(ctx, u.g, c.AssessmentQuery{Month: month, Assignment: assignment, Revision: ref})
		if e == nil {
			return map[string]any{"record": nil, "regular": v}, nil
		}
		if !assessmentHidden(kind, e) {
			return nil, assessmentServiceError(kind, e)
		}
	}
	// A passive receipt lookup always refers to a specific regular
	// revision. A missing one cannot authorize a legacy payroll search.
	if u.q.Get("passive") == "true" {
		return nil, statutoryMissing()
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
					return nil, assessmentLookupError(e, false)
				}
				if found {
					return nil, statutoryMissing()
				}
				old, e := reg.taxes.Current(ctx, person, month)
				if e != nil {
					return nil, assessmentLookupError(e, false)
				}
				if old == nil {
					return map[string]any{"record": nil}, nil
				}
			} else {
				old, e := reg.contributions.Current(ctx, person, month)
				if e != nil {
					return nil, assessmentLookupError(e, false)
				}
				if old == nil {
					return map[string]any{"record": nil}, nil
				}
				found, e := reg.contributions.IsRegular(ctx, person, month, "")
				if e != nil {
					return nil, assessmentLookupError(e, false)
				}
				if found {
					return nil, statutoryMissing()
				}
			}
		}
	}

	if err := u.g.ValidateUse(); err != nil {
		return nil, assessmentFinishError(err)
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
		return nil, assessmentFinishError(e)
	}
	ctx = dbtx.With(g.Bind(ctx), tx)
	ent, e := s.enterprise.StaffingEnterprise(ctx, false)
	if e != nil {
		return nil, assessmentLookupError(e, false)
	}
	var today string
	if e = tx.QueryRow(ctx, "SELECT (clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date::text").Scan(&today); e != nil {
		return nil, assessmentLookupError(e, false)
	}
	old := assignmentSession{assignment: assignment, month: month, enterprise: ent.ID, guard: g, subject: g.Principal().ID, operator: g.Principal().Login, today: today}
	out, e := api.withLegacyPost(ctx, old, r, kind+".assess", "amount", ref != "", func(ctx context.Context, v assignmentSession) (any, error) {
		return api.legacyAssessment(ctx, v, kind, ref)
	})
	if assessmentHidden("legacy", e) {
		return nil, statutoryMissing()
	}
	if e != nil {
		return nil, e
	}
	if e = g.ValidateUse(); e != nil {
		return nil, assessmentFinishError(e)
	}
	return out, nil
}

// The session guard alone may establish that a grant expired at finish.
func assessmentFinishError(err error) error {
	if v := assessmentDecision(err); v != nil && v.Status == 403 && v.Code == "ACCESS_DENIED" {
		return f.Fail(403, "ACCESS_DENIED", "查询授权已变化，请重新查询")
	}
	return assessmentLookupError(err, false)
}
