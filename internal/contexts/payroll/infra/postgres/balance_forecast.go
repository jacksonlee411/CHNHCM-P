package postgres

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"time"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// The entire trial census supplies the rows, including posts that only
// carry an earlier issue. The current members supply amounts independently.
type forecastBasis struct {
	plan       proposalState
	posts      map[string][]string
	increments map[string][]p.OpeningBalanceLine
}

func (b forecastBasis) includePayers(payers map[string]bool, head p.Settlement) {
	for payer := range b.posts {
		payers[payer] = payers[payer] || len(b.increments[payer]) != 0
	}
	for _, n := range head.Net {
		payers[n.Payer] = true
	}
	for _, m := range b.plan.Members {
		payers[m.Payer] = true
	}
}

func forecastPosts(trials []p.Trial) (map[string][]string, error) {
	posts := map[string][]string{}
	for _, t := range trials {
		if len(t.Attributions) == 0 {
			return nil, notRegular()
		}
		for _, a := range t.Attributions {
			if a.BonusGrant != "" || !f.ValidID(a.Payer) {
				return nil, notRegular()
			}
			posts[a.Payer] = append(posts[a.Payer], t.Assignment)
		}
	}
	for id, v := range posts {
		slices.Sort(v)
		posts[id] = slices.Compact(v)
	}
	return posts, nil
}

func (s *Store) lockForecast(ctx context.Context, person, period string) error {
	return dbtx.Lock(ctx, "payroll/settle/"+s.Instance+"/"+person+"/"+period)
}

// Both selectors and exact queries hold the person-period lock here.
func (s *Store) forecastHead(ctx context.Context, u *unit, person, period, month string) (p.Settlement, error) {
	var zero p.Settlement
	head, err := s.settlementHead(ctx, u, person, period)
	if err != nil {
		return zero, err
	}
	if err = s.forecastAccess(ctx, u, head); err != nil {
		return zero, err
	}
	u.forecasting = true
	members, err := s.settlementMembers(ctx, u, person, p.PayPeriod{ID: period, Month: month}, true)
	if err != nil {
		return zero, err
	}
	if err = s.currentForecastAccess(ctx, u, members, person, month); err != nil {
		return zero, err
	}
	return head, nil
}

func (s *Store) forecastAccess(ctx context.Context, u *unit, v p.Settlement) error {
	for _, t := range v.Trials {
		_, rights, err := s.assignmentRights(ctx, u, t.Assignment, false)
		if err != nil {
			return err
		}
		if !rights.CanRead("history") {
			return missing()
		}
		if err = s.requireOriginal(ctx, u, t, false); err != nil {
			return err
		}
		// Losing run on a historical group hides only originals from that
		// group. A failed guard call must still abort the entire selection.
		ok, err := s.originalPermit(ctx, u, "run", t)
		if err != nil {
			return err
		}
		if !ok {
			return missing()
		}
		ok, err = s.originalGroupPermit(ctx, u, "accumulator.read", v, t)
		if err != nil {
			return err
		}
		if !ok {
			return missing()
		}
	}
	return nil
}

func (s *Store) forecastPlan(ctx context.Context, u *unit, plan proposalState, head p.Settlement, c regularCandidate, candidate string) (forecastBasis, error) {
	var out forecastBasis
	snap := p.Settlement{Person: plan.Person, Period: plan.Period, Month: plan.Month, Previous: plan.Previous, Trials: plan.Original}
	if err := s.forecastAccess(ctx, u, snap); err != nil {
		return out, err
	}
	if err := s.checkOriginalPayers(ctx, u, plan.Original); err != nil {
		return out, err
	}
	posts, err := forecastPosts(plan.Original)
	if err != nil {
		return out, err
	}
	for _, payer := range slices.Sorted(maps.Keys(posts)) {
		if _, err = s.currentOpeningScope(ctx, u, plan.Person, payer, plan.Month, ""); err != nil {
			return out, err
		}
	}
	if plan.Previous != head.ID || head.BonusOnly {
		return out, notRegular()
	}
	out.posts = posts
	if candidate == "" {
		if _, _, err = s.proposeBasis(ctx, u, &plan, head, true); err != nil {
			return out, err
		}
		out.increments = map[string][]p.OpeningBalanceLine{}
		for _, m := range plan.Members {
			if m.Kind != "benefit" {
				out.increments[m.Payer] = append(out.increments[m.Payer], p.OpeningBalanceLine{Assignment: m.Assignment, Member: "GROSS", Amount: m.Cents})
			}
		}
	} else {
		var v p.Settlement
		var completed bool
		err = u.tx.QueryRow(ctx, `SELECT payroll.candidate_original_result(c.instance_id,c.id),
   EXISTS(SELECT FROM payroll.sealed_result r WHERE r.instance_id=c.instance_id AND r.candidate_id=c.id)
   OR EXISTS(SELECT FROM payroll.candidate_cancellation x WHERE (x.instance_id,x.id)=(c.instance_id,c.id))
   FROM payroll.settlement_candidate c WHERE c.instance_id=$1 AND c.id=$2 AND c.period_id=$3 AND c.person_id=$4`, s.Instance, candidate, plan.Period, plan.Person).Scan(&v, &completed)
		if errors.Is(err, pgx.ErrNoRows) {
			return out, missing()
		}
		if err != nil {
			return out, err
		}
		if err = s.forecastAccess(ctx, u, v); err != nil {
			return out, err
		}
		if completed || v.State != "PENDING" || v.ID != candidate || v.BonusOnly || v.Previous != head.ID || v.Tax.Revision != c.assessment || v.Contribution.Revision != c.contribution {
			return out, notRegular()
		}
		ready, err := s.candidateTrialsReady(ctx, u, v, true)
		if err != nil {
			return out, err
		}
		if !ready {
			return out, notRegular()
		}
		checked, err := s.regularBasis(ctx, u, plan.Assignment, plan.Person, plan.Period, head, c, true)
		if err != nil {
			return out, err
		}
		v.Tax.RecordedAt, v.Contribution.RecordedAt = checked.Tax.RecordedAt, checked.Contribution.RecordedAt
		same, err := s.sameSettlementBasis(ctx, v, checked.Settlement)
		if err != nil {
			return out, err
		}
		if !same {
			return out, notRegular()
		}
		out.increments, err = balanceIncrements(checked.Settlement, head, checked.plan)
		if err != nil {
			return out, err
		}
	}
	for payer, lines := range out.increments {
		for _, l := range lines {
			if l.Amount < 0 || !slices.Contains(posts[payer], l.Assignment) {
				return out, balanceConflict()
			}
		}
	}
	out.plan = plan
	return out, nil
}

// Take these locks last, including the other payers of a split issue.
// No tax, contribution or payment lookups are permitted after this point.
func (s *Store) forecastPrefixes(ctx context.Context, u *unit, person, month string, payers map[string]bool) error {
	for _, payer := range slices.Sorted(maps.Keys(payers)) {
		n, err := s.balanceLock(ctx, u, person, payer)
		if err != nil {
			return err
		}
		if n > 0 {
			if err = s.authorizeBalancePrefix(ctx, u, p.BalanceQuery{Person: person, Payer: payer, To: month, Sequence: n}); err != nil {
				return err
			}
		}
	}
	return s.checkForecastHandoff(ctx, u, person, month, payers)
}

// The keys are the complete authorization scope. Only true values post.
func (s *Store) checkForecastHandoff(ctx context.Context, u *unit, person, month string, payers map[string]bool) error {
	for _, payer := range slices.Sorted(maps.Keys(payers)) {
		if payers[payer] {
			if err := s.checkBalanceHandoff(ctx, u, person, payer, month, false); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Store) forecastOriginal(ctx context.Context, u *unit, q p.BalanceQuery) (forecastBasis, error) {
	var out forecastBasis
	c := regularCandidate{proposal: q.Proposal, revision: q.ProposalRevision}
	if q.Candidate != "" {
		link, err := s.regularLink(ctx, u, q.Candidate)
		if err != nil {
			return out, err
		}
		if link.proposal == "" {
			return out, missing()
		}
		c = link
	}
	v, err := s.proposal(ctx, c.proposal, c.revision)
	if err != nil {
		return out, err
	}
	if v.Person != q.Person || v.Month != q.To {
		return out, missing()
	}
	if err = s.lockForecast(ctx, v.Person, v.Period); err != nil {
		return out, err
	}
	v, err = s.proposal(ctx, c.proposal, c.revision)
	if err != nil {
		return out, err
	}
	// Until this scope is established, even an empty current workforce
	// must be indistinguishable from an unknown reference.
	original := p.Settlement{Person: v.Person, Period: v.Period, Month: v.Month, Previous: v.Previous, Trials: v.Original}
	if err = s.forecastAccess(ctx, u, original); err != nil {
		return out, err
	}
	if v.Previous != "" {
		prior, err := s.previousSettlement(ctx, u, original)
		if err != nil {
			return out, err
		}
		if err = s.forecastAccess(ctx, u, prior); err != nil {
			return out, err
		}
	}
	posts, err := forecastPosts(v.Original)
	if err != nil {
		return out, err
	}
	if len(posts[q.Payer]) == 0 || q.Assignment != "" && !slices.Contains(posts[q.Payer], q.Assignment) {
		return out, missing()
	}
	head, err := s.forecastHead(ctx, u, v.Person, v.Period, v.Month)
	if err != nil {
		return out, err
	}
	out, err = s.forecastPlan(ctx, u, v, head, c, q.Candidate)
	if err != nil {
		return out, err
	}
	payers := map[string]bool{}
	out.includePayers(payers, head)
	return out, s.forecastPrefixes(ctx, u, v.Person, v.Month, payers)
}

type forecastKey struct{ definition, post string }
type forecastPosted struct {
	sum    int64
	months map[string]bool
}

func forecastRows(q p.BalanceQuery, basis forecastBasis, defs []p.BalanceDefinition, lines []p.PayrollBalanceLine, originals map[string]string) (*p.PayrollBalanceForecast, error) {
	result := &p.PayrollBalanceForecast{Proposal: basis.plan.ID, Revision: basis.plan.Revision, Mode: "proposal", Condition: "awaitingAssessment", Rows: []p.PayrollForecastRow{}}
	if q.Candidate != "" {
		result.Candidate = q.Candidate
		result.Mode = "candidate"
		result.Condition = "awaitingSeal"
	}
	posted := map[forecastKey]forecastPosted{}
	for _, l := range lines {
		id := originals[l.Revision]
		if id == "" {
			return nil, balanceConflict()
		}
		key := forecastKey{id, l.Assignment}
		before := posted[key]
		if before.months == nil {
			before.months = map[string]bool{}
		}
		n, err := addBalance(before.sum, l.Amount)
		if err != nil {
			return nil, err
		}
		before.sum = n
		before.months[l.Month] = true
		posted[key] = before
	}
	from, _ := time.Parse("2006-01", q.From)
	to, _ := time.Parse("2006-01", q.To)
	for _, d := range defs {
		if q.Code != "" && q.Code != d.Code || q.Assignment != "" && d.Dimension == "person" {
			continue
		}
		ids := basis.posts[q.Payer]
		if d.Dimension == "person" {
			ids = []string{""}
		}
		for _, post := range ids {
			if q.Assignment != "" && post != q.Assignment {
				continue
			}
			before := posted[forecastKey{d.ID, post}]
			row := p.PayrollForecastRow{Definition: d.ID, Revision: d.Revision, Code: d.Code, Assignment: post, Dimension: d.Dimension, Stage: d.Stage, PostedMissing: []string{}}
			if len(before.months) > 0 {
				row.Posted = &before.sum
			}
			for m := from; !m.After(to); m = m.AddDate(0, 1, 0) {
				month := m.Format("2006-01")
				if !before.months[month] {
					row.PostedMissing = append(row.PostedMissing, month)
				}
			}
			if q.Candidate == "" && d.Stage != "gross" {
				row.Unavailable = "notReached"
			} else {
				var current int64
				for _, m := range d.Members {
					for _, l := range basis.increments[q.Payer] {
						if l.Member != m.Member || post != "" && l.Assignment != post {
							continue
						}
						n, err := addBalance(current, l.Amount*m.Sign)
						if err != nil {
							return nil, err
						}
						current = n
						row.Reached = true
					}
				}
				if !row.Reached {
					row.Unavailable = "noMember"
				} else {
					projected, err := addBalance(before.sum, current)
					if err != nil {
						return nil, err
					}
					missing := slices.Clone(row.PostedMissing)
					if len(missing) > 0 && missing[len(missing)-1] == q.To {
						missing = missing[:len(missing)-1]
					}
					row.Current, row.Projected, row.ProjectedMissing = &current, &projected, &missing
				}
			}
			result.Rows = append(result.Rows, row)
		}
	}
	slices.SortFunc(result.Rows, func(a, b p.PayrollForecastRow) int {
		return cmp.Or(cmp.Compare(a.Code, b.Code), cmp.Compare(a.Assignment, b.Assignment), cmp.Compare(a.Definition, b.Definition))
	})
	return result, nil
}
