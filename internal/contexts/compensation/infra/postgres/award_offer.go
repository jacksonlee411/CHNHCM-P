package postgres

import (
	"context"
	"errors"

	"chnhcm.local/chnhcm/internal/foundation"

	d "chnhcm.local/chnhcm/internal/contexts/compensation/domain"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	"github.com/jackc/pgx/v5"
)

// acceptedOffer resolves the assignment's founding action. Historical callers
// provide the five keys saved with the award, even after cancellation or rehire.
func (s *Store) acceptedOffer(ctx context.Context, u *unit, person, assignment, day string, saved *c.AwardOfferRef) (*c.AwardOffer, error) {
	hire, err := s.HireOffers.HireOfferForPay(ctx, u.enterprise.ID, u.guard.Principal().ID, person, assignment, day, u.today)
	if err != nil {
		return nil, err
	}
	if hire == nil {
		if saved != nil {
			return nil, d.Conflict()
		}
		return nil, nil
	}
	ref := c.AwardOfferRef{OfferID: hire.OfferID, HandoffVersion: hire.HandoffVersion, HireAction: hire.HireAction, HireRevision: hire.HireRevision}
	if saved != nil {
		ref.AcceptedRevision = saved.AcceptedRevision
		if ref != *saved {
			return nil, d.Conflict()
		}
	}
	accepted, err := s.AcceptedQuotes.AcceptedQuoteForHire(ctx, u.credentials, person, assignment, ref.OfferID, ref.HandoffVersion, ref.HireAction, ref.HireRevision)
	if err != nil {
		return nil, err
	}
	if accepted.OfferID != ref.OfferID || saved != nil && saved.AcceptedRevision != accepted.AcceptedRevision {
		return nil, d.Conflict()
	}
	ref.AcceptedRevision = accepted.AcceptedRevision
	offer := &c.AwardOffer{Source: ref}
	if q := accepted.Quote; q != nil {
		offer.Quote = &c.AwardOfferQuote{Amount: q.Amount, Currency: q.Currency, Frequency: q.Frequency}
	}
	return offer, nil
}

func (s *Store) savedAwardOffer(ctx context.Context, u *unit, id, revision string) (*c.AwardOffer, error) {
	var v c.AwardOffer
	var conf c.AwardOfferConfirmation
	r := &v.Source
	err := u.tx.QueryRow(ctx, `SELECT s.offer_id::text,s.handoff_version::text,s.hire_action::text,s.hire_revision::text,s.accepted_revision::text,
		coalesce(f.revision::text,''),coalesce(f.difference::text,''),coalesce(f.reason,''),
		coalesce(nullif(op.operator_name,''),nullif(op.operator_login,''),op.operator_subject::text,'')
		FROM compensation.award_accepted_offer_source s
		LEFT JOIN compensation.award_offer_confirmation f ON (f.instance_id,f.award_id,f.revision)=(s.instance_id,s.award_id,s.confirmation_revision)
		LEFT JOIN compensation.award_comparison op ON (op.instance_id,op.assignment_id,op.award_id,op.revision)=(f.instance_id,f.assignment_id,f.award_id,f.revision)
		WHERE s.instance_id=$1 AND s.award_id=$2 AND s.revision=$3`, s.Instance, id, revision).
		Scan(&r.OfferID, &r.HandoffVersion, &r.HireAction, &r.HireRevision, &r.AcceptedRevision, &conf.Revision, &conf.Difference, &conf.Reason, &conf.Operator)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if conf.Revision != "" {
		v.Confirmation = &conf
	}
	return &v, nil
}

// Legacy free text is checked against its assignment's offer only to decide
// disclosure. It is never turned into a retroactive adoption or a quotation.
func (s *Store) projectAwardOffer(ctx context.Context, u *unit, person string, award *c.PayAward) (textVisible bool, err error) {
	saved, err := s.savedAwardOffer(ctx, u, award.ID, award.Revision)
	if err != nil {
		return false, err
	}
	var expected *c.AwardOfferRef
	if saved != nil {
		expected = &saved.Source
	}
	source, err := s.acceptedOffer(ctx, u, person, award.Assignment, award.Day, expected)
	if err != nil {
		f, ok := fault(err)
		if !ok || (f.Status != 403 && f.Status != 404 && f.Status != 409 && f.Status != 422) {
			return false, err
		}
		award.Reason, award.Note = "", ""
		if f.Status == 409 || f.Status == 422 {
			award.OfferSourceIssue = "录用来源暂时无法核实"
		}
		return false, nil
	}
	if saved != nil {
		source.Confirmation = saved.Confirmation
		award.Offer = source
	}
	return true, nil
}

func (s *Store) PreviewAwardOffer(ctx context.Context, cred foundation.Credentials, assignment string, in c.ConfirmAward) (out c.AwardOfferComparison, err error) {
	if !foundation.ValidID(assignment) || in.ExpectedOffer == nil || (in.Action != "FIRST" && in.Action != "CORRECT") {
		return out, d.Invalid("expectedOffer", "请选择待核定的录用来源")
	}
	if _, err = validateAward(assignment, &in); err != nil {
		return out, err
	}
	err = s.readSalary(ctx, cred, func(ctx context.Context, u *unit) error {
		out = c.AwardOfferComparison{}
		return s.writeAward(ctx, u, assignment, "", nil, in, nil, &out)
	})
	if err != nil {
		return c.AwardOfferComparison{}, err
	}
	return
}

// offerForDecision selects the existing decision, if any. Only a first award
// or a change in the actual amount or measure creates a new comparison.
func (s *Store) offerForDecision(ctx context.Context, u *unit, person string, r, old awardRow, in c.ConfirmAward) (*c.AwardOffer, bool, error) {
	var source *c.AwardOffer
	var err error
	if in.Action == "CORRECT" || in.Action == "WITHDRAW" {
		source, err = s.savedAwardOffer(ctx, u, old.ID, old.Revision)
		if err != nil {
			return nil, false, err
		}
	}
	reprice := source != nil && in.Action == "CORRECT" && (r.Amount != old.Amount || r.adoption.measure() != old.adoption.measure())
	fresh := in.Action == "FIRST" || reprice
	if !fresh && in.ExpectedOffer == nil {
		return source, false, nil
	}
	if !fresh && (source == nil || in.Action != "CORRECT") {
		return nil, false, d.Conflict()
	}
	var saved *c.AwardOfferRef
	if source != nil {
		saved = &source.Source
	}
	current, err := s.acceptedOffer(ctx, u, person, r.Assignment, r.Day, saved)
	if err != nil {
		return nil, false, err
	}
	if current == nil {
		if in.ExpectedOffer != nil {
			return nil, false, d.Conflict()
		}
		return nil, false, nil
	}
	if in.ExpectedOffer == nil || *in.ExpectedOffer != current.Source {
		return nil, false, d.Conflict()
	}
	if !fresh {
		current.Confirmation = source.Confirmation
	}
	return current, fresh, nil
}

func (s *Store) awardOfferDecision(ctx context.Context, u *unit, person string, r, old awardRow, in c.ConfirmAward, preview *c.AwardOfferComparison) (*c.AwardOffer, error) {
	source, fresh, err := s.offerForDecision(ctx, u, person, r, old, in)
	if err != nil {
		return nil, err
	}
	comparison := c.AwardOfferComparison{Amount: r.Amount, PayMeasure: r.adoption.measure()}
	if source != nil && source.Quote != nil {
		q := source.Quote
		gap, different, err := d.OfferDifference(r.Amount, r.adoption.Currency, r.adoption.Frequency, q.Amount, q.Currency, q.Frequency)
		if err != nil {
			return nil, err
		}
		comparison.Difference, comparison.RequiresConfirmation = gap, fresh && different
	}
	if preview != nil {
		*preview = comparison
		return source, nil
	}
	if comparison.RequiresConfirmation {
		if in.DifferenceReason == "" {
			return nil, d.Invalid("differenceReason", "请说明本次核定与接受报价的差异")
		}
		source.Confirmation = &c.AwardOfferConfirmation{Revision: r.Revision, Difference: comparison.Difference, Reason: in.DifferenceReason}
	} else if in.DifferenceReason != "" {
		return nil, d.Invalid("differenceReason", "本次核定无需另作差异确认")
	}
	return source, nil
}

func (s *Store) recordAwardOffer(ctx context.Context, u *unit, r awardRow, source *c.AwardOffer) error {
	if source == nil {
		return nil
	}
	var confirmation string
	if source.Confirmation != nil {
		confirmation = source.Confirmation.Revision
	}
	var err error
	if confirmation == r.Revision {
		_, err = u.tx.Exec(ctx, `INSERT INTO compensation.award_offer_confirmation
			(instance_id,assignment_id,award_id,revision,difference,reason) VALUES ($1,$2,$3,$4,$5,$6)`,
			s.Instance, r.Assignment, r.ID, r.Revision, optional(source.Confirmation.Difference), source.Confirmation.Reason)
		if err != nil {
			return err
		}
	}
	ref := source.Source
	_, err = u.tx.Exec(ctx, `INSERT INTO compensation.award_accepted_offer_source
		(instance_id,assignment_id,award_id,revision,offer_id,handoff_version,hire_action,hire_revision,accepted_revision,confirmation_revision)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, s.Instance, r.Assignment, r.ID, r.Revision,
		ref.OfferID, ref.HandoffVersion, ref.HireAction, ref.HireRevision, ref.AcceptedRevision, optional(confirmation))
	return err
}
