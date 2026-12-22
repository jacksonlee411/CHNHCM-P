//go:build integration

package bootstrap

import (
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	social "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Expose the actual Go read boundary to the external integration fixture.
func ReadPayrollOriginalForTest(rt *Runtime, cred f.Credentials, kind, assignment, path string) (any, error) {
	req, err := http.NewRequest("GET", path, nil)
	if err != nil {
		return nil, err
	}
	req.SetPathValue("assignmentId", assignment)
	req.AddCookie(&http.Cookie{Name: cookieName, Value: cred.Token})
	api := &API{Runtime: rt}
	if kind == "absence" || kind == "attendance" {
		return api.withAssignmentSource(req, true, func(ctx context.Context, u assignmentSession) (any, error) {
			return api.readWorktime(ctx, u, kind, req.URL.Query().Get("revision"))
		})
	}
	var out any
	err = rt.withStatutory(req.Context(), cred, kind, req, func(ctx context.Context, u statutorySession) error {
		u.q = req.URL.Query()
		var e error
		out, e = api.readAssessment(ctx, u, req, kind)
		return e
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func ReplacePayrollOriginalReaderForTest(rt *Runtime, rights a.BasePayAuthorizer, posts st.PayAssignments) func() {
	original := rt.settlement
	if rights != nil {
		rt.settlement.payAccess = rights
	}
	if posts != nil {
		rt.settlement.posts = posts
	}
	return func() { rt.settlement = original }
}

func ReadLegacyOriginalForTest(rt *Runtime, cred f.Credentials, kind, assignment, path string) (any, error) {
	req, err := http.NewRequest("GET", path, nil)
	if err != nil {
		return nil, err
	}
	req.SetPathValue("assignmentId", assignment)
	req.AddCookie(&http.Cookie{Name: cookieName, Value: cred.Token})
	ref := req.URL.Query().Get("revision")
	api := &API{Runtime: rt}
	return api.withPost(req, kind+".assess", "amount", ref != "", func(ctx context.Context, u assignmentSession) (any, error) {
		return api.legacyAssessment(ctx, u, kind, ref)
	})
}

func OverrideOriginalFinishForTest(rt *Runtime, decorate func(a.Guard) a.Guard) func() {
	original := rt.settlement.guard
	rt.settlement.guard = func(ctx context.Context, tx pgx.Tx, cred f.Credentials) (a.Guard, error) {
		g, err := original(ctx, tx, cred)
		if err != nil {
			return nil, err
		}
		return decorate(g), nil
	}
	return func() { rt.settlement.guard = original }
}

// Force rollback after a successful authorization finish, before pgx.Commit.
type failOriginalCommit struct {
	a.Guard
	tx pgx.Tx
}

func (g failOriginalCommit) RecordSessionActivity(ctx context.Context) error {
	if e := g.Guard.RecordSessionActivity(ctx); e != nil {
		return e
	}
	_, err := g.tx.Exec(ctx, "SELECT 1/0")
	if err == nil {
		return errors.New("expected transaction abort")
	}
	return nil
}
func AbortOriginalCommitForTest(rt *Runtime) func() {
	live, pending := rt.settlement.guard, rt.regular.guard
	rt.settlement.guard = func(ctx context.Context, tx pgx.Tx, cred f.Credentials) (a.Guard, error) {
		g, e := live(ctx, tx, cred)
		if e != nil {
			return nil, e
		}
		return failOriginalCommit{g, tx}, nil
	}
	rt.regular.guard = func(ctx context.Context, tx pgx.Tx, cred f.Credentials, actions []string) (a.Guard, error) {
		g, e := pending(ctx, tx, cred, actions)
		if e != nil {
			return nil, e
		}
		return failOriginalCommit{g, tx}, nil
	}
	return func() { rt.settlement.guard, rt.regular.guard = live, pending }
}
func TestAssessmentReadDecisions139(t *testing.T) {
	dependency := errors.New("private-dependency")
	for _, tc := range []struct {
		source string
		status int
		code   string
	}{
		{"legacy", 403, "SETTLEMENT_FORBIDDEN"}, {"legacy", 404, "ASSIGNMENT_UNAVAILABLE"},
		{"tax", 403, "M11_ACCESS"}, {"contribution", 404, "CONTRIBUTION_UNAVAILABLE"}, {"contribution", 403, "CONTRIBUTION_DENIED"},
	} {
		public := map[string]string{"SETTLEMENT_FORBIDDEN": "当前权限不能查看此项业务", "ASSIGNMENT_UNAVAILABLE": "所选任职不可用", "M11_ACCESS": "当前人员或扣缴范围不可用", "CONTRIBUTION_UNAVAILABLE": "参缴原件不可用", "CONTRIBUTION_DENIED": "当前操作不可用"}
		business := f.Fail(tc.status, tc.code, public[tc.code])
		for _, kind := range []string{"tax", "contribution", "legacy"} {
			if assessmentHidden(kind, fmt.Errorf("wrapped: %w", business)) != (tc.source == kind) {
				t.Fatal(kind, tc.code)
			}
			for _, e := range []error{errors.Join(business, dependency), errors.Join(dependency, business), f.Fail(tc.status, "PRIVATE", "private-code"), dependency} {
				if assessmentHidden(kind, e) {
					t.Fatal("suppressed dependency")
				}
				got := assessmentServiceError(kind, e)
				w := httptest.NewRecorder()
				respond(w, 200, nil, got)
				if w.Code != 503 || strings.Contains(w.Body.String(), "private") || got.Error() != "STATUTORY_VERIFICATION" || !errors.Is(got, e) {
					t.Fatal(kind, tc.code, w.Code)
				}
			}
		}
	}
}

func TestAssessmentPublicErrors139(t *testing.T) {
	private := errors.New("private-dependency")
	auth := f.Fail(401, "AUTH_REQUIRED", "private-session")
	old := f.Fail(404, "STATUTORY_ORIGINAL", "所选税费原件不可用")
	changed := f.Fail(409, "CONTRIBUTION_CHANGED", "private-message")
	changed.Field = "private-field"
	for _, tc := range []struct {
		e      error
		status int
	}{
		{assessmentServiceError("contribution", changed), 409},
		{assessmentServiceError("tax", changed), 503},
		{assessmentServiceError("tax", taxdb.VerificationFailure(auth)), 401},
		{assessmentServiceError("tax", errors.Join(taxdb.VerificationFailure(auth), private)), 503},
		{assessmentServiceError("tax", errors.Join(private, taxdb.VerificationFailure(auth))), 503},
		{legacyOriginalError(old), 404},
		{legacyOriginalError(f.Fail(404, "STATUTORY_ORIGINAL", "private-origin")), 503},
		{assessmentLookupError(f.Fail(404, "ASSIGNMENT_UNAVAILABLE", "private-origin"), true), 503},
		{assessmentLookupError(errors.Join(auth, auth), false), 401},
		{legacyOriginalError(errors.Join(old, private)), 503},
		{legacyOriginalError(errors.Join(private, old)), 503},
		{legacyOriginalError(changed), 503},
	} {
		w := httptest.NewRecorder()
		respond(w, 200, nil, tc.e)
		if w.Code != tc.status || strings.Contains(w.Body.String(), "private") || strings.Contains(tc.e.Error(), "private") {
			t.Errorf("unsafe status %d want %d", w.Code, tc.status)
		}
	}
}

type taxOriginalFailure struct {
	tax.Service
	fault error
}

func (r taxOriginalFailure) Original(ctx context.Context, person, month, revision string) (*tax.Assessment, error) {
	v, e := r.Service.Original(ctx, person, month, revision)
	if e != nil {
		return nil, e
	}
	return v, r.fault
}

type socialOriginalFailure struct {
	social.Service
	fault error
}

func (r socialOriginalFailure) Original(ctx context.Context, person, month, revision string) (*social.Obligation, error) {
	v, e := r.Service.Original(ctx, person, month, revision)
	if e != nil {
		return nil, e
	}
	return v, r.fault
}
func FailOriginalReadForTest(rt *Runtime, cause error) func() {
	svc := rt.settlement
	rt.settlement.tax = taxOriginalFailure{svc.tax, cause}
	rt.settlement.contribution = socialOriginalFailure{svc.contribution, cause}
	return func() { rt.settlement = svc }
}

type taxOtherBearer struct {
	tax.Service
	other string
}

func (s taxOtherBearer) Current(ctx context.Context, person, month string) (*tax.Assessment, error) {
	v, e := s.Service.Current(ctx, person, month)
	if e != nil || v == nil {
		return nil, e
	}
	copy := *v
	copy.Assignment = s.other
	return &copy, nil
}

type socialOtherBearer struct {
	social.Service
	other string
}

func (s socialOtherBearer) Current(ctx context.Context, person, month string) (*social.Obligation, error) {
	v, e := s.Service.Current(ctx, person, month)
	if e != nil || v == nil {
		return nil, e
	}
	copy := *v
	copy.Assignment = s.other
	return &copy, nil
}

type otherBearerPosts struct {
	st.PayAssignments
	other string
	fault error
	hits  *int
}

func (s otherBearerPosts) PayAssignment(ctx context.Context, enterprise, subject, id, at, today string, write bool) (st.PayAssignment, error) {
	if id == s.other {
		*s.hits++
		return st.PayAssignment{}, s.fault
	}
	return s.PayAssignments.PayAssignment(ctx, enterprise, subject, id, at, today, write)
}
func OtherBearerForTest(rt *Runtime, cause error, hits *int) func() {
	original := rt.settlement
	other := f.NewID()
	rt.settlement.tax = taxOtherBearer{original.tax, other}
	rt.settlement.contribution = socialOtherBearer{original.contribution, other}
	rt.settlement.posts = otherBearerPosts{original.posts, other, cause, hits}
	return func() { rt.settlement = original }
}

type expireOuter struct {
	a.Guard
	hits *int
}

func (g expireOuter) RecordSessionActivity(ctx context.Context) error {
	if err := g.Guard.RecordSessionActivity(ctx); err != nil {
		return err
	}
	*g.hits++
	return f.Fail(403, "ACCESS_DENIED", "当前授权已到期")
}
func ExpireOuterForTest(rt *Runtime, hits *int) func() {
	old := rt.regular.guard
	rt.regular.guard = func(ctx context.Context, tx pgx.Tx, cred f.Credentials, actions []string) (a.Guard, error) {
		g, e := old(ctx, tx, cred, actions)
		if e != nil {
			return nil, e
		}
		return expireOuter{g, hits}, nil
	}
	return func() { rt.regular.guard = old }
}

func TestAssessmentDirectoryConflict139(t *testing.T) {
	gap := f.Fail(409, "ASSIGNMENT_CHANGED", "任职或原办理已更新，请重读后核对")
	other := errors.New("private-dependency")
	verify := taxdb.VerificationFailure
	disguised := f.Fail(409, "ASSIGNMENT_CHANGED", "private-message")
	for _, kind := range []string{"tax", "contribution"} {
		wrap := func(e error) error {
			if kind == "tax" {
				return verify(e)
			}
			return e
		}
		for _, tc := range []struct {
			cause  error
			status int
		}{
			{wrap(gap), 409}, {wrap(disguised), 503}, {wrap(errors.Join(gap, other)), 503}, {wrap(errors.Join(other, gap)), 503},
			{errors.Join(wrap(gap), other), 503}, {errors.Join(other, wrap(gap)), 503},
		} {
			e := assignmentDirectoryError(kind, tc.cause)
			w := httptest.NewRecorder()
			respond(w, 200, nil, e)
			if w.Code != tc.status || strings.Contains(w.Body.String(), "private") {
				t.Errorf("directory %s %v status %d want %d", kind, e, w.Code, tc.status)
			}
			if tc.status == 409 && e.Error() != map[string]string{"tax": "M11_VERIFICATION", "contribution": "ASSIGNMENT_CHANGED"}[kind] {
				t.Fatal("directory code", e)
			}
		}
	}
}

type directoryPostFailure struct {
	st.StatutorySources
	candidates st.StatutoryCandidates
	cause      error
	visits     *int
}

func (s directoryPostFailure) StatutoryPeriods(ctx context.Context, person string, period f.Period) ([]st.StatutoryPeriod, error) {
	v, e := s.StatutorySources.StatutoryPeriods(ctx, person, period)
	if e != nil {
		return nil, e
	}
	*s.visits++
	return v, s.cause
}
func DirectoryPostFailureForTest(rt *Runtime, cause error, visits *int) func() {
	tax, social := rt.regular.directory.Posts, rt.regular.contributions.Posts
	rt.regular.directory.Posts = directoryPostFailure{tax, tax, cause, visits}
	rt.regular.contributions.Posts = directoryPostFailure{social, social.(st.StatutoryCandidates), cause, visits}
	return func() { rt.regular.directory.Posts, rt.regular.contributions.Posts = tax, social }
}
func (s directoryPostFailure) StatutoryCandidates(ctx context.Context, employer string, period f.Period) ([]string, error) {
	return s.candidates.StatutoryCandidates(ctx, employer, period)
}

// Substitute only a successful M04 response after its real access decision.
type changedBearer struct {
	st.PayAssignments
	target string
	change func(*st.PayAssignment)
}

func (s changedBearer) PayAssignment(ctx context.Context, enterprise, subject, id, day, today string, write bool) (st.PayAssignment, error) {
	v, e := s.PayAssignments.PayAssignment(ctx, enterprise, subject, id, day, today, write)
	if e == nil && id == s.target {
		s.change(&v)
	}
	return v, e
}
func ChangeBearerForTest(rt *Runtime, target string, change func(*st.PayAssignment)) func() {
	original := rt.settlement.posts
	rt.settlement.posts = changedBearer{original, target, change}
	return func() { rt.settlement.posts = original }
}
