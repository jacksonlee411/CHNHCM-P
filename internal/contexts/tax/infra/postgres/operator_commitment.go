package postgres

import (
	"context"
	"errors"

	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type previewPayee struct {
	id, post, payer string
	amount          int64
}

// Resolve a recognition by its own immutable key. The right to browse the
// withholding record never implies the right to follow a bank reference.
func (op *Operator) CommitmentAt(ctx context.Context, id string, recognition bool, canLink func(context.Context, string) (bool, error)) (p.CommitmentView, error) {
	var out p.CommitmentView
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return out, err
	}
	missing := f.Fail(404, "STATUTORY_ORIGINAL", "所选税费原件不可用")
	if !f.ValidID(id) {
		return out, missing
	}
	if recognition {
		err = tx.QueryRow(ctx, "SELECT commitment_id::text FROM tax.ledger_entry WHERE instance_id=$1 AND id=$2", op.Instance, id).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return out, missing
		}
		if err != nil {
			return out, err
		}
	}
	v, err := op.OriginalCommitment(ctx, id)
	if decisionOf(err) == noBasis {
		return out, missing
	}
	if err == nil {
		err = op.allowAssessment(ctx, v.Revision, "")
	}
	if unavailable(err) {
		return out, missing
	}
	if err != nil {
		return out, err
	}
	link := false
	if canLink != nil {
		link, err = canLink(ctx, v.Result)
		if err != nil {
			return out, VerificationFailure(err)
		}
	}
	l, a, err := op.forResult(ctx, v.Result)
	if err != nil {
		return out, err
	}
	v, err = op.OriginalCommitment(ctx, id)
	if err != nil {
		return out, err
	}
	out.Commitment = v
	out.Capabilities = map[string]p.Capability{"recognize": {}}
	preview := &out.Preview
	preview.Member, preview.Status, preview.IncomeDate = v.Member, v.Status, v.IncomeDate
	err = tx.QueryRow(ctx, "SELECT current_gross,current_personal,current_tax,current_net FROM tax.regular_assessment WHERE instance_id=$1 AND revision=$2", op.Instance, v.Revision).Scan(&preview.Gross, &preview.Personal, &preview.Tax, &preview.Net)
	if err != nil {
		return p.CommitmentView{}, err
	}
	rows, err := tx.Query(ctx, "SELECT line_id::text,assignment_id::text,payer_id::text,cents FROM tax.promise_payee WHERE instance_id=$1 AND commitment_id=$2 ORDER BY line_id", op.Instance, id)
	if err != nil {
		return p.CommitmentView{}, err
	}
	payees, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (previewPayee, error) {
		var v previewPayee
		e := row.Scan(&v.id, &v.post, &v.payer, &v.amount)
		return v, e
	})
	if err != nil {
		return p.CommitmentView{}, err
	}
	if len(payees) == 0 {
		return p.CommitmentView{}, pending()
	}
	for _, line := range payees {
		preview.Lines = append(preview.Lines, p.RecognitionLine{ID: line.id, Amount: line.amount, Status: "pending"})
	}
	setStatus := func(status string) {
		preview.Status = status
		for i := range preview.Lines {
			preview.Lines[i].Status = status
		}
	}
	if v.Status == "released" {
		setStatus("released")
		return out, nil
	}
	transfers := make([]p.NetTransfer, len(payees))
	for i, v := range payees {
		transfers[i] = p.NetTransfer{Assignment: v.post, Payer: v.payer, Cents: v.amount}
	}
	if err = checkTransfers(transfers, preview.Net); err != nil {
		return p.CommitmentView{}, err
	}
	if a.commitment != id || recognition && v.Recognition == "" {
		return p.CommitmentView{}, pending()
	}
	check := paymentCheck{commitment: id}
	if state := op.adoptionState(ctx, l, a, &check); state != nil {
		if !isAdoptionChange(state) {
			return p.CommitmentView{}, state
		}
		setStatus("invalid")
		return out, nil
	}
	pay := check.payment
	if !pay.Complete {
		if v.Status != "pending" {
			return p.CommitmentView{}, pending()
		}
		return out, nil
	}
	if link {
		preview.Event, preview.Request = pay.Event, pay.Request
	}
	preview.IncomeDate = pay.PaidOn
	for i, v := range payees {
		for _, line := range pay.Lines {
			if v.post == line.Assignment && v.payer == line.Payer && v.amount == line.Cents {
				preview.Lines[i].Status = "matched"
				if link {
					preview.Lines[i].PaymentLine = line.Line
				}
			}
		}
		if preview.Lines[i].Status != "matched" {
			return p.CommitmentView{}, pending()
		}
	}
	if v.Status == "pending" {
		preview.Status = "ready"
		err = op.allowAssessment(ctx, v.Revision, "tax.recognize")
		if err != nil {
			if decisionOf(err) != deniedAccess {
				return p.CommitmentView{}, err
			}
			// An action denial must not revive a person who left the
			// retention window while this preview was being checked.
			if e := op.allowAssessment(ctx, v.Revision, ""); e != nil {
				if unavailable(e) {
					return p.CommitmentView{}, missing
				}
				return p.CommitmentView{}, e
			}
		}
		out.Capabilities["recognize"] = p.Capability{Allowed: err == nil}
	}
	return out, nil
}
