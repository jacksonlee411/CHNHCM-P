package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"time"

	"chnhcm.local/chnhcm/internal/contexts/benefits/infra/postgres/generated"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type CommandActor struct {
	Subject, Name, Request string
}

type commandReceipt struct {
	query  *generated.Queries
	key    generated.FindCommandReceiptParams
	digest [sha256.Size]byte
	prior  *generated.FindCommandReceiptRow
}

func (s *Store) loadCommand(ctx context.Context, query *generated.Queries, actor CommandActor, operation string, input any) (commandReceipt, error) {
	receipt, err := s.lookupCommand(ctx, query, actor, operation, input)
	if err != nil {
		return receipt, err
	}
	return receipt, receipt.checkDigest()
}

func (s *Store) lookupCommand(ctx context.Context, query *generated.Queries, actor CommandActor, operation string, input any) (commandReceipt, error) {
	key := generated.FindCommandReceiptParams{
		InstanceID: s.Instance, SubjectID: actor.Subject, RequestID: actor.Request, Operation: operation,
	}
	receipt := commandReceipt{query: query, key: key}
	if !foundation.ValidID(actor.Subject) || !foundation.ValidID(actor.Request) || actor.Name == "" {
		return receipt, foundation.Fail(422, "BENEFIT_COMMAND_ID", "请使用有效的办理申请号")
	}
	if err := dbtx.Lock(ctx, "benefits/request/"+s.Instance+"/"+actor.Subject+"/"+operation+"/"+actor.Request); err != nil {
		return receipt, err
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return receipt, err
	}
	receipt.digest = sha256.Sum256(raw)
	row, err := query.FindCommandReceipt(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return receipt, nil
	}
	if err != nil {
		return receipt, err
	}
	receipt.prior = &row
	return receipt, nil
}

func (r commandReceipt) checkDigest() error {
	if r.prior != nil && !bytes.Equal(r.prior.Digest, r.digest[:]) {
		return foundation.Fail(409, "BENEFIT_COMMAND_REUSE", "此申请号已用于其他办理内容")
	}
	return nil
}

func (r commandReceipt) save(ctx context.Context, enrollmentRevision, costRevision *string) error {
	return r.query.InsertCommandReceipt(ctx, generated.InsertCommandReceiptParams{
		InstanceID: r.key.InstanceID, SubjectID: r.key.SubjectID, RequestID: r.key.RequestID, Operation: r.key.Operation,
		Digest: r.digest[:], EnrollmentRevision: enrollmentRevision, CostRevision: costRevision,
	})
}

func (s *Store) lockEnrollment(ctx context.Context, id string) error {
	return dbtx.Lock(ctx, "benefits/enrollment/"+s.Instance+"/"+id)
}

func optionalID(id string) *string {
	if id == "" {
		return nil
	}
	return &id
}

// dbBusinessDate converts a validated date or an open upper bound.
func dbBusinessDate(day string) pgtype.Date {
	value, err := time.Parse(time.DateOnly, day)
	return pgtype.Date{Time: value, Valid: err == nil}
}
