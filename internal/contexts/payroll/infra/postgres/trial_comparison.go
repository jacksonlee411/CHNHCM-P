package postgres

import (
	"context"
	"errors"
	"math/big"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func (s *Store) CompareTrials(ctx context.Context, cred f.Credentials, id, previous string) (out p.PayrollTrialComparison, original *p.Trial, err error) {
	if !f.ValidID(id) || !f.ValidID(previous) {
		return out, nil, missing()
	}
	err = s.within(ctx, cred, "read", func(ctx context.Context, u *unit) error {
		current, err := s.comparisonOriginal(ctx, u, id)
		if err != nil {
			if !hidden(err) {
				return err
			}
			current = p.Trial{}
		}
		before, err := s.comparisonOriginal(ctx, u, previous)
		if err != nil {
			if !hidden(err) {
				return err
			}
			before = p.Trial{}
		}
		switch {
		case current.ID != "" && before.ID != "":
			out = compareOriginalTrials(before, current)
			if err := s.projectPayrollTrial(ctx, u, &before); err != nil {
				return err
			}
			if err := s.projectPayrollTrial(ctx, u, &current); err != nil {
				return err
			}
			for i := range out.Rows {
				if ref := out.Rows[i].Before; ref != nil {
					applyComparisonOrigin(ref, before.Lines[ref.OriginalLine-1])
				}
				if ref := out.Rows[i].Current; ref != nil {
					applyComparisonOrigin(ref, current.Lines[ref.OriginalLine-1])
				}
			}
		case current.ID != "":
			original = &current
			return s.projectPayrollTrial(ctx, u, original)
		case before.ID != "":
			original = &before
			return s.projectPayrollTrial(ctx, u, original)
		default:
			return missing()
		}
		return nil
	})
	return
}

func (s *Store) comparisonOriginal(ctx context.Context, u *unit, id string) (out p.Trial, err error) {
	e := u.tx.QueryRow(ctx, `SELECT payroll.trial_original_result(instance_id,id),status,period_id::text
FROM payroll.trial WHERE instance_id=$1 AND id=$2`, s.Instance, id).Scan(&out, &out.Status, &out.PeriodID)
	if errors.Is(e, pgx.ErrNoRows) {
		return p.Trial{}, missing()
	}
	if e != nil {
		return p.Trial{}, e
	}
	_, rights, e := s.assignmentRights(ctx, u, out.Assignment, false)
	if e != nil {
		return p.Trial{}, e
	}
	if e = s.requireOriginal(ctx, u, out, false); e != nil {
		return p.Trial{}, e
	}
	if e = s.authorizeResult(ctx, u, rights.CanRead("history"), out); e != nil {
		return p.Trial{}, e
	}
	if e = s.currentStatus(ctx, u, out.Assignment, &out); e != nil {
		return p.Trial{}, e
	}
	projectEligibility(&out, rights.CanRead("history"))
	describeTrialLines(&out)
	return
}

type payrollLineIdentity struct {
	instance, assignment, period, calendar, payer, group, from, until string
}

func compareIdentity(trial p.Trial, line p.Line) payrollLineIdentity {
	if line.Member == nil || line.Member.Calendar.ID == "" || line.Member.Group.ID == "" {
		return payrollLineIdentity{}
	}
	var instance string
	// ADOPTED_AMOUNT adds a calculation trace to an existing award line.
	// Keep its original business key even when the calculation label changes.
	switch {
	case line.Benefit != nil:
		instance = "benefit/" + line.Benefit.Cost
	case line.Bonus != nil && line.Bonus.ID != "":
		instance = "bonus/" + line.Bonus.ID
	case line.Allowance != nil && line.Allowance.Source != "" && line.Allowance.Entitlement != "":
		instance = "allowance/" + line.Allowance.Source + "/" + line.Allowance.Entitlement
	case line.Award != "":
		instance = adoptedInstance(line.Award)
		if isAbsenceDeduction(line) {
			instance = "absence/" + instance
		}
	case line.Calculation != nil:
		instance = line.Calculation.Instance
	}
	if instance == "" {
		return payrollLineIdentity{}
	}
	return payrollLineIdentity{instance: instance, assignment: trial.Assignment, period: trial.PeriodID, calendar: line.Member.Calendar.ID,
		payer: line.Member.Group.Employer, group: line.Member.Group.ID, from: line.From, until: line.Until}
}

// A rule boundary can split one award into several lines without adding
// or withdrawing it. Preserve the original lines when pairing is ambiguous.
func overlapsComparisonLine(key payrollLineIdentity, other map[payrollLineIdentity][]int) bool {
	for match := range other {
		if match.from >= key.until || key.from >= match.until {
			continue
		}
		match.from, match.until = key.from, key.until
		if match == key {
			return true
		}
	}
	return false
}

func compareOriginalTrials(previous, current p.Trial) p.PayrollTrialComparison {
	comp := p.PayrollTrialComparison{Previous: previous.ID, Current: current.ID, Rows: []p.PayrollLineDifference{}}
	previousByIdentity, currentByIdentity := indexComparisonLines(previous), indexComparisonLines(current)
	paired := make([]bool, len(current.Lines))
	for _, line := range previous.Lines {
		key := compareIdentity(previous, line)
		diff := p.PayrollLineDifference{Change: "UNMATCHED", Before: comparisonLine(previous, line)}
		if key.instance != "" && len(previousByIdentity[key]) == 1 {
			switch matches := currentByIdentity[key]; len(matches) {
			case 0:
				if overlapsComparisonLine(key, currentByIdentity) {
					break
				}
				diff.Change = "REMOVED"
				diff.Difference = payrollDifference("0", line.DisplayAmount)
			case 1:
				match := current.Lines[matches[0]]
				diff.Change, diff.Current = "PAIRED", comparisonLine(current, match)
				diff.Difference = payrollDifference(match.DisplayAmount, line.DisplayAmount)
				paired[matches[0]] = true
			}
		}
		comp.Rows = append(comp.Rows, diff)
	}
	for i, line := range current.Lines {
		if paired[i] {
			continue
		}
		key := compareIdentity(current, line)
		diff := p.PayrollLineDifference{Change: "UNMATCHED", Current: comparisonLine(current, line)}
		if key.instance != "" && len(currentByIdentity[key]) == 1 && len(previousByIdentity[key]) == 0 && !overlapsComparisonLine(key, previousByIdentity) {
			diff.Change, diff.Difference = "ADDED", payrollDifference(line.DisplayAmount, "0")
		}
		comp.Rows = append(comp.Rows, diff)
	}
	if previous.Assignment == current.Assignment && previous.PeriodID == current.PeriodID {
		comp.Difference = payrollDifference(current.Gross, previous.Gross)
	}
	return comp
}

func indexComparisonLines(trial p.Trial) map[payrollLineIdentity][]int {
	out := make(map[payrollLineIdentity][]int, len(trial.Lines))
	for i, line := range trial.Lines {
		key := compareIdentity(trial, line)
		if key.instance != "" {
			out[key] = append(out[key], i)
		}
	}
	return out
}

func comparisonLine(trial p.Trial, line p.Line) *p.ComparedPayrollLine {
	return &p.ComparedPayrollLine{Trial: trial.ID, OriginalLine: line.OriginalLine,
		ResultItem: line.ResultItem, ResultName: line.ResultName, DisplayAmount: line.DisplayAmount}
}

func applyComparisonOrigin(ref *p.ComparedPayrollLine, line p.Line) {
	ref.Adoption = line.Adoption
	if line.Benefit != nil {
		ref.Adoption = line.Benefit.Adoption
	}
	if line.Calculation != nil && line.Calculation.InputRevision != "" {
		ref.Input, ref.InputRevision = line.Calculation.Instance, line.Calculation.InputRevision
	}
}

func payrollDifference(amount, original string) string {
	next, nextOK := new(big.Rat).SetString(amount)
	prior, priorOK := new(big.Rat).SetString(original)
	if !nextOK || !priorOK {
		return ""
	}
	return next.Sub(next, prior).FloatString(2)
}
