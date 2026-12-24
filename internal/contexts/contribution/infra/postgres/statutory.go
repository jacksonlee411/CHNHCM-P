package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"slices"
	"strings"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	people "chnhcm.local/chnhcm/internal/contexts/personnel/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type Store struct {
	purposeVersions map[string][2]string
	// Only a positive M02 determination may filter a purpose from choices.
	PurposeInapplicable func(error) bool
	Instance            string
	People              people.StatutoryIdentities
	Posts               st.StatutorySources
	Purpose             func(context.Context, access.Guard, string, org.PurposeCheck) ([]org.LegalAdoption, error)
	Principal           func(context.Context, access.Guard, string, org.PurposeCheck) ([]org.LegalAdoption, error)
	EnterpriseID        func(context.Context) (string, error)
	guard               access.Guard
}

// WithGuard returns a request-local copy. Never retain a guard in the shared store.
func (s Store) WithGuard(g access.Guard) *Store { s.guard = g; return &s }
func missing() error                            { return f.Fail(404, "CONTRIBUTION_UNAVAILABLE", "参缴原件不可用") }
func denied() error                             { return f.Fail(403, "CONTRIBUTION_DENIED", "当前操作不可用") }
func invalid() error {
	return f.Fail(400, "CONTRIBUTION_INPUT", "请核对参缴原件、期间和必填字段")
}
func conflict() error {
	return f.Fail(409, "CONTRIBUTION_CHANGED", "参缴依据、余额或前件已变化，请重新核对")
}
func ids(v ...string) bool {
	for _, id := range v {
		if !f.ValidID(id) {
			return false
		}
	}
	return true
}
func monthPeriod(m string) (f.Period, error) {
	t, e := time.Parse("2006-01", m)
	if e != nil || t.Year() < 1 || t.Year() >= 9999 {
		return f.Period{}, invalid()
	}
	return f.Period{From: m + "-01", Until: t.AddDate(0, 1, 0).Format(time.DateOnly)}, nil
}
func covers(a, b f.Period) bool {
	return a.From <= b.From && (a.Until == "" || b.Until != "" && a.Until >= b.Until)
}

// Reuse the immutable enterprise identifier only during one current
// enrollment listing. Session validity and grant windows are not cached.
type enrollmentEnterpriseKey struct{}
type enrollmentEnterprise struct {
	store       *Store
	tx          pgx.Tx
	subject, id string
}

func (s *Store) enterprise(ctx context.Context, g access.Guard) (string, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return "", e
	}
	if g == nil || g.Principal().InstanceID != s.Instance || !ids(s.Instance, g.Principal().ID) || s.EnterpriseID == nil {
		return "", missing()
	}
	if e := g.ValidateUse(); e != nil {
		return "", accessFailure(e)
	}
	if v, ok := ctx.Value(enrollmentEnterpriseKey{}).(enrollmentEnterprise); ok && v.store == s && v.tx == tx && v.subject == g.Principal().ID {
		return v.id, nil
	}
	id, err := s.EnterpriseID(ctx)
	return id, dependencyFailure(err)
}

type scope struct {
	owner, person, id, revision, version string
	period                               f.Period
}

func (s *Store) authorize(ctx context.Context, g access.Guard, d scope, action string) (access.Decision, error) {
	enterprise, e := s.enterprise(ctx, g)
	if e != nil {
		return access.Decision{}, e
	}
	kind := "contribution_account"
	if d.person == "" {
		kind = "contribution_principal"
	}
	fact := access.StatutoryFact{InstanceID: s.Instance, EnterpriseID: enterprise, ScopeKind: kind, ScopeID: d.owner, PersonID: d.person, RecordID: d.id, Revision: d.revision, SourceVersion: d.version, Period: d.period, BusinessAt: d.period.From}
	var fields []string
	switch action {
	case "setup":
		fields = []string{"contributionSetup"}
	case "enroll":
		fields = []string{"contributionBasis"}
	}
	decision, err := access.StatutoryAccess(ctx, g, "contribution."+action, fact, fields)
	return decision, accessFailure(err)
}

func (s *Store) check(ctx context.Context, g access.Guard, d scope, action string) (bool, error) {
	read, field := "read", "contributionBasis"
	if d.person == "" {
		read, field = "setup.read", "contributionSetup"
	}
	decision, e := s.authorize(ctx, g, d, read)
	if e != nil {
		return false, e
	}
	if !decision.Allowed || !slices.Contains(decision.ReadFields, field) {
		return false, missing()
	}
	employer := slices.Contains(decision.ReadFields, "contributionEmployerAmount")
	if action != "" {
		if (action == "determine" || action == "reassess") && !employer {
			return false, denied()
		}
		decision, e = s.authorize(ctx, g, d, action)
		if e != nil {
			return false, e
		}
		if !decision.Allowed {
			return false, denied()
		}
	}
	return employer, nil
}

// The exact records whose access was checked travel with the receipt.
// A replay must not project a second, independently selected version.
type checkedReceipt struct {
	p.Receipt
	digest []byte
	quote  p.QuoteResult
	source record
}

func (s *Store) receipt(ctx context.Context, g access.Guard, key string) (*checkedReceipt, []byte, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, nil, e
	}
	if !ids(key) {
		return nil, nil, invalid()
	}
	if _, e = s.enterprise(ctx, g); e != nil {
		return nil, nil, e
	}
	subject := g.Principal().ID
	if e = dbtx.Lock(ctx, "contribution/request/"+s.Instance+"/"+subject+"/"+key); e != nil {
		return nil, nil, e
	}
	var r checkedReceipt
	var raw string
	r.RequestID = key
	e = tx.QueryRow(ctx, `SELECT action,object_id::text,revision::text,digest FROM contribution.command_receipt WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3`, s.Instance, subject, key).Scan(&raw, &r.Original.ID, &r.Original.Revision, &r.digest)
	if e == pgx.ErrNoRows {
		return nil, nil, nil
	}
	if e != nil {
		return nil, nil, dependencyFailure(e)
	}
	kind, action, ok := strings.Cut(raw, "/")
	if !ok || !ids(r.Original.ID, r.Original.Revision) || len(r.digest) != sha256.Size ||
		!(kind == "assessment" && (action == "determine" || action == "reassess") || category(kind) && (action == "create" || action == "correct" || action == "delete")) {
		return nil, nil, missing()
	}
	r.Original.Kind, r.Action = kind, action
	if e = s.receiptAccess(ctx, g, &r); e != nil {
		return nil, nil, e
	}
	return &r, r.digest, nil
}
func (s *Store) request(ctx context.Context, g access.Guard, key, kind, action string, in any) (*checkedReceipt, []byte, error) {
	r, old, e := s.receipt(ctx, g, key)
	if e != nil {
		return nil, nil, e
	}
	b, e := json.Marshal(in)
	if e != nil {
		return nil, nil, e
	}
	h := sha256.Sum256(append([]byte(kind+"/"+action+"/"), b...))
	if r != nil {
		if r.Original.Kind != kind || r.Action != action || !bytes.Equal(h[:], old) {
			return nil, nil, conflict()
		}
	} else {
		tx, _ := dbtx.Require(ctx)
		var taken bool
		e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM contribution.obligation WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3)", s.Instance, g.Principal().ID, key).Scan(&taken)
		if e != nil {
			return nil, nil, e
		}
		if taken {
			return nil, nil, conflict()
		}
	}
	return r, h[:], nil
}
func (s *Store) saveReceipt(ctx context.Context, g access.Guard, key, kind, action, id, rev string, digest []byte) error {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO contribution.command_receipt(instance_id,subject_id,request_id,action,object_id,revision,digest) VALUES($1,$2,$3,$4,$5,$6,$7)`, s.Instance, g.Principal().ID, key, kind+"/"+action, id, rev, digest)
	return e
}
func (s *Store) CommandReceipt(ctx context.Context, g access.Guard, key string) (p.Receipt, error) {
	r, _, e := s.receipt(ctx, g, key)
	if e != nil {
		return p.Receipt{}, e
	}
	if r == nil {
		return p.Receipt{}, missing()
	}
	return r.Receipt, nil
}

func (s *Store) IsRegular(ctx context.Context, person, month, revision string) (bool, error) {
	if !ids(person) {
		return false, missing()
	}
	if _, e := monthPeriod(month); e != nil {
		return false, e
	}
	head, e := s.Current(ctx, person, month)
	if e != nil || head == nil {
		return false, e
	}
	if revision == "" {
		revision = head.Revision
	}
	if !ids(revision) {
		return false, missing()
	}
	tx, _ := dbtx.Require(ctx)
	var ok bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM contribution.regular_assessment r JOIN contribution.obligation b USING(instance_id,revision)
 WHERE b.instance_id=$1 AND b.person_id=$2 AND b.month=$3 AND b.revision=$4)`, s.Instance, person, month+"-01", revision).Scan(&ok)
	if e != nil {
		return false, e
	}
	return ok, nil
}
