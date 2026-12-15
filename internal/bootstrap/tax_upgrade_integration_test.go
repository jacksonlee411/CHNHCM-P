//go:build integration

package bootstrap_test

// Called only on the initially empty disposable exact-prefix fixture.
func removeEmptyTaxLedgerFixture(h *fixture) {
	h.t.Helper()
	if h.scalar(`SELECT (SELECT count(*) FROM tax.withholding_scope) +
(SELECT count(*) FROM tax.source_purpose_use) +
(SELECT count(*) FROM tax.source_record) +
(SELECT count(*) FROM tax.withholding_registration) +
(SELECT count(*) FROM tax.tax_identity) +
(SELECT count(*) FROM tax.tax_policy) +
(SELECT count(*) FROM tax.rate_bracket) +
(SELECT count(*) FROM tax.deduction_evidence) +
(SELECT count(*) FROM tax.deduction) +
(SELECT count(*) FROM tax.ledger) +
(SELECT count(*) FROM tax.opening) +
(SELECT count(*) FROM tax.opening_month) +
(SELECT count(*) FROM tax.regular_assessment) +
(SELECT count(*) FROM tax.income_line) +
(SELECT count(*) FROM tax.applied_proof) +
(SELECT count(*) FROM tax.promise) +
(SELECT count(*) FROM tax.promise_payee) +
(SELECT count(*) FROM tax.income_evidence) +
(SELECT count(*) FROM tax.ledger_entry) +
(SELECT count(*) FROM tax.payment_use) +
(SELECT count(*) FROM tax.promise_release) +
(SELECT count(*) FROM tax.command_receipt) +
(SELECT count(*) FROM tax.deduction_basis) +
(SELECT count(*) FROM tax.deduction_use) +
(SELECT count(*) FROM tax.source_assignment_use) +
(SELECT count(*) FROM tax.assignment_use)`) != 0 {
		h.t.Fatal("tax ledger fixture has original data")
	}
	h.exec(`DROP TABLE tax.source_assignment_use,
tax.assignment_use,
tax.deduction_basis,
tax.deduction_use,
tax.command_receipt,
tax.promise_release,
tax.payment_use,
tax.ledger_entry,
tax.income_evidence,
tax.promise_payee,
tax.promise,
tax.applied_proof,
tax.income_line,
tax.regular_assessment,
tax.opening_month,
tax.opening,
tax.ledger,
tax.deduction_evidence,
tax.deduction,
tax.rate_bracket,
tax.tax_policy,
tax.tax_identity,
tax.withholding_registration,
tax.source_purpose_use,
tax.source_record,
tax.withholding_scope;
 DELETE FROM public.goose_db_version WHERE version_id=137`)
}
