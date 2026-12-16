package postgres

import (
	"context"
	"slices"
	"strings"
	"time"

	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// Only the actual income-year intervals contribute employment months.
// Evidence for the wage period may lie on either side of that window.
func unionUses(year, wages []p.SourceSlice) ([]p.SourceSlice, error) {
	if len(year) == 0 || len(wages) == 0 {
		return nil, pending()
	}
	type evidence struct {
		span p.SourceSlice
		wage bool
	}
	byPost := map[string][]evidence{}
	for i, spans := range [][]p.SourceSlice{year, wages} {
		for _, span := range spans {
			if !span.Period.Valid() || span.Until == "" || !f.ValidID(span.Assignment) || !f.ValidID(span.Source) || !f.ValidID(span.Employer) ||
				!f.ValidID(span.PurposeVersion) || !f.ValidID(span.Declaration) || !f.ValidID(span.EntityVersion) || !f.ValidID(span.EntityRevision) ||
				span.BU != "" && !f.ValidID(span.BU) || span.Location != "" && !f.ValidID(span.Location) ||
				len(span.Bindings) > 2 || slices.ContainsFunc(span.Bindings, func(id string) bool { return !f.ValidID(id) }) ||
				len(span.Bindings) == 2 && span.Bindings[0] == span.Bindings[1] {
				return nil, pending()
			}
			byPost[span.Assignment] = append(byPost[span.Assignment], evidence{span, i == 1})
		}
	}
	var result []p.SourceSlice
	for _, spans := range byPost {
		var cuts []string
		for _, v := range spans {
			cuts = append(cuts, v.span.From, v.span.Until)
		}
		slices.Sort(cuts)
		cuts = slices.Compact(cuts)
		for i, day := range cuts[:len(cuts)-1] {
			var annual, wage *p.SourceSlice
			for _, item := range spans {
				if !item.span.Includes(day) {
					continue
				}
				slot := &annual
				if item.wage {
					slot = &wage
				}
				if *slot != nil {
					return nil, pending()
				}
				v := item.span
				v.Period = f.Period{From: day, Until: cuts[i+1]}
				*slot = &v
			}
			if annual != nil && wage != nil && !sameAssignments([]p.SourceSlice{*annual}, []p.SourceSlice{*wage}) {
				return nil, pending()
			}
			if annual != nil {
				result = append(result, *annual)
			} else if wage != nil {
				result = append(result, *wage)
			}
		}
	}
	slices.SortFunc(result, func(a, b p.SourceSlice) int {
		if a.Assignment != b.Assignment {
			return strings.Compare(a.Assignment, b.Assignment)
		}
		return strings.Compare(a.From, b.From)
	})
	return result, nil
}

func coversWagePost(original []p.SourceSlice, post st.StatutoryPeriod) bool {
	next := post.From
	for _, v := range original {
		if v.Assignment != post.Assignment || !v.Overlaps(post.Period) {
			continue
		}
		if v.Source != post.Source || v.Employer != post.Employer || v.BU != post.BU || v.Location != post.Location ||
			!v.Period.Valid() || v.Until == "" || max(v.From, post.From) != next {
			return false
		}
		next = min(v.Until, post.Until)
	}
	return next == post.Until
}

func (op *Operator) wageUse(ctx context.Context, plan p.Plan, result string, original []p.SourceSlice) ([]p.SourceSlice, error) {
	month, err := time.Parse("2006-01", plan.Month)
	if err != nil || op.directory.WagePeriods == nil || op.directory.Originals == nil {
		return nil, pending()
	}
	period := f.Period{From: plan.Month + "-01", Until: month.AddDate(0, 1, 0).Format(time.DateOnly)}
	intervals, err := op.directory.WagePeriods(ctx, plan, result)
	if err != nil {
		return nil, VerificationFailure(err)
	}
	if len(intervals) == 0 {
		return nil, pending()
	}
	var out []p.SourceSlice
	var gap bool
	for _, part := range intervals {
		if !f.ValidID(part.Assignment) || !f.ValidID(part.Source) || !part.Period.Valid() || part.From < period.From || part.Until == "" || part.Until > period.Until {
			return nil, pending()
		}
		posts, err := op.directory.Originals.OriginalPayrollPeriods(ctx, plan.Person, part.Assignment, part.Source, part.Period)
		if err != nil {
			return nil, VerificationFailure(err)
		}
		next := part.From
		for _, post := range posts {
			if post.Person != plan.Person || post.Assignment != part.Assignment || post.Source != part.Source ||
				!f.ValidID(post.Employment) || post.Employer != plan.Authority || !post.Period.Valid() ||
				post.From != next || post.Until == "" || post.Until > part.Until || post.BU != "" && !f.ValidID(post.BU) || post.Location != "" && !f.ValidID(post.Location) {
				return nil, pending()
			}
			if result != "" && !coversWagePost(original, post) {
				return nil, pending()
			}
			next = post.Until
			local, e := op.resolveWithholding(ctx, plan.Authority, post)
			if e != nil {
				return nil, e
			}
			if len(local) == 0 {
				gap = true
			}
			out = append(out, local...)
		}
		if next != part.Until {
			return nil, pending()
		}
	}
	if gap {
		if result != "" {
			return nil, adoptionChanged()
		}
		return nil, pending()
	}
	return out, nil
}

// Salary use and annual use may have different valid boundaries. Their
// intersection must be covered by both, including non-paying assignments.
func (s *RegularStore) assessmentUses(ctx context.Context, plan p.Plan, result string, original, year []p.SourceSlice, window f.Period) ([]p.SourceSlice, error) {
	if s.WageUse == nil {
		return nil, pending()
	}
	wages, err := s.WageUse(ctx, plan, result, original)
	if err != nil {
		return nil, err
	}
	posts := map[string]bool{}
	for _, span := range wages {
		if span.Employer != plan.Authority {
			return nil, pending()
		}
		posts[span.Assignment] = true
		if !span.Overlaps(window) {
			continue
		}
		start, end := max(span.From, window.From), min(span.Until, window.Until)
		for day := start; day < end; {
			next := day
			for _, annual := range year {
				if annual.Assignment == span.Assignment && annual.Source == span.Source && annual.Includes(day) {
					next = max(next, annual.Until)
				}
			}
			if next == day {
				if result != "" {
					return nil, adoptionChanged()
				}
				return nil, pending()
			}
			day = next
		}
	}
	if result == "" {
		if !posts[plan.Assignment] || len(posts) != len(plan.Assignments) {
			return nil, pending()
		}
		for _, id := range plan.Assignments {
			if !posts[id] {
				return nil, pending()
			}
		}
	}
	return unionUses(year, wages)
}

// Compare by evidence on each intersection. Former assessments can have
// one continuous interval over a boundary introduced by the wage month.
func equivalentUses(original, current []p.SourceSlice) bool {
	union, err := unionUses(original, current)
	if err != nil {
		return false
	}
	for _, part := range union {
		for _, set := range [][]p.SourceSlice{original, current} {
			if !slices.ContainsFunc(set, func(v p.SourceSlice) bool {
				return v.Assignment == part.Assignment && v.Includes(part.From)
			}) {
				return false
			}
		}
	}
	return true
}
