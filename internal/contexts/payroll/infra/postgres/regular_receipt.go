package postgres

import (
	"context"
	"errors"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Use the same subject-scoped fence as both command stores. Never replay
// the command or select a later revision in order to answer a receipt GET.
func (s *Store) RegularReceipt(ctx context.Context, cred f.Credentials, key string) (p.RegularReceipt, error) {
	if !f.ValidID(key) {
		return p.RegularReceipt{}, missing()
	}
	out := p.RegularReceipt{Request: key}
	err := s.within(ctx, cred, "read", func(ctx context.Context, u *unit) error {
		if err := dbtx.Lock(ctx, "payroll/regular/"+s.Instance+"/"+u.subject+"/"+key); err != nil {
			return err
		}
		o := &out.Original
		err := u.tx.QueryRow(ctx, `SELECT kind,action,original_id::text,revision::text FROM payroll.regular_receipt WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3`, s.Instance, u.subject, key).Scan(&o.Kind, &out.Action, &o.ID, &o.Revision)
		if errors.Is(err, pgx.ErrNoRows) {
			return s.settlementReceipt(ctx, u, &out)
		}
		if err != nil {
			return err
		}
		switch o.Kind {
		case "proposal":
			plan, e := s.proposal(ctx, o.ID, o.Revision)
			if e != nil {
				return e
			}
			snap := p.Settlement{Person: plan.Person, Period: plan.Period, Month: plan.Month, Previous: plan.Previous, Trials: plan.Original}
			if e = s.authorizeSettlement(ctx, u, snap, true, true); e != nil {
				return e
			}
			out.Assignment, out.Person, out.Period, out.Month = plan.Assignment, plan.Person, plan.Period, plan.Month
			out.Proposal, out.ProposalRevision = o.ID, o.Revision
		case "openingBalance":
			v, e := s.visibleOpening(ctx, u, o.ID)
			if e != nil {
				return e
			}
			if _, e = s.currentOpeningScope(ctx, u, v.Person, v.Payer, v.Month, out.Action); e != nil {
				return e
			}
			if e = s.openingOriginals(ctx, u, o.ID, out.Action); e != nil {
				return e
			}
			out.Person, out.Payer, out.Month = v.Person, v.Payer, v.Month
		case "balanceDefinition":
			v, e := s.visibleDefinition(ctx, u, o.ID, o.Revision)
			if e != nil {
				return e
			}
			if !v.Capabilities["create"].Allowed {
				return missing()
			}
			if v.Previous != "" {
				prior, e := s.visibleDefinition(ctx, u, o.ID, v.Previous)
				if e != nil {
					return e
				}
				if !prior.Capabilities["create"].Allowed {
					return missing()
				}
			}
		default:
			return missing()
		}
		return nil
	})
	if hidden(err) || errors.Is(err, pgx.ErrNoRows) {
		return p.RegularReceipt{}, missing()
	}
	if err != nil {
		return p.RegularReceipt{}, err
	}
	return out, nil
}

func (s *Store) settlementReceipt(ctx context.Context, u *unit, out *p.RegularReceipt) error {
	var v p.Settlement
	err := u.tx.QueryRow(ctx, `SELECT payroll.settlement_response(instance_id,subject_id,request_id)
 FROM payroll.settlement_receipt WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3 AND slip_response IS NULL`, s.Instance, u.subject, out.Request).Scan(&v)
	if err != nil {
		return err
	}
	out.Original = p.RegularOriginal{Kind: "candidate", ID: v.ID, Revision: v.ID}
	switch v.State {
	case "PENDING":
		out.Action = "prepare"
	case "CANCELLED":
		out.Action = "cancel"
	case "SEALED":
		out.Original.Kind = "result"
		out.Action = "confirm"
		out.Result = v.ID
	default:
		return missing()
	}
	// Reversals have their own action. A receipt read already owns the request
	// fence, so it must not take a settlement writer lock in the opposite order.
	if v.State == "SEALED" && v.GrossDelta < 0 {
		var reversed bool
		if err = u.tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM payroll.regular_reversal WHERE instance_id=$1 AND successor_id=$2 AND original_id=$3)", s.Instance, v.ID, v.Previous).Scan(&reversed); err != nil {
			return err
		}
		if !reversed {
			return missing()
		}
		out.Action = "reverse"
		if err = s.authorizeSettlement(ctx, u, v, false, false); err != nil {
			return err
		}
		if err = s.requireSettlementScope(ctx, u, "reverse", v); err != nil {
			return err
		}
	} else if err = s.authorizeSettlementCommand(ctx, u, v, out.Action); err != nil {
		return err
	}
	found, err := s.regularProjection(ctx, u, &v)
	if err != nil {
		return err
	}
	if !found {
		return missing()
	}
	out.Person, out.Period, out.Month = v.Person, v.Period, v.Month
	out.Proposal, out.ProposalRevision = v.Regular.Proposal, v.Regular.Revision
	plan, err := s.proposal(ctx, out.Proposal, out.ProposalRevision)
	if err != nil {
		return err
	}
	out.Assignment = plan.Assignment
	return nil
}
