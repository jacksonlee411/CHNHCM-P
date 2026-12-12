package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"github.com/jackc/pgx/v5"
	"time"

	work "chnhcm.local/chnhcm/internal/contexts/worktime/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

var _ work.Withdrawals = (*Store)(nil)

func (s *Store) Withdraw(ctx context.Context, post work.Assignment, month, kind, subject, operator, key string, cmd work.Withdrawal) (work.SourceRevision, error) {
	assignment := post.ID
	if !validPublicationRequest(assignment, month, kind, key) || !foundation.ValidID(cmd.Expected) {
		return work.SourceRevision{}, foundation.Fail(422, "TIME_INPUT", "请选择任职、所属月及要撤回的确认修订")
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return work.SourceRevision{}, err
	}
	head, err := s.head(ctx, assignment, month, kind, true)
	if err != nil {
		return work.SourceRevision{}, err
	}
	digest := sha256.Sum256([]byte("withdraw/" + assignment + "/" + month + "/" + kind + "/" + cmd.Expected))
	receipt, err := s.publicationReceipt(ctx, tx, subject, key, digest)
	if err != nil || receipt.Status != work.SourceMissing {
		return receipt, err
	}
	if len(post.Active) == 0 {
		return work.SourceRevision{}, foundation.Fail(422, "SETTLEMENT_ASSIGNMENT", "所属月内须有实际任职")
	}
	if head.Status != work.SourceConfirmed || head.Revision != cmd.Expected || head.Person != post.Person {
		return work.SourceRevision{}, foundation.Fail(409, "TIME_VERSION", "确认记录已变化，请重读原件后撤回")
	}

	published := time.Now().UTC()
	result := work.SourceRevision{
		Status: work.SourceWithdrawn, Revision: foundation.NewID(), Previous: head.Revision, Version: head.Version + 1,
		Assignment: head.Assignment, AssignmentSource: head.AssignmentSource, Person: head.Person,
		Kind: head.Kind, Month: head.Month, Unit: head.Unit, Operator: operator, RecordedAt: published.Format(time.RFC3339Nano),
	}
	_, err = tx.Exec(ctx, `INSERT INTO worktime.publication(instance_id,revision,assignment_id,month,kind,version,subject_id,request_id,
		digest,previous_revision,assignment_source,person_id,unit,operator_name,published_second,published_nanosecond,status)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,'withdrawn')`,
		s.Instance, result.Revision, result.Assignment, result.Month+"-01", result.Kind, result.Version, subject, key,
		digest[:], result.Previous, result.AssignmentSource, result.Person, result.Unit, operator,
		published.Truncate(time.Second), published.Nanosecond())
	if err != nil {
		return work.SourceRevision{}, err
	}
	return result, nil
}

// LookupWithdrawal never publishes or closes a request. A missing receipt
// alone says nothing about a write that has not yet reached the service.
func (s *Store) LookupWithdrawal(ctx context.Context, assignment, month, kind, subject, key, target string) (work.WithdrawalLookup, error) {
	var empty work.WithdrawalLookup
	if !validPublicationRequest(assignment, month, kind, key) || !foundation.ValidID(subject) {
		return empty, foundation.Fail(422, "TIME_INPUT", "请核对撤回申请")
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return empty, err
	}
	// Same order as Withdraw. Re-read after waiting for an in-flight write.
	head, err := s.head(ctx, assignment, month, kind, false)
	if err != nil {
		return empty, err
	}
	if err = dbtx.Lock(ctx, "worktime/request/"+s.Instance+"/"+subject+"/"+key); err != nil {
		return empty, err
	}
	prefix := "withdraw/" + s.Instance + "/" + subject + "/" + key + "/" + assignment + "/" + month + "/" + kind + "/"
	matches := func(revision string) bool {
		sum := sha256.Sum256([]byte(prefix + revision))
		return target == hex.EncodeToString(sum[:])
	}
	saved, _, err := scanPublication(tx.QueryRow(ctx, "SELECT "+publicationColumns+" FROM worktime.publication p WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3", s.Instance, subject, key))
	if err == nil {
		if saved.Status != work.SourceWithdrawn || saved.Assignment != assignment || saved.Kind != kind || saved.Month != month ||
			(target != "" && !matches(saved.Previous)) {
			return empty, nil
		}
		return work.WithdrawalLookup{Record: saved}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return empty, err
	}
	if target == "" || head.Status == work.SourceMissing {
		return empty, nil
	}
	if head.Status == work.SourceConfirmed && matches(head.Revision) {
		return work.WithdrawalLookup{Record: head}, nil
	}

	// Only a proven immutable successor rules out *any* later CAS on
	// this exact original. Never infer non-application from a different head.
	rows, err := tx.Query(ctx, `SELECT p.revision FROM worktime.publication p
		WHERE p.instance_id=$1 AND p.assignment_id=$2 AND p.month=$3 AND p.kind=$4 AND p.status='confirmed'
		AND EXISTS (SELECT FROM worktime.publication n WHERE n.instance_id=p.instance_id
			AND n.assignment_id=p.assignment_id AND n.month=p.month AND n.kind=p.kind AND n.previous_revision=p.revision)`,
		s.Instance, assignment, month+"-01", kind)
	if err != nil {
		return empty, err
	}
	defer rows.Close()
	for rows.Next() {
		var revision string
		if err := rows.Scan(&revision); err != nil {
			return empty, err
		}
		if matches(revision) {
			rows.Close()
			prior, err := s.OriginalRevision(ctx, assignment, month, kind, revision)
			return work.WithdrawalLookup{Record: prior, Superseded: true}, err
		}
	}
	return empty, rows.Err()
}
