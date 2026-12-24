package domain

import f "chnhcm.local/chnhcm/internal/foundation"

// Transfer identifies the intended net change per assignment and payer.
// The clearing instruction holds independent line and reference identifiers.
type Transfer struct {
	Assignment, Payer string
	Cents             int64
}

type ClearedLine struct {
	Transfer
	Line, Reference string
}

type Payment struct {
	Person, Period, Result, Request, Event, Revision, PaidOn string
	Complete                                                 bool
	Lines                                                    []ClearedLine
}

type WithholdingRecord struct {
	Person, Authority, Result, Event, Line, Revision, PaymentEvent, PaidOn string
	Gross, Personal, Tax, Net                                              int64
}

type Promise struct {
	Person, Authority, Result, Period, PlannedDate string
	Gross, Personal, Tax, Net                      int64
	Transfers                                      []Transfer
}

// CheckRecognition joins two independently supplied originals to a single
// promised member. A later reversal makes the same check fail on re-read.
func (promise Promise) CheckRecognition(pay Payment, record WithholdingRecord) error {
	if err := promise.CheckRecord(record); err != nil {
		return err
	}
	if pay.Event != record.PaymentEvent {
		return unavailable()
	}
	return promise.CheckPayment(pay)
}

// CheckRecord validates a withholding original independently of the bank.
func (promise Promise) CheckRecord(record WithholdingRecord) error {
	if record.Event == "" || record.Line == "" || record.Revision == "" || record.PaymentEvent == "" ||
		record.Person != promise.Person || promise.Authority != record.Authority || record.Result != promise.Result ||
		record.PaidOn != promise.PlannedDate || promise.Gross != record.Gross || promise.Personal != record.Personal ||
		promise.Tax != record.Tax || promise.Net != record.Net {
		return unavailable()
	}
	return nil
}

// CheckPayment also applies when the withholding record has yet to arrive.
func (promise Promise) CheckPayment(pay Payment) error {
	if promise.Person == "" || promise.Authority == "" || promise.Result == "" || promise.Period == "" ||
		!f.ValidDate(promise.PlannedDate) || !pay.Complete || pay.Event == "" || pay.Request == "" || pay.Revision == "" ||
		pay.Person != promise.Person || pay.Result != promise.Result || pay.Period != promise.Period || pay.PaidOn != promise.PlannedDate {
		return unavailable()
	}
	return promise.CheckTransferLines(pay.Lines)
}

// CheckTransferLines compares a bank statement with the original promise.
// It does not establish that any payment has been observed or cleared.
func (promise Promise) CheckTransferLines(lines []ClearedLine) error {
	if promise.Gross <= 0 || promise.Personal < 0 || promise.Personal > promise.Gross || promise.Tax < 0 || promise.Net <= 0 ||
		promise.Gross-promise.Personal-promise.Tax != promise.Net || len(promise.Transfers) != len(lines) {
		return unavailable()
	}
	type key struct{ assignment, payer string }
	left := map[key]int64{}
	var total int64
	for _, t := range promise.Transfers {
		k := key{t.Assignment, t.Payer}
		if t.Assignment == "" || t.Payer == "" || t.Cents <= 0 || left[k] != 0 || !add(&total, t.Cents) {
			return unavailable()
		}
		left[k] = t.Cents
	}
	if total != promise.Net {
		return unavailable()
	}
	ids, refs := map[string]bool{}, map[string]bool{}
	for _, l := range lines {
		k := key{l.Assignment, l.Payer}
		if l.Line == "" || l.Reference == "" || l.Cents <= 0 || left[k] != l.Cents || ids[l.Line] || refs[l.Reference] {
			return unavailable()
		}
		delete(left, k)
		ids[l.Line] = true
		refs[l.Reference] = true
	}
	return nil
}
