package postgres

import (
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"math/big"
	"slices"
	"time"

	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

const noPendingBonus = "本期没有待单发的奖金授予"

func bonusBasis(g c.BonusGrant) p.BonusBasis {
	return p.BonusBasis{Revision: g.Revision, Withdrawn: g.Withdrawn, Assignment: g.Assignment, ID: g.ID, Cycle: g.Cycle, Line: g.Line, RosterVersion: g.RosterVersion, Name: g.Name, Cents: g.Cents}
}

func bonusMapping(records []p.Mapping, day string) (*p.Mapping, string) {
	mapping := mappingAt(records, day)
	if mapping == nil {
		return nil, "奖金授予日缺少一次性工资项目对应"
	}
	return mapping, ""
}

// A withdrawal that preceded consumption is absent from the payable set.
// Resolve all withdrawn grants before deriving the assignment scope.
func (s *Store) consumedWithdrawals(ctx context.Context, u *unit, grants []c.BonusGrant) (map[string]bool, error) {
	var withdrawn []string
	for _, g := range grants {
		if g.Withdrawn {
			withdrawn = append(withdrawn, g.ID)
		}
	}
	if len(withdrawn) == 0 {
		return nil, nil
	}
	if sel := u.selection; sel != nil && sel.withdrawals != nil && !slices.ContainsFunc(withdrawn, func(id string) bool { _, ok := sel.withdrawals[id]; return !ok }) {
		return sel.withdrawals, nil
	}
	rows, err := u.tx.Query(ctx, "SELECT grant_id::text FROM payroll.bonus_consumption WHERE instance_id=$1 AND grant_id=ANY($2::uuid[])", s.Instance, withdrawn)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	consumed := make(map[string]bool, len(withdrawn))
	for _, id := range withdrawn {
		consumed[id] = false
	}
	for _, id := range ids {
		consumed[id] = true
	}
	return consumed, nil
}

func (s *Store) consumableBonuses(ctx context.Context, u *unit, grants []c.BonusGrant) ([]c.BonusGrant, error) {
	consumed, err := s.consumedWithdrawals(ctx, u, grants)
	if err != nil || consumed == nil {
		return grants, err
	}
	return slices.DeleteFunc(slices.Clone(grants), func(g c.BonusGrant) bool { return g.Withdrawn && !consumed[g.ID] }), nil
}

// Each source revision has an immutable adoption. Formal consumption is keyed by the original grant.
func (s *Store) bonusLines(ctx context.Context, u *unit, grants []c.BonusGrant, members []memberWindow) (out []p.Line, e error) {
	mappings := map[string][]p.Mapping{}
	for _, g := range grants {
		var err error
		records, ok := mappings[g.Component]
		if !ok {
			records, err = s.mappingRecords(ctx, u, g.Component, "ONE_TIME_BONUS", false)
			if err != nil {
				return nil, err
			}
			mappings[g.Component] = records
		}
		mapping, issue := bonusMapping(records, g.Effective)
		if issue != "" {
			return nil, conflict(issue)
		}
		revision := g.Revision
		if revision == "" {
			revision = g.ID
		}
		basis := bonusBasis(g)
		amount := big.NewRat(g.Cents, 100)
		day, _ := time.Parse(time.DateOnly, g.Effective)
		period := f.Period{From: g.Effective, Until: day.AddDate(0, 0, 1).Format(time.DateOnly)}
		// Viewing a candidate can compare an existing adoption. Only a wage
		// command records a new grant revision as adopted.
		var adoption string
		if u.bonusCheck == nil {
			if u.action != "read" {
				if _, e = u.tx.Exec(ctx, insertBonus, s.Instance, g.ID, f.NewID(), g); e != nil {
					return nil, e
				}
			}
			e = u.tx.QueryRow(ctx, "SELECT id::text FROM payroll.bonus_adoption WHERE instance_id=$1 AND grant_id=$2 AND source_revision=$3 AND payroll.adopted_bonus_value(instance_id,id)=$4::jsonb", s.Instance, g.ID, revision, g).Scan(&adoption)
			if errors.Is(e, pgx.ErrNoRows) && u.action == "read" {
				return nil, conflict("奖金授予已变化，请重新计算")
			}
			if e != nil {
				return nil, e
			}
		}
		shares := new(big.Rat)
		for _, m := range members {
			if !m.span.Includes(g.Effective) {
				continue
			}
			share, ok := new(big.Rat).SetString(m.basis.Percent)
			if !ok {
				return nil, conflict("奖金发薪归属比例无效")
			}
			shares.Add(shares, share)
			exact := new(big.Rat).Mul(amount, share)
			exact.Quo(exact, big.NewRat(100, 1))
			out = append(out, p.Line{Bonus: &basis, Member: &m.basis, Period: period, Award: g.ID, Revision: revision, Delivery: revision, Adoption: adoption, Version: int64(max(1, g.Version)), Component: g.Component, Currency: "CNY", Unit: "PER_AWARD", Frequency: "ONCE", Amount: amount.FloatString(2), DisplayAmount: exact.FloatString(2), Applied: []string{"已按原授予折算服务期并封顶"}, ResultItem: "BONUS", Mapping: *mapping, Covered: 1, Exact: exact.RatString()})
		}
		if shares.Cmp(big.NewRat(100, 1)) != 0 {
			return nil, conflict("奖金授予日缺少完整的发薪归属与成员日历")
		}
	}
	return out, nil
}
func (s *Store) consumeBonuses(ctx context.Context, u *unit, result p.Settlement) error {
	seen := map[string]bool{}
	for _, trial := range result.Trials {
		for _, line := range trial.Lines {
			g := line.Bonus
			if g == nil || seen[g.ID] {
				continue
			}
			seen[g.ID] = true
			tag, e := u.tx.Exec(ctx, "INSERT INTO payroll.bonus_consumption(instance_id,grant_id,purpose,original_result,first_revision) VALUES($1,$2,'ONE_TIME_BONUS',$3,nullif($4,'')::uuid) ON CONFLICT DO NOTHING", s.Instance, g.ID, result.ID, g.Revision)
			if e != nil {
				return e
			}
			if tag.RowsAffected() == 1 {
				continue
			}
			// A successor of the same settlement may retain a previously paid grant.
			var carried bool
			if result.Previous != "" {
				e = u.tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM payroll.bonus_consumption c JOIN payroll.sealed_result r ON (r.instance_id,r.id)=(c.instance_id,c.original_result) WHERE c.instance_id=$1 AND c.grant_id=$2 AND r.person_id=$3 AND r.period_id=$4)`, s.Instance, g.ID, result.Person, result.Period).Scan(&carried)
				if e != nil {
					return e
				}
			}
			if !carried {
				return conflict("该笔一次性奖金已有正式工资消费")
			}
		}
	}
	return nil
}
func bonusRevisions(lines []p.Line) map[string]string {
	ids := map[string]string{}
	for _, l := range lines {
		if l.Bonus != nil {
			ids[l.Bonus.ID] = l.Bonus.Revision
		}
	}
	return ids
}

// A separate candidate retains the previously sealed lines and values only new
// grants. Unrelated regular earnings and attendance can be prepared independently.
func (s *Store) retainedBonusTrial(ctx context.Context, u *unit, id string, prior p.Settlement, grants []c.BonusGrant) (out p.Trial, scopeKnown, changed bool, err error) {
	scopeKnown = true
	for _, t := range prior.Trials {
		if t.Assignment == id {
			out = t
			out.Attributions = slices.DeleteFunc(slices.Clone(t.Attributions), func(part p.AttributionSegment) bool { return part.BonusGrant != "" })
			if len(t.Attributions) == 0 {
				out.Attributions, scopeKnown, err = s.legacyTrialSegments(ctx, u, prior, t)
				if err != nil {
					return out, false, false, err
				}
			}
			out.Lines = slices.Clone(t.Lines)
			break
		}
	}
	// Keep unrelated original wages. A changed or reassigned bonus is replaced
	// within the same wage series, including the outgoing assignment's lines.
	current := map[string]c.BonusGrant{}
	for _, g := range grants {
		current[g.ID] = g
	}
	out.Lines = slices.DeleteFunc(out.Lines, func(l p.Line) bool {
		if l.Bonus == nil {
			return false
		}
		g, ok := current[l.Bonus.ID]
		replace := ok && (g.Assignment != id || g.Revision != l.Bonus.Revision)
		if replace {
			changed = true
		}
		return replace
	})
	return out, scopeKnown, changed, nil
}

func (s *Store) separateBonusTrial(ctx context.Context, u *unit, id, person, period, month string, prior p.Settlement, grants []c.BonusGrant, persist bool) (out p.Trial, added bool, err error) {
	out, scopeKnown, added, err := s.retainedBonusTrial(ctx, u, id, prior, grants)
	if err != nil {
		return out, false, err
	}
	out.Person, out.Assignment, out.PeriodID = person, id, period
	out.TrialRef = p.TrialRef{ID: f.NewID(), Status: "READY", Month: month}
	out.Submission = f.NewID()
	seen := bonusRevisions(out.Lines)
	// Membership, calendars, processing and duty depend on the assignment
	// and award day. Keep grant order stable within each business day.
	byDate := map[string][]c.BonusGrant{}
	days := bonusDays(out)
	for _, grant := range grants {
		_, retained := seen[grant.ID]
		if grant.Assignment != id || retained {
			continue
		}
		if len(byDate[grant.Effective]) == 0 {
			days = append(days, grant.Effective)
		}
		byDate[grant.Effective] = append(byDate[grant.Effective], grant)
	}
	slices.Sort(days)
	for _, effective := range slices.Compact(days) {
		term, rights, e := s.assignmentRights(ctx, u, id, u.action != "read")
		if e != nil {
			return out, false, e
		}
		day, _ := time.Parse(time.DateOnly, effective)
		span := f.Period{From: effective, Until: day.AddDate(0, 0, 1).Format(time.DateOnly)}
		if u.action == "read" {
			allowed, err := s.periodPermit(ctx, u, "read", id, span)
			if err != nil {
				return out, false, err
			}
			if !allowed {
				return out, false, forbidden()
			}
		}
		active, e := s.activeWindows(ctx, u, id, span)
		if e != nil {
			return out, false, e
		}
		if len(active) == 0 {
			return out, false, conflict("授予日没有有效发薪任职")
		}
		members, e := s.bonusDayMembers(ctx, u, out, effective)
		if e != nil {
			return out, false, e
		}
		if e = s.checkCarriedBonuses(ctx, u, out, effective, members, true); e != nil {
			return out, false, e
		}
		lines, e := s.bonusLines(ctx, u, byDate[effective], members)
		if e != nil {
			return out, false, e
		}
		if len(lines) == 0 {
			continue
		}
		out.Lines = append(out.Lines, lines...)
		if e = s.authorizeResult(ctx, u, rights.CanRead("history"), out); e != nil {
			return out, false, e
		}
		if !slices.ContainsFunc(out.Lines, func(line p.Line) bool { return line.Bonus == nil }) {
			out.AssignmentSource = term.Source
		}
		added = true
	}
	if len(out.Lines) == 0 {
		return out, added, nil
	}
	if out.Lines[0].Member == nil || out.Lines[0].Member.Processing == nil {
		return out, false, conflict("原正式工资缺少可追溯的发薪归属")
	}
	if scopeKnown {
		if err := includeBonusAttributions(&out); err != nil {
			return out, false, err
		}
	}
	err = s.finishTrial(ctx, u, &out, persist)
	return out, added, err
}

// BonusConsumption exposes only the sealed series that consumed this grant.
func (s *Store) BonusConsumption(ctx context.Context, grant string) (out p.BonusConsumption, err error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return out, err
	}
	err = tx.QueryRow(ctx, `SELECT r.person_id::text,r.period_id::text,r.id::text,array_agg(h.id::text ORDER BY h.ordinal)
 FROM payroll.bonus_consumption c JOIN payroll.sealed_result r ON (r.instance_id,r.id)=(c.instance_id,c.original_result)
 JOIN payroll.sealed_result h ON (h.instance_id,h.person_id,h.period_id)=(r.instance_id,r.person_id,r.period_id) AND h.ordinal>=r.ordinal
 WHERE c.instance_id=$1 AND c.grant_id=$2 GROUP BY r.person_id,r.period_id,r.id`, s.Instance, grant).Scan(&out.Person, &out.Period, &out.Original, &out.Results)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	return out, nil
}

func (s *Store) PayableBonusCurrent(ctx context.Context, v p.Settlement) (bool, error) {
	var expected = map[string]string{}
	for _, trial := range v.Trials {
		for _, line := range trial.Lines {
			if line.Bonus != nil {
				expected[line.Bonus.ID] = line.Bonus.Revision
			}
		}
	}
	if len(expected) == 0 {
		return true, nil
	}
	grants, err := s.PersonBonuses(ctx, v.Person, monthPeriod(v.Month))
	if err != nil {
		return false, err
	}
	for _, g := range grants {
		if revision, used := expected[g.ID]; used {
			if g.Person != v.Person || g.Revision != revision {
				return false, nil
			}
			delete(expected, g.ID)
		} else if v.BonusOnly && !g.Withdrawn {
			return false, nil
		}
	}
	return len(expected) == 0, nil
}

// Retained earnings and newly adopted grants carry their own attribution.
// Older bonus originals only pinned the group on the earning line.
func includeBonusAttributions(trial *p.Trial) error {
	for _, line := range trial.Lines {
		if line.Bonus == nil {
			continue
		}
		if line.Member == nil || line.Member.Processing == nil {
			return conflict("原奖金缺少可追溯的发薪归属")
		}
		part := memberSegment(line.Period, line.Member)
		part.BonusGrant = line.Bonus.ID
		trial.Attributions = append(trial.Attributions, part)
	}
	return nil
}

// The earning lines also exist on older originals without a bonus segment.
// A split grant needs one coverage check, regardless of the number of shares.
func bonusDays(t p.Trial) []string {
	var days []string
	for _, line := range t.Lines {
		if line.Bonus != nil {
			days = append(days, line.From)
		}
	}
	slices.Sort(days)
	return slices.Compact(days)
}

// A term revision can change after the effective day. Only treat two source
// references as equivalent when both pinned revisions cover each grant day.
// The caller still compares amounts, all lines and the actual adopted shares.
func (s *Store) sameBonusCoverage(ctx context.Context, before, after p.Trial) (bool, error) {
	days := bonusDays(before)
	if len(days) == 0 || !slices.Equal(days, bonusDays(after)) || before.AssignmentSource == "" || after.AssignmentSource == "" {
		return false, nil
	}
	for _, trial := range []p.Trial{before, after} {
		active, err := s.Assignments.OriginalPayPeriods(ctx, trial.Assignment, trial.AssignmentSource, monthPeriod(trial.Month))
		if err != nil {
			return false, err
		}
		for _, day := range days {
			if _, ok := activePeriodAt(active, day); !ok {
				return false, nil
			}
		}
	}
	return true, nil
}
