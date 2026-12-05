package postgres

import (
	"context"
	"errors"

	app "chnhcm.local/chnhcm/internal/contexts/staffing/application"
	s "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func (u *unit) hierarchyTerminal(ctx context.Context, id string) (app.StoredResult, error) {
	var stored app.StoredResult
	var code, message, field string
	r := &stored.Result
	err := u.tx.QueryRow(ctx, `SELECT digest,outcome,coalesce(action,''),coalesce(hierarchy_id::text,''),coalesce(source_id::text,''),
		coalesce(failure_status,0),coalesce(failure_code,''),coalesce(failure_message,''),coalesce(failure_field,'')
		FROM staffing.position_hierarchy_terminal WHERE instance_id=$1 AND subject_id=$2 AND submission_id=$3`,
		u.store.Instance, u.guard.Principal().ID, id).Scan(&stored.Digest, &r.Outcome, &r.Action, &r.ObjectID, &r.SourceVersion,
		&r.FailureStatus, &code, &message, &field)
	if errors.Is(err, pgx.ErrNoRows) {
		return stored, nil
	}
	if err != nil {
		return stored, err
	}
	r.Kind, r.SubmissionID = s.Hierarchy, id
	if r.Outcome == "rejected" {
		r.Failure = &f.Fault{Code: code, Message: message, Field: field, Status: r.FailureStatus}
	}
	stored.Exists = true
	return stored, nil
}

func (u *unit) closeHierarchy(ctx context.Context, id string, digest []byte, r s.Result) error {
	var code, message any
	var field string
	if r.Failure != nil {
		code, message, field = r.Failure.Code, r.Failure.Message, r.Failure.Field
	}
	_, err := u.tx.Exec(ctx, `INSERT INTO staffing.position_hierarchy_terminal
		(instance_id,subject_id,submission_id,digest,outcome,hierarchy_id,source_id,action,failure_status,failure_code,failure_message,failure_field)
		VALUES ($1,$2,$3,$4,$5,nullif($6,'')::uuid,nullif($7,'')::uuid,nullif($8,''),nullif($9::integer,0),$10,$11,nullif($12,''))`,
		u.store.Instance, u.guard.Principal().ID, id, digest, r.Outcome, r.ObjectID, r.SourceVersion, r.Action,
		r.FailureStatus, code, message, field)
	return err
}
