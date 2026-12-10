package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	app "chnhcm.local/chnhcm/internal/contexts/analytics/application"
	r "chnhcm.local/chnhcm/internal/contexts/analytics/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	person "chnhcm.local/chnhcm/internal/contexts/personnel/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	Directory  a.HRServiceDirectory
	Pool       *pgxpool.Pool
	Guard      func(context.Context, pgx.Tx, f.Credentials) (a.Guard, error)
	Session    func(context.Context, f.Credentials) (a.Principal, error)
	Enterprise func(context.Context) (string, error)
	Staffing   interface {
		st.HRServiceReportPopulation
		st.HRServiceReportLookup
		st.HRServiceSources
	}
	People   person.ReportIdentity
	Units    org.ReportBusinessUnit
	PageSize int
}

var _ r.Reports = (*Store)(nil)

type inquiry struct {
	store                       *Store
	ctx                         context.Context
	tx                          pgx.Tx
	guard                       a.Guard
	instance, enterprise, today string
}

const (
	summary  = "hrservice.report.summary"
	detail   = "hrservice.report.detail"
	original = "hrservice.report.original"
	publish  = a.HRServiceReportPublish
	export   = "hrservice.report.export"
	download = "hrservice.report.download"
)

func denied() error {
	return f.Fail(403, "REPORT_DENIED", "当前职责不允许读取或办理这份报告")
}
func missing() error {
	return f.Fail(404, "REPORT_NOT_FOUND", "未找到这份报告原件或办理回执")
}
func requestConflict() error {
	return f.Fail(409, "REPORT_REQUEST_REUSED", "该请求号已用于其他报告条件或用途")
}
func validRequest(id string) error {
	if !f.ValidID(id) {
		return f.Fail(422, "REPORT_REQUEST", "请使用有效的办理请求号")
	}
	return nil
}

// Touch activity outside the repeatable-read snapshot for reads. Writes record it
// after the report work and any export audit. Every attempt reopens the live guard.
func run[T any](ctx context.Context, s *Store, c f.Credentials, write bool, work func(*inquiry) (T, error)) (T, error) {
	var zero T
	if !write {
		if _, err := s.Session(ctx, c); err != nil {
			return zero, err
		}
	}
	for attempt := 0; attempt < 4; attempt++ {
		var result T
		err := pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
			g, err := s.Guard(ctx, tx, c)
			if err != nil {
				return err
			}
			bound := g.Bind(dbtx.With(ctx, tx))
			enterprise, err := s.Enterprise(bound)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			var now time.Time
			if err = tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
				return err
			}
			u := &inquiry{store: s, ctx: bound, tx: tx, guard: g, instance: g.Principal().InstanceID, enterprise: enterprise, today: now.In(f.Shanghai).Format(time.DateOnly)}
			if result, err = work(u); err != nil {
				return err
			}
			if write {
				if err = g.RecordSessionActivity(bound); err != nil {
					return err
				}
			}
			return g.ValidateUse()
		})
		if err == nil {
			return result, nil
		}
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "40001" && pg.Code != "40P01" && !(pg.Code == "23505" && (pg.ConstraintName == "hr_report_receipt_pkey" || pg.ConstraintName == "hr_report_export_instance_id_actor_request_id_key")) {
			return zero, err
		}
	}
	return zero, f.Fail(503, "REPORT_RETRY", "报告或授权正在变化，请用同一条件或请求号重试")
}

func (u *inquiry) eachTerm(day string, visit func(st.HRServiceReportTerm) (bool, error)) error {
	limit := u.store.PageSize
	if limit == 0 {
		limit = 100
	}
	cursor := ""
	for {
		terms, err := u.store.Staffing.HRServiceReportTerms(u.ctx, day, cursor, limit)
		if err != nil {
			return err
		}
		for _, t := range terms {
			if t.Assignment <= cursor {
				return errors.New("invalid HR service report source cursor")
			}
			cursor = t.Assignment
			done, err := visit(t)
			if done || err != nil {
				return err
			}
		}
		if len(terms) < limit {
			return nil
		}
	}
}

func (u *inquiry) unregistered(t st.HRServiceReportTerm) a.HRServiceUnregisteredReport {
	return a.HRServiceUnregisteredReport{SourceKind: "unregistered", Object: a.HRServiceObject{InstanceID: u.instance, EnterpriseID: u.enterprise,
		EmploymentID: t.Employment, AssignmentID: t.Assignment, PersonID: t.Person, EmployerID: t.Employer, Revision: t.Revision},
		Term: a.QueryTerm{Assignment: t.Assignment, Person: t.Person, Employer: t.Employer, Department: t.Department, CurrentDepartment: t.Department, CurrentGrade: t.Grade, CurrentDay: u.today}}
}
func (u *inquiry) entry(action, day string) (bool, error) {
	ok, err := a.HRServiceReportEntryAllowed(u.ctx, u.guard, u.enterprise, action, day)
	if err != nil || ok || day != "" || action != publish {
		return ok, err
	}
	// A cross-scoped empty publication needs a real, currently readable common term.
	hasPublish, hasSummary := false, false
	for _, grant := range u.guard.Grants() {
		hasPublish = hasPublish || grant.Action == publish
		hasSummary = hasSummary || grant.Action == summary
	}
	if !hasPublish || !hasSummary {
		return false, nil
	}
	err = u.eachTerm(u.today, func(t st.HRServiceReportTerm) (bool, error) {
		term, active, e := u.store.Staffing.HRServiceReportTermAt(u.ctx, t.Assignment, u.today)
		if e != nil || !active {
			return false, e
		}
		fact, e := u.store.Staffing.HRServiceAt(u.ctx, term.Employment, term.Assignment, u.today)
		if e != nil || fact.SourceKind != "unregistered" {
			return false, e
		}
		ok, e = a.HRServiceReportEntryAllowed(u.ctx, u.guard, u.enterprise, action, "", u.unregistered(term))
		return ok, e
	})
	return ok, err
}
func (u *inquiry) require(action, day string) error {
	ok, err := u.entry(action, day)
	if err != nil {
		return err
	}
	if !ok {
		return denied()
	}
	return nil
}
func reference(q r.Filter) string {
	if q.Mode == "bydate" {
		return q.ReportDay
	}
	return ""
}

func filterHash(value any) string {
	encoded, _ := json.Marshal(value)
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:])
}

// Each proof is an extent X03 has authorized for this output. An enterprise
// can cover a person or employer duty, and a whole area can cover its parts.
func reportExtentProof(scope a.HRServiceReportScope) string {
	scope.ReportDay = ""
	exact := filterHash(scope)
	switch {
	case scope.Kind == a.HRServiceScopeKind && !scope.IncludeSubareas:
		scope.SubareaID, scope.IncludeSubareas = "", true
	case scope.Kind == "employer" || scope.Kind == "person":
		scope.Kind, scope.ScopeID = "enterprise", scope.EnterpriseID
	default:
		return exact
	}
	return exact + "." + filterHash(scope)
}

type filterPurpose struct {
	action    string
	available bool
	proofs    *[]string
}

func (u *inquiry) filterAccess(day string, rights r.Actions) (r.FilterGrants, error) {
	var out r.FilterGrants
	uses := []filterPurpose{{summary, rights.Summary, &out.Summary}, {detail, rights.Detail, &out.Detail}, {publish, rights.Publish, &out.Publish}}
	scopes := map[a.HRServiceReportScope]bool{}
	objects := map[string]map[string]bool{}
	for _, grant := range u.guard.Grants() {
		switch grant.Action {
		case summary, detail, publish, "hrservice.report.bydate":
		default:
			continue
		}
		scope := a.HRServiceReportScope{InstanceID: u.instance, EnterpriseID: u.enterprise, ReportDay: day,
			Kind: grant.ScopeKind, ScopeID: grant.ScopeID}
		if scope.Kind == a.HRServiceScopeKind && grant.HRService != nil {
			scope.ScopeID, scope.IncludeSubareas = grant.HRService.Area.ID, grant.HRService.IncludeSubareas
			if grant.HRService.Subarea != nil {
				scope.SubareaID = grant.HRService.Subarea.ID
			}
		}
		if !scope.Valid(u.instance) {
			continue
		}
		scopes[scope] = true
		if scope.Kind != a.HRServiceScopeKind {
			if objects[scope.Kind] == nil {
				objects[scope.Kind] = map[string]bool{}
			}
			objects[scope.Kind][scope.ScopeID] = true
		}
	}
	for _, use := range uses {
		*use.proofs = []string{}
		if !use.available {
			continue
		}
		for scope := range scopes {
			ok, err := a.HRServiceReportScopeAllowed(u.ctx, u.guard, use.action, scope)
			if err != nil {
				return out, err
			}
			if ok {
				*use.proofs = append(*use.proofs, reportExtentProof(scope))
			}
		}
	}
	if len(objects) != 0 && (rights.Summary || rights.Detail || rights.Publish) {
		if err := u.addUnregisteredFilterProofs(objects, uses); err != nil {
			return out, err
		}
	}
	for _, use := range uses {
		slices.Sort(*use.proofs)
		*use.proofs = slices.Compact(*use.proofs)
	}
	return out, nil
}

// A daily unregistered term also needs its own live employment read. X03
// resolves directed grants in this transaction. A session-bound witness lets
// the page distinguish additional and withdrawn terms without exposing IDs.
func (u *inquiry) addUnregisteredFilterProofs(objects map[string]map[string]bool, uses []filterPurpose) error {
	return u.eachTerm(u.today, func(t st.HRServiceReportTerm) (bool, error) {
		if !objects["enterprise"][u.enterprise] && !objects["employer"][t.Employer] && !objects["person"][t.Person] {
			return false, nil
		}
		fact, err := u.store.Staffing.HRServiceAt(u.ctx, t.Employment, t.Assignment, u.today)
		if err != nil || fact.SourceKind != "unregistered" {
			return false, err
		}
		for _, use := range uses {
			if !use.available {
				continue
			}
			allowed, err := a.UnregisteredHRServiceReportAllowed(u.ctx, u.guard, use.action, u.unregistered(t))
			if err != nil {
				return false, err
			}
			if allowed {
				proof := filterHash([4]string{"unregistered", u.guard.Principal().SessionID, use.action, t.Assignment})
				*use.proofs = append(*use.proofs, proof)
			}
		}
		return false, nil
	})
}

func (s *Store) Entry(ctx context.Context, c f.Credentials, day string) (r.Entry, error) {
	return run(ctx, s, c, false, func(u *inquiry) (out r.Entry, err error) {
		out.BusinessDay = u.today
		if day == "" {
			day = u.today
		}
		if !f.ValidDate(day) {
			return out, f.Fail(422, "REPORT_DAY", "请填写有效的报告日期")
		}
		for _, mode := range []struct {
			day    string
			rights *r.Actions
		}{{"", &out.Daily}, {day, &out.ByDate}} {
			x := mode.rights
			for _, op := range []struct {
				action  string
				allowed *bool
			}{{summary, &x.Summary}, {detail, &x.Detail}, {original, &x.Original}, {publish, &x.Publish}, {export, &x.Export}, {download, &x.Download}} {
				*op.allowed, err = u.entry(op.action, mode.day)
				if err != nil {
					return out, err
				}
			}
		}
		out.FilterAccess.Daily, err = u.filterAccess("", out.Daily)
		if err == nil {
			out.FilterAccess.ByDate, err = u.filterAccess(day, out.ByDate)
		}
		return out, err
	})
}

// Dated reads bind authorization to the saved source. Ordinary reads resolve
// this same assignment today, before grouping it under the report-day facts.
func (u *inquiry) visible(action string, q r.Filter, m r.Member) (bool, error) {
	day := reference(q)
	area, child, revision := m.Area, m.Subarea, m.Revision
	if day == "" {
		t, active, err := u.store.Staffing.HRServiceReportTermAt(u.ctx, m.Assignment, u.today)
		if err != nil || !active {
			return false, err
		}
		if t.Employment != m.Employment || t.Person != m.Person {
			return false, errors.New("report assignment identity changed")
		}
		v, err := u.store.Staffing.HRServiceAt(u.ctx, t.Employment, t.Assignment, u.today)
		if err != nil {
			return false, err
		}
		if v.SourceKind == "unregistered" {
			return a.UnregisteredHRServiceReportAllowed(u.ctx, u.guard, action, u.unregistered(t))
		}
		area, child, revision = v.Area, v.Subarea, v.Revision
	} else if m.Kind == "unregistered" {
		return false, nil
	}
	effective := day
	if effective == "" {
		effective = u.today
	}
	return a.HRServiceAllowed(u.ctx, u.guard, action, a.HRServiceUse{ReferenceDay: day, Fact: a.HRServiceFact{
		InstanceID: u.instance, EnterpriseID: u.enterprise, ObjectKind: "assignment", ObjectID: m.Assignment, Revision: revision, Day: effective, AreaID: area, SubareaID: child}})
}
func (u *inquiry) members(q r.Filter, action string) ([]r.Member, error) {
	day := reference(q)
	if err := u.require(action, day); err != nil {
		return nil, err
	}
	var out []r.Member
	identities := make(map[string][2]string)
	units := make(map[string]string)
	err := u.eachTerm(q.ReportDay, func(t st.HRServiceReportTerm) (bool, error) {
		v, e := u.store.Staffing.HRServiceAt(u.ctx, t.Employment, t.Assignment, q.ReportDay)
		if e != nil {
			return false, e
		}
		if v.SourceKind != "employment" && v.SourceKind != "assignment" && v.SourceKind != "unregistered" {
			return false, errors.New("unknown HR service source")
		}
		m := r.Member{Person: t.Person, Employment: t.Employment, Assignment: t.Assignment, BU: t.BU, TermVersion: t.Source, Action: t.Action, TermRevision: t.Revision,
			Kind: v.SourceKind, Record: v.Record, Revision: v.Revision, Version: v.Publication, Area: v.Area, AreaName: v.AreaName, AreaVersion: v.AreaSource, AreaRecord: v.AreaRecord, AreaRevision: v.AreaRevision,
			Subarea: v.Subarea, SubareaName: v.SubareaName, ChildVersion: v.ChildSource, ChildRecord: v.ChildRecord, ChildRevision: v.ChildRevision}
		ok, e := u.visible(action, q, m)
		if e != nil || !ok {
			return false, e
		}
		id, found := identities[t.Person]
		if !found {
			id[0], id[1], e = u.store.People.ReportPersonIdentity(u.ctx, u.instance, t.Person)
			if e != nil {
				return false, e
			}
			identities[t.Person] = id
		}
		m.Name, m.Number = id[0], id[1]
		if m.BU != "" {
			code, found := units[m.BU]
			if !found {
				code, e = u.store.Units.ReportBUCode(u.ctx, m.BU)
				if e != nil {
					return false, e
				}
				units[m.BU] = code
			}
			m.BUCode = code
		}
		if app.Matches(q, m) {
			out = append(out, m)
		}
		return false, nil
	})
	return out, err
}
func (s *Store) Query(ctx context.Context, c f.Credentials, q r.Filter, withDetails bool) (r.Result, error) {
	q, err := app.Normalize(q)
	if err != nil {
		return r.Result{}, err
	}
	action := summary
	if withDetails {
		action = detail
	}
	return run(ctx, s, c, false, func(u *inquiry) (r.Result, error) {
		rows, err := u.members(q, action)
		if err != nil {
			return r.Result{}, err
		}
		out := app.Summarize(q, rows, withDetails)
		if q.Area != "" {
			out.FilterCovered, err = u.namedFilterCovered(q, action)
		}
		return out, err
	})
}
