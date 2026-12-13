package postgres

import (
	"context"
	"errors"

	"chnhcm.local/chnhcm/internal/contexts/benefits/domain"
	"chnhcm.local/chnhcm/internal/contexts/benefits/infra/postgres/generated"
	"chnhcm.local/chnhcm/internal/contexts/benefits/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

type CostWithdrawal struct {
	Person, Enrollment, Assignment string
	Month, Cost, Expected          string
}

// CostWithdrawalAccess checks the actual confirmed cost for a new write, or
// the exact saved withdrawal for replay, including a different submitted key.
type CostWithdrawalAccess func(ctx context.Context, actual public.PersonalCost, replay bool) error

// WithdrawCost appends an unpriced successor in the caller's transaction.
// The caller must authorize personal read and withdrawal on the actual target
// and recheck its use before commit. The HTTP adapter supplies this check.
func (s *Store) WithdrawCost(ctx context.Context, actor CommandActor, in CostWithdrawal, authorize CostWithdrawalAccess) (public.PersonalCost, error) {
	var empty public.PersonalCost
	if authorize == nil {
		return empty, errors.New("benefit withdrawal requires an authorization check")
	}
	if _, err := costMonth(in.Assignment, in.Month); err != nil {
		return empty, err
	}
	if !foundation.ValidID(in.Person) || !foundation.ValidID(in.Enrollment) ||
		!foundation.ValidID(in.Cost) || !foundation.ValidID(in.Expected) {
		return empty, unavailableCost()
	}
	query, err := s.lockCostCommand(ctx, in.Assignment, in.Month, in.Enrollment)
	if err != nil {
		return empty, err
	}
	const operation, purpose = "withdraw_cost", domain.PersonalDeductionPurpose
	input := struct {
		Operation, Purpose string
		CostWithdrawal
	}{operation, purpose, in}
	receipt, err := s.lookupCommand(ctx, query, actor, operation, RequestTarget{ID: in.Assignment, Enrollment: in.Enrollment, Month: in.Month}, input)
	if err != nil {
		return empty, err
	}
	target := generated.CostWithdrawalTargetParams{InstanceID: s.Instance, CostID: in.Cost, Purpose: purpose}
	if saved := receipt.prior; saved != nil {
		if saved.CostID == nil || saved.CostRevision == nil {
			return empty, errors.New("benefit withdrawal receipt has no cost original")
		}
		// The submitted assignment and month may differ from the saved ones.
		target.CostID, target.SavedRevision = *saved.CostID, saved.CostRevision
	}
	row, err := query.CostWithdrawalTarget(ctx, target)
	if errors.Is(err, pgx.ErrNoRows) {
		return empty, unavailableCost()
	}
	if err != nil {
		return empty, err
	}
	actual := personalCost(row.BenefitsCost, row.BenefitsCostRevision, row.PersonID, row.OptionID)
	replay := receipt.prior != nil
	if !replay && (actual.Person != in.Person || actual.Enrollment != in.Enrollment ||
		actual.Assignment != in.Assignment || actual.Month != in.Month) {
		return empty, unavailableCost()
	}
	if err := authorize(ctx, actual, replay); err != nil {
		return empty, err
	}
	if replay {
		if actual.Status != public.CostWithdrawn {
			return empty, unavailableCost()
		}
		if err := receipt.checkDigest(); err != nil {
			return empty, err
		}
		return actual, nil
	}
	current := priorCost(row.BenefitsCost, row.BenefitsCostRevision)
	next, err := current.Withdraw(in.Expected, foundation.NewID())
	if err != nil {
		return empty, err
	}
	if err := query.InsertWithdrawnCostRevision(ctx, generated.InsertWithdrawnCostRevisionParams{
		InstanceID: s.Instance, CostID: next.ID, Revision: next.Revision, PreviousRevision: &next.Previous,
		EnrollmentID: next.Key.Enrollment, EnrollmentRevision: next.EnrollmentRevision,
		AssignmentSource: next.AssignmentSource, BusinessAt: dbBusinessDate(next.BusinessAt),
		SubjectID: actor.Subject, OperatorName: actor.Name,
	}); err != nil {
		return empty, err
	}
	if err := receipt.save(ctx, nil, &next.Revision); err != nil {
		return empty, err
	}
	return s.OriginalPersonalCost(ctx, next.Assignment, next.Key.Month, next.ID, next.Revision)
}
