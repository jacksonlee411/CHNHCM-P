package department

import (
	"context"
	"slices"

	"chnhcm.local/chnhcm/internal/foundation"
)

type ManagementMode string

const (
	ManagementDesignated ManagementMode = "designated"
	ManagementInherited  ManagementMode = "inherit"
)

// Each assignment points to the actual legacy record and relation member.
// The previous BU is evidence. Only a designated assignment fixes a BU.
type CutoverAssignment struct {
	DepartmentID string         `json:"departmentId"`
	Source       string         `json:"sourceVersion"`
	RecordID     string         `json:"recordId"`
	Revision     string         `json:"revisionId"`
	MemberSource string         `json:"relationSourceVersion"`
	MemberID     string         `json:"relationMemberId"`
	Start        string         `json:"start"`
	End          string         `json:"endExclusive,omitempty"`
	Parent       string         `json:"parentDepartmentId,omitempty"`
	OriginalBU   string         `json:"originalManagementBuId"`
	Mode         ManagementMode `json:"managementMode"`
	DesignatedBU string         `json:"designatedManagementBuId,omitempty"`
}

type CutoverConflict struct {
	Code         string `json:"code"`
	DepartmentID string `json:"departmentId"`
	Source       string `json:"sourceVersion"`
	RecordID     string `json:"recordId"`
	Revision     string `json:"revisionId"`
	DependencyID string `json:"dependencyId"`
	Start        string `json:"start"`
	End          string `json:"endExclusive,omitempty"`
}

type CutoverReview struct {
	BusinessDate string              `json:"businessDate"`
	Assignments  []CutoverAssignment `json:"assignments"`
	Conflicts    []CutoverConflict   `json:"conflicts"`
}

// ReviewManagementCutover checks a complete, single-enterprise snapshot.
// On each legacy interval equality along every active parent edge and an
// acyclic path to an active root prove inheritance preserves the recorded BU.
// An inconsistent future interval withholds the entire set of assignments.
func ReviewManagementCutover(ctx context.Context, s Snapshot, date string) (CutoverReview, error) {
	if !foundation.ValidDate(date) {
		return CutoverReview{}, Fault("M02_INVALID_INPUT", "businessDate", "请输入有效的切换日期")
	}
	if err := ctx.Err(); err != nil {
		return CutoverReview{}, err
	}
	s = s.ReadIndexed()
	deps := Dependencies{}
	for i := range s.Departments {
		deps.Departments = append(deps.Departments, s.Departments[i].ID)
	}
	for i := range s.BusinessUnits {
		deps.BUs = append(deps.BUs, s.BusinessUnits[i].ID)
	}
	slices.Sort(deps.Departments)
	report := CutoverReview{BusinessDate: date, Assignments: []CutoverAssignment{}, Conflicts: []CutoverConflict{}}
	// Changes on unrelated branches can split the boundary scan. Combine
	// adjacent failures only when they concern the same original revision.
	last := map[[4]string]int{}
	err := checkLegacyHierarchy(ctx, s, deps, date, func(q *QualificationError, end string) error {
		t := s.Department(q.DepartmentID)
		r := recordAt(t.Records, q.Start)
		key := [4]string{q.DepartmentID, r.Revision, q.Code, q.DependencyID}
		if i, ok := last[key]; ok && report.Conflicts[i].End == q.Start {
			report.Conflicts[i].End = end
			return nil
		}
		last[key] = len(report.Conflicts)
		report.Conflicts = append(report.Conflicts, CutoverConflict{
			Code: q.Code, DepartmentID: t.ID, Source: t.Source, RecordID: r.ID,
			Revision: r.Revision, DependencyID: q.DependencyID, Start: q.Start, End: end,
		})
		return nil
	})
	if err != nil {
		return CutoverReview{}, err
	}
	if len(report.Conflicts) != 0 {
		return report, nil
	}
	for _, id := range deps.Departments {
		if err := ctx.Err(); err != nil {
			return CutoverReview{}, err
		}
		t := s.Department(id)
		for _, r := range t.Records {
			if r.State != "active" || r.End != "" && r.End <= date {
				continue
			}
			a := CutoverAssignment{
				DepartmentID: id, Source: t.Source, RecordID: r.ID, Revision: r.Revision,
				MemberSource: r.Data.Member.Source, MemberID: r.Data.Member.MemberID,
				Start: max(date, r.Date), End: r.End, Parent: r.Data.Parent, OriginalBU: r.Data.BU,
				Mode: ManagementInherited,
			}
			if a.Parent == "" {
				a.Mode, a.DesignatedBU = ManagementDesignated, a.OriginalBU
			}
			report.Assignments = append(report.Assignments, a)
		}
	}
	return report, nil
}
