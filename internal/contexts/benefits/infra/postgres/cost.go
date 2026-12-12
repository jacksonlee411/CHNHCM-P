package postgres

import (
	"context"
	"errors"
	"time"

	"chnhcm.local/chnhcm/internal/contexts/benefits/domain"
	"chnhcm.local/chnhcm/internal/contexts/benefits/infra/postgres/generated"
	"chnhcm.local/chnhcm/internal/contexts/benefits/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type Store struct{ Instance string }

var _ public.PersonalCosts = (*Store)(nil)

func (s *Store) CurrentPersonalCosts(ctx context.Context, assignment, month string) ([]public.PersonalCost, error) {
	start, err := costMonth(assignment, month)
	if err != nil {
		return nil, err
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	queries := generated.New(tx)
	// The shared transaction lock protects the observed slot even when no cost exists.
	if err := queries.LockCostMonthForRead(ctx, s.costMonthLockKey(assignment, month)); err != nil {
		return nil, err
	}
	rows, err := queries.CurrentPersonalCosts(ctx, generated.CurrentPersonalCostsParams{
		InstanceID: s.Instance, AssignmentID: assignment, Month: start, Purpose: domain.PersonalDeductionPurpose,
	})
	if err != nil {
		return nil, err
	}
	out := make([]public.PersonalCost, 0, len(rows))
	for _, row := range rows {
		out = append(out, personalCost(row.BenefitsCost, row.BenefitsCostRevision, row.PersonID, row.OptionID))
	}
	return out, nil
}

func (s *Store) OriginalPersonalCost(ctx context.Context, assignment, month, cost, revision string) (public.PersonalCost, error) {
	start, err := costMonth(assignment, month)
	if err != nil || !foundation.ValidID(cost) || !foundation.ValidID(revision) {
		return public.PersonalCost{}, unavailableCost()
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return public.PersonalCost{}, err
	}
	row, err := generated.New(tx).OriginalPersonalCost(ctx, generated.OriginalPersonalCostParams{
		InstanceID: s.Instance, AssignmentID: assignment, Month: start, Purpose: domain.PersonalDeductionPurpose,
		CostID: cost, Revision: revision,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return public.PersonalCost{}, unavailableCost()
	}
	if err != nil {
		return public.PersonalCost{}, err
	}
	return personalCost(row.BenefitsCost, row.BenefitsCostRevision, row.PersonID, row.OptionID), nil
}

func (s *Store) costMonthLockKey(assignment, month string) string {
	return "benefits/" + s.Instance + "/" + assignment + "/" + month
}

func costMonth(assignment, month string) (pgtype.Date, error) {
	day := month + "-01"
	if !foundation.ValidID(assignment) || !foundation.ValidDate(day) {
		return pgtype.Date{}, foundation.Fail(422, "BENEFIT_COST_PERIOD", "请选择实际发薪任职和费用所属月")
	}
	return dbBusinessDate(day), nil
}

func unavailableCost() error {
	return foundation.Fail(404, "BENEFIT_COST_ORIGINAL", "所选福利费用原件不可用")
}

func personalCost(record generated.BenefitsCost, version generated.BenefitsCostRevision, person, option string) public.PersonalCost {
	out := public.PersonalCost{
		ID: record.ID, Revision: version.Revision,
		Person: person, Option: option, Enrollment: record.EnrollmentID, EnrollmentSource: version.EnrollmentRevision,
		Assignment: record.AssignmentID, AssignmentSource: version.AssignmentSource,
		Month: record.Month.Time.Format("2006-01"), BusinessAt: version.BusinessAt.Time.Format(time.DateOnly),
		Purpose: record.Purpose, Currency: record.Currency, Status: public.CostStatus(version.Status),
		PersonalCents: version.PersonalCents, RecordedAt: version.RecordedAt.Time.UTC(),
	}
	if version.PreviousRevision != nil {
		out.Previous = *version.PreviousRevision
	}
	return out
}
