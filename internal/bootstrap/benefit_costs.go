package bootstrap

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/contexts/benefits/domain"
	db "chnhcm.local/chnhcm/internal/contexts/benefits/infra/postgres"
	b "chnhcm.local/chnhcm/internal/contexts/benefits/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

type benefitPost struct {
	ID         string `json:"assignmentId"`
	Source     string `json:"assignmentSource,omitempty"`
	Historical bool   `json:"originalOnly,omitempty"`
	Number     int    `json:"recordNumber"`
}
type managedCostView struct {
	Enrollment string `json:"enrollmentId"`
	personalCostSource
	Employer *int64 `json:"employerCents,omitempty"`
	Operator string `json:"operator,omitempty"`
}
type costState struct {
	ReadEmployer *bool            `json:"canReadEmployer,omitempty"`
	BasisChanged bool             `json:"basisChanged"`
	Record       *managedCostView `json:"record"`
	Confirm      bool             `json:"canConfirm"`
	Correct      bool             `json:"canCorrect"`
	Both         bool             `json:"canCorrectBoth"`
	Withdraw     bool             `json:"canWithdraw"`
}
type costInput struct {
	Request  string `json:"requestId"`
	Cost     string `json:"costId,omitempty"`
	Expected string `json:"expected,omitempty"`
	Day      string `json:"businessAt,omitempty"`
	Source   string `json:"assignmentSource,omitempty"`
	Enrolled string `json:"enrollmentRevision,omitempty"`
	Personal string `json:"personalAmount,omitempty"`
	Employer string `json:"employerAmount,omitempty"`
}

// decode already rejected duplicate, unknown and mistyped properties. Reject
// even empty optional properties when the selected operation excludes them.
func benefitShape(body []byte, expected map[string]bool) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil {
		return false
	}
	for key, want := range expected {
		value, ok := fields[key]
		if ok != want || ok && string(value) == "null" {
			return false
		}
	}
	return true
}

var costActions = map[string]string{"confirm_cost": a.DeductionConfirm, "correct_cost": a.DeductionCorrect, "withdraw_cost": a.DeductionWithdraw}
var bothAmounts = []string{a.DeductionAmountField, a.EmployerAmountField}

func (api *API) benefitCostRoutes(mux *http.ServeMux) {
	const base = "/api/v1/benefits/assignments/{assignmentId}/enrollments/{enrollmentId}/cost"
	register := func(pattern string, handler func(context.Context, assignmentSession, *http.Request) (any, error)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			v, err := api.withAssignmentSource(r, false, func(ctx context.Context, u assignmentSession) (any, error) {
				if !f.ValidID(r.PathValue("enrollmentId")) {
					return nil, benefitInvalid()
				}
				target := u.originTarget(api.Runtime.Instance, "deduction")
				entry, err := a.PayrollOriginEntry(ctx, u.guard, a.DeductionRead, target)
				if err != nil {
					return nil, err
				}
				if !entry.Allowed {
					return nil, benefitDenied()
				}
				return handler(ctx, u, r)
			})
			respond(w, 200, v, err)
		})
	}
	register("GET "+base, api.currentBenefitCost)
	register("GET "+base+"/records/{costId}/revisions/{revision}", api.benefitCostOriginal)
	register("GET "+base+"/receipts/{operation}/{requestId}", api.benefitCostOriginal)
	register("POST "+base+"/receipts/{operation}/{requestId}/resolve", api.benefitCostOriginal)
	register("POST "+base+"/actions/{operation}", api.submitBenefitCost)
}

func (api *API) benefitPosts(ctx context.Context, u enrollmentSession, r *http.Request) (any, error) {
	day := r.URL.Query().Get("day")
	if !f.ValidDate(day) {
		return nil, benefitInvalid()
	}
	if _, err := api.currentParticipation(ctx, u.assignmentSession, u.who.PersonID, r.PathValue("enrollmentId")); err != nil {
		return nil, err
	}
	rows, err := api.Runtime.settlement.posts.PayPersonPosts(ctx, u.enterprise, u.subject, u.who.PersonID, day, u.today)
	if err != nil {
		return nil, err
	}
	out := []benefitPost{}
	for _, post := range rows {
		u.assignment, u.post, u.month = post.Assignment, post, day[:7]
		d, err := a.PayrollOriginEntry(ctx, u.guard, a.DeductionRead, u.originTarget(api.Runtime.Instance, "deduction"))
		if err != nil {
			return nil, err
		}
		if d.Allowed && post.Person == u.who.PersonID && post.Active && !post.Cancelled {
			out = append(out, benefitPost{ID: post.Assignment, Source: post.Source, Number: post.RecordNumber})
		}
	}
	// The originally charged post can have no active days after a retroactive
	// change. Do not offer its current source as a new confirmation basis.
	id, err := api.Runtime.benefits.store.OriginalPost(ctx, r.PathValue("enrollmentId"), day[:7])
	if err != nil {
		return nil, err
	}
	if id == "" || slices.ContainsFunc(out, func(p benefitPost) bool { return p.ID == id }) {
		return out, nil
	}
	u.assignment, u.month = id, day[:7]
	prior, err := api.originalBenefitPost(ctx, u, r.PathValue("enrollmentId"), day)
	if err != nil {
		return nil, err
	}
	if prior != nil {
		out = append(out, *prior)
	}
	return out, nil
}

func (api *API) originalBenefitPost(ctx context.Context, u enrollmentSession, enrollment, day string) (*benefitPost, error) {
	post, err := api.Runtime.settlement.assignmentAt(ctx, u.assignmentSession, day, false)
	if errors.Is(err, st.PayAssignmentDenied) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if post.Person != u.who.PersonID {
		return nil, benefitMissing()
	}
	u.post = post
	d, err := a.PayrollOriginEntry(ctx, u.guard, a.DeductionRead, u.originTarget(api.Runtime.Instance, "deduction"))
	if err != nil || !d.Allowed {
		return nil, err
	}
	costs, err := api.Runtime.benefits.store.CurrentPersonalCosts(ctx, u.assignment, u.month)
	if err != nil {
		return nil, err
	}
	for _, cost := range costs {
		if cost.Enrollment != enrollment {
			continue
		}
		if _, err = api.costView(ctx, u.assignmentSession, cost, true); err != nil {
			if errors.Is(err, errBenefitCostHidden) {
				return nil, nil
			}
			return nil, err
		}
		return &benefitPost{ID: u.assignment, Number: post.RecordNumber, Historical: true}, nil
	}
	return nil, benefitMissing()
}

func (api *API) currentParticipation(ctx context.Context, u assignmentSession, person, id string) (b.Enrollment, error) {
	who := a.BenefitEnrollmentPerson{InstanceID: api.Runtime.Instance, EnterpriseID: u.enterprise, PersonID: person}
	ok, err := a.BenefitEnrollmentEntry(ctx, u.guard, who)
	if err != nil {
		return b.Enrollment{}, err
	}
	if !ok {
		return b.Enrollment{}, benefitDenied()
	}
	rows, err := api.Runtime.benefits.store.CurrentEnrollments(ctx, person)
	if err != nil {
		return b.Enrollment{}, err
	}
	for _, row := range rows {
		if row.ID == id && !row.Deleted {
			d, err := a.BenefitEnrollmentAccess(ctx, u.guard, a.BenefitEnrollmentRead, enrollmentFact(who, row, false), nil)
			if err != nil {
				return b.Enrollment{}, err
			}
			if !d.Allowed {
				return b.Enrollment{}, benefitDenied()
			}
			return row, nil
		}
	}
	return b.Enrollment{}, benefitMissing()
}

func (api *API) currentBenefitCost(ctx context.Context, u assignmentSession, r *http.Request) (any, error) {
	enrollment := r.PathValue("enrollmentId")
	participation, err := api.currentParticipation(ctx, u, u.post.Person, enrollment)
	if err != nil {
		return nil, err
	}
	costs, err := api.Runtime.benefits.store.CurrentPersonalCosts(ctx, u.assignment, u.month)
	if err != nil {
		return nil, err
	}
	var state costState
	target := u.originTarget(api.Runtime.Instance, "deduction")
	for _, row := range costs {
		if row.Enrollment != enrollment {
			continue
		}
		state.Record, err = api.costView(ctx, u, row, true)
		if err != nil {
			return nil, err
		}
		if row.Status == b.CostConfirmed {
			post, err := api.Runtime.settlement.assignmentAt(ctx, u, row.BusinessAt, false)
			if err != nil {
				return nil, err
			}
			state.BasisChanged = row.EnrollmentSource != participation.Revision || row.AssignmentSource != post.Source
		}
		break
	}
	active, err := api.Runtime.settlement.activeAssignmentMonth(ctx, u)
	if err != nil {
		return nil, err
	}
	if len(active) == 0 {
		if state.Record != nil && state.Record.Status == b.CostConfirmed {
			state.Withdraw, err = a.BenefitCostCommandEntry(ctx, u.guard, a.DeductionWithdraw, target, nil)
		}
		return state, err
	}
	if state.Record == nil || state.Record.Status == b.CostWithdrawn {
		canRead, err := a.BenefitCostFormEmployerRead(ctx, u.guard, target, a.PersonalDeduction)
		if err != nil {
			return nil, err
		}
		state.ReadEmployer = &canRead
		state.Confirm, err = a.BenefitCostCommandEntry(ctx, u.guard, a.DeductionConfirm, target, bothAmounts)
		return state, err
	}
	if !state.BasisChanged {
		state.Correct, err = a.BenefitCostCommandEntry(ctx, u.guard, a.DeductionCorrect, target, bothAmounts[:1])
		if err != nil {
			return nil, err
		}
	}
	state.Both, err = a.BenefitCostCommandEntry(ctx, u.guard, a.DeductionCorrect, target, bothAmounts)
	if err != nil {
		return nil, err
	}
	state.Withdraw, err = a.BenefitCostCommandEntry(ctx, u.guard, a.DeductionWithdraw, target, nil)
	return state, err
}

func (api *API) benefitCostOriginal(ctx context.Context, u assignmentSession, r *http.Request) (any, error) {
	id, revision := r.PathValue("costId"), r.PathValue("revision")
	store := api.Runtime.benefits.store
	if op := r.PathValue("operation"); op != "" {
		if costActions[op] == "" {
			return nil, benefitInvalid()
		}
		if r.Method == http.MethodPost {
			if r.ContentLength != 0 {
				return nil, benefitInvalid()
			}
			closed, e := store.ResolveMissing(ctx, u.benefitActor(r.PathValue("requestId")), op, db.RequestTarget{ID: u.assignment, Enrollment: r.PathValue("enrollmentId"), Month: u.month})
			if e != nil {
				return nil, e
			}
			if closed {
				return map[string]bool{"notApplied": true}, nil
			}
		}
		var err error
		id, revision, err = store.ReceiptOriginal(ctx, u.benefitActor(r.PathValue("requestId")), op)
		if err != nil {
			return nil, err
		}
	}
	row, err := store.OriginalPersonalCost(ctx, u.assignment, u.month, id, revision)
	if err != nil {
		var fault *f.Fault
		if errors.As(err, &fault) && fault.Status == 404 {
			return nil, benefitMissing()
		}
		return nil, err
	}
	if row.Enrollment != r.PathValue("enrollmentId") {
		return nil, benefitMissing()
	}
	return api.costView(ctx, u, row, true)
}

var errBenefitCostHidden = benefitDenied()

func (api *API) costView(ctx context.Context, u assignmentSession, row b.PersonalCost, managed bool) (*managedCostView, error) {
	target := u.originTarget(api.Runtime.Instance, "deduction")
	fact, err := personalCostFact(target, row)
	if err != nil {
		return nil, err
	}
	if !managed {
		v, err := api.Runtime.settlement.personalCostSource(ctx, u.guard, target, row)
		if err != nil {
			return nil, err
		}
		if v == nil {
			return nil, benefitDenied()
		}
		return &managedCostView{Enrollment: row.Enrollment, personalCostSource: *v}, nil
	}
	d, err := a.BenefitCostRead(ctx, u.guard, fact)
	if err != nil {
		return nil, err
	}
	if !d.Allowed || !slices.Contains(d.ReadFields, a.DeductionAmountField) {
		return nil, errBenefitCostHidden
	}
	saved, err := api.Runtime.benefits.store.CostOriginal(ctx, row.ID, row.Revision)
	if err != nil {
		return nil, err
	}
	view := &managedCostView{Enrollment: row.Enrollment, personalCostSource: personalCostSource{ID: row.ID, Revision: row.Revision, Assignment: row.Assignment, Month: row.Month, BusinessAt: row.BusinessAt, Status: row.Status}}
	if row.Status == b.CostConfirmed {
		view.PersonalCents, view.Currency = row.PersonalCents, row.Currency
		if slices.Contains(d.ReadFields, a.EmployerAmountField) {
			view.Employer = saved.EmployerCents
		}
	}
	if slices.Contains(d.ReadFields, "sourceAudit") {
		view.Operator = saved.Operator
		view.RecordedAt = &row.RecordedAt
	}
	if row.Previous != "" {
		prior, err := api.Runtime.benefits.store.OriginalPersonalCost(ctx, u.assignment, u.month, row.ID, row.Previous)
		if err != nil {
			return nil, err
		}
		read, err := personalCostDecision(ctx, u.guard, target, prior)
		if err != nil {
			return nil, err
		}
		if read.Allowed {
			view.Previous = row.Previous
		}
	}
	return view, nil
}

func (api *API) submitBenefitCost(ctx context.Context, u assignmentSession, r *http.Request) (any, error) {
	var in costInput
	body, err := decode(r, &in)
	if err != nil {
		return nil, err
	}
	action := costActions[r.PathValue("operation")]
	withdraw, correct := action == a.DeductionWithdraw, action == a.DeductionCorrect
	prior := withdraw || correct || in.Cost != ""
	var supplied map[string]json.RawMessage
	if err := json.Unmarshal(body, &supplied); err != nil {
		return nil, benefitInvalid()
	}
	_, hasEmployer := supplied["employerAmount"]
	both := !withdraw && (!correct || hasEmployer)
	if action == "" || !f.ValidID(in.Request) || prior && (!f.ValidID(in.Cost) || !f.ValidID(in.Expected)) ||
		!benefitShape(body, map[string]bool{"costId": prior, "expected": prior, "businessAt": !withdraw, "personalAmount": !withdraw,
			"assignmentSource": !withdraw, "enrollmentRevision": !withdraw, "employerAmount": both}) {
		return nil, benefitInvalid()
	}
	var fields []string
	if both {
		fields = bothAmounts
	} else if correct {
		fields = bothAmounts[:1]
	}
	target := u.originTarget(api.Runtime.Instance, "deduction")
	allowed, err := a.BenefitCostCommandEntry(ctx, u.guard, action, target, fields)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, benefitDenied()
	}
	actor := u.benefitActor(in.Request)
	enrollment := r.PathValue("enrollmentId")
	store := api.Runtime.benefits.store
	authorize := func(actual b.PersonalCost, replay bool) error {
		// A reused key can locate a different original. Check that object's
		// current duty before reporting even a digest conflict.
		original := target
		original.AssignmentID, original.Month, original.PersonID = actual.Assignment, actual.Month, actual.Person
		fact, err := personalCostFact(original, actual)
		if err != nil {
			return err
		}
		if replay {
			ok, err := a.BenefitCostCommandEntry(ctx, u.guard, action, fact.Target, fields)
			if err != nil {
				return err
			}
			if !ok {
				return benefitDenied()
			}
			var d a.Decision
			if both {
				d, err = a.BenefitCostRead(ctx, u.guard, fact)
			} else {
				d, err = personalCostDecision(ctx, u.guard, fact.Target, actual)
			}
			if err != nil {
				return err
			}
			if !d.Allowed {
				return benefitDenied()
			}
			return nil
		}
		if action == a.DeductionConfirm && actual.Status == b.CostWithdrawn {
			fact.PreviouslyWithdrawn = true
		}
		d, err := a.PayrollOriginAccess(ctx, u.guard, action, fact, fields)
		if err != nil {
			return err
		}
		if !d.Allowed {
			return benefitDenied()
		}
		return nil
	}
	var result b.PersonalCost
	if withdraw {
		cmd := db.CostWithdrawal{Person: u.post.Person, Enrollment: enrollment, Assignment: u.assignment, Month: u.month, Cost: in.Cost, Expected: in.Expected}
		result, err = store.WithdrawCost(ctx, actor, cmd, func(_ context.Context, actual b.PersonalCost, replay bool) error { return authorize(actual, replay) })
	} else {
		if !f.ValidDate(in.Day) || in.Day[:7] != u.month || !f.ValidID(in.Source) || !f.ValidID(in.Enrolled) {
			return nil, benefitInvalid()
		}
		post, e := api.Runtime.settlement.assignmentAt(ctx, u, in.Day, true)
		if e != nil {
			return nil, e
		}
		basis := domain.AssignmentBasis{ID: u.assignment, Person: post.Person, Source: post.Source, Active: post.Active && !post.Cancelled, Effective: f.Period{From: post.From, Until: post.Until}}
		cmd := db.CostConfirmation{Person: post.Person, Enrollment: enrollment, EnrollmentRevision: in.Enrolled, Assignment: u.assignment, Month: u.month, BusinessAt: in.Day, Cost: in.Cost, Expected: in.Expected}
		if both {
			cmd.Shares, err = domain.ParseCostShares(in.Personal, in.Employer)
		} else {
			cmd.Shares.PersonalCents, err = f.CNYCents(in.Personal)
			if err != nil {
				return nil, &f.Fault{Status: 422, Code: "BENEFIT_COST_AMOUNT", Field: "personalAmount", Message: err.Error()}
			}
		}
		if err != nil {
			return nil, err
		}
		result, err = store.SubmitCost(ctx, actor, cmd, basis, db.CostSubmission{Source: in.Source, Correct: correct, PersonalOnly: !both, Authorize: authorize})
	}
	if err != nil {
		var fault *f.Fault
		// Invalid predecessors, stale participation and a business key already
		// assigned elsewhere must not distinguish another post's cost.
		if errors.As(err, &fault) && fault.Code != "BENEFIT_REQUEST_CLOSED" && fault.Code != "BENEFIT_COMMAND_REUSE" && (fault.Status == 409 ||
			fault.Status == 404 || fault.Code == "BENEFIT_COST_ENROLLMENT" || fault.Code == "BENEFIT_COST_ASSIGNMENT" ||
			fault.Code == "BENEFIT_COST_ASSIGNMENT_FIXED") {
			return nil, benefitConflict()
		}
		return nil, err
	}
	return api.costView(ctx, u, result, both)
}
