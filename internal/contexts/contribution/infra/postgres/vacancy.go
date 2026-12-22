package postgres

import (
	"context"
	"slices"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// Only CheckAdoption may supply these already verified monthly snapshots.
// Never pass an empty current roster off as an eligible new assessment.
type adoptionPosts struct {
	original, head []use
	vacant         bool
}

func (s *Store) verifyVacancy(ctx context.Context, g access.Guard, authority, employer, person, assignment string, period f.Period, saved *adoptionPosts) error {
	source, ok := s.Posts.(st.StatutoryVacancies)
	if !ok {
		return verificationFailure{}
	}
	versions := [][]use{saved.head}
	if len(saved.original) > 0 {
		versions = append(versions, saved.original)
	}
	var assignments []string
	for _, version := range versions {
		for _, u := range version {
			assignments = append(assignments, u.post.Assignment)
		}
	}
	slices.Sort(assignments)
	empty, err := source.StatutoryMonthVacant(ctx, person, period, slices.Compact(assignments))
	if err != nil {
		return dependencyFailure(err)
	}
	if !empty {
		return verificationFailure{}
	}
	// Check applicability on the adopted placement intervals, even when
	// today's census no longer supplies any BU or location.
	for _, version := range versions {
		for _, u := range version {
			if _, err = s.purposes(ctx, g, authority, u.post.Period, u.post.BU, u.post.Location); err != nil {
				return err
			}
		}
	}
	saved.vacant = true
	return nil
}

// Use the same verified original for a still-active transfer and a
// wholly vacant month. An assignment_use has no person column.
func originalPost(uses []use, person, assignment string) (st.StatutoryPeriod, error) {
	for _, u := range uses {
		if u.post.Assignment == assignment {
			post := u.post
			post.Person = person
			return post, nil
		}
	}
	return st.StatutoryPeriod{}, verificationFailure{}
}

func (s *Store) verifyAdoptedIncome(ctx context.Context, post st.StatutoryPeriod, period f.Period, incomeYear int) error {
	// A clipped adoption is not evidence for the declared annual basis.
	// Its published assignment and employment were verified in validateUses.
	year := f.Period{From: "2024-01-01", Until: "2025-01-01"}
	if incomeYear == 2025 {
		ok, err := s.checkTransfer(ctx, post, period)
		if err != nil {
			return err
		}
		if !ok {
			return verificationFailure{}
		}
		year = period
	} else if incomeYear != 2024 {
		return verificationFailure{}
	}
	source, ok := s.Posts.(st.StatutoryVacancies)
	if !ok {
		return verificationFailure{}
	}
	spans, err := source.OriginalPayPeriods(ctx, post.Assignment, post.Source, year)
	if err != nil {
		return dependencyFailure(err)
	}
	cursor := year.From
	for _, span := range spans {
		if !span.Valid() || !covers(year, span) || span.From != cursor {
			return verificationFailure{}
		}
		cursor = span.Until
	}
	if cursor != year.Until {
		return verificationFailure{}
	}

	return nil
}
