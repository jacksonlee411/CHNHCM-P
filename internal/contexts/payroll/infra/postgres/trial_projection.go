package postgres

import (
	"context"
	"math/big"
	"slices"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	w "chnhcm.local/chnhcm/internal/contexts/worktime/public"
)

// TimeSourcePolicy adapts the X03 public source reads to an actual worktime
// original. Assessing a source here never changes access to the wage result.
type TimeSourcePolicy struct {
	Entry func(context.Context, a.Guard, string, string, string, string, string) (a.Decision, error)
	Read  func(context.Context, a.Guard, string, string, w.Publication) (a.Decision, error)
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
			case line.ResultItem == "ABSENCE":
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
	if s.TimeSourcePolicy.Read == nil {
		return nil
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
	for i := range trial.Lines {
		line := &trial.Lines[i]
		if line.Time == nil {
			continue
		}
		allowed, err := canRead(line.Time.Kind, line.Time.Revision)
		if err != nil {
			return err
		}
		if !allowed {
			line.HideSource()
		}
	}
	var err error
	if trial.AttendanceRevision, err = permittedTimeRevision(trial.AttendanceRevision, "attendance", canRead); err != nil {
		return err
	}
	trial.AbsenceRevision, err = permittedTimeRevision(trial.AbsenceRevision, "absence", canRead)
	return err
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
	} else {
		original, e := s.Times.Original(ctx, assignment, revision)
		if hidden(e) {
			return false, nil
		}
		if e != nil {
			return false, e
		}
		if original.Kind != kind || original.Month != month || original.Assignment != assignment {
			return false, nil
		}
		decision, err = s.TimeSourcePolicy.Read(ctx, u.guard, s.Instance, u.enterprise, original)
	}
	return decision.Allowed && slices.Contains(decision.ReadFields, "days"), err
}

func (s *Store) projectSettlementTrials(ctx context.Context, u *unit, trials []p.Trial) error {
	for i := range trials {
		if err := s.projectPayrollTrial(ctx, u, &trials[i]); err != nil {
			return err
		}
	}
	return nil
}
