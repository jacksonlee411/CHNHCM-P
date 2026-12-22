package postgres

import (
	"cmp"
	"context"
	"math/big"
	"slices"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func (s *Store) CompareTrials(ctx context.Context, cred f.Credentials, id, previous string) (out p.PayrollTrialComparison, original *p.Trial, err error) {
	if !f.ValidID(id) || !f.ValidID(previous) {
		return out, nil, missing()
	}
	err = s.within(ctx, cred, "read", func(ctx context.Context, u *unit) error {
		sides, err := s.comparisonOriginals(ctx, u, id, previous)
		if err != nil {
			return err
		}
		current, before := sides[id], sides[previous]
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
	if err != nil {
		return p.PayrollTrialComparison{}, nil, err
	}
	return out, original, nil
}

// The URL establishes presentation order only. Acquire M04 locks in
// person order, and protect both months before reading any current cost.
func (s *Store) comparisonOriginals(ctx context.Context, u *unit, id, previous string) (map[string]p.Trial, error) {
	rows, err := u.tx.Query(ctx, `SELECT payroll.trial_original_result(t.instance_id,t.id),t.status,t.period_id::text
FROM payroll.trial t JOIN payroll.trial_original o ON (t.instance_id,t.id)=(o.instance_id,o.trial_id)
WHERE t.instance_id=$1 AND t.id IN ($2,$3) ORDER BY o.person_id,t.assignment_id,t.id`, s.Instance, id, previous)
	if err != nil {
		return nil, err
	}
	trials, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (v p.Trial, err error) {
		err = row.Scan(&v, &v.Status, &v.PeriodID)
		return
	})
	if err != nil {
		return nil, err
	}
	history := map[string]bool{}
	var permitted []p.Trial
	var months []string
	for _, v := range trials {
		_, rights, e := s.assignmentRights(ctx, u, v.Assignment, false)
		if e == nil {
			e = s.requireOriginal(ctx, u, v, false)
		}
		if e == st.PayAssignmentAbsent {
			return nil, rightsFailure(e)
		}
		if IsResultHidden(e) {
			continue
		}
		if e != nil {
			return nil, e
		}
		history[v.ID] = rights.CanRead("history")
		permitted = append(permitted, v)
		months = append(months, v.Month)
	}
	slices.SortFunc(permitted, func(a, b p.Trial) int {
		return cmp.Or(cmp.Compare(a.Assignment, b.Assignment), cmp.Compare(a.Month, b.Month))
	})
	for _, v := range permitted {
		if _, err := s.worktimeHead(ctx, u, v.Assignment, v.Month, "absence"); err != nil {
			return nil, err
		}
	}
	slices.Sort(months)
	if len(months) > 1 && months[0] != months[1] {
		for _, month := range months {
			for _, v := range permitted {
				if v.Month == month {
					if _, err := s.benefitAssignments(ctx, v.Person, month, true); err != nil {
						return nil, err
					}
				}
			}
		}
	}
	out := make(map[string]p.Trial, len(permitted))
	for _, v := range permitted {
		e := s.authorizeResult(ctx, u, history[v.ID], v)
		if e == nil {
			e = s.currentStatus(ctx, u, v.Assignment, &v)
		}
		if e == st.PayAssignmentAbsent {
			return nil, rightsFailure(e)
		}
		if IsResultHidden(e) {
			continue
		}
		if e != nil {
			return nil, e
		}
		projectEligibility(&v, history[v.ID])
		describeTrialLines(&v)
		out[v.ID] = v
	}
	return out, nil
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
