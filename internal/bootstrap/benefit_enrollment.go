package bootstrap

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	db "chnhcm.local/chnhcm/internal/contexts/benefits/infra/postgres"
	b "chnhcm.local/chnhcm/internal/contexts/benefits/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type benefitServices struct {
	store     *db.Store
	directory func(context.Context, a.Credentials, string, int) (a.BenefitEnrollmentPeoplePage, error)
	persons   func(context.Context, string, []string, string, int, int, bool) ([]a.QueryCandidate, int, error)
}
type enrollmentSession struct {
	assignmentSession
	who    a.BenefitEnrollmentPerson
	person a.BenefitEnrollmentPersonOption
}
type enrollmentView struct {
	Person     string     `json:"personId"`
	ID         string     `json:"id"`
	Revision   string     `json:"revision"`
	Previous   string     `json:"previous,omitempty"`
	Option     string     `json:"optionId"`
	Name       string     `json:"optionName"`
	Effective  f.Period   `json:"effective"`
	Deleted    bool       `json:"deleted"`
	Operator   string     `json:"operator,omitempty"`
	RecordedAt *time.Time `json:"recordedAt,omitempty"`
	Correct    bool       `json:"canCorrect"`
	Delete     bool       `json:"canDelete"`
}
type benefitDirectory struct {
	Person  a.BenefitEnrollmentPersonOption `json:"person"`
	Create  bool                            `json:"canCreate"`
	Records []enrollmentView                `json:"records"`
}
type enrollmentInput struct {
	Request   string    `json:"requestId"`
	Option    string    `json:"optionId"`
	ID        string    `json:"enrollmentId,omitempty"`
	Expected  string    `json:"expected,omitempty"`
	Effective *f.Period `json:"effective,omitempty"`
}

func benefitInvalid() error {
	return f.Fail(400, "BENEFIT_INPUT", "请核对本次办理的字段和原件")
}
func benefitDenied() error {
	return f.Fail(403, "BENEFIT_FORBIDDEN", "当前权限不能办理此项福利业务")
}
func benefitMissing() error { return f.Fail(404, "BENEFIT_ORIGINAL", "所选福利记录不可用") }
func benefitConflict() error {
	return f.Fail(409, "BENEFIT_CHANGE", "当前资料不适用，请重新选择记录或核对期间")
}

func (api *API) benefitManagementRoutes(mux *http.ServeMux) {
	const people = "/api/v1/benefits/people"
	const base = people + "/{personId}/enrollments"
	mux.HandleFunc("GET /api/v1/benefits/access", func(w http.ResponseWriter, r *http.Request) {
		if _, err := queryValues(r); err != nil {
			writeError(w, err)
			return
		}
		page, err := api.Runtime.benefits.directory(r.Context(), credentials(r), "", 1)
		respond(w, 200, map[string]bool{"enrollmentRead": page.Total > 0}, err)
	})
	mux.HandleFunc("POST "+people+"/queries", api.benefitPeople)
	mux.HandleFunc("GET "+people, api.benefitPeople)
	type handler func(context.Context, enrollmentSession, *http.Request) (any, error)
	register := func(pattern string, h handler, keys ...string) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if _, err := queryValues(r, keys...); err != nil {
				writeError(w, err)
				return
			}
			v, e := api.withEnrollment(r, func(ctx context.Context, u enrollmentSession) (any, error) { return h(ctx, u, r) })
			respond(w, 200, v, e)
		})
	}
	register("GET "+base, api.listEnrollments)
	register("GET "+base+"/options", api.enrollmentOptions, "from")
	register("GET "+base+"/records/{enrollmentId}/revisions/{revision}", api.enrollmentOriginal)
	register("GET "+base+"/receipts/{operation}/{requestId}", api.enrollmentOriginal)
	register("POST "+base+"/receipts/{operation}/{requestId}/resolve", api.enrollmentOriginal)
	register("GET "+base+"/{enrollmentId}/posts", api.benefitPosts, "day")
	register("POST "+base+"/actions/{operation}", api.submitEnrollment)
	api.benefitCostRoutes(mux)
}

func (api *API) withEnrollment(r *http.Request, fn func(context.Context, enrollmentSession) (any, error)) (any, error) {
	person := r.PathValue("personId")
	if !f.ValidID(person) {
		return nil, benefitInvalid()
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	s := api.Runtime.settlement
	var result any
	err := pgx.BeginFunc(ctx, api.Runtime.Pool, func(tx pgx.Tx) error {
		g, err := s.guard(ctx, tx, credentials(r))
		if err != nil {
			return err
		}
		ctx := dbtx.With(g.Bind(ctx), tx)
		enterprise, err := s.enterprise.StaffingEnterprise(ctx, false)
		if err != nil {
			return err
		}
		who := a.BenefitEnrollmentPerson{InstanceID: api.Runtime.Instance, EnterpriseID: enterprise.ID, PersonID: person}
		allowed, err := a.BenefitEnrollmentEntry(ctx, g, who)
		if err != nil {
			return err
		}
		if !allowed {
			return benefitDenied()
		}
		rows, _, err := api.Runtime.benefits.persons(ctx, who.InstanceID, []string{person}, "", 0, 1, r.Method == "POST")
		if err != nil {
			return err
		}
		if len(rows) != 1 || rows[0].ID != person {
			return benefitMissing()
		}
		u := enrollmentSession{who: who, person: a.BenefitEnrollmentPersonOption{ID: person, Name: rows[0].Name, Number: rows[0].Number},
			assignmentSession: assignmentSession{guard: g, enterprise: enterprise.ID, subject: g.Principal().ID, operator: g.Principal().Login, today: time.Now().In(f.Shanghai).Format(time.DateOnly)}}
		result, err = fn(ctx, u)
		if err != nil {
			return err
		}
		return g.RecordSessionActivity(ctx)
	})
	return result, err
}

func enrollmentFact(who a.BenefitEnrollmentPerson, row b.Enrollment, original bool) a.BenefitEnrollmentFact {
	return a.BenefitEnrollmentFact{BenefitEnrollmentTarget: a.BenefitEnrollmentTarget{BenefitEnrollmentPerson: who, OptionID: row.Option, Effective: row.Effective},
		EnrollmentID: row.ID, Revision: row.Revision, BusinessAt: row.Effective.From, Original: original, Deleted: row.Deleted}
}

func (api *API) enrollmentView(ctx context.Context, u enrollmentSession, row b.Enrollment, original bool) (enrollmentView, error) {
	var out enrollmentView
	if row.Person != u.who.PersonID {
		return out, benefitMissing()
	}
	fact := enrollmentFact(u.who, row, original || row.Deleted)
	d, err := a.BenefitEnrollmentAccess(ctx, u.guard, a.BenefitEnrollmentRead, fact, nil)
	if err != nil {
		return out, err
	}
	if !d.Allowed {
		return out, benefitDenied()
	}
	out = enrollmentView{Person: row.Person, ID: row.ID, Revision: row.Revision, Previous: row.Previous, Option: row.Option, Name: row.OptionName, Effective: row.Effective, Deleted: row.Deleted}
	if slices.Contains(d.ReadFields, a.BenefitEnrollmentAuditField) {
		out.Operator = row.Operator
		out.RecordedAt = &row.RecordedAt
	}
	if original || row.Deleted {
		return out, nil
	}
	out.Correct, err = a.BenefitEnrollmentCommandEntry(ctx, u.guard, a.BenefitEnrollmentCorrect, u.who)
	if err != nil {
		return out, err
	}
	del, err := a.BenefitEnrollmentAccess(ctx, u.guard, a.BenefitEnrollmentDelete, fact, nil)
	if err != nil {
		return out, err
	}
	if del.Allowed {
		used, err := api.Runtime.benefits.store.EverConfirmed(ctx, row.ID)
		if err != nil {
			return out, err
		}
		out.Delete = !used
	}
	return out, nil
}

func (api *API) listEnrollments(ctx context.Context, u enrollmentSession, r *http.Request) (any, error) {
	create, err := a.BenefitEnrollmentCommandEntry(ctx, u.guard, a.BenefitEnrollmentCreate, u.who)
	if err != nil {
		return nil, err
	}
	rows, err := api.Runtime.benefits.store.CurrentEnrollments(ctx, u.who.PersonID)
	if err != nil {
		return nil, err
	}
	out := benefitDirectory{Person: u.person, Create: create, Records: []enrollmentView{}}
	for _, row := range rows {
		v, err := api.enrollmentView(ctx, u, row, false)
		if err != nil {
			return nil, err
		}
		out.Records = append(out.Records, v)
	}
	return out, nil
}

func (api *API) enrollmentOptions(ctx context.Context, u enrollmentSession, r *http.Request) (any, error) {
	day := r.URL.Query().Get("from")
	if !f.ValidDate(day) {
		return nil, benefitInvalid()
	}
	allowed, err := a.BenefitEnrollmentCreateOptionsAccess(ctx, u.guard, u.who, day)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, benefitDenied()
	}
	return api.Runtime.benefits.store.EnrollmentOptions(ctx, u.who.PersonID, day)
}

func (u assignmentSession) benefitActor(request string) db.CommandActor {
	return db.CommandActor{Subject: u.subject, Name: u.operator, Request: request}
}

var enrollmentActions = map[string]string{"enroll": a.BenefitEnrollmentCreate, "correct_enrollment": a.BenefitEnrollmentCorrect, "delete_enrollment": a.BenefitEnrollmentDelete}

func (api *API) enrollmentOriginal(ctx context.Context, u enrollmentSession, r *http.Request) (any, error) {
	store := api.Runtime.benefits.store
	id, revision := r.PathValue("enrollmentId"), r.PathValue("revision")
	if op := r.PathValue("operation"); op != "" {
		if enrollmentActions[op] == "" {
			return nil, benefitInvalid()
		}
		if r.Method == http.MethodPost {
			if r.ContentLength != 0 {
				return nil, benefitInvalid()
			}
			closed, e := store.ResolveMissing(ctx, u.benefitActor(r.PathValue("requestId")), op, db.RequestTarget{ID: u.who.PersonID})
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
	row, err := store.OriginalEnrollment(ctx, u.who.PersonID, id, revision)
	if err != nil {
		var fault *f.Fault
		if errors.As(err, &fault) && fault.Status == 404 {
			return nil, benefitMissing()
		}
		return nil, err
	}
	return api.enrollmentView(ctx, u, row, true)
}

func (api *API) submitEnrollment(ctx context.Context, u enrollmentSession, r *http.Request) (any, error) {
	var in enrollmentInput
	body, err := decode(r, &in)
	if err != nil {
		return nil, err
	}
	op := r.PathValue("operation")
	action := enrollmentActions[op]
	create, del := op == "enroll", op == "delete_enrollment"
	if action == "" || !f.ValidID(in.Option) || !f.ValidID(in.Request) || !benefitShape(body, map[string]bool{"enrollmentId": !create, "expected": !create, "effective": !del}) ||
		!create && (!f.ValidID(in.ID) || !f.ValidID(in.Expected)) || !del && in.Effective == nil {
		return nil, benefitInvalid()
	}
	allowed, err := a.BenefitEnrollmentCommandEntry(ctx, u.guard, action, u.who)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, benefitDenied()
	}
	if !del && !in.Effective.Valid() {
		if !f.ValidDate(in.Effective.From) {
			return nil, &f.Fault{Status: 422, Code: "BENEFIT_PERIOD", Field: "from", Message: "请输入有效的开始日期"}
		}
		return nil, &f.Fault{Status: 422, Code: "BENEFIT_PERIOD", Field: "until", Message: "结束日期须晚于开始日期"}
	}
	cmd := db.EnrollmentCommand{Person: u.who.PersonID, Option: in.Option, Enrollment: in.ID, Expected: in.Expected, Delete: del}
	if !del {
		cmd.Effective = *in.Effective
	}
	next := a.BenefitEnrollmentTarget{BenefitEnrollmentPerson: u.who, OptionID: cmd.Option, Effective: cmd.Effective}
	result, err := api.Runtime.benefits.store.SubmitEnrollment(ctx, u.benefitActor(in.Request), cmd, func(head *b.Enrollment) error {
		var d a.Decision
		var e error
		if head == nil {
			d, e = a.BenefitEnrollmentCreateAccess(ctx, u.guard, next)
		} else {
			fact := enrollmentFact(u.who, *head, false)
			var fields []string
			if !del {
				fact.Proposed = &next
				fields = []string{a.BenefitEnrollmentPeriodField}
			}
			d, e = a.BenefitEnrollmentAccess(ctx, u.guard, action, fact, fields)
		}
		if e != nil {
			return e
		}
		if !d.Allowed {
			return benefitDenied()
		}
		return nil
	})
	if err != nil {
		var fault *f.Fault
		if errors.As(err, &fault) && fault.Status == 409 && fault.Code != "BENEFIT_REQUEST_CLOSED" && fault.Code != "BENEFIT_COMMAND_REUSE" {
			return nil, benefitConflict()
		}
		return nil, err
	}
	return api.enrollmentView(ctx, u, result, true)
}
