package postgres

import (
	"context"
	"slices"
	"strings"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

type payerWindow struct {
	payer string
	post  st.StatutoryPeriod
	uses  []p.PayerAdoption
}

// Assignment segments and M02 purpose revisions may introduce different
// boundaries. Each instant must have the same evidence on both sides.
func payerAtPost(post f.Period, saved, now []p.PayerAdoption) bool {
	if !completePayerWindow(post, now) {
		return false
	}
	for _, use := range now {
		for _, prior := range saved {
			if use.Overlaps(prior.Period) && !samePayerEvidence(prior, use) {
				return false
			}
		}
	}
	return true
}

func validOriginalPost(post st.StatutoryPeriod, person, assignment, source string) bool {
	return post.Person == person && post.Assignment == assignment && post.Source == source &&
		f.ValidID(post.Employment) && f.ValidID(post.Employer) && post.Period.Valid() && post.Until != "" &&
		(post.BU == "" || f.ValidID(post.BU)) && (post.Location == "" || f.ValidID(post.Location))
}

// First verify every frozen position. The original trial employer denotes
// its first payer and has no authority over the withholding relationship.
func (s *Store) verifyTrialPayers(ctx context.Context, u *unit, v proposalState, reversing bool) (string, error) {
	if s.PayrollPosts == nil || s.PayrollPurpose == nil || u.guard == nil || !f.ValidID(v.Person) ||
		!f.ValidDate(v.Month+"-01") || len(v.Original) == 0 {
		return "", notRegular()
	}
	window := monthPeriod(v.Month)
	var jobs []payerWindow
	var employer string
	for _, t := range v.Original {
		if t.Person != v.Person || t.Month != v.Month || !f.ValidID(t.AssignmentSource) || !f.ValidID(t.Assignment) || len(t.Attributions) == 0 {
			return "", notRegular()
		}
		for i, part := range t.Attributions {
			if !part.Period.Valid() || part.From < window.From || part.Until == "" || part.Until > window.Until ||
				!f.ValidID(part.Payer) || !f.ValidID(part.Group) || !f.ValidID(part.GroupRevision) ||
				!f.ValidID(part.Membership) || !f.ValidID(part.CalendarRevision) {
				return "", notRegular()
			}
			saved, err := s.originalTrialPayers(ctx, u, t, i)
			if err != nil {
				return "", err
			}
			posts, err := s.PayrollPosts.OriginalPayrollPeriods(ctx, v.Person, t.Assignment, t.AssignmentSource, part.Period)
			if err != nil {
				return "", err
			}
			next := part.From
			for _, post := range posts {
				if !validOriginalPost(post, v.Person, t.Assignment, t.AssignmentSource) ||
					post.From != next || post.Until > part.Until || employer != "" && post.Employer != employer {
					return "", notRegular()
				}
				next, employer = post.Until, post.Employer
				jobs = append(jobs, payerWindow{part.Payer, post, saved})
			}
			if next != part.Until {
				return "", notRegular()
			}
		}
	}
	if v.Authority != "" && v.Authority != employer {
		return "", notRegular()
	}
	if reversing {
		return employer, u.guard.ValidateUse()
	}
	live, err := s.PayrollPosts.StatutoryPeriods(ctx, v.Person, window)
	if err != nil {
		return "", err
	}
	changed := false
	for _, post := range live {
		if !validOriginalPost(post, v.Person, post.Assignment, post.Source) || !f.ValidID(post.Assignment) || !f.ValidID(post.Source) || post.From < window.From || post.Until > window.Until {
			return "", notRegular()
		}
		if !coversPost(post, jobs) {
			changed = true
		}
	}
	slices.SortStableFunc(jobs, func(a, b payerWindow) int { return strings.Compare(a.payer, b.payer) })
	for _, job := range jobs {
		post := job.post
		if !slices.ContainsFunc(live, func(current st.StatutoryPeriod) bool {
			return samePost(current, post) && current.From <= post.From && current.Until >= post.Until
		}) {
			changed = true
		}
		result, e := s.PayrollPurpose(ctx, u.guard, job.payer, org.PurposeCheck{Role: "payroll", Period: post.Period, BU: post.BU, Location: post.Location})
		if org.IsStatutoryPurposeInapplicable(e) {
			changed = true
			continue
		}
		if e != nil {
			return "", e
		}
		now := payerAdoptions(result)
		if !completePayerWindow(post.Period, now) {
			return "", unverifiedPayer()
		}
		if !payerAtPost(post.Period, job.uses, now) {
			changed = true
		}
	}
	if err = u.guard.ValidateUse(); err != nil {
		return "", err
	}
	if changed {
		return "", incomeSourceChanged()
	}
	return employer, nil
}

func samePost(a, b st.StatutoryPeriod) bool {
	return a.Person == b.Person && a.Assignment == b.Assignment && a.Source == b.Source && a.Employer == b.Employer &&
		a.Employment == b.Employment && a.BU == b.BU && a.Location == b.Location
}

func coversPost(post st.StatutoryPeriod, jobs []payerWindow) bool {
	for day := post.From; day < post.Until; {
		next := day
		for _, job := range jobs {
			if samePost(job.post, post) && job.post.Includes(day) && job.post.Until > next {
				next = job.post.Until
			}
		}
		if next == day {
			return false
		}
		day = next
	}
	return true
}

// CheckPlanPayers is invoked only after authorization of the assessment.
func (s *Store) CheckPlanPayers(ctx context.Context, g a.Guard, plan tax.Plan) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	v, err := s.proposal(ctx, plan.ID, plan.Revision)
	if err != nil {
		return err
	}
	if v.Authority != plan.Authority || v.Person != plan.Person || v.Month != plan.Month {
		return notRegular()
	}
	_, err = s.verifyTrialPayers(ctx, &unit{tx: tx, guard: g}, v, false)
	return err
}

// WagePeriods resolves the authorized original even when the post has
// since ended. For an adopted assessment the seal must match the result.
func (s *Store) WagePeriods(ctx context.Context, plan tax.Plan, result string) ([]tax.WagePeriod, error) {
	v, err := s.proposal(ctx, plan.ID, plan.Revision)
	if err != nil {
		return nil, err
	}
	if v.Person != plan.Person || v.Authority != plan.Authority || v.Month != plan.Month || v.Period != plan.Period || v.PlannedDate != plan.PlannedDate {
		return nil, notRegular()
	}
	if result != "" {
		tx, e := dbtx.Require(ctx)
		if e != nil {
			return nil, e
		}
		var match bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM payroll.regular_seal WHERE instance_id=$1 AND proposal_id=$2 AND result_id=$3)`, s.Instance, v.ID, result).Scan(&match); e != nil {
			return nil, e
		}
		if !match {
			return nil, notRegular()
		}
	}
	var out []tax.WagePeriod
	for _, t := range v.Original {
		if t.Person != v.Person || t.PeriodID != v.Period || t.Month != v.Month || len(t.Attributions) == 0 {
			return nil, notRegular()
		}
		var spans []f.Period
		for _, part := range t.Attributions {
			if !part.Period.Valid() || part.Until == "" {
				return nil, notRegular()
			}
			spans = append(spans, part.Period)
		}
		// Split shares can refer to the same assignment on the same day.
		// Keep each occupied day once, without bridging an inactive gap.
		slices.SortFunc(spans, func(a, b f.Period) int { return strings.Compare(a.From, b.From) })
		for _, span := range spans {
			if n := len(out); n > 0 && out[n-1].Assignment == t.Assignment && out[n-1].Until >= span.From {
				out[n-1].Until = max(out[n-1].Until, span.Until)
				continue
			}
			out = append(out, tax.WagePeriod{Period: span, Assignment: t.Assignment, Source: t.AssignmentSource})
		}
	}
	if len(out) == 0 {
		return nil, notRegular()
	}
	return out, nil
}
