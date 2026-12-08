package postgres

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	recruit "chnhcm.local/chnhcm/internal/contexts/recruiting/public"
	app "chnhcm.local/chnhcm/internal/contexts/staffing/application"
	h "chnhcm.local/chnhcm/internal/contexts/staffing/application/hireprep"
	d "chnhcm.local/chnhcm/internal/contexts/staffing/domain"
	staff "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// Each rule covers the job actually held during its accepted arrangement segment.
type offerGradeRule struct {
	segment  staff.AssignmentSegment
	job      app.PositionSource
	required string
}

func (u *unit) offerGradeRules(ctx context.Context, p hirePlan, locked bool) ([]offerGradeRule, error) {
	rules := make([]offerGradeRule, 0, len(p.Adoption.Segments))
	for _, seg := range p.Adoption.Segments {
		id := seg.JobID
		if id == "" {
			id = p.job
		}
		job, err := u.gradeJob(ctx, id, seg.From, locked)
		if err != nil {
			return nil, err
		}
		if job.Source != seg.JobSource || job.Records[d.At(job.Timeline, seg.From)].Revision != seg.JobRevision {
			return nil, assignmentConflict()
		}
		required, err := u.requiredPositionGrade(ctx, seg)
		if err != nil {
			return nil, err
		}
		rules = append(rules, offerGradeRule{seg, job, required})
	}
	return rules, nil
}

func (rule offerGradeRule) allows(id string) bool {
	return (rule.required == "" || rule.required == id) && d.PositionConflict(rule.job.Timeline, rule.segment.From, rule.segment.Until, id) == ""
}

// Preserve the grade revision in effect in each placement, including a grade
// revision boundary within a single M03 arrangement segment.
func (u *unit) offerGradePlacements(ctx context.Context, rules []offerGradeRule, grade app.PositionSource) ([]hirePlacement, *h.OfferGradeOption, error) {
	var result []hirePlacement
	var option *h.OfferGradeOption
	var boundaries []string
	for _, record := range grade.Records {
		boundaries = append(boundaries, record.Date, record.End)
	}
	for _, rule := range rules {
		if !rule.allows(grade.ID) {
			return nil, nil, gradeUnavailable()
		}
		for _, term := range rule.segment.Split(boundaries) {
			name, code, err := app.HireTargetDisplay(ctx, u, "gradeId", grade, term)
			if err != nil {
				return nil, nil, err
			}
			if name == "" {
				return nil, nil, gradeUnavailable()
			}
			if option == nil {
				option = &h.OfferGradeOption{ID: grade.ID, Name: name, Code: code}
			}
			seg := rule.segment
			seg.Period = term
			ref := &h.GradeRef{ID: grade.ID, Name: name, Source: grade.Source, Revision: grade.Records[d.At(grade.Timeline, term.From)].Revision, Job: rule.job.ID, JobSource: rule.job.Source, JobRevision: rule.job.Records[d.At(rule.job.Timeline, term.From)].Revision}
			result = append(result, hirePlacement{seg, ref})
		}
	}
	if len(result) == 0 {
		return nil, nil, gradeUnavailable()
	}
	return result, option, nil
}

func (u *unit) prepareOfferArrangement(ctx context.Context, v recruit.Offer, cmd h.OfferHireCommand) (hirePlan, error) {
	in := offerHireInput(cmd)
	p, err := u.prepareHireArrangement(offerWork(ctx, v), in, false)
	if err == nil && len(p.Missing) == 0 {
		err = checkOfferHire(v, in, p)
	}
	return p, err
}

func (u *unit) adoptOfferGrade(ctx context.Context, p *hirePlan, rules []offerGradeRule, id string) ([]h.OfferGradePeriod, *h.OfferGradeOption, error) {
	if id == "" {
		for _, seg := range p.Adoption.Segments {
			if err := u.checkPlacementGrade(ctx, seg, ""); err != nil {
				return nil, nil, err
			}
		}
		p.placements = uniformHirePlacements(p.Adoption.Segments, nil)
		return nil, nil, nil
	}
	grades, err := u.PositionSources(ctx, "gradeId", []string{id}, true)
	if err != nil {
		return nil, nil, err
	}
	if len(grades) != 1 {
		return nil, nil, gradeUnavailable()
	}
	var selected *h.OfferGradeOption
	p.placements, selected, err = u.offerGradePlacements(ctx, rules, grades[0])
	if err != nil {
		return nil, nil, err
	}
	// The selected row can keep its revision while another eligible grade takes its name.
	err = u.eachOfferGrade(ctx, rules, p.term.From, strings.ToLower(selected.Name), func(option h.OfferGradeOption) bool {
		selected.DuplicateName = option.ID != selected.ID && option.Name == selected.Name
		return !selected.DuplicateName
	})
	if err != nil {
		return nil, nil, err
	}
	if selected.DuplicateName && selected.Code == "" {
		return nil, selected, f.Fail(409, "ASSIGNMENT_GRADE", "所选职级与其他候选同名，缺少可见的区分信息，请重新选择。")
	}
	p.Adoption.Grade = p.placements[0].grade
	periods := make([]h.OfferGradePeriod, 0, len(p.placements))
	for _, row := range p.placements {
		periods = append(periods, h.OfferGradePeriod{Period: row.segment.Period, Grade: *row.grade})
	}
	return periods, selected, nil
}

func (st *Store) OfferHireGrades(ctx context.Context, c f.Credentials, id string, in h.OfferGradeSearch) (out h.OfferGradePage, err error) {
	out.Items = []h.OfferGradeOption{}
	if !f.ValidID(id) || !f.ValidID(in.Version) || in.Page < 1 || in.Page > 1000000 || utf8.RuneCountInString(in.Search) > 400 {
		return out, f.Fail(400, "OFFER_INPUT", "请核对原录用、版本和职级查询条件")
	}
	err = st.within(ctx, c, false, true, func(u *unit) error {
		v, e := st.OfferHandoffs.OfferForHire(u.transactionContext(ctx), c, id, in.Version, false)
		if e != nil {
			return e
		}
		state, e := u.visibleHandoff(ctx, v)
		if e != nil {
			return e
		}
		if !state.CanHire {
			return f.Fail(403, "HIRE_DENIED", "当前无法为该录用选择入职职级")
		}
		p, e := u.prepareOfferArrangement(ctx, v, *state.Binding)
		if e != nil {
			return e
		}
		if len(p.Missing) > 0 {
			return nil
		}
		rules, e := u.offerGradeRules(ctx, p, false)
		if e != nil {
			return e
		}
		const pageSize = 20
		skip := (in.Page - 1) * pageSize
		var previousName string
		return u.eachOfferGrade(ctx, rules, v.Arrival, strings.ToLower(strings.TrimSpace(in.Search)), func(option h.OfferGradeOption) bool {
			// Eligible rows are ordered by arrival name and ID. Check both page edges.
			option.DuplicateName = option.Name == previousName
			if last := len(out.Items) - 1; option.DuplicateName && last >= 0 {
				out.Items[last].DuplicateName = true
			}
			previousName = option.Name
			if skip > 0 {
				skip--
				return true
			}
			if len(out.Items) == pageSize {
				out.HasMore = true
				return false
			}
			out.Items = append(out.Items, option)
			return true
		})
	})
	return
}

// Visit the visible, eligible arrival options in list order until visit returns false.
func (u *unit) eachOfferGrade(ctx context.Context, rules []offerGradeRule, arrival, needle string, visit func(h.OfferGradeOption) bool) error {
	if len(rules) == 0 {
		return nil
	}
	first := rules[0]
	members := first.job.Records[d.At(first.job.Timeline, first.segment.From)].Grades.IDs()
	members = slices.DeleteFunc(members, func(id string) bool {
		return slices.ContainsFunc(rules, func(r offerGradeRule) bool { return !r.allows(id) })
	})
	if len(members) == 0 {
		return nil
	}
	const batch = 64
	for offset := 0; ; offset += batch {
		ids, e := u.PositionCandidateIDs(ctx, "gradeId", arrival, needle, members, offset, batch)
		if e != nil {
			return e
		}
		grades, e := u.PositionSources(ctx, "gradeId", ids, false)
		if e != nil {
			return e
		}
		byID := make(map[string]app.PositionSource, len(grades))
		for _, grade := range grades {
			byID[grade.ID] = grade
		}
		for _, key := range ids {
			grade, ok := byID[key]
			if !ok {
				continue
			}
			_, option, e := u.offerGradePlacements(ctx, rules, grade)
			var fault *f.Fault
			if errors.As(e, &fault) && fault.Code == "ASSIGNMENT_GRADE" {
				continue
			}
			if e != nil {
				return e
			}
			if !strings.Contains(strings.ToLower(option.Name), needle) {
				continue
			}
			if !visit(*option) {
				return nil
			}
		}
		if len(ids) < batch {
			return nil
		}
	}
}
