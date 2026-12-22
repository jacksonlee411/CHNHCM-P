//go:build integration

package postgres

import (
	"context"

	d "chnhcm.local/chnhcm/internal/contexts/tax/domain"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

// IndependentIncome is a fixture for the withholding source. The test
// administrator supplies the original values independently from payroll.
type IndependentIncome = d.WithholdingRecord

func (s *RegularStore) ImportIndependentIncome(ctx context.Context, in IndependentIncome) error {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return err
	}
	if !f.ValidID(in.Person) || !f.ValidID(in.Authority) || !f.ValidID(in.Result) || in.Event == "" || in.Line == "" || in.Revision == "" || in.PaymentEvent == "" || !f.ValidDate(in.PaidOn) {
		return pending()
	}
	if err = dbtx.Lock(ctx, "tax/original/"+s.Instance+"/"+in.Result); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO tax.income_evidence(instance_id,event_id,line_id,revision,person_id,authority_id,result_id,payment_event,paid_on,gross,personal,withheld,net)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) ON CONFLICT DO NOTHING`, s.Instance, in.Event, in.Line, in.Revision, in.Person, in.Authority, in.Result, in.PaymentEvent, in.PaidOn, in.Gross, in.Personal, in.Tax, in.Net)
	if err != nil {
		return err
	}
	var ok bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM tax.income_evidence WHERE instance_id=$1 AND event_id=$2 AND line_id=$3 AND revision=$4 AND person_id=$5 AND authority_id=$6 AND result_id=$7 AND payment_event=$8 AND paid_on=$9 AND gross=$10 AND personal=$11 AND withheld=$12 AND net=$13)`, s.Instance, in.Event, in.Line, in.Revision, in.Person, in.Authority, in.Result, in.PaymentEvent, in.PaidOn, in.Gross, in.Personal, in.Tax, in.Net).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return pending()
	}
	return nil
}
