package postgres

import (
	"context"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	h "chnhcm.local/chnhcm/internal/contexts/staffing/application/hireprep"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func secondaryDenied() error {
	return f.Fail(403, "SECONDARY_DENIED", "当前安排不在授权范围内")
}

// A dedicated grant on any original segment selects the dedicated path.
// It cannot be supplemented by a legacy target permission or vice versa.
func (u *unit) secondaryAccess(ctx context.Context, a h.Action, term f.Period, parallel bool, position string) (string, string, error) {
	var head string
	if !parallel && a.RecordNumber == 0 {
		parts, e := u.additionalParts(ctx, a, term)
		if e != nil {
			return "", "", e
		}
		selected := false
		for _, part := range parts {
			ok, err := u.employmentAllowed(ctx, access.AdditionalJob, a.Person, a.Employer, part.dept, false)
			if err != nil {
				return "", "", err
			}
			if ok {
				selected = true
				break
			}
		}
		if selected {
			version, policies, e := u.arrangementRules(ctx)
			if e != nil {
				return "", "", e
			}
			var mode h.ArrangementMode
			if e = assignmentMode(term, u.enterprise.ID, "secondary", policies, &mode); e != nil {
				return "", "", e
			}
			if version == "" {
				return "", "", assignmentConflict()
			}
			head = version
			if mode.JobRequired && !mode.PositionRequired {
				if position != "" {
					return "", "", secondaryDenied()
				}
				return access.AdditionalJob, head, u.checkAdditionalParts(ctx, a, term, parts)
			}
		}
	}
	permit := secondaryPermission(parallel)
	return permit, head, u.requireEmployment(ctx, permit, a.Person, a.Employer, a.Department)
}

// A reused appointment does not run CheckAssignment. If policy determined
// its authorization route, pin the same version before returning it.
func (u *unit) checkSecondaryPolicy(ctx context.Context, expected string) error {
	if expected == "" {
		return nil
	}
	if _, e := u.Enterprise(ctx, true); e != nil {
		return e
	}
	if e := u.policyLock(ctx, true); e != nil {
		return e
	}
	repo := u.policyStore()
	got, e := repo.Head(ctx)
	if e != nil {
		return e
	}
	if got != expected {
		return f.Fail(409, "M03_SOURCE_CHANGED", "任职政策已更新")
	}
	return nil
}

// Read the exact publication. A date before entry, a gap and an open end
// must not inherit the original appointment's department.
type additionalSpan struct{ dept, from, until string }

func (u *unit) additionalParts(ctx context.Context, a h.Action, term f.Period) ([]additionalSpan, error) {
	rows, err := u.tx.Query(ctx, `SELECT department_id::text,lower(part)::text,coalesce(upper(part)::text,'')
 FROM staffing.assignment_placement_details s
 CROSS JOIN LATERAL (SELECT period * daterange($4::date,nullif($5,'')::date,'[)') AS part) p
 WHERE s.instance_id=$1 AND s.assignment_id=$2 AND s.version=$3 AND s.period && daterange($4::date,nullif($5,'')::date,'[)')
 ORDER BY lower(part)`, u.store.Instance, a.Assignment, a.SourceVersion, term.From, term.Until)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (s additionalSpan, e error) { e = r.Scan(&s.dept, &s.from, &s.until); return })
}
func (u *unit) additionalAnchor(ctx context.Context, a h.Action, term f.Period) error {
	parts, e := u.additionalParts(ctx, a, term)
	if e != nil {
		return e
	}
	return u.checkAdditionalParts(ctx, a, term, parts)
}
func (u *unit) checkAdditionalParts(ctx context.Context, a h.Action, term f.Period, parts []additionalSpan) error {
	if a.RecordNumber != 0 {
		return secondaryDenied()
	}
	if u.store.AdditionalIdentity == nil {
		return secondaryDenied()
	}
	lookup, err := u.store.AdditionalIdentity(u.transactionContext(ctx), u.credentials)
	if err != nil {
		return err
	}
	who, ok, err := lookup(a.Person)
	if err != nil {
		return err
	}
	if !ok || who.ID != a.Person {
		return secondaryDenied()
	}
	next := term.From
	for _, s := range parts {
		if next != s.from || s.dept == "" {
			return secondaryDenied()
		}
		for _, action := range []string{"read", "directory"} {
			ok, e := u.termQuery(ctx, action, a.Assignment, a.Person, a.Employer, s.dept, false)
			if e != nil {
				return e
			}
			if !ok {
				return secondaryDenied()
			}
		}
		if err = u.requireEmployment(ctx, access.AdditionalJob, a.Person, a.Employer, s.dept); err != nil {
			return err
		}
		next = s.until
	}
	if next != term.Until {
		return secondaryDenied()
	}
	return nil
}

func (u *unit) secondaryTarget(ctx context.Context, permit, person, employer, department string) (bool, error) {
	ok, e := u.employmentAllowed(ctx, permit, person, employer, department, false)
	if e != nil || !ok {
		return false, e
	}
	read := "read"
	if permit == access.AdditionalJob {
		read = access.AdditionalJobTarget
	}
	return u.employmentAllowed(ctx, read, person, employer, department, false)
}

func (u *unit) requireSecondaryTarget(ctx context.Context, permit, person, employer, department string) error {
	ok, e := u.secondaryTarget(ctx, permit, person, employer, department)
	if e == nil && !ok {
		return secondaryDenied()
	}
	return e
}
