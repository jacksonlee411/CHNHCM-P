package postgres

import (
	"context"
	"errors"
	"math/big"
	"slices"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	w "chnhcm.local/chnhcm/internal/contexts/worktime/public"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// TimeSourcePolicy adapts the X03 public source reads to an actual worktime
// original. Assessing a source here never changes access to the wage result.
type TimeSourcePolicy struct {
	Entry func(context.Context, a.Guard, string, string, string, string, string) (a.Decision, error)
	Read  func(context.Context, a.Guard, string, string, w.SourceRevision) (a.Decision, error)
}

func describeTrialLines(trial *p.Trial) {
	trial.CalculationDigest = ""
	for i := range trial.Lines {
		line := &trial.Lines[i]
		line.OriginalLine = i + 1
		if line.ResultItem == "" {
			line.ResultItem = line.Mapping.Item
		}
		if line.ResultItem == "" {
			switch {
			case line.Bonus != nil:
				line.ResultItem = "BONUS"
			case line.Allowance != nil:
				line.ResultItem = "ALLOWANCE"
			default:
				line.ResultItem = "BASIC"
			}
		}
		if line.ResultName == "" {
			switch {
			case line.ResultItem == benefitResultItem:
				line.ResultName = "福利个人扣费"
			case isAbsenceDeduction(*line):
				line.ResultName = "无薪缺勤"
			case line.Bonus != nil && line.Bonus.Name != "":
				line.ResultName = line.Bonus.Name
			case line.Allowance != nil && line.Allowance.Name != "":
				line.ResultName = line.Allowance.Name
			case line.ResultItem == "BASIC":
				line.ResultName = "基本工资"
			case line.ResultItem == "BONUS":
				line.ResultName = "奖金"
			default:
				line.ResultName = line.ResultItem
			}
		}
		if line.DisplayAmount == "" {
			if exact, ok := new(big.Rat).SetString(line.Exact); ok {
				line.DisplayAmount = exact.FloatString(2)
			}
		}
	}
}

func describeTrialResults(trials []p.Trial) {
	for i := range trials {
		describeTrialLines(&trials[i])
	}
}

func (s *Store) projectPayrollTrial(ctx context.Context, u *unit, trial *p.Trial) error {
	describeTrialLines(trial)
	if err := s.projectCalculationDecisions(ctx, u, trial); err != nil {
		return err
	}
	permissions := map[[2]string]bool{}
	canRead := func(kind, revision string) (bool, error) {
		if revision == "" {
			return false, nil
		}
		key := [2]string{kind, revision}
		if allowed, ok := permissions[key]; ok {
			return allowed, nil
		}
		allowed, err := s.readTimeAmounts(ctx, u, trial.Assignment, trial.Month, kind, revision)
		if err == nil {
			permissions[key] = allowed
		}
		return allowed, err
	}
	sourceVisible := make([]bool, len(trial.Lines))
	for i := range trial.Lines {
		line := &trial.Lines[i]
		allowed, err := s.canReadCalculationLine(ctx, u, *line)
		if err != nil {
			return err
		}
		if allowed && line.Allowance != nil {
			allowed = !u.restrictedAllowances[allowanceDecisionKey{trial.Assignment, line.Allowance.Source, line.Revision}]
		}
		if allowed && line.Time != nil && s.TimeSourcePolicy.Read != nil {
			allowed, err = canRead(line.Time.Kind, line.Time.Revision)
			if err != nil {
				return err
			}
		}
		if allowed && line.Benefit != nil {
			allowed, err = s.readBenefitOriginal(ctx, u, *line.Benefit)
			if err != nil {
				return err
			}
		}
		if line.Calculation != nil {
			trace := *line.Calculation
			for _, position := range trace.BasisOriginalLines {
				if position < 1 || position > i || !sourceVisible[position-1] {
					allowed = false
					break
				}
			}
			trace.BasisOriginalLines = nil
			line.Calculation = &trace
		}
		sourceVisible[i] = allowed
		if !allowed {
			line.HideSource()
			trial.Calendar.Denominator = 0
		} else if trace := line.Calculation; trace != nil && trace.InputRevision != "" && line.Adoption == "" {
			// Only the authorized result copy gets this reference. During storage
			// and replay Adoption on a calculated line identifies an M09 award.
			line.Adoption = onceInputAdoption(s.Instance, trace.Instance, trace.InputRevision)
		}
	}
	if s.TimeSourcePolicy.Read == nil {
		return nil
	}
	var err error
	if trial.AttendanceRevision, err = permittedTimeRevision(trial.AttendanceRevision, "attendance", canRead); err != nil {
		return err
	}
	trial.AbsenceRevision, err = permittedTimeRevision(trial.AbsenceRevision, "absence", canRead)
	return err
}

// trial_calculation fixes the input and revision actually used. The same
// regular-pay adoption can appear on several trials, at different positions.
func onceInputAdoption(instance, input, revision string) string {
	name := "urn:chnhcm:payroll:regular:once-input:" + instance + ":" + input + ":" + revision
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte(name)).String()
}

func (s *Store) readBenefitOriginal(ctx context.Context, u *unit, cost p.BenefitDeduction) (bool, error) {
	fact := a.PayrollOriginFact{
		Target: a.PayrollOriginTarget{InstanceID: s.Instance, EnterpriseID: u.enterprise, AssignmentID: cost.Assignment,
			AssignmentRevision: cost.AssignmentSource, PersonID: cost.Person, Month: cost.Month, Kind: "deduction"},
		RecordID: cost.Cost, Revision: cost.SourceRevision, BusinessAt: cost.BusinessAt, EnrollmentID: cost.Enrollment,
		EnrollmentRevision: cost.EnrollmentRevision, Purpose: cost.Purpose,
	}
	d, err := a.PayrollOriginAccess(ctx, u.guard, a.DeductionRead, fact, nil)
	return d.Allowed && slices.Contains(d.ReadFields, "deductionAmount"), err
}

func (s *Store) canReadCalculationLine(ctx context.Context, u *unit, line p.Line) (bool, error) {
	trace := line.Calculation
	if trace == nil {
		return true, nil
	}
	if line.Member == nil || s.CalculationPolicy == nil {
		return false, nil
	}
	group := line.Member.Group
	span := InputPolicyScope{Period: line.Period, PayrollAttribution: a.PayrollAttribution{Payer: group.Employer, Definition: group.Definition, Group: group.ID}}
	allowed, err := s.readCalculationAttribution(ctx, u, trace.ProgramRevision, span)
	if err != nil || !allowed || trace.InputRevision == "" {
		return allowed, err
	}
	return s.readCalculationInput(ctx, u, trace.Instance, trace.InputRevision)
}

func (s *Store) readCalculationAttribution(ctx context.Context, u *unit, revision string, span InputPolicyScope) (bool, error) {
	if s.CalculationPolicy == nil {
		return false, nil
	}
	program, err := scanCalculationProgram(u.tx.QueryRow(ctx, `SELECT `+calculationProgramIdentity+`
FROM payroll.calculation_program p JOIN payroll.calculation_program_revision r ON (p.instance_id,p.id)=(r.instance_id,r.program_id)
WHERE p.instance_id=$1 AND p.definition_id=$2 AND r.revision=$3`, s.Instance, span.Definition, revision))
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	fact := CalculationPolicyFact{Program: program, Scope: []InputPolicyScope{span}}
	decision, err := s.CalculationPolicy(ctx, u.guard, s.Instance, u.enterprise, "read", fact, nil, nil)
	return decision.Allowed, err
}

func (s *Store) readCalculationInput(ctx context.Context, u *unit, id, revision string) (bool, error) {
	input, err := s.onceInputRecord(ctx, u, id, revision)
	if err != nil {
		return false, err
	}
	visible, err := s.authorizeInput(ctx, u, "read", nil, input, nil)
	if hidden(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return visible.Target.Assignment != "" && visible.Directive != "" &&
		(input.Value == nil || visible.Value != nil && *visible.Value == *input.Value), nil
}

func permittedTimeRevision(revision, kind string, check func(string, string) (bool, error)) (string, error) {
	allowed, err := check(kind, revision)
	if !allowed || err != nil {
		return "", err
	}
	return revision, nil
}

func (s *Store) readTimeAmounts(ctx context.Context, u *unit, assignment, month, kind, revision string) (bool, error) {
	if s.TimeSourcePolicy.Read == nil {
		return true, nil
	}
	var decision a.Decision
	var err error
	if revision == "" {
		if s.TimeSourcePolicy.Entry == nil {
			return false, nil
		}
		decision, err = s.TimeSourcePolicy.Entry(ctx, u.guard, s.Instance, u.enterprise, assignment, month, kind)
		if hidden(err) {
			return false, nil
		}
		return decision.Allowed, err
	} else {
		original, e := s.Times.OriginalRevision(ctx, assignment, month, kind, revision)
		if hidden(e) {
			return false, nil
		}
		if e != nil {
			return false, e
		}
		if original.Revision != revision || original.Kind != kind || original.Month != month || original.Assignment != assignment {
			return false, nil
		}
		decision, err = s.TimeSourcePolicy.Read(ctx, u.guard, s.Instance, u.enterprise, original)
	}
	return decision.Allowed && slices.Contains(decision.ReadFields, "quantity"), err
}

func (s *Store) worktimeOrigin(ctx context.Context, assignment, month, kind, revision string) (w.Publication, error) {
	value, err := s.Times.OriginalRevision(ctx, assignment, month, kind, revision)
	if err != nil {
		return w.Publication{}, err
	}
	if value.Status != w.SourceConfirmed || value.Days == nil || value.Revision != revision ||
		value.Assignment != assignment || value.Month != month || value.Kind != kind {
		return w.Publication{}, conflict("计薪引用须对应有确认量的确切原件")
	}
	return worktimePublication(value), nil
}

func (s *Store) projectSettlementTrials(ctx context.Context, u *unit, trials []p.Trial) error {
	for i := range trials {
		if err := s.projectPayrollTrial(ctx, u, &trials[i]); err != nil {
			return err
		}
	}
	return nil
}
