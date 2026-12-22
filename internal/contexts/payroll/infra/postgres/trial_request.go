package postgres

import (
	"context"
	"errors"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"github.com/jackc/pgx/v5"
)

// Both submission forms share one request namespace. Authorize the stored
// assignments and original group shares before comparing even the form.
func (s *Store) savedTrial(ctx context.Context, u *unit, key string) (p.Trial, bool, bool, error) {
	var v p.Trial
	err := u.tx.QueryRow(ctx, "SELECT payroll.trial_original_result(instance_id,id),status,period_id::text FROM payroll.trial WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3", s.Instance, u.subject, key).Scan(&v, &v.Status, &v.PeriodID)
	if errors.Is(err, pgx.ErrNoRows) {
		return p.Trial{}, false, false, nil
	}
	if err != nil {
		return p.Trial{}, false, false, err
	}
	_, r, err := s.assignmentRights(ctx, u, v.Assignment, true)
	if err == st.PayAssignmentAbsent {
		return p.Trial{}, false, false, rightsFailure(err)
	}
	if err != nil {
		return p.Trial{}, false, false, err
	}
	// Cancellation owns the same lock. Only the immutable original can
	// be reused from before the wait.
	if err := u.tx.QueryRow(ctx, "SELECT status FROM payroll.trial WHERE instance_id=$1 AND id=$2", s.Instance, v.ID).Scan(&v.Status); err != nil {
		return p.Trial{}, false, false, err
	}
	if err := s.requireOriginal(ctx, u, v, true); err != nil {
		return p.Trial{}, false, false, err
	}
	history := r.CanRead("history")
	if err := s.authorizeResult(ctx, u, history, v); err != nil {
		return p.Trial{}, false, false, err
	}
	return v, history, true, nil
}

func (s *Store) trialAssignments(ctx context.Context, u *unit, ids []string, saved bool) (string, map[string]bool, error) {
	var person string
	rights := map[string]bool{}
	for _, id := range ids {
		term, r, e := s.assignmentRights(ctx, u, id, true)
		if saved && e == st.PayAssignmentAbsent {
			return "", nil, rightsFailure(e)
		}
		if u.action == "run" && (IsResultHidden(e) || e == st.PayAssignmentAbsent) {
			return "", nil, forbidden()
		}
		if e != nil {
			return "", nil, e
		}
		if person != "" && person != term.Person {
			return "", nil, forbidden()
		}
		person = term.Person
		rights[id] = r.CanRead("history")
	}
	return person, rights, nil
}

func (s *Store) savedTrialBatch(ctx context.Context, u *unit, key string) ([]p.Trial, p.TrialBatch, bool, error) {
	var batch p.TrialBatch
	var trials []string
	err := u.tx.QueryRow(ctx, "SELECT period_id::text,assignments::text[],trials::text[] FROM payroll.trial_batch WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3", s.Instance, u.subject, key).Scan(&batch.Period, &batch.Assignments, &trials)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, batch, false, nil
	}
	if err != nil {
		return nil, p.TrialBatch{}, false, err
	}
	if len(batch.Assignments) < 2 || len(batch.Assignments) != len(trials) {
		return nil, p.TrialBatch{}, false, rightsFailure(errors.New("incomplete trial batch"))
	}
	_, rights, err := s.trialAssignments(ctx, u, batch.Assignments, true)
	if err != nil {
		return nil, p.TrialBatch{}, false, err
	}
	results, err := s.readBatchTrials(ctx, u, batch.Assignments, trials, rights)
	if u.action == "run" && IsResultHidden(err) {
		err = forbidden()
	}
	if err != nil {
		return nil, p.TrialBatch{}, false, err
	}
	return results, batch, true, nil
}
