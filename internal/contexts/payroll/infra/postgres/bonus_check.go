package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	fee "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// A check computes the same earnings as settlement but never records a
// candidate, trial, source adoption, response or statutory decision.
type bonusCheck struct {
	before, next c.BonusGrant
	export       bool
	result       p.BonusStatementResult
}

func tryBonusLock(ctx context.Context, u *unit, key string, shared bool) error {
	query := "SELECT pg_try_advisory_xact_lock(hashtextextended($1,0))"
	if shared {
		query = "SELECT pg_try_advisory_xact_lock_shared(hashtextextended($1,0))"
	}
	var ok bool
	if err := u.tx.QueryRow(ctx, query, key).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return conflict("该工资期正在办理，请稍后重试")
	}
	return nil
}

// CheckBonusChange is called with the original M09 transaction and guard.
// The exclusive award-month lock is already held, so upstream locks cannot wait.
func (s *Store) CheckBonusChange(ctx context.Context, g a.Guard, cred f.Credentials, enterprise, today string, before, next c.BonusGrant, export bool, register func(int, func(context.Context) error)) (result p.BonusStatementResult, err error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return result, err
	}
	u := &unit{guard: g, cred: cred, subject: g.Principal().ID, operator: g.Principal().Login, tx: tx, enterprise: enterprise, today: today, action: "settlement", bonusCheck: &bonusCheck{before: before, next: next, export: export}}
	if err = tryBonusLock(ctx, u, "payroll/config/"+s.Instance, true); err != nil {
		return result, err
	}
	use, err := s.BonusConsumption(ctx, before.ID)
	if err != nil {
		return result, err
	}
	if use.Person != before.Person || use.Original == "" {
		return result, conflict("原奖金消费不可用")
	}
	if err = tryBonusLock(ctx, u, "payroll/settle/"+s.Instance+"/"+use.Person+"/"+use.Period, false); err != nil {
		return result, err
	}
	head, err := s.settlementHead(ctx, u, use.Person, use.Period)
	if err != nil {
		return result, err
	}
	if head.Month != before.Effective[:7] || head.Month != next.Effective[:7] || head.ID == "" || head.ID != use.Results[len(use.Results)-1] {
		return result, conflict("原工资已变化")
	}
	u.reviewHistory = map[string]p.Settlement{head.ID: head}
	proposed, err := s.snapshot(ctx, u, use.Person, head.Month, use.Period, head, false, true)
	if err != nil {
		return result, err
	}
	if !export {
		size, err := s.saveBonusReview(ctx, u, next.Revision, head, proposed)
		if err != nil {
			return result, err
		}
		register(size, u.verifyBonus)
	} else if u.verifyBonus != nil {
		register(0, u.verifyBonus)
	}
	return u.bonusCheck.result, nil
}

func (s *Store) BonusStatement(ctx context.Context, cred f.Credentials, assignment, period string) (result p.BonusStatementResult, err error) {
	if !f.ValidID(period) {
		return result, missing()
	}
	err = s.withSession(ctx, cred, "settlement", true, func(ctx context.Context, u *unit) error {
		term, _, e := s.assignmentRights(ctx, u, assignment, false)
		if e != nil {
			return e
		}
		month, e := s.periodMonth(ctx, u, period)
		if e != nil {
			return e
		}
		if e = dbtx.Lock(ctx, "payroll/settle/"+s.Instance+"/"+term.Person+"/"+period); e != nil {
			return e
		}
		head, e := s.settlementHead(ctx, u, term.Person, period)
		if e != nil {
			return e
		}
		u.bonusCheck = &bonusCheck{export: true}
		if _, e = s.snapshot(ctx, u, term.Person, month, period, head, false, true); e != nil {
			return e
		}
		result = u.bonusCheck.result
		return nil
	})
	if err != nil {
		return p.BonusStatementResult{}, err
	}
	return result, nil
}

// Only the entry is advertised here. Submit and statement reads still
// authorize the actual payroll period, assignments and historical groups.
func (s *Store) CanCheckBonus(ctx context.Context, g a.Guard, enterprise string) (bool, error) {
	if s.BonusEdition == 0 {
		return false, nil
	}
	u := unit{guard: g, enterprise: enterprise}
	return settlementActionAvailable(u.requireSeparateAccess(ctx))
}

func (u *unit) requireSeparateAccess(ctx context.Context) error {
	if err := payerCheckAccess(ctx, u); err != nil {
		return err
	}
	for _, op := range []string{"tax.assess", "contribution.assess"} {
		if err := u.requireSettlement(ctx, op); err != nil {
			return err
		}
	}
	for _, op := range []string{"read", "performance"} {
		v, e := u.guard.Decide(ctx, a.Intent{Action: "bonus." + op, EnterpriseID: u.enterprise, Kind: "object"})
		if e != nil {
			return rightsFailure(e)
		}
		if !v.Allowed || !slices.Contains(v.ReadFields, "amount") {
			return forbidden()
		}
	}
	{
		for _, action := range []string{"read", "run"} {
			d, e := u.guard.Decide(ctx, a.Intent{Action: "payroll." + action, EnterpriseID: u.enterprise, Kind: "payroll-entry"})
			if e != nil {
				return rightsFailure(e)
			}
			if !d.Allowed {
				return forbidden()
			}
		}
	}
	return nil
}

func bonusDigest(facts p.BonusStatement) (p.BonusStatementResult, error) {
	data, e := json.Marshal(facts)
	if e != nil {
		return p.BonusStatementResult{}, e
	}
	sum := sha256.Sum256(data)
	return p.BonusStatementResult{Facts: facts, Digest: hex.EncodeToString(sum[:])}, nil
}

// For a change to a consumed grant the exact predecessor plus the unique
// following ordinal identifies the intended version before its random ID exists.
// The candidate and the payroll adoption retain the actual ID after submission.
func bonusEarnings(v p.Settlement, previous map[string]p.BonusEarning) (lines []p.BonusEarning, gross int64, err error) {
	for _, t := range v.Trials {
		amounts, e := allocateEarningCents(t, false)
		if e != nil {
			return nil, 0, e
		}
		byLine := map[int]int64{}
		for _, part := range amounts {
			if !part.cents.IsInt64() {
				return nil, 0, invalid("应计金额越界")
			}
			byLine[part.line] = part.cents.Int64()
			gross += part.cents.Int64()
		}
		for i, l := range t.Lines {
			m := l.Member
			if m == nil || m.Calendar.Revision == "" || m.Membership == "" || m.Group.Revision == "" || !f.ValidID(m.Group.Employer) {
				return nil, 0, conflict("单发工资行缺少原归属")
			}
			row := p.BonusEarning{Assignment: t.Assignment, MembershipSource: m.AssignmentSource, From: l.From, Until: l.Until, Group: m.Group.Revision, Calendar: m.Calendar.Revision, Membership: m.Membership, Payer: m.Group.Employer, Mapping: l.Mapping.Revision, Share: m.Percent, Item: l.ResultItem, Component: l.Component, Award: l.Award, Revision: l.Revision, Exact: l.Exact, Version: l.Version, Cents: byLine[i]}
			// Sign immutable entity and purpose revisions, including geographical
			// bindings. Display names are not part of the archival source.
			for _, ref := range m.Legal {
				if !validPayerEvidence(ref) {
					return nil, 0, unverifiedPayer()
				}
				ref.EntityName = ""
				if len(ref.Bindings) == 0 {
					ref.Bindings = []string{}
				}
				row.PayerUses = append(row.PayerUses, ref)
			}
			if len(row.PayerUses) == 0 {
				return nil, 0, unverifiedPayer()
			}
			if l.Bonus != nil {
				b := l.Bonus
				row.Grant, row.Line, row.Cycle, row.RosterVersion, row.Withdrawn = b.ID, b.Line, b.Cycle, b.RosterVersion, b.Withdrawn
				if old, ok := previous[b.ID]; ok && old.Version+1 == l.Version {
					row.Revision = ""
					row.CarriedFrom = old.Revision
				}
			}
			lines = append(lines, row)
		}
	}
	return
}

func (s *Store) responsibilities(ctx context.Context, u *unit, v p.Settlement, originals map[string]string, withholding, contribution p.BonusOffice, segments *[]p.BonusSegment) (p.BonusResponsibility, p.BonusResponsibility, error) {
	tax, fee := p.BonusResponsibility{Appointment: withholding.Appointment, Authority: withholding.Authority, Assignment: withholding.Assignment, Region: withholding.Region}, p.BonusResponsibility{Appointment: contribution.Appointment, Authority: contribution.Authority, Assignment: contribution.Assignment, Region: contribution.Region}
	type segment struct {
		bonus      bool
		assignment string
		span       f.Period
	}
	seen := map[segment]bool{}
	responsible := false
	for _, trial := range v.Trials {
		for _, l := range trial.Lines {
			k := segment{l.Bonus != nil, trial.Assignment, l.Period}
			if seen[k] {
				continue
			}
			seen[k] = true
			if !l.Period.Valid() || l.Until == "" {
				return tax, fee, noEvidence()
			}
			for start := l.From; start < l.Until; {
				post, err := s.Assignments.PayAssignment(ctx, u.enterprise, u.subject, trial.Assignment, start, u.today, false)
				if err != nil {
					return tax, fee, err
				}
				if post.Person != v.Person || post.Assignment != trial.Assignment || post.Cancelled {
					return tax, fee, noEvidence()
				}
				if l.Bonus == nil {
					// Unrelated retained wages use the original payroll employment
					// publication. A later exit does not revalue those wages.
					parts, e := s.PayrollPosts.OriginalPayrollPeriods(ctx, v.Person, trial.Assignment, originals[trial.Assignment], f.Period{From: start, Until: l.Until})
					if e != nil {
						return tax, fee, e
					}
					if len(parts) == 0 {
						return tax, fee, noEvidence()
					}
					part := parts[0]
					post.Source, post.BU, post.Location = part.Source, part.BU, part.Location
					post.Until, post.SegmentUntil, post.NextChange = part.Until, part.Until, part.Until
				} else if !post.Active || post.Source == "" || post.From > start || post.SegmentFrom > start {
					return tax, fee, conflict("原单发任职作用段已变化")
				}
				if l.Bonus != nil {
					post.Source, err = s.PayrollPosts.BonusDaySource(ctx, post, start)
					if err != nil {
						return tax, fee, err
					}
				}
				until := l.Until
				for _, cut := range []string{post.Until, post.NextChange, post.SegmentUntil} {
					if cut != "" && cut < until {
						until = cut
					}
				}
				if until <= start {
					return tax, fee, conflict("原任职不能完整覆盖单发工资行")
				}
				part := p.BonusSegment{RecordNumber: post.RecordNumber, Assignment: post.Assignment, Source: post.Source, From: start, Until: until, BU: post.BU, Location: post.Location}
				responsible = responsible || post.Assignment == tax.Assignment
				for _, one := range []struct {
					role   string
					target *p.BonusResponsibility
					uses   *[]string
				}{
					{"withholding", &tax, &part.TaxUses}, {"contribution", &fee, &part.ContributionUses},
				} {
					b := one.target
					if one.role == "contribution" && b.Assignment != trial.Assignment {
						continue
					}
					refs, err := s.BonusPurpose(ctx, u.guard, b.Authority, org.PurposeCheck{Role: one.role, Period: f.Period{From: start, Until: until}, BU: post.BU, Location: post.Location})
					if org.IsStatutoryPurposeInapplicable(err) {
						return tax, fee, noEvidence()
					}
					if err != nil {
						return tax, fee, err
					}
					if len(refs) == 0 {
						return tax, fee, noEvidence()
					}
					for _, ref := range refs {
						b.Uses = append(b.Uses, ref.PurposeVersion, ref.Declaration)
						*one.uses = append(*one.uses, ref.PurposeVersion, ref.Declaration)
					}
				}
				*segments = append(*segments, part)
				start = until
			}
		}
	}
	if !responsible || len(tax.Uses) == 0 || len(fee.Uses) == 0 {
		return tax, fee, conflict("缺少单发工资税费承担岗")
	}
	return tax, fee, nil
}

func matchesBasis(b p.StatutoryBasis, rev, authority, assignment, region, kind, evidence string, cents, employer int64) bool {
	return b.Revision == rev && b.Authority == authority && b.Assignment == assignment && b.Region == region && b.Kind == kind && b.Evidence == evidence && b.Amount == cents && b.Employer == employer
}

func (s *Store) checkBonusAdoption(ctx context.Context, v p.Settlement) error {
	_, t, e := s.Tax.SettlementEvent(ctx, v.ID)
	if e != nil {
		return e
	}
	_, b, e := s.Contributions.SettlementEvent(ctx, v.ID)
	if e != nil {
		return e
	}
	if t.Person != v.Person || b.Person != v.Person || t.Month != v.Month || b.Month != v.Month || t.GrossCents != v.GrossCents ||
		!matchesBasis(v.Tax, t.Revision, t.Authority, t.Assignment, t.Region, t.BasisKind, t.Evidence, t.AmountCents, 0) ||
		!matchesBasis(v.Contribution, b.Revision, b.Authority, b.Assignment, b.Region, b.BasisKind, b.Evidence, b.AmountCents, b.EmployerCents) ||
		len(t.AuthorityRevisions) == 0 || len(b.AuthorityRevisions) == 0 {
		return noEvidence()
	}
	ok, e := s.BonusTax.SeparateAdopted(ctx, v.ID, v.Previous, t)
	if e != nil {
		return e
	}
	if !ok {
		return noEvidence()
	}
	ok, e = s.BonusContributions.SeparateAdopted(ctx, v.ID, v.Previous, b)
	if e != nil {
		return e
	}
	if !ok {
		return noEvidence()
	}
	return nil
}

func paired(b p.BonusDocument) f.PairedOriginal {
	return f.PairedOriginal{Seal: b.Seal, Statement: b.Statement, Pair: b.Pair, Other: b.Other}
}
func separateMoney(cents int64) string { return fmt.Sprintf("%d.%02d", cents/100, cents%100) }

// An accepted pair has one first candidate, even after cancellation and
// reuse. Check the exact head and exclude a later acceptance pointing to
// either half. A missing latest row must not make its predecessor current.
const pairedHeadSQL = `SELECT coalesce(b.prior_tax_original::text,''),coalesce(b.prior_contribution_original::text,'')
 FROM payroll.bonus_statement b
 JOIN LATERAL (SELECT c.person_id,c.period_id FROM payroll.settlement_candidate c
  WHERE c.instance_id=b.instance_id AND c.id=b.candidate_id LIMIT 1) candidate ON true
 JOIN LATERAL (SELECT o.tax_revision,o.contribution_revision,o.previous FROM payroll.candidate_original o
  WHERE o.instance_id=b.instance_id AND o.candidate_id=b.candidate_id LIMIT 1) basis ON true
 WHERE b.instance_id=$1 AND b.pair_id=$2 AND b.tax_original=$3 AND b.contribution_original=$4 AND b.statement_hash=$5
 AND candidate.person_id=$6 AND candidate.period_id=$7 AND basis.tax_revision=$8 AND basis.contribution_revision=$9
 AND (SELECT count(*)=$10 AND count(*) FILTER (WHERE n.prior_tax_original=$3 OR n.prior_contribution_original=$4)=0
  FROM payroll.settlement_candidate c
  CROSS JOIN LATERAL (SELECT prior_tax_original,prior_contribution_original FROM payroll.bonus_statement n
   WHERE n.instance_id=c.instance_id AND n.candidate_id=c.id LIMIT 1) n
  WHERE c.instance_id=$1 AND c.person_id=$6 AND c.period_id=$7)
 AND CASE WHEN $10=1 THEN
  b.prior_tax_original IS NULL AND b.prior_contribution_original IS NULL
  AND (basis.previous IS NULL OR (
    SELECT true FROM payroll.sealed_result r
    CROSS JOIN LATERAL (SELECT tax_revision,contribution_revision FROM payroll.candidate_original o
     WHERE o.instance_id=r.instance_id AND o.candidate_id=r.candidate_id LIMIT 1) prev
    WHERE r.instance_id=$1 AND r.id=basis.previous AND r.person_id=$6 AND r.period_id=$7
      AND prev.tax_revision=$11 AND prev.contribution_revision=$12 LIMIT 1) IS TRUE)
 ELSE (
  SELECT true FROM payroll.bonus_statement a
  CROSS JOIN LATERAL (SELECT person_id,period_id FROM payroll.settlement_candidate c
   WHERE c.instance_id=a.instance_id AND c.id=a.candidate_id LIMIT 1) parent
  CROSS JOIN LATERAL (SELECT tax_revision,contribution_revision FROM payroll.candidate_original o
   WHERE o.instance_id=a.instance_id AND o.candidate_id=a.candidate_id LIMIT 1) prev
  WHERE a.instance_id=$1 AND a.tax_original=b.prior_tax_original AND a.contribution_original=b.prior_contribution_original
   AND parent.person_id=$6 AND parent.period_id=$7 AND prev.tax_revision=$11 AND prev.contribution_revision=$12 LIMIT 1) IS TRUE
 END`

// A cancellation does not release the pair. Its first acceptance and its
// exact predecessor must agree before we can offer either reuse or reissue.
func (s *Store) checkPairedHead(ctx context.Context, u *unit, replay *p.BonusStatement, first f.PairedOriginal, priorTax, priorFee string) error {
	if (priorTax == "") != (priorFee == "") || priorTax == replay.TaxHead || priorFee == replay.ContributionHead {
		return noEvidence()
	}
	var tax, fee any
	if priorTax != "" {
		tax, fee = priorTax, priorFee
	}
	err := u.tx.QueryRow(ctx, pairedHeadSQL, s.Instance, first.Pair, replay.TaxOriginal, replay.ContributionOriginal,
		first.Statement, replay.Person, replay.Period, replay.TaxHead, replay.ContributionHead, first.Seal.Version, tax, fee).
		Scan(&replay.TaxOriginal, &replay.ContributionOriginal)
	if errors.Is(err, pgx.ErrNoRows) {
		return noEvidence()
	}
	return err
}

// Separate decisions can advance only from the latest accepted revision.
// A batch-two open trial only has to exclude its own exact bases.
const unpairedHeadSQL = `SELECT EXISTS (SELECT FROM payroll.settlement_candidate c
 WHERE c.instance_id=$1 AND c.person_id=$2 AND c.period_id=$3
 AND ($4::uuid IS NULL OR (SELECT o.tax_revision=$4 OR o.contribution_revision=$5
     FROM payroll.candidate_original o WHERE o.instance_id=c.instance_id AND o.candidate_id=c.id LIMIT 1) IS TRUE)
 AND ((SELECT true FROM payroll.bonus_statement b WHERE b.instance_id=c.instance_id AND b.candidate_id=c.id LIMIT 1) IS TRUE
 OR (SELECT true FROM payroll.bonus_review_scope o WHERE o.instance_id=c.instance_id AND o.source_kind='prepare'
    AND o.source_id=c.id LIMIT 1) IS TRUE))`

func (s *Store) checkUnpairedHead(ctx context.Context, u *unit, person, period, taxID, feeID string) error {
	var tax, fee any
	if taxID != "" || feeID != "" {
		if !f.ValidID(taxID) || !f.ValidID(feeID) {
			return noEvidence()
		}
		tax, fee = taxID, feeID
	}
	var accepted bool
	if err := u.tx.QueryRow(ctx, unpairedHeadSQL, s.Instance, person, period, tax, fee).Scan(&accepted); err != nil {
		return err
	}
	if accepted {
		return noEvidence()
	}
	return nil
}

func noEvidence() error {
	return conflict("原单发税费依据缺失或已变更，请核对责任原件")
}
func (s *Store) checkSeparate(ctx context.Context, u *unit, v *p.Settlement, prior p.Settlement, persist, changed bool) error {
	if s.BonusAuthority == nil || s.BonusTax == nil || s.BonusContributions == nil {
		return noEvidence()
	}
	if err := s.currentRegister(ctx, u); err != nil {
		return err
	}
	if u.action != "read" {
		if err := u.requireSeparateAccess(ctx); err != nil {
			return err
		}
	}
	if u.bonusCheck != nil && u.bonusCheck.export {
		for _, v := range []p.Settlement{prior, *v} {
			for _, trial := range v.Trials {
				trial.Lines = slices.Clone(trial.Lines)
				if err := s.projectPayrollTrial(ctx, u, &trial); err != nil {
					return err
				}
				for _, l := range trial.Lines {
					if l.SourceRestricted() {
						return forbidden()
					}
				}
			}
		}
	}
	var posts []string
	for _, t := range v.Trials {
		if slices.ContainsFunc(t.Lines, func(line p.Line) bool { return line.Bonus != nil }) {
			posts = append(posts, t.Assignment)
		}
	}
	if len(posts) == 0 {
		return conflict(noPendingBonus)
	}
	slices.Sort(posts)
	now, err := bonusWindow(u.guard)
	if err != nil {
		return err
	}
	w, c, err := s.BonusAuthority.Offices(v.Person, v.Period, v.Month, posts, now)
	if err != nil {
		return noEvidence()
	}
	facts := p.BonusStatement{Instance: s.Instance, Person: v.Person, Month: v.Month, Period: v.Period, Previous: prior.ID, AdoptedTax: prior.Tax.Revision, AdoptedContribution: prior.Contribution.Revision}
	facts.Before, _, err = bonusEarnings(prior, nil)
	if err != nil {
		return err
	}
	old := map[string]p.BonusEarning{}
	for _, l := range facts.Before {
		if l.Grant != "" {
			old[l.Grant] = l
		}
	}
	if check := u.bonusCheck; check != nil && check.next.ID != "" {
		priorLine, known := old[check.next.ID]
		base := check.before.Revision
		if base == "" {
			base = check.before.ID
		}
		if !known || priorLine.Version+1 != int64(check.next.Version) || priorLine.Revision != base {
			return conflict("原授予已改，请先在工资工作台办理本期工资更正")
		}
	}
	facts.After, facts.GrossCents, err = bonusEarnings(*v, old)
	if err != nil {
		return err
	}
	originals, err := s.carriedEmploymentSources(ctx, u, prior)
	if err != nil {
		return err
	}
	facts.Withholding, facts.Contribution, err = s.responsibilities(ctx, u, *v, originals, w, c, &facts.Segments)
	if err != nil {
		return err
	}
	if prior.ID != "" {
		if prior.Tax.Authority != w.Authority || prior.Contribution.Authority != c.Authority {
			return noEvidence()
		}
		if err = s.checkBonusAdoption(ctx, prior); err != nil {
			return err
		}
		oldTax := p.BonusOffice{Assignment: prior.Tax.Assignment, Authority: prior.Tax.Authority, Region: prior.Tax.Region}
		oldFee := p.BonusOffice{Assignment: prior.Contribution.Assignment, Authority: prior.Contribution.Authority, Region: prior.Contribution.Region}
		if _, _, err = s.responsibilities(ctx, u, prior, originals, oldTax, oldFee, &facts.PreviousSegments); err != nil {
			return err
		}
	}
	var taxKey, feeKey string
	if persist {
		if taxKey, err = s.BonusTax.BeginSeparate(ctx, u.subject); err != nil {
			return err
		}
		if feeKey, err = s.BonusContributions.BeginSeparate(ctx, u.subject); err != nil {
			return err
		}
	}
	t, complete, err := s.BonusTax.SeparateCurrent(ctx, v.Person, v.Month)
	if err != nil {
		return err
	}
	if allowed, e := s.BonusTax.CheckSeparate(ctx, v.Person, v.Month); e != nil {
		return e
	} else if !allowed || !complete {
		return noEvidence()
	}
	if t != nil {
		if t.Authority != w.Authority {
			return noEvidence()
		}
		facts.TaxHead = t.Revision
	}
	b, complete, err := s.BonusContributions.SeparateCurrent(ctx, v.Person, v.Month)
	if err != nil {
		return err
	}
	if allowed, e := s.BonusContributions.CheckSeparate(ctx, v.Person, v.Month); e != nil {
		return e
	} else if !allowed || !complete {
		return noEvidence()
	}
	if b != nil {
		if b.Authority != c.Authority {
			return noEvidence()
		}
		facts.ContributionHead = b.Revision
	}
	if (t == nil) != (b == nil) || prior.ID != "" && t == nil {
		return noEvidence()
	}
	key := [2]string{facts.TaxHead, facts.ContributionHead}
	original, loaded := u.deskOriginals[key]
	if !loaded {
		original.tax, err = s.BonusTax.SeparateOriginal(ctx, facts.TaxHead)
		if err != nil {
			return err
		}
		original.contribution, err = s.BonusContributions.SeparateOriginal(ctx, facts.ContributionHead)
		if err != nil {
			return err
		}
		if u.deskOriginals != nil && original.tax.Pair != "" && original.contribution.Pair != "" {
			u.deskOriginals[key] = original
		}
	}
	first, second := original.tax, original.contribution
	facts.TaxOriginal, facts.ContributionOriginal = first.Seal.Original, second.Seal.Original
	if first.Pair != second.Pair || first.Other != second.Seal.Original || second.Other != first.Seal.Original || first.Statement != second.Statement {
		return noEvidence()
	}
	if first.Pair == "" && prior.ID != "" && (facts.AdoptedTax != facts.TaxHead || facts.AdoptedContribution != facts.ContributionHead) {
		return noEvidence()
	}
	replay := facts
	if first.Pair == "" {
		if err := s.checkUnpairedHead(ctx, u, facts.Person, facts.Period, "", ""); err != nil {
			return err
		}
	} else if first.Seal.Version < 1 || first.Seal.Version != second.Seal.Version {
		return noEvidence()
	} else if err := s.checkPairedHead(ctx, u, &replay, first, t.Previous, b.Previous); err != nil {
		return err
	}
	current, err := bonusDigest(facts)
	if err != nil {
		return err
	}
	// Statutory locks can outlive the appointment or a saved pair. The
	// predecessor for a fresh signing must reflect the post-wait state.
	if now, err = bonusWindow(u.guard); err != nil {
		return err
	}
	if tw, cf, e := s.BonusAuthority.Offices(facts.Person, facts.Period, facts.Month, posts, now); e != nil || tw != w || cf != c {
		return noEvidence()
	}
	var saved bool
	// A prepared head already contains its new revision. Restore the two
	// predecessors as they were at issue time when rechecking that same pair.
	if first.Pair != "" && prior.Tax.Revision != t.Revision && prior.Contribution.Revision != b.Revision {
		replay.TaxHead, replay.ContributionHead = t.Previous, b.Previous
		original, e := bonusDigest(replay)
		if e != nil {
			return e
		}
		if original.Digest == first.Statement {
			issued, other, e := s.BonusAuthority.Decisions(original.Digest, now)
			if e == nil && reflect.DeepEqual(first, paired(issued)) && reflect.DeepEqual(second.PairedOriginal, paired(other)) && second.EmployerReference == other.EmployerReference {
				current = original
				saved = true
			}
		}
	}
	if u.bonusCheck != nil && u.bonusCheck.export {
		u.verifyBonus = func(context.Context) error {
			final, err := bonusWindow(u.guard)
			if err != nil {
				return err
			}
			if tw, cf, e := s.BonusAuthority.Offices(facts.Person, facts.Period, facts.Month, posts, final); e != nil || tw != w || cf != c {
				return noEvidence()
			}
			if saved {
				l, r, e := s.BonusAuthority.Decisions(current.Digest, final)
				if e != nil || !reflect.DeepEqual(first, paired(l)) || !reflect.DeepEqual(second.PairedOriginal, paired(r)) {
					return noEvidence()
				}
			}
			return nil
		}
		u.bonusCheck.result = current
		return nil
	}
	if now, err = bonusWindow(u.guard); err != nil {
		return err
	}
	dt, dc, err := s.BonusAuthority.Decisions(current.Digest, now)
	if err != nil || dt.Gross != facts.GrossCents || dt.Seal.Appointment != w.Appointment || dc.Seal.Appointment != c.Appointment || dt.Seal.Issuer == u.subject || dc.Seal.Issuer == u.subject {
		return noEvidence()
	}
	separate, err := s.ExternalIssuers(ctx, []string{dt.Seal.Issuer, dc.Seal.Issuer})
	if err != nil {
		return err
	}
	if !separate {
		return noEvidence()
	}
	if !changed && !prior.BonusOnly {
		return conflict(noPendingBonus)
	}
	if saved {
		if !reflect.DeepEqual(first, paired(dt)) || !reflect.DeepEqual(second.PairedOriginal, paired(dc)) || second.EmployerReference != dc.EmployerReference || t.BasisKind != dt.Kind || b.BasisKind != dc.Kind || t.GrossCents != dt.Gross || t.AmountCents != dt.Amount || b.AmountCents != dc.Amount || b.EmployerCents != dc.Employer || t.Assignment != w.Assignment || b.Assignment != c.Assignment || t.Region != w.Region || b.Region != c.Region || t.Evidence != dt.Reference || b.Evidence != dc.Reference || !slices.Equal(t.AuthorityRevisions, facts.Withholding.Uses) || !slices.Equal(b.AuthorityRevisions, facts.Contribution.Uses) {
			return noEvidence()
		}
	} else {
		if dt.Seal.Version != first.Seal.Version+1 || dc.Seal.Version != second.Seal.Version+1 || dt.Seal.Original == first.Seal.Original || dc.Seal.Original == second.Seal.Original || dt.Pair == first.Pair {
			return noEvidence()
		}
		var used bool
		if err = u.tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM payroll.bonus_statement WHERE instance_id=$1 AND (pair_id=$2 OR tax_original=$3 OR contribution_original=$4))", s.Instance, dt.Pair, dt.Seal.Original, dc.Seal.Original).Scan(&used); err != nil {
			return err
		}
		if used {
			return noEvidence()
		}
		if !persist && u.bonusCheck == nil {
			return noEvidence()
		}
		if persist {
			input := tax.SeparateDecision{Request: taxKey, Source: paired(dt), Confirmation: tax.Confirmation{Expected: facts.TaxHead, Authority: w.Authority, Region: w.Region, Evidence: dt.Reference, BasisKind: dt.Kind, Gross: separateMoney(dt.Gross), Amount: separateMoney(dt.Amount)}}
			next, e := s.BonusTax.AcceptSeparate(ctx, v.Person, w.Assignment, v.Month, u.subject, u.operator, facts.Withholding.Uses, input)
			if e != nil {
				return e
			}
			t = &next
			contribution := fee.SeparateDecision{Request: feeKey, Source: paired(dc), EmployerReference: dc.EmployerReference, Confirmation: fee.Confirmation{Expected: facts.ContributionHead, Authority: c.Authority, Region: c.Region, Evidence: dc.Reference, BasisKind: dc.Kind, Amount: separateMoney(dc.Amount), EmployerAmount: separateMoney(dc.Employer)}}
			other, e := s.BonusContributions.AcceptSeparate(ctx, v.Person, c.Assignment, v.Month, u.subject, u.operator, facts.Contribution.Uses, contribution)
			if e != nil {
				return e
			}
			b = &other
			_, e = u.tx.Exec(ctx, `INSERT INTO payroll.bonus_statement(instance_id,pair_id,candidate_id,statement_hash,tax_original,contribution_original,prior_tax_original,prior_contribution_original)
     VALUES($1,$2,$3,$4,$5,$6,nullif($7,'')::uuid,nullif($8,'')::uuid)`, s.Instance, dt.Pair, v.ID, current.Digest, dt.Seal.Original, dc.Seal.Original, facts.TaxOriginal, facts.ContributionOriginal)
			if e != nil {
				return e
			}
			if e = s.saveSegments(ctx, u, dt.Pair, facts); e != nil {
				return e
			}
		}
	}
	v.Tax = p.StatutoryBasis{Authority: w.Authority, Assignment: w.Assignment, Amount: dt.Amount, Evidence: dt.Reference, Kind: dt.Kind, Region: w.Region}
	v.Contribution = p.StatutoryBasis{Authority: c.Authority, Assignment: c.Assignment, Amount: dc.Amount, Employer: dc.Employer, Evidence: dc.Reference, Kind: dc.Kind, Region: c.Region}
	if t != nil {
		v.Tax.Revision, v.Tax.RecordedAt = t.Revision, t.RecordedAt
	}
	if b != nil {
		v.Contribution.Revision, v.Contribution.RecordedAt = b.Revision, b.RecordedAt
	}
	if err = completeBalances(v, &prior); err != nil {
		return err
	}
	if v.GrossCents != facts.GrossCents {
		return noEvidence()
	}
	u.verifyBonus = func(context.Context) error {
		final, err := bonusWindow(u.guard)
		if err != nil {
			return err
		}
		t, f, e := s.BonusAuthority.Offices(facts.Person, facts.Period, facts.Month, posts, final)
		if e != nil || t != w || f != c {
			return noEvidence()
		}
		left, right, e := s.BonusAuthority.Decisions(current.Digest, final)
		if e != nil || !reflect.DeepEqual(dt, left) || !reflect.DeepEqual(dc, right) {
			return noEvidence()
		}
		return nil
	}
	return u.verifyBonus(ctx)
}

func (s *Store) checkNewInstruction(ctx context.Context, u *unit, v p.Settlement, action string) error {
	if v.BonusOnly {
		var found bool
		var err error
		switch action {
		case "payment.reconcile":
			found, err = s.PaymentIssued(ctx, v.Person, v.Period, v.ID)
		case "cost.post":
			found, err = s.CostOccupied(ctx, v)
		}
		if err != nil || found {
			return err
		}
	}
	return s.checkExecution(ctx, u, v)
}
func (s *Store) checkBonusExecution(ctx context.Context, u *unit, v p.Settlement) error {
	v.Trials = slices.Clone(v.Trials)
	if err := s.protectEarnings(ctx, u, v.Trials); err != nil {
		return err
	}
	for _, trial := range v.Trials {
		if trial.Status == "CANCELLED" {
			return noEvidence()
		}
	}
	current, err := s.PayableBonusCurrent(ctx, v)
	if err != nil {
		return err
	}
	if !current {
		return conflict("原奖金已变化，请先核对最新工资")
	}
	var prior p.Settlement
	if v.Previous != "" {
		prior, err = s.previousSettlement(ctx, u, v)
		if err != nil {
			return err
		}
	}
	checked := p.Settlement{Person: v.Person, Period: v.Period, Month: v.Month, Trials: v.Trials, Previous: v.Previous, BonusOnly: true}
	saved := u.action
	u.action = "read"
	defer func() { u.action = saved }()
	if err = s.checkBonusSources(ctx, u, v); err != nil {
		return err
	}
	if err = s.checkSeparate(ctx, u, &checked, prior, false, true); err != nil {
		return err
	}
	if checked.Tax.Revision != v.Tax.Revision || checked.Contribution.Revision != v.Contribution.Revision || v.GrossCents != checked.GrossCents || v.NetCents != checked.NetCents || v.GrossDelta != checked.GrossDelta || v.NetDelta != checked.NetDelta || !slices.Equal(v.Earnings, checked.Earnings) || !slices.Equal(v.Net, checked.Net) {
		return noEvidence()
	}
	return s.checkBonusAdoption(ctx, v)
}

func bonusWindow(guard a.Guard) (p.BonusWindow, error) {
	checker, ok := guard.(a.TimedUse)
	if !ok {
		return p.BonusWindow{}, noEvidence()
	}
	at, through, err := checker.ValidateUseWindow()
	return p.BonusWindow{At: at, Through: through}, err
}
