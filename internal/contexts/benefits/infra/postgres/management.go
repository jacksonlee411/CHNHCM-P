package postgres

import (
	"context"
	"errors"

	"chnhcm.local/chnhcm/internal/contexts/benefits/domain"
	"chnhcm.local/chnhcm/internal/contexts/benefits/infra/postgres/generated"
	"chnhcm.local/chnhcm/internal/contexts/benefits/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func (s *Store) EnrollmentOptions(ctx context.Context, person, day string) ([]public.EnrollmentOption, error) {
	if !foundation.ValidID(person) || !foundation.ValidDate(day) {
		return nil, unavailableEnrollment()
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := generated.New(tx).EnrollmentOptions(ctx, generated.EnrollmentOptionsParams{InstanceID: s.Instance, PersonID: person, Day: dbBusinessDate(day)})
	if err != nil {
		return nil, err
	}
	out := make([]public.EnrollmentOption, 0, len(rows))
	for _, row := range rows {
		out = append(out, public.EnrollmentOption{ID: row.ID, Name: row.Name})
	}
	return out, nil
}

func (s *Store) EverConfirmed(ctx context.Context, enrollment string) (bool, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return false, err
	}
	return generated.New(tx).EnrollmentEverConfirmedCosts(ctx, generated.EnrollmentEverConfirmedCostsParams{InstanceID: s.Instance, EnrollmentID: enrollment})
}

// This projection is confined to M13 management. Payroll never receives it.
type ManagedCost struct {
	public.PersonalCost
	EmployerCents *int64
	Operator      string
}

func (s *Store) CostOriginal(ctx context.Context, id, revision string) (ManagedCost, error) {
	if !foundation.ValidID(id) || !foundation.ValidID(revision) {
		return ManagedCost{}, unavailableCost()
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return ManagedCost{}, err
	}
	row, err := generated.New(tx).CostWithdrawalTarget(ctx, generated.CostWithdrawalTargetParams{
		InstanceID: s.Instance, CostID: id, SavedRevision: &revision, Purpose: domain.PersonalDeductionPurpose})
	if errors.Is(err, pgx.ErrNoRows) {
		return ManagedCost{}, unavailableCost()
	}
	if err != nil {
		return ManagedCost{}, err
	}
	return ManagedCost{personalCost(row.BenefitsCost, row.BenefitsCostRevision, row.PersonID, row.OptionID), row.BenefitsCostRevision.EmployerCents, row.BenefitsCostRevision.OperatorName}, nil
}

// ReceiptOriginal only locates an immutable result. The caller checks its
// identity and current read rights, independently of the originating duty.
func (s *Store) ReceiptOriginal(ctx context.Context, actor CommandActor, operation string) (id, revision string, err error) {
	missing := foundation.Fail(404, "BENEFIT_ORIGINAL", "所选福利记录不可用")
	if !foundation.ValidID(actor.Subject) || !foundation.ValidID(actor.Request) {
		return "", "", missing
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return "", "", err
	}
	saved, err := generated.New(tx).FindCommandReceipt(ctx, generated.FindCommandReceiptParams{
		InstanceID: s.Instance, SubjectID: actor.Subject, RequestID: actor.Request, Operation: operation})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", missing
	}
	if err != nil {
		return "", "", err
	}
	switch operation {
	case "confirm_cost", "correct_cost", "withdraw_cost":
		if saved.CostID != nil && saved.CostRevision != nil {
			return *saved.CostID, *saved.CostRevision, nil
		}
	case "enroll", "correct_enrollment", "delete_enrollment":
		if saved.EnrollmentID != nil && saved.EnrollmentRevision != nil {
			return *saved.EnrollmentID, *saved.EnrollmentRevision, nil
		}
	}
	return "", "", missing
}
