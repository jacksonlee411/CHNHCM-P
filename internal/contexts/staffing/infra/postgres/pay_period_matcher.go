package postgres

import (
	"context"
	"errors"

	"chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5/pgconn"
)

var _ public.PayPeriodMatcher = (*Store)(nil)

func (s *Store) HasActivePayDay(ctx context.Context, assignment string, span foundation.Period) (bool, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return false, err
	}
	if !foundation.ValidID(assignment) || span.Until == "" || !span.Valid() {
		return false, errors.New("invalid pay period lookup")
	}

	// Lock first. A join in this statement could still see an older snapshot
	// of the immutable rows if the publisher just replaced the head.
	var version string
	err = tx.QueryRow(ctx, `SELECT version FROM staffing.assignment_head
		WHERE instance_id=$1 AND assignment_id=$2 FOR SHARE NOWAIT`, s.Instance, assignment).Scan(&version)
	if err != nil {
		return false, payPeriodError(err)
	}

	var cancelled bool
	var active *bool
	err = tx.QueryRow(ctx, activePayDaySQL, s.Instance, assignment, version, span.From, span.Until).Scan(&cancelled, &active)
	if err != nil {
		return false, payPeriodError(err)
	}
	if cancelled {
		return false, nil
	}
	// NULL is a missing placement basis, distinct from a gap in a known one.
	if active == nil {
		return false, errors.New("missing assignment placements")
	}
	return *active, nil
}

func payPeriodError(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "55P03", "40001", "40P01":
			return assignmentConflict()
		}
	}
	return err
}

// The action identifies the exit boundary even when its occurrence department
// has been rebased onto a new revision, or a Leave closes several assignments.
const activePayDaySQL = `
WITH members AS (
	SELECT a.kind, a.id, m.revision
	FROM staffing.assignment_member m
	JOIN staffing.employment_action a ON (a.instance_id,a.id)=(m.instance_id,m.action_id)
	JOIN staffing.employment_action_revision r ON (r.instance_id,r.action_id,r.revision)=(m.instance_id,m.action_id,m.revision)
	WHERE m.instance_id=$1 AND m.assignment_id=$2 AND m.version=$3
), term AS (
	SELECT t.period * daterange(NULL,x.first_inactive,'[)') AS effective
	FROM staffing.assignment t
	JOIN staffing.assignment_publication p ON (p.instance_id,p.assignment_id)=(t.instance_id,t.id)
	JOIN staffing.assignment_source s ON (s.instance_id,s.assignment_id,s.version)=(p.instance_id,p.assignment_id,p.version)
	LEFT JOIN staffing.assignment_exit x ON (x.instance_id,x.assignment_id)=(t.instance_id,t.id)
	WHERE t.instance_id=$1 AND t.id=$2 AND p.version=$3
	  AND EXISTS (SELECT FROM members WHERE kind IN ('Hire','AdditionalAssignment','ParallelEmployment','Rehire'))
	  AND EXISTS (SELECT FROM members WHERE (id,revision)=(s.action_id,s.revision))
	  AND x.action_id IS NOT DISTINCT FROM (SELECT id FROM members WHERE kind IN ('Leave','EndAssignment'))
)
SELECT EXISTS (SELECT FROM members WHERE kind='CancelHire'),
       (SELECT bool_or((seg.period * term.effective) && daterange($4::date,$5::date,'[)'))
        FROM staffing.assignment_segment seg
        WHERE seg.instance_id=$1 AND seg.assignment_id=$2 AND seg.version=$3
          AND seg.period && term.effective)
FROM term`
