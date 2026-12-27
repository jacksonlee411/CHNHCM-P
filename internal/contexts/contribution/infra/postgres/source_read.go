package postgres

import (
	"context"

	"slices"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/contribution/domain"
	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func category(kind string) bool {
	return slices.Contains([]string{"account", "policy", "enrollment", "proof"}, kind)
}
func sourceAction(kind string) string {
	if kind == "policy" || kind == "account" {
		return "setup"
	}
	return "enroll"
}

const currentRecord = `r.operation<>'delete' AND NOT EXISTS(SELECT FROM contribution.source_record n WHERE n.instance_id=r.instance_id AND n.previous=r.revision)`

type record struct {
	adopted, employerUses []org.LegalAdoption
	p.Source
	kind, employment, person, account string
}

func (r record) scope() scope {
	owner := r.Authority
	if r.person != "" {
		owner = r.account
	}
	version := r.PurposeVersion
	if r.Enrollment != nil {
		version = r.Enrollment.AssignmentSource
	}
	if r.Proof != nil {
		version = r.Proof.EnrollmentVersion
	}
	return scope{owner, r.person, r.ID, r.Revision, version, r.Period}
}
func (r record) policy() d.Policy {
	v := r.Policy
	return d.Policy{Kind: v.Kind, Region: v.Region, Published: v.Published, Period: r.Period, Lower: *v.Lower, Upper: *v.Upper, EmployeeBPS: *v.Employee, EmployerBPS: *v.Employer}
}

func (r *record) headerDestinations() []any {
	return []any{&r.ID, &r.Revision, &r.Previous, &r.Action, &r.Subject, &r.Authority, &r.From, &r.Until, &r.RecordedAt}
}

func (r *record) enrollmentDestinations() []any {
	v := new(p.EnrollmentInput)
	r.Enrollment = v
	return []any{&v.Account, &v.AccountVersion, &v.Person, &r.employment, &v.Assignment, &v.AssignmentSource, &v.Kind, &v.Eligibility, &v.IncomeSource, &v.IncomeYear, &v.Declared}
}

func (r *record) checkEnrollment(version string) error {
	if r.Enrollment.IncomeSource != version {
		return incompleteSource{}
	}
	r.person, r.account = r.Enrollment.Person, r.Enrollment.Account
	return nil
}

func (s *Store) record(ctx context.Context, kind, id, rev string) (record, error) {
	var r record
	if !category(kind) || id == "" && rev == "" || id != "" && !ids(id) || rev != "" && !ids(rev) {
		return r, missing()
	}
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return r, e
	}
	source, _ := ctx.Value(setupKey{}).(*payrollSetup)
	reuse := rev != "" && (kind == "enrollment" || kind == "proof") && source != nil && source.tx == tx && source.instance == s.Instance
	key := [3]string{kind, id, rev}
	if reuse {
		if v, ok := source.originals[key]; ok {
			return copyPayrollSource(v), nil
		}
	}
	r.kind = kind
	e = tx.QueryRow(ctx, `SELECT id::text,revision::text,coalesce(previous::text,''),operation,subject_id::text,authority_id::text,
 lower(period)::text,coalesce(upper(period)::text,''),to_jsonb(recorded_at)#>>'{}'
 FROM contribution.source_record r WHERE instance_id=$1 AND category=$2
 AND ($3::text='' OR id=nullif($3,'')::uuid)
 AND (revision=nullif($4,'')::uuid OR ($4::text='' AND `+currentRecord+`))`, s.Instance, kind, id, rev).Scan(r.headerDestinations()...)
	if e == pgx.ErrNoRows {
		return record{}, missing()
	}
	if e != nil {
		return record{}, dependencyFailure(e)
	}
	version := r.Revision
	if r.Action == "delete" {
		version = r.Previous
	}
	if sourceAction(kind) == "setup" {
		r.adopted, e = s.configurationUses(ctx, version, "contribution", r.Period)
		if e != nil {
			return record{}, e
		}
		r.PurposeVersion = r.adopted[0].PurposeVersion
	}
	row := func(q string) pgx.Row { return tx.QueryRow(ctx, q, s.Instance, version) }
	switch kind {
	case "policy":
		v := new(p.PolicyInput)
		r.Policy = v
		e = row(`SELECT kind,region,published::text,reference,lower_cents,upper_cents,employee_bps,employer_bps FROM contribution.policy WHERE instance_id=$1 AND revision=$2`).Scan(&v.Kind, &v.Region, &v.Published, &v.Reference, &v.Lower, &v.Upper, &v.Employee, &v.Employer)
	case "account":
		v := new(p.AccountInput)
		r.Account = v
		r.employerUses, e = s.configurationUses(ctx, version, "employer", r.Period)
		if e != nil {
			return record{}, e
		}
		v.EmployerPurposeVersion = r.employerUses[0].PurposeVersion
		e = row(`SELECT employer_id::text,region,scheme,code,name,unit_bps FROM contribution.agency_account WHERE instance_id=$1 AND revision=$2`).Scan(&v.Employer, &v.Region, &v.Scheme, &v.Code, &v.Name, &v.Unit)
	case "enrollment":
		e = row(`SELECT account_id::text,account_version::text,person_id::text,employment_id::text,assignment_id::text,assignment_source::text,kind,eligibility,income_source::text,income_year,declared_cents FROM contribution.enrollment WHERE instance_id=$1 AND revision=$2`).Scan(r.enrollmentDestinations()...)
		if e == nil {
			if err := r.checkEnrollment(version); err != nil {
				return record{}, err
			}
		}
	case "proof":
		v := new(p.ProofInput)
		r.Proof = v
		e = row(`SELECT enrollment_id::text,enrollment_version::text,origin,event_id,line_id,source_version,status,business_day::text,amount_cents,e.person_id::text,e.account_id::text FROM contribution.proof q JOIN contribution.enrollment e ON e.instance_id=q.instance_id AND e.revision=q.enrollment_version WHERE q.instance_id=$1 AND q.revision=$2`).Scan(&v.Enrollment, &v.EnrollmentVersion, &v.Origin, &v.Event, &v.Line, &v.Version, &v.Status, &v.BusinessDay, &v.Amount, &r.person, &r.account)
	}
	if e == pgx.ErrNoRows {
		return record{}, incompleteSource{verificationFailure{e}}
	}
	if e != nil {
		return record{}, dependencyFailure(e)
	}
	if reuse && r.Revision == rev && r.Capabilities == nil {
		source.originals[key] = copyPayrollSource(r)
	}
	return r, nil
}

func (s *Store) Source(ctx context.Context, g access.Guard, kind, id, rev string) (p.Source, error) {
	if !ids(id) {
		return p.Source{}, missing()
	}
	r, e := s.record(ctx, kind, id, rev)
	if e != nil {
		return p.Source{}, e
	}
	return s.sourceView(ctx, g, r)
}
func (s *Store) sourceView(ctx context.Context, g access.Guard, r record) (p.Source, error) {
	if e := s.checkSource(ctx, g, r, ""); e != nil {
		return p.Source{}, e
	}
	write, e := s.authorize(ctx, g, r.scope(), sourceAction(r.kind))
	if e != nil {
		return p.Source{}, e
	}
	current, e := s.capabilityRecord(ctx, r.kind, r.ID)
	if e != nil && !unavailable(e) {
		return p.Source{}, e
	}
	if e == nil {
		if current.ID != r.ID || current.Action == "delete" {
			return p.Source{}, incompleteSource{}
		}
		if err := s.matchRecord(ctx, current); err != nil {
			return p.Source{}, err
		}
	}
	can := write.Allowed && current.Revision == r.Revision
	remove := can
	if can {
		if err := s.canRemove(ctx, r); err != nil {
			if !inapplicable(err) {
				return p.Source{}, err
			}
			remove = false
		}
	}
	if can && r.Proof != nil {
		// A new correction has to adopt the current registration. Reading
		// this proof or removing an unused one does not require that grant.
		reg, err := s.capabilityRecord(ctx, "enrollment", r.Proof.Enrollment)
		if err == nil {
			if reg.ID != r.Proof.Enrollment || reg.Action == "delete" {
				return p.Source{}, incompleteSource{}
			}
			if failure := s.matchRecord(ctx, reg); failure != nil {
				return p.Source{}, failure
			}
			_, err = s.check(ctx, g, reg.scope(), "enroll")
		}
		if err != nil && !unavailable(err) {
			return p.Source{}, err
		}
		can = err == nil && covers(reg.Period, r.Period)
	}
	r.Capabilities = map[string]p.Capability{"correct": {Allowed: can}, "delete": {Allowed: remove}}
	return r.Source, nil
}

func (s *Store) StatutoryTargets(ctx context.Context, kind string, list []string, period f.Period) ([]access.Target, error) {
	start, e := time.Parse(time.DateOnly, period.From)
	if kind != "contribution_account" || e != nil || period != daySpan(start) || !ids(list...) {
		return nil, invalid()
	}
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, e
	}
	if list != nil {
		list = slices.Clone(list)
		slices.Sort(list)
		list = slices.Compact(list)
		for _, id := range list {
			if e = s.accountLock(ctx, id, false); e != nil {
				return nil, e
			}
		}
	}
	rows, e := tx.Query(ctx, `SELECT r.id::text,a.code,a.name FROM contribution.source_record r JOIN contribution.agency_account a USING(instance_id,revision)
 WHERE r.instance_id=$1 AND ($2::uuid[] IS NULL OR r.id=ANY($2)) AND r.period @> $3::date AND `+currentRecord+` ORDER BY a.code,r.id`, s.Instance, list, period.From)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (access.Target, error) {
		v := access.Target{Kind: kind}
		err := row.Scan(&v.ID, &v.Code, &v.Name)
		return v, err
	})
}

// Bind the administration check to the selected identity through commit.
// Nil lists are discovery, explicit keys are publication or first issue.
func (s *Store) accountLock(ctx context.Context, id string, write bool) error {
	key := "contribution/account/" + s.Instance + "/" + id
	if write {
		return dbtx.Lock(ctx, key)
	}
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(hashtextextended($1,0))", key)
	return e
}

// A deleted source has no current version. A failed selection of a live
// version must not silently disable actions on an otherwise valid replay.
func (s *Store) capabilityRecord(ctx context.Context, kind, id string) (record, error) {
	current, err := s.record(ctx, kind, id, "")
	if err != nil && !unavailable(err) {
		return record{}, err
	}
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return record{}, e
	}
	var ok bool
	e = tx.QueryRow(ctx, `SELECT coalesce((SELECT r.revision::text FROM contribution.source_record r
 WHERE r.instance_id=$1 AND r.category=$2 AND r.id=$3 AND `+currentRecord+`),'')=$4`, s.Instance, kind, id, current.Revision).Scan(&ok)
	if e != nil {
		return record{}, dependencyFailure(e)
	}
	if !ok {
		return record{}, incompleteSource{}
	}
	return current, err
}
