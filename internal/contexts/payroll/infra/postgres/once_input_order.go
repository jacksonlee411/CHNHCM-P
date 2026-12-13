package postgres

import (
	"context"
	"slices"
	"strings"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// M04 exchanges lock people by person ID. Even a read of a hidden or
// inactive assignment can take that lock. Membership history supplies
// only a stable order; M04 still owns the actual assignment and its access.
func (s *Store) inputPersonOrder(ctx context.Context, u *unit, ids []string) (map[string]string, error) {
	order := make(map[string]string, len(ids))
	if len(ids) == 0 {
		return order, nil
	}
	for _, id := range ids {
		if !f.ValidID(id) {
			return nil, field("target", "请选择实际任职")
		}
	}
	rows, err := u.tx.Query(ctx, `SELECT DISTINCT assignment_id::text,person_id::text FROM payroll.membership_revision
 WHERE instance_id=$1 AND assignment_id=ANY($2::text[]::uuid[])`, s.Instance, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var assignment, person string
		if err = rows.Scan(&assignment, &person); err != nil {
			return nil, err
		}
		if order[assignment] != "" {
			return nil, conflict("无法核对任职对应的计薪人员")
		}
		order[assignment] = person
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range ids {
		if order[id] == "" {
			return nil, missing()
		}
	}
	return order, nil
}

func inputAssignmentLess(order map[string]string, a, b string) int {
	if order[a] != order[b] {
		return strings.Compare(order[a], order[b])
	}
	return strings.Compare(a, b)
}

// Resolve the old side before a draft or a write can change assignment.
// Prelock the union when processing the old target first would otherwise
// leave the new targets unordered. Never prelock a deleted calendar's old
// assignment solely on account of the predecessor.
func (s *Store) prepareInputChange(ctx context.Context, u *unit, src *inputCorrectionSource, candidates []string) error {
	ids := slices.Clone(candidates)
	var err error
	var cal p.MemberCalendar
	if src != nil {
		cal, err = s.priorInputCalendar(ctx, u, src.original)
		if err != nil {
			return err
		}
		if !cal.Deleted {
			ids = append(ids, src.original.Target.Assignment)
		}
	}
	order, err := s.inputPersonOrder(ctx, u, ids)
	if err != nil {
		return err
	}
	if len(order) > 1 {
		slices.SortFunc(ids, func(a, b string) int { return inputAssignmentLess(order, a, b) })
		for _, id := range slices.Compact(ids) {
			_, err = s.Assignments.PayAssignment(ctx, u.enterprise, u.subject, id, u.today, u.today, false)
			if err != nil && !hidden(err) {
				return err
			}
		}
	}
	if src != nil {
		src.effect, err = s.currentInputEffect(ctx, u, src.original, cal)
		return err
	}
	return nil
}

// Candidates and list rows have a presentation order of their own.
// Evaluate only the side effects in person order.
func (s *Store) inputReadOrder(ctx context.Context, u *unit, ids []string) ([]int, error) {
	order, err := s.inputPersonOrder(ctx, u, ids)
	if err != nil {
		return nil, err
	}
	indexes := make([]int, len(ids))
	for i := range indexes {
		indexes[i] = i
	}
	slices.SortStableFunc(indexes, func(i, j int) int { return inputAssignmentLess(order, ids[i], ids[j]) })
	return indexes, nil
}
