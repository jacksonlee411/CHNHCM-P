//go:build integration

package bootstrap_test

// Only exact-prefix tests call this on their own empty, disposable fixture.
func removeEmptyContributionFixture(f *fixture) {
	f.t.Helper()
	if f.scalar(`SELECT (SELECT count(*) FROM contribution.source_record) +
(SELECT count(*) FROM contribution.source_purpose_use) +
(SELECT count(*) FROM contribution.policy) +
(SELECT count(*) FROM contribution.agency_account) +
(SELECT count(*) FROM contribution.enrollment) +
(SELECT count(*) FROM contribution.proof) +
(SELECT count(*) FROM contribution.command_receipt) +
(SELECT count(*) FROM contribution.regular_assessment) +
(SELECT count(*) FROM contribution.assignment_use) +
(SELECT count(*) FROM contribution.obligation_account) +
(SELECT count(*) FROM contribution.obligation_line) +
(SELECT count(*) FROM contribution.collection) +
(SELECT count(*) FROM contribution.reservation_review) +
(SELECT count(*) FROM contribution.regular_adoption) +
(SELECT count(*) FROM contribution.adoption_line)`) != 0 {
		f.t.Fatal("contribution fixture has original data")
	}
	f.exec(`DROP TABLE contribution.adoption_line,
contribution.regular_adoption,
contribution.reservation_review,
contribution.collection,
contribution.obligation_line,
contribution.obligation_account,
contribution.assignment_use,
contribution.regular_assessment,
contribution.command_receipt,
contribution.proof,
contribution.enrollment,
contribution.agency_account,
contribution.source_purpose_use,
contribution.policy,
contribution.source_record;
 DELETE FROM public.goose_db_version WHERE version_id=135`)
}
