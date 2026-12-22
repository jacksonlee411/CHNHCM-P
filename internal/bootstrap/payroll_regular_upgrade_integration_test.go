//go:build integration

package bootstrap_test

// Only used on the empty, disposable exact-prefix fixture.
func removeEmptyIncomeFixture(f *fixture) {
	f.t.Helper()
	if f.scalar(`SELECT (SELECT count(*) FROM payroll.income_proposal) +
(SELECT count(*) FROM payroll.income_trial) +
(SELECT count(*) FROM payroll.income_member) +
(SELECT count(*) FROM payroll.regular_candidate) +
(SELECT count(*) FROM payroll.regular_seal) +
(SELECT count(*) FROM payroll.regular_allocation) +
(SELECT count(*) FROM payroll.personal_cost_entry) +
(SELECT count(*) FROM payroll.regular_reversal) +
(SELECT count(*) FROM payroll.regular_receipt) +
(SELECT count(*) FROM payroll.balance_definition) +
(SELECT count(*) FROM payroll.balance_member) +
(SELECT count(*) FROM payroll.balance_batch) +
(SELECT count(*) FROM payroll.balance_attribution) +
(SELECT count(*) FROM payroll.balance_entry)`) != 0 {
		f.t.Fatal("regular payroll fixture contains originals")
	}
	f.exec(`DROP TABLE payroll.personal_cost_entry,
payroll.balance_entry,
payroll.balance_attribution,
payroll.balance_batch,
payroll.balance_member,
payroll.balance_definition,
payroll.regular_receipt,
payroll.regular_reversal,
payroll.regular_allocation,
payroll.regular_seal,
payroll.regular_candidate,
payroll.income_member,
payroll.income_trial,
payroll.income_proposal;
DELETE FROM public.goose_db_version WHERE version_id=138`)
}
