package postgres

import (
	"context"
	"crypto/sha256"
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
