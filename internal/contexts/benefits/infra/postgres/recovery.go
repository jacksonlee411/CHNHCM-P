package postgres

import (
	"context"
	"errors"

	"chnhcm.local/chnhcm/internal/contexts/benefits/domain"
	"chnhcm.local/chnhcm/internal/contexts/benefits/infra/postgres/generated"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func (s *Store) lockCommand(ctx context.Context, actor CommandActor, operation string) error {
	return dbtx.Lock(ctx, "benefits/request/"+s.Instance+"/"+actor.Subject+"/"+operation+"/"+actor.Request)
}

// A negative result fences only this exact route. Neither a successful
// request elsewhere nor a concurrent request elsewhere changes that result.
type RequestTarget struct {
	ID                string // enrollment person or cost assignment
	Enrollment, Month string
}

func (target RequestTarget) key(key generated.FindCommandReceiptParams) generated.CommandClosedParams {
	result := generated.CommandClosedParams{InstanceID: key.InstanceID, SubjectID: key.SubjectID, Operation: key.Operation, RequestID: key.RequestID, TargetID: target.ID, EnrollmentID: optionalID(target.Enrollment)}
	if target.Month != "" {
		result.Month = dbBusinessDate(target.Month + "-01")
	}
	return result
}

// ResolveMissing and lookupCommand serialize on the same actor and operation.
// A GET never closes anything. When a receipt exists the caller still has to
// authorize the actual original in the same transaction.
func (s *Store) ResolveMissing(ctx context.Context, actor CommandActor, operation string, target RequestTarget) (bool, error) {
	if !f.ValidID(actor.Subject) || !f.ValidID(actor.Request) {
		return false, f.Fail(400, "BENEFIT_COMMAND_ID", "请使用有效的办理申请号")
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return false, err
	}
	if err = s.lockCommand(ctx, actor, operation); err != nil {
		return false, err
	}
	q := generated.New(tx)
	key := generated.FindCommandReceiptParams{InstanceID: s.Instance, SubjectID: actor.Subject, Operation: operation, RequestID: actor.Request}
	scope := target.key(key)
	found, err := q.ReceiptForTarget(ctx, generated.ReceiptForTargetParams(scope))
	if err != nil || found {
		return false, err
	}
	return true, q.CloseCommand(ctx, generated.CloseCommandParams(scope))
}

// This is only a locator, including explicit zero. Never project the assignment
// until M04 and the original cost have both passed current access checks.
func (s *Store) OriginalPost(ctx context.Context, enrollment, month string) (string, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return "", err
	}
	row, err := generated.New(tx).CostByBusinessKey(ctx, generated.CostByBusinessKeyParams{InstanceID: s.Instance, EnrollmentID: enrollment, Month: dbBusinessDate(month + "-01"), Purpose: domain.PersonalDeductionPurpose})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return row.BenefitsCost.AssignmentID, nil
}

func (s *Store) PeopleQuery(ctx context.Context, subject, session, ref, keyword string) (string, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return "", err
	}
	q := generated.New(tx)
	if ref == "" {
		id := f.NewID()
		return id, q.CreatePeopleQuery(ctx, generated.CreatePeopleQueryParams{InstanceID: s.Instance, SubjectID: subject, SessionID: session, Ref: id, Keyword: keyword})
	}
	word, err := q.PeopleKeyword(ctx, generated.PeopleKeywordParams{InstanceID: s.Instance, SubjectID: subject, SessionID: session, Ref: ref})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", f.Fail(404, "BENEFIT_QUERY_EXPIRED", "查询条件已失效，请重新查询")
	}
	return word, err
}

func (s *Store) ClearQueries(ctx context.Context, db generated.DBTX, session string) error {
	q := generated.New(db)
	if session == "" {
		return q.SweepPeopleQueries(ctx, s.Instance)
	}
	return q.DropPeopleQueries(ctx, generated.DropPeopleQueriesParams{InstanceID: s.Instance, SessionID: session})
}
