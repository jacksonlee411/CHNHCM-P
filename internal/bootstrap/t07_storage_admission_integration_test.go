//go:build integration

package bootstrap_test

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Only the two legacy upgrade tests capture the real empty public 00057 schema.
func restoreGrantPredecessor(f *fixture) {
	if f.scalar("SELECT count(*) FROM pg_class WHERE oid=to_regclass('access.bound_permission')") == 0 {
		return
	}
	removeEmptyRegularPayrollFixture(f)
	// T07 reconstructs the prefix twice. On the second pass 00133 has
	// copied the fixture policy. Only that reproducible legacy copy may
	// be removed, never a policy command or a direct-hire original.
	if f.scalar(`SELECT (SELECT count(*) FROM access.direct_hire_scope)
		+ (SELECT count(*) FROM access.person_policy_revision r
		   WHERE r.operation <> 'legacy' OR r.previous_version IS NOT NULL OR r.instance_id <> $1
		      OR r.version <> 'local-retention-1' OR NOT EXISTS (
		        SELECT FROM access.person_policy p WHERE p.instance_id = r.instance_id AND p.version = r.version
		          AND (p.valid_until,p.ordinary_days,p.evidence_days,p.allow_permanent_decision,
		               p.material_days,p.material_evidence_days,p.contact_days,p.contact_evidence_days)
		            = (r.valid_until,r.ordinary_days,r.evidence_days,r.allow_permanent_decision,
		               r.material_days,r.material_evidence_days,r.contact_days,r.contact_evidence_days)))`, f.instance) != 0 {
		f.t.Fatal("predecessor fixture would remove first-business originals")
	}
	if f.scalar("SELECT count(*) FROM pg_namespace WHERE nspname='benefits'") != 0 {
		if f.scalar(`SELECT (SELECT count(*) FROM benefits.plan_option)
			+ (SELECT count(*) FROM benefits.enrollment)
			+ (SELECT count(*) FROM benefits.enrollment_revision)
			+ (SELECT count(*) FROM benefits.cost)
			+ (SELECT count(*) FROM benefits.cost_revision)
			+ (SELECT count(*) FROM benefits.command_receipt)
			+ (SELECT count(*) FROM benefits.closed_request)
			+ (SELECT count(*) FROM benefits.people_query)`) != 0 {
			f.t.Fatal("predecessor fixture would remove benefit originals")
		}
		f.exec(`DROP TABLE benefits.closed_request, benefits.people_query,
			benefits.command_receipt, benefits.cost_revision, benefits.cost,
			benefits.enrollment_revision, benefits.enrollment, benefits.plan_option;
			DROP FUNCTION benefits.immutable_source();
			DROP SCHEMA benefits;`)
	}
	if f.scalar("SELECT count(*) FROM pg_namespace WHERE nspname='analytics'") != 0 {
		if f.scalar(`SELECT (SELECT count(*) FROM analytics.hr_report)
			+ (SELECT count(*) FROM analytics.hr_report_member)
			+ (SELECT count(*) FROM analytics.hr_report_scope)
			+ (SELECT count(*) FROM analytics.hr_report_receipt)
			+ (SELECT count(*) FROM analytics.hr_report_export)
			+ (SELECT count(*) FROM analytics.hr_report_request_outcome)`) != 0 {
			f.t.Fatal("predecessor fixture would remove report originals")
		}
		f.exec(`DROP TABLE analytics.hr_report_request_outcome, analytics.hr_report_member,
			analytics.hr_report_scope, analytics.hr_report_receipt, analytics.hr_report_export, analytics.hr_report;
			DROP FUNCTION analytics.protect_report_original();
			DROP SCHEMA analytics;`)
	}
	// Restore the original 00057 tables in this test-owned database, removing
	// later foreign keys before the prior grants are loaded.
	f.exec(`DROP FUNCTION organization.department_management_bu_at(uuid,uuid,date,uuid);
 DROP TABLE organization.department_management_period,organization.department_management_policy,organization.department_management_cutover;
 DROP TABLE organization.hr_management_request_closure,organization.hr_management_member,
    organization.hr_management_head,organization.hr_management_publication,organization.hr_management_revision,organization.hr_management_item;
 DROP FUNCTION organization.seal_hr_management_member();
 DROP VIEW IF EXISTS access.fixture_person_grant,access.fixture_employment_grant,access.fixture_base_pay_grant;
 DROP FUNCTION IF EXISTS access.read_subject_grants(uuid,uuid);
 DROP VIEW access.query_permission;
 CREATE TEMP TABLE original_bound_permission ON COMMIT DROP AS TABLE access.bound_permission;
 DROP VIEW IF EXISTS access.subject_grant;
 DROP VIEW access.bound_permission,access.grant_configuration_period,access.role_binding_period,access.role_period;
 -- Only this fixture reconstructs the pre-00058 database. Remove the new
 -- selection ownership links before removing the historical grant parents.
 DROP TABLE IF EXISTS access.hr_service_selection,access.authorization_selection,
    access.salary_selection,
    access.salary_scope_department,
    access.salary_scope_grade,
    access.salary_scope_plan,
    access.attribution_selection,
    access.attribution_group,
    access.assignment_input CASCADE;
 DO $$ DECLARE proc regprocedure;
 BEGIN
   FOR proc IN SELECT oid::regprocedure FROM pg_proc WHERE pronamespace='access'::regnamespace AND proname=ANY(ARRAY[
     'check_hr_service_selection','hr_service_selection_value','original_pre_hr_service_command',
     'freeze_scope_original','salary_scope_department_value','salary_scope_department_store','salary_scope_grade_value',
     'salary_scope_grade_store','salary_scope_plan_value','salary_scope_plan_store','salary_selection_value',
     'salary_selection_store','salary_selection_complete','capture_salary','attribution_group_value',
     'attribution_group_store','attribution_selection_value','attribution_selection_store','attribution_selection_complete',
     'capture_attribution','assignment_input_value','assignment_input_store','command_fields',
     'capture_assignment_input','original_command','allowed_query_selection','check_query_selection_members','check_input_selection_owners']) LOOP
     EXECUTE format('DROP FUNCTION %s CASCADE',proc);
   END LOOP;
 END $$;
 DROP TABLE access.role_cutover,access.role_record_history,access.role_record,access.role_identity;
 DROP TRIGGER check_query_binding ON access.grant_revision;
 DROP FUNCTION access.check_query_binding(),access.import_query_grant(uuid,uuid,uuid,text,text,text[],uuid[],uuid,uuid,uuid,uuid,boolean,uuid,uuid,timestamptz);
 DROP TABLE access.query_target;
 ALTER TABLE access.person_grant DROP CONSTRAINT directory_grants_moved;
 ALTER TABLE access.employment_grant DROP CONSTRAINT employment_query_grants_moved;
 ALTER TABLE access.security_event DROP CONSTRAINT security_event_kind,
 DROP COLUMN session_ref, DROP COLUMN export_object_type, DROP COLUMN export_fields, DROP COLUMN export_rows,
 ADD CONSTRAINT security_event_event_kind_check CHECK(event_kind IN ('authentication','security_change'));
 DROP TABLE IF EXISTS access.management_mandate,access.management_publication,access.management_receipt,access.management_root;
 DROP FUNCTION IF EXISTS access.protect_management_mandate();
 DROP FUNCTION IF EXISTS access.check_population_mandate();
 DROP FUNCTION IF EXISTS access.valid_pre_group_settlement_permission(uuid,text,uuid,text,text[],text[]);
 DROP FUNCTION IF EXISTS access.valid_pre_population_permission(uuid,text,uuid,text,text[],text[]);
 ALTER TABLE access.principal DROP COLUMN IF EXISTS management_owner;
 DROP TABLE IF EXISTS personnel.history_query_version,personnel.history_query_version_set,personnel.history_query_source;
 DROP FUNCTION IF EXISTS personnel.history_selection(personnel.history_query);
 DROP TABLE IF EXISTS recruiting.offer_query,personnel.history_query;
 DROP SCHEMA IF EXISTS configuration CASCADE;
 DROP SCHEMA IF EXISTS worktime,tax,contribution,payment,cost CASCADE;
 DROP SCHEMA IF EXISTS payroll CASCADE;
 DROP SCHEMA IF EXISTS compensation CASCADE;
 DROP TABLE IF EXISTS access.base_pay_grant;
 ALTER TABLE personnel.profile_item_payload DROP COLUMN address_type_id, DROP COLUMN address_type_revision, DROP COLUMN address_type_day;
 DROP TABLE IF EXISTS personnel.address_type_stop_deletion;
 DROP TABLE personnel.address_type_revision,personnel.address_type,personnel.address_type_not_applied;
 DROP FUNCTION personnel.initialize_address_types(uuid),personnel.reject_address_type_revision_change();
 ALTER TABLE access.person_grant DROP CONSTRAINT person_address_type_grant_scope;
 DROP VIEW IF EXISTS access.subject_grant;
 CREATE TABLE access.subject_grant (LIKE fixture.prefix_grant INCLUDING ALL);
 INSERT INTO access.subject_grant SELECT instance_id,grant_id,principal_id,scope_kind,scope_id,action,read_fields,write_fields FROM original_bound_permission WHERE purpose NOT IN ('directory','employment','basepay','hrservicecatalog') AND action NOT LIKE 'graderate.%' AND action NOT LIKE 'compplan.%' AND action NOT IN ('country.record.delete','geoarea.record.delete') AND action NOT IN ('worktime.attendance','worktime.absence','tax.assess','contribution.assess','payment.reconcile','cost.post') AND action NOT LIKE 'payroll.%' AND action NOT LIKE 'raise.%' AND action NOT LIKE 'bonus.%' AND action NOT LIKE 'awarddelivery.%';
 DROP TABLE access.direct_hire_scope,access.person_policy_revision;
 DROP TABLE access.grant_assignment,access.grant_revision,access.policy_version;
 DROP FUNCTION access.valid_pre_first_business_permission(uuid,text,uuid,text,text[],text[]);
 DROP FUNCTION access.check_binding(),access.protect_assignment_terms(),access.protect_policy_version(),access.valid_permission(uuid,text,uuid,text,text[],text[]);
 DROP FUNCTION IF EXISTS access.check_attribution_binding(),access.valid_attribution(jsonb),access.valid_pre_attribution_permission(uuid,text,uuid,text,text[],text[]);
 DROP FUNCTION IF EXISTS access.valid_pre_pay_source_permission(uuid,text,uuid,text,text[],text[]);
 DROP FUNCTION IF EXISTS access.valid_pre_benefit_employer_amount_permission(uuid,text,uuid,text,text[],text[]);
 DROP FUNCTION IF EXISTS access.valid_pre_benefit_enrollment_permission(uuid,text,uuid,text,text[],text[]);
 DROP FUNCTION IF EXISTS access.valid_pre_payroll_input_permission(uuid,text,uuid,text,text[],text[]);
 DROP FUNCTION IF EXISTS access.valid_pre_hr_service_permission(uuid,text,uuid,text,text[],text[]);
 DROP FUNCTION IF EXISTS access.valid_pre_raise_permission(uuid,text,uuid,text,text[],text[]);
 DROP FUNCTION IF EXISTS access.valid_pre_bonus_permission(uuid,text,uuid,text,text[],text[]);
 DROP FUNCTION IF EXISTS access.valid_pre_pay_scope_permission(uuid,text,uuid,text,text[],text[]);
 DROP FUNCTION IF EXISTS access.valid_pre_settlement_permission(uuid,text,uuid,text,text[],text[]);
 DROP FUNCTION IF EXISTS access.valid_pre_pay_group_permission(uuid,text,uuid,text,text[],text[]);
 DROP FUNCTION IF EXISTS access.valid_pre_catalog_deletion_permission(uuid,text,uuid,text,text[],text[]);
 DROP FUNCTION IF EXISTS access.valid_object_permission(uuid,text,uuid,text,text[],text[]);
 DROP FUNCTION IF EXISTS access.valid_pre_trial_permission(uuid,text,uuid,text,text[],text[]);
 DROP FUNCTION IF EXISTS access.valid_pre_plan_permission(uuid,text,uuid,text,text[],text[]);
 DROP FUNCTION IF EXISTS access.valid_pre_compensation_permission(uuid,text,uuid,text,text[],text[]);
 DELETE FROM public.goose_db_version WHERE version_id >= 58`)
}

func TestCompensationUpgradeFromReleasedLedgers(t *testing.T) {
	runReleasedLedgers(t, false)
}

func TestCompensationUpgradeFromReleasedLedgersSecondHalf(t *testing.T) {
	runReleasedLedgers(t, true)
}

// The first group owns the prerequisite rejection and the first 50 regular
// upgrades. Each group has its own cluster and every subtest a separate DB.
func runReleasedLedgers(t *testing.T, second bool) {
	t.Helper()
	cluster := newStaffingMigrationPool(t)
	clusterContext := t.Context()
	// Each old ledger starts in an empty database. Only the PostgreSQL server
	// is shared across cases, so every case installs and upgrades its own files.
	newLedgerPool := func(t *testing.T) *pgxpool.Pool {
		t.Helper()
		name := "ledger_" + strings.ReplaceAll(foundation.NewID(), "-", "")
		_, err := cluster.Exec(t.Context(), "CREATE DATABASE "+name)
		must(t, err)
		t.Cleanup(func() {
			_, err := cluster.Exec(clusterContext, "DROP DATABASE "+name)
			must(t, err)
		})
		config := cluster.Config()
		config.ConnConfig.Database = name
		pool, err := pgxpool.NewWithConfig(t.Context(), config)
		must(t, err)
		t.Cleanup(pool.Close)
		return pool
	}
	const prerequisite = "assignment_policy_requires_88"
	if !second {
		t.Run(prerequisite, func(t *testing.T) {
			pool := newLedgerPool(t)
			prior := hireMigrationSet(t, func(version string) bool {
				return version <= "00087" || version == "00093"
			})
			must(t, bootstrap.Migrate(t.Context(), pool, prior))
			if err := bootstrap.Migrate(t.Context(), pool, migrations.Files); err == nil || !strings.Contains(err.Error(), "refusing to migrate") {
				t.Fatalf("upgrading 00093 without its 00088 prerequisite: %v", err)
			}
			checkAppliedMigrations(t, pool, prior)
		})
	}
	cases := []struct {
		name, prefix string
		extra        []string
	}{
		{"hr_catalog_116", "00114", []string{"00116"}},
		{"hr_service_118", "00114", []string{"00118"}},
		{"released_offer_114", "00114", nil},
		{"released_offer_113", "00113", nil},
		{"released_offer_112", "00112", nil},
		{"assignment_policy_on_worktime", "00089", []string{"00093"}},
		{"purpose_on_worktime", "00089", []string{"00094"}},
		{"standalone_policy_columns", "00088", []string{"00093"}},
		{"worktime_publication_release", "00089", nil},
		{"standalone_purpose_columns", "00088", []string{"00094"}},
		{"published_time_89", "00089", nil},
		{"assignment_policy_without_time", "00088", []string{"00093"}},
		{"released_assignment_policy", "00089", []string{"00093"}},
		{"personnel_employment_without_policy", "00089", []string{"00095", "00100", "00104"}},
		{"profile_without_time", "00088", []string{"00095"}},
		{"recruiting_without_profile", "00089", []string{"00100"}},
		{"employment_without_recruiting", "00089", []string{"00095", "00104"}},
		{"legal_purpose_and_policy_release", "00089", []string{"00093", "00094"}},
		{"personnel_employment_before_legal_purpose", "00089", []string{"00093", "00095", "00100", "00104"}},
		{"worktime_policy_and_purpose", "00089", []string{"00093", "00094"}},
		{"classification_before_policy", "00089", []string{"00094", "00099"}},
		{"combined_worktime_and_purpose", "00089", []string{"00094"}},
		{"standalone_classification_with_purpose", "00088", []string{"00094", "00099"}},
		{"raise_relations_before_worktime", "00088", []string{"00090"}},
		{"raise_relations_with_worktime", "00090", nil},
		{"raise_with_assignment_policy", "00090", []string{"00093"}},
		{"assignment_policy_and_purpose_on_worktime", "00089", []string{"00093", "00094"}},
		{"raise_with_purpose_and_classification", "00090", []string{"00094", "00099"}},
		{"raise_with_position_sources", "00090", []string{"00093", "00098", "00105"}},
		{"raise_and_job_position_before_payroll_originals", "00090", []string{"00093", "00094", "00098", "00099", "00105", "00110"}},
		{"released_payroll_access_originals_before_raise", "00089", []string{"00092", "00093", "00094", "00098", "00099", "00101", "00105", "00106", "00107", "00108", "00109", "00110", "00111"}},
		{"job_originals_with_raise_and_classification", "00090", []string{"00093", "00094", "00098", "00099", "00105"}},
		{"classification_on_complete_base_without_purpose", "00088", []string{"00099"}},
		{"released_job_position_before_personnel", "00089", []string{"00093", "00094", "00098", "00099", "00105", "00110"}},
		{"released_personnel_before_job_position", "00089", []string{"00093", "00094", "00095", "00099", "00100", "00104"}},
		{"released_classification_before_personnel", "00089", []string{"00093", "00094", "00099"}},
		{"released_personnel_before_classification", "00089", []string{"00093", "00094", "00095", "00100", "00104"}},
		{"released_employment_payroll_before_raise", "00089", []string{"00092", "00093", "00094", "00095", "00098", "00099", "00100", "00101", "00104", "00105", "00106", "00107", "00108", "00109", "00110", "00111"}},
		{"released_quota_before_raise", "00089", []string{"00091", "00092", "00093", "00094", "00095", "00098", "00099", "00100", "00101", "00104", "00105", "00106", "00107", "00108", "00109", "00110", "00111"}},
		{"released_raise_before_quota", "00090", []string{"00092", "00093", "00094", "00095", "00098", "00099", "00100", "00101", "00104", "00105", "00106", "00107", "00108", "00109", "00110", "00111"}},
		{"released_grade_before_raise", "00089", []string{"00091", "00092", "00093", "00094", "00095", "00097", "00098", "00099", "00100", "00101", "00104", "00105", "00106", "00107", "00108", "00109", "00110", "00111"}},
		{"released_raise_quota_before_grade", "00095", []string{"00098", "00099", "00100", "00101", "00104", "00105", "00106", "00107", "00108", "00109", "00110", "00111"}},
		{"released_grade_raise_before_pay_relations", "00095", []string{"00097", "00098", "00099", "00100", "00101", "00104", "00105", "00106", "00107", "00108", "00109", "00110", "00111"}},
		{"released_pay_relations_before_grade", "00096", []string{"00098", "00099", "00100", "00101", "00102", "00103", "00104", "00105", "00106", "00107", "00108", "00109", "00110", "00111"}},
		{"raise_payroll_before_employment_sources", "00090", []string{"00092", "00093", "00094", "00098", "00099", "00101", "00105", "00106", "00107", "00108", "00109", "00110", "00111"}},
		{"main_before_document_columns", "00086", []string{"00088"}},
		{"personnel_document_release", "00079", []string{"00081", "00083", "00084", "00085", "00087"}},
		{"merged_before_mandate_revocation", "00086", nil},
		{"department_grants_release", "00080", []string{"00082", "00086"}},
		{"before_population_reads", "00080", []string{"00082"}},
		{"before_trial_save_order", "00080", nil},
		{"last_pre_attribution_release", "00079", nil},
		{"main_before_department_grants", "00079", []string{"00081", "00083", "00084", "00085"}},
		{"offer_query_release", "00079", []string{"00081"}},
		{"offer_query_with_worksheet", "00079", []string{"00081", "00083"}},
		{"offer_query_with_closure", "00079", []string{"00081", "00084"}},
		{"offer_query_with_worksheet_and_closure", "00079", []string{"00081", "00083", "00084"}},
		{"offer_query_with_allocation", "00079", []string{"00081", "00083", "00085"}},
		{"raise_and_close_before_offer_query", "00079", []string{"00083", "00084", "00085"}},
		{"raise_worksheet_release", "00079", []string{"00083"}},
		{"bonus_revisions_release", "00079", nil},
		{"bonus_close_release", "00079", []string{"00084"}},
		{"raise_allocation_release", "00079", []string{"00083", "00085"}},
		{"worksheet_with_closure", "00079", []string{"00083", "00084"}},
		{"annual_bonus_release", "00078", nil},
		{"main_before_bonus", "00077", nil},
		{"pay_scope_release", "00072", []string{"00076"}},
		{"pay_scope_after_member_calendar", "00073", []string{"00076"}},
		{"pay_scope_after_recommendations", "00074", []string{"00076"}},
		{"main_77_before_pay_scope", "00075", []string{"00077"}},
		{"product_225_release", "00074", nil},
		{"settlement_release", "00075", nil},
		{"settlement_before_role_dates", "00071", []string{"00073", "00074", "00075"}},
		{"reconciliation_before_role_dates", "00071", []string{"00073", "00074", "00075", "00077"}},
		{"member_calendar_release", "00071", []string{"00073"}},
		{"recommendation_release_before_role_dates", "00071", []string{"00073", "00074"}},
		{"role_dates_release", "00072", nil},
		{"role_dates_and_member_calendar", "00073", nil},
		{"single_calendar_release", "00071", nil},
		{"address_types_release", "00058", []string{"00061"}},
		{"address_types_retry_after_grade_rates", "00059", []string{"00061"}},
		{"compensation_plans_release", "00060", nil},
		{"address_periods_release", "00058", []string{"00061", "00062"}},
		{"address_periods_retry_after_grade_rates", "00059", []string{"00061", "00062"}},
		{"combined_release_before_periods", "00061", nil},
		{"combined_address_periods", "00062", nil},
		{"main_before_security_management", "00063", nil},
		{"main_before_address_revision_links", "00064", nil},
		{"main_before_operation_audit", "00065", nil},
		{"before_salary_history", "00066", nil},
		{"before_unified_log_query", "00067", nil},
		{"before_payroll_trial", "00068", nil},
		{"directed_query_release", "00066", []string{"00069"}},
		{"directed_query_retry_after_salary_history", "00067", []string{"00069"}},
		{"payroll_trial_release", "00068", []string{"00070"}},
		{"main_before_catalog_deletion", "00070", nil},
		{"catalog_deletion_release", "00066", []string{"00069", "00071"}},
		{"catalog_deletion_retry_after_salary_history", "00067", []string{"00069", "00071"}},
		{"catalog_deletion_retry_after_query", "00069", []string{"00069", "00071"}},
		{"main_before_role_dates", "00071", nil},
	}
	// Pin the original ordered inventory, including the rejection. An added,
	// omitted, reordered or repeated entry must be reviewed before repartition.
	names := []string{prerequisite}
	for _, tc := range cases {
		names = append(names, tc.name)
	}
	const inventory = "2bbb05e303af455660997be7274db8dfb763c414ee171c1549fb113e7f7043df"
	if len(cases) != 100 || fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(names, "\n")))) != inventory {
		t.Fatal("released ledger inventory changed")
	}
	if second {
		cases = cases[50:]
	} else {
		cases = cases[:50]
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pool := newLedgerPool(t)
			ctx := t.Context()
			inRelease := func(version string) bool {
				return version <= tc.prefix || slices.Contains(tc.extra, version)
			}
			prior := hireMigrationSet(t, inRelease)
			hasSettlementOriginals := tc.prefix >= "00108" || slices.Contains(tc.extra, "00108")
			seedSchema := prior
			if hasSettlementOriginals {
				// Record the two-post batch while the original payroll writer is available.
				// Then take it through the released payroll migrations before testing this upgrade.
				seedSchema = hireMigrationSet(t, func(version string) bool {
					return version < "00108" && inRelease(version)
				})
			}
			must(t, bootstrap.Migrate(ctx, pool, seedSchema))
			var err error
			var sampleSQL, upgradedSampleSQL string
			switch {
			case slices.Contains(tc.extra, "00084"):
				_, err = pool.Exec(ctx, `WITH cycle AS (
					INSERT INTO compensation.bonus_cycle VALUES(gen_random_uuid(),gen_random_uuid(),gen_random_uuid(),'{}') RETURNING instance_id,id
				) INSERT INTO compensation.bonus_cycle_closure(instance_id,cycle_id,operator_id)
				  SELECT instance_id,id,gen_random_uuid() FROM cycle`)
				must(t, err)
				sampleSQL = "SELECT to_jsonb(t) AS fact, t.xmin::text AS original FROM compensation.bonus_cycle_closure t"
			case slices.Contains(tc.extra, "00083"):
				_, err = pool.Exec(ctx, `INSERT INTO compensation.raise_cycle VALUES(gen_random_uuid(),gen_random_uuid(),gen_random_uuid(), '{"name":"春季","fiscalFrom":"2027-01-01","fiscalThrough":"2027-12-31","effectiveDate":"2027-04-01","openDate":"2027-01-01","closeDate":"2027-04-01"}');
					INSERT INTO compensation.raise_pool SELECT instance_id,id,'春季合成拨付','FISCAL',500000 FROM compensation.raise_cycle`)
				must(t, err)
				sampleSQL = "SELECT to_jsonb(t) AS fact, t.xmin::text AS original FROM compensation.raise_pool t"
				if slices.Contains(tc.extra, "00085") {
					_, err = pool.Exec(ctx, `INSERT INTO compensation.raise_line SELECT instance_id,gen_random_uuid(),id,gen_random_uuid(),gen_random_uuid(),0,jsonb_build_object('assignmentSource',gen_random_uuid(),'monthlyCents',1000000) FROM compensation.raise_cycle;
						INSERT INTO compensation.raise_allocation(instance_id,line_id,version,state,parts,costs,basis_token,operator_id)
						SELECT instance_id,id,1, 'RESERVED','[{"reason":"春调","reference":"春季合成拨付","monthlyCents":50000}]','{"春季合成拨付":450000}','原冻结依据' ,gen_random_uuid() FROM compensation.raise_line;
						INSERT INTO compensation.raise_budget_entry SELECT instance_id,line_id,version,'春季合成拨付',450000,0 FROM compensation.raise_allocation`)
					must(t, err)
					sampleSQL += " UNION ALL SELECT to_jsonb(t), t.xmin::text FROM compensation.raise_budget_entry t"
				}
			case slices.Contains(tc.extra, "00081"):
				_, err = pool.Exec(ctx, `INSERT INTO recruiting.offer_query(instance_id,subject,session_id,ref,keyword,expires_at)
					VALUES(gen_random_uuid(),gen_random_uuid(),gen_random_uuid(),gen_random_uuid(),'录用查询样例',now()+interval '1 day')`)
				must(t, err)
				sampleSQL = "SELECT to_jsonb(t) AS fact, t.xmin::text AS original FROM recruiting.offer_query t"
			case tc.prefix >= "00079":
				// The last released schema could already hold a two-post batch. Seed
				// the original IDs, amounts and receipt before running either upgrade.
				_, err := pool.Exec(ctx, `INSERT INTO payroll.pay_period VALUES(gen_random_uuid(),gen_random_uuid(),'2027-04-01');
WITH originals AS (
 SELECT p.instance_id,p.id AS period_id,gen_random_uuid() trial_id,gen_random_uuid() submission,gen_random_uuid() assignment,gross
 FROM payroll.pay_period p CROSS JOIN (VALUES ('8000.00'),('800.00')) v(gross)
) INSERT INTO payroll.trial(instance_id,id,subject_id,request_id,assignment_id,period_id,result,status)
 SELECT instance_id,trial_id,instance_id,submission,assignment,period_id,jsonb_build_object(
     'id',trial_id,'status','READY','month','2027-04','periodId',period_id,'submissionId',submission,'calendarId',period_id,
     'item','BASIC','watermark',1,'assignmentId',assignment,'personId',instance_id,'allocationId',assignment,'assignmentSource',assignment,
     'employerId',instance_id,'calendar',jsonb_build_object('id',period_id,'month','2027-04','basis','CALENDAR','denominator',30),
     'calendarName','合成双任职','rule','BASIC-CNY-MONTH/HALF_UP-2/v1','gross',gross,'lines',jsonb_build_array(
       jsonb_build_object('from','2027-04-01','until','2027-05-01','awardId',assignment,'revision',assignment,'deliveryId',trial_id,
         'adoptionId',trial_id,'version',1,'componentId',instance_id,'currency','CNY','unit','PER_MONTH','frequency','MONTH',
         'amount',gross,'appliedSteps','[]'::jsonb,'mapping',jsonb_build_object('from','1900-01-01','revision',assignment,'factor',1,'frequency','MONTH'),
         'covered',30,'exact',trunc(gross::numeric)::text))), 'READY'
 FROM originals;
INSERT INTO payroll.trial_batch SELECT instance_id,subject_id,gen_random_uuid(),period_id,
 array_agg(assignment_id ORDER BY id),array_agg(id ORDER BY id) FROM payroll.trial GROUP BY instance_id,subject_id,period_id`)
				must(t, err)
				sampleSQL = "SELECT to_jsonb(t)-'save_order' AS fact,t.xmin::text AS original FROM payroll.trial t UNION ALL SELECT to_jsonb(b),b.xmin::text FROM payroll.trial_batch b"
				upgradedSampleSQL = "SELECT (to_jsonb(t)-'save_order')||jsonb_build_object('result',payroll.trial_original_result(t.instance_id,t.id)),t.xmin::text FROM payroll.trial t UNION ALL SELECT to_jsonb(b),b.xmin::text FROM payroll.trial_batch b"
			case slices.Contains(tc.extra, "00069"):
				must(t, bootstrap.Initialize(ctx, pool, bootstrap.InitInput{
					Instance: foundation.NewID(), EnterpriseCode: "PRIOR", EnterpriseName: "升级样例企业", Login: "reader", Password: foundation.NewID(), PersonnelProfile: "reader",
				}))
				sampleSQL = "SELECT to_jsonb(t) - 'pay_scope' AS fact, t.xmin::text AS original FROM access.query_target t"
				upgradedSampleSQL = "SELECT to_jsonb(t)-'salary_selection_id', t.xmin::text FROM access.query_target t"
			case slices.Contains(tc.extra, "00070"):
				_, err := pool.Exec(ctx, "INSERT INTO payroll.basic_scheme VALUES($1,gen_random_uuid(),'月薪日历','BASIC','CNY','v1',2)", foundation.NewID())
				must(t, err)
				_, err = pool.Exec(ctx, "INSERT INTO payroll.calendar_period SELECT instance_id,gen_random_uuid(),DATE '2027-04-01','WEEKDAYS',ARRAY[DATE '2027-04-01'] FROM payroll.basic_scheme")
				must(t, err)
				sampleSQL = "SELECT to_jsonb(t) AS fact, t.xmin::text AS original FROM payroll.calendar_period t"
			}
			if sampleSQL != "" {
				_, err := pool.Exec(ctx, "CREATE TABLE public.release_sample AS "+sampleSQL)
				must(t, err)
				if upgradedSampleSQL != "" {
					sampleSQL = upgradedSampleSQL
				}
			}
			if hasSettlementOriginals {
				must(t, bootstrap.Migrate(ctx, pool, prior))
				var originalsMatch bool
				must(t, pool.QueryRow(ctx, "WITH actual AS ("+sampleSQL+`) SELECT
					(SELECT count(*) FROM public.release_sample) = 3
					AND NOT EXISTS (TABLE public.release_sample EXCEPT ALL TABLE actual)
					AND NOT EXISTS (TABLE actual EXCEPT ALL TABLE public.release_sample)`).Scan(&originalsMatch))
				if !originalsMatch {
					t.Fatal("released payroll ledger did not preserve both original trials and their batch")
				}
			}
			if bootstrap.CheckCurrentStorage(ctx, pool) == nil {
				t.Fatal("runtime admitted an incomplete release")
			}
			_, err = pool.Exec(ctx, "CREATE TABLE public.prior_ledger AS TABLE public.goose_db_version")
			must(t, err)
			for range 2 {
				must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
				must(t, bootstrap.CheckCurrentStorage(ctx, pool))
				var preserved bool
				must(t, pool.QueryRow(ctx, `SELECT
					NOT EXISTS (TABLE public.prior_ledger EXCEPT ALL TABLE public.goose_db_version)
					AND (SELECT count(*) FROM public.goose_db_version WHERE is_applied AND version_id BETWEEN 69 AND 88) = 20
					AND (SELECT count(*) FROM public.goose_db_version) = $1`, currentGooseLedgerRows(t)).Scan(&preserved))
				if sampleSQL != "" {
					var intact bool
					must(t, pool.QueryRow(ctx, "SELECT EXISTS(TABLE public.release_sample) AND NOT EXISTS(TABLE public.release_sample EXCEPT ALL ("+sampleSQL+"))").Scan(&intact))
					if !intact {
						t.Fatal("upgrade changed an original query grant or payroll period")
					}
				}
				var valid bool
				must(t, pool.QueryRow(ctx, `SELECT access.valid_permission(NULL,'person',NULL,'basepay.read',ARRAY['amount'],'{}')
                    AND access.valid_permission(NULL,'enterprise',NULL,'basepay.adjust','{}',ARRAY['amount','planId'])
                    AND NOT access.valid_permission(NULL,'enterprise',NULL,'basepay.adjust','{}',ARRAY['quantity'])
                    AND access.valid_permission(NULL,'enterprise',NULL,'payroll.run',ARRAY['amount'],'{}')
                    AND NOT access.valid_permission(NULL,'person',NULL,'payroll.run',ARRAY['amount'],'{}')
                    AND access.valid_permission(NULL,'enterprise',NULL,'tax.assess',ARRAY['amount'],'{}')
                    AND access.valid_permission(NULL,'enterprise',NULL,'raise.read',ARRAY['amount'],'{}')
                    AND access.valid_permission(id,'payroll_attribution',id,'payroll.run',ARRAY['amount'],'{}')
                    AND access.valid_permission(id,'assignment_population',id,'basepay.read',ARRAY['amount'],'{}')
                    FROM (SELECT gen_random_uuid() AS id) ids`).Scan(&valid))
				if !valid {
					t.Fatal("installed permission rules differ by upgrade order")
				}
				if !preserved {
					t.Fatal("upgrade changed a previous ledger row or recorded a migration more than once")
				}
			}
		})
	}
}

func currentGooseLedgerRows(t *testing.T) int {
	t.Helper()
	files, err := fs.Glob(migrations.Files, "*.sql")
	must(t, err)
	return len(files) + 1 // Goose records version zero before applying the product migrations.
}

func TestOperationAuditUpgradeFillsAddressRevisionGap(t *testing.T) {
	ctx, pool := t.Context(), newStaffingMigrationPool(t)
	auditRelease := hireMigrationSet(t, func(version string) bool { return version <= "00064" || version == "00066" })
	must(t, bootstrap.Migrate(ctx, pool, auditRelease))
	must(t, bootstrap.Initialize(ctx, pool, bootstrap.InitInput{
		Instance: foundation.NewID(), EnterpriseCode: "AUDIT", EnterpriseName: "操作审计升级",
		Start: "2020-01-01", Login: "audit-upgrade", Password: foundation.NewID(),
	}))
	_, err := pool.Exec(ctx, `INSERT INTO access.security_event
		(instance_id,event_id,event_kind,occurred_at,action,decision,reason_code,actor_subject_id,request_id,export_object_type,export_fields,export_rows)
		SELECT instance_id,gen_random_uuid(),'export',clock_timestamp(),'bu.export','allow','generated',principal_id,
			gen_random_uuid(),'business_unit',ARRAY['status'],3 FROM access.principal LIMIT 1;
		CREATE TABLE public.prior_ledger AS TABLE public.goose_db_version;
		CREATE TABLE public.prior_exports AS SELECT to_jsonb(e) original,e.xmin::text tx FROM access.security_event e WHERE event_kind='export';
		CREATE TABLE public.prior_addresses AS SELECT to_jsonb(r) original,r.xmin::text tx FROM personnel.address_type_revision r`)
	must(t, err)
	if bootstrap.CheckCurrentStorage(ctx, pool) == nil {
		t.Fatal("runtime admitted the audit-only release")
	}
	_, err = pool.Exec(ctx, "ALTER TABLE personnel.address_type_revision ADD COLUMN previous_revision uuid")
	must(t, err)
	if err := bootstrap.Migrate(ctx, pool, migrations.Files); err == nil || !strings.Contains(err.Error(), "refusing to migrate") {
		t.Fatalf("incomplete address backfill passed storage admission: %v", err)
	}
	_, err = pool.Exec(ctx, "ALTER TABLE personnel.address_type_revision DROP COLUMN previous_revision")
	must(t, err)
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
		must(t, bootstrap.CheckCurrentStorage(ctx, pool))
		var preserved bool
		must(t, pool.QueryRow(ctx, `SELECT
			NOT EXISTS (TABLE public.prior_ledger EXCEPT ALL TABLE public.goose_db_version)
			AND (SELECT count(*) FROM public.goose_db_version)= $1
			AND (SELECT count(*)=1 FROM public.prior_exports)
			AND NOT EXISTS (TABLE public.prior_exports EXCEPT ALL
				SELECT to_jsonb(e),e.xmin::text FROM access.security_event e WHERE event_kind='export')
			AND EXISTS (TABLE public.prior_addresses)
			AND NOT EXISTS (TABLE public.prior_addresses EXCEPT ALL
				SELECT to_jsonb(r)-'previous_revision',r.xmin::text FROM personnel.address_type_revision r
				WHERE previous_revision IS NULL)`, currentGooseLedgerRows(t)).Scan(&preserved))
		if !preserved {
			t.Fatal("upgrade changed a ledger entry, existing export event or original address revision")
		}
	}
}

// 4380's salary release used 61 before the address-type branch reached main.
// A second upgrade covers both the saved 62 checkpoint and the converged installation.
func TestCompensationUpgradeFromSalary61(t *testing.T) {
	pool := newStaffingMigrationPool(t)
	ctx := t.Context()
	prior := hireMigrationSet(t, func(version string) bool { return version <= "00060" })
	canonical := hireMigrationSet(t, func(version string) bool { return version == "00063" })
	prior["00061_assignment_base_pay.sql"] = canonical["00063_assignment_base_pay.sql"]
	must(t, bootstrap.Migrate(ctx, pool, prior))
	_, err := pool.Exec(ctx, `INSERT INTO compensation.award_revision
	 (instance_id,assignment_id,award_id,revision,effective_date,amount,action,reason,note,adoption,operator_id)
	 SELECT instance,term,award,revision,'2026-11-30',12000,'FIRST','核定','','{"originalBand":15000}'::jsonb,gen_random_uuid()
	 FROM (SELECT gen_random_uuid() instance,gen_random_uuid() term,gen_random_uuid() award,gen_random_uuid() revision) ids;
	 INSERT INTO compensation.award_timeline SELECT instance_id,assignment_id,revision FROM compensation.award_revision;
	 INSERT INTO compensation.award_period(instance_id,assignment_id,award_id,revision,start_date) SELECT instance_id,assignment_id,award_id,revision,effective_date FROM compensation.award_revision;
	 INSERT INTO compensation.award_outbox SELECT instance_id,assignment_id,award_id,revision FROM compensation.award_revision;
	 INSERT INTO compensation.award_receipt SELECT instance_id,operator_id,gen_random_uuid(),decode(repeat('ab',32),'hex'),award_id,revision FROM compensation.award_revision;
	 CREATE TABLE public.prior_ledger AS TABLE public.goose_db_version;
	 CREATE TABLE public.prior_award AS SELECT to_jsonb(r) original FROM compensation.award_revision r;
	 CREATE TABLE public.prior_receipt AS TABLE compensation.award_receipt;
	 ALTER TABLE compensation.award_receipt DISABLE TRIGGER immutable_receipt`)
	must(t, err)
	if bootstrap.CheckCurrentStorage(ctx, pool) == nil || bootstrap.Migrate(ctx, pool, migrations.Files) == nil {
		t.Fatal("admitted the incomplete salary release")
	}
	_, err = pool.Exec(ctx, "ALTER TABLE compensation.award_receipt ENABLE TRIGGER immutable_receipt")
	must(t, err)
	if bootstrap.CheckCurrentStorage(ctx, pool) == nil {
		t.Fatal("runtime admitted the old layout")
	}
	// Goose records the address backfill and periods in one transaction. A retry sees them both.
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(v string) bool { return v <= "00062" })))
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
		must(t, bootstrap.CheckCurrentStorage(ctx, pool))
		var ok bool
		must(t, pool.QueryRow(ctx, `SELECT
		 NOT EXISTS (TABLE public.prior_ledger EXCEPT ALL TABLE public.goose_db_version)
		 AND (SELECT count(*) FROM public.goose_db_version) = $1
		 AND (SELECT to_jsonb(r) @> (a.original-'adoption') AND compensation.award_adoption(r)=a.original->'adoption' FROM compensation.award_revision r CROSS JOIN public.prior_award a)
		 AND NOT EXISTS(TABLE public.prior_receipt EXCEPT ALL TABLE compensation.award_receipt)
		 AND (SELECT count(*)=1 FROM compensation.award_receipt)
		 AND (SELECT count(*)=1 FROM compensation.award_period WHERE valid_period @> '2026-12-01'::date)
		 AND (SELECT count(*)=1 FROM compensation.award_outbox)
		 AND to_regclass('personnel.address_type_choices') IS NOT NULL`, currentGooseLedgerRows(t)).Scan(&ok))
		if !ok {
			t.Fatal("old payroll facts, receipts, periods or ledger changed during upgrade")
		}
	}
}

func TestT07ExactCurrentMigrationSetAdmission(t *testing.T) {
	// The empty 00134 table keeps the same foreign key even when the
	// generated discriminator is replaced with an unsafe expression.
	replaceStatutoryKind := func(definition string) string {
		return `ALTER TABLE access.statutory_scope DROP COLUMN kind;
 ALTER TABLE access.statutory_scope ADD COLUMN kind ` + definition + `,
 ADD FOREIGN KEY(instance_id,kind,version_id) REFERENCES access.policy_version`
	}
	originalKind := replaceStatutoryKind("text GENERATED ALWAYS AS ('scope'::text) STORED")
	f := freshWithSchema(t, "2020-01-01", true)
	b := f.login("admin", f.password)
	b.call("POST", "/api/v1/business-units", createBody("T07_ADMISSION", "2026-01-01"), foundation.NewID(), 201)
	before := businessSnapshot(t, f)
	dsn := f.runtime.Pool.Config().ConnConfig.ConnString()
	for _, tc := range []struct{ name, setup, restore string }{
		{"missing_profile_country", `ALTER TABLE personnel.identity_payload RENAME COLUMN nationality_revision TO missing_revision`, `ALTER TABLE personnel.identity_payload RENAME COLUMN missing_revision TO nationality_revision`},
		{"missing_history_members", `ALTER TABLE personnel.history_query_version RENAME TO missing_members`, `ALTER TABLE personnel.missing_members RENAME TO history_query_version`},
		{"expired_profile_query_members", `ALTER TABLE personnel.history_query_version RENAME TO missing_query_version`, `ALTER TABLE personnel.missing_query_version RENAME TO history_query_version`},
		{"unsealed_published_offer", `ALTER TABLE recruiting.offer_legal_binding DISABLE TRIGGER seal_original`, `ALTER TABLE recruiting.offer_legal_binding ENABLE TRIGGER seal_original`},
		{"missing_issued_roster", `ALTER TABLE staffing.appointment_member RENAME TO missing_roster`, `ALTER TABLE staffing.missing_roster RENAME TO appointment_member`},
		{"unsealed_action_evidence", `ALTER TABLE staffing.action_placement DISABLE TRIGGER seal_original`, `ALTER TABLE staffing.action_placement ENABLE TRIGGER seal_original`},
		{"missing_subject_grant_reader", `ALTER FUNCTION access.read_subject_grants(uuid,uuid) RENAME TO missing_subject_reader`, `ALTER FUNCTION access.missing_subject_reader(uuid,uuid) RENAME TO read_subject_grants`},
		{"missing_balance_attribution", "ALTER TABLE payroll.balance_attribution RENAME TO missing_facts", "ALTER TABLE payroll.missing_facts RENAME TO balance_attribution"},
		{"mutable_balance_attribution", "ALTER TABLE payroll.balance_attribution DISABLE TRIGGER immutable_fact", "ALTER TABLE payroll.balance_attribution ENABLE TRIGGER immutable_fact"},
		{"writable_balance_attribution", "GRANT UPDATE(group_id) ON payroll.balance_attribution TO chnhcm_app", "REVOKE UPDATE(group_id) ON payroll.balance_attribution FROM chnhcm_app"},
		{"unbound_balance_attribution", "ALTER TABLE payroll.balance_attribution DROP CONSTRAINT balance_attribution_batch", "ALTER TABLE payroll.balance_attribution ADD CONSTRAINT balance_attribution_batch FOREIGN KEY(instance_id,batch_id) REFERENCES payroll.balance_batch"},
		{"missing_balance_position", "ALTER TABLE payroll.balance_member RENAME COLUMN position TO missing_order", "ALTER TABLE payroll.balance_member RENAME COLUMN missing_order TO position"},
		{"deferred_bonus_parent", `DO $$ DECLARE fk name; BEGIN
 SELECT conname INTO STRICT fk FROM pg_constraint WHERE conrelid='payroll.candidate_trial'::regclass AND confrelid='payroll.candidate_original'::regclass;
 EXECUTE format('ALTER TABLE payroll.candidate_trial ALTER CONSTRAINT %I DEFERRABLE INITIALLY DEFERRED',fk);
 END $$`, `DO $$ DECLARE fk name; BEGIN
 SELECT conname INTO STRICT fk FROM pg_constraint WHERE conrelid='payroll.candidate_trial'::regclass AND confrelid='payroll.candidate_original'::regclass;
 EXECUTE format('ALTER TABLE payroll.candidate_trial ALTER CONSTRAINT %I NOT DEFERRABLE',fk);
 END $$`},
		{"disabled_bonus_exclusion", "ALTER TABLE payroll.candidate_trial DISABLE TRIGGER exclude_bonus_adoption", "ALTER TABLE payroll.candidate_trial ENABLE TRIGGER exclude_bonus_adoption"},
		{"missing_assessment_lookup", "DROP INDEX tax.regular_assessment_by_ledger", "CREATE INDEX regular_assessment_by_ledger ON tax.regular_assessment(instance_id,ledger_id,revision);"},
		{"wrong_assessment_lookup", "DROP INDEX tax.regular_assessment_by_ledger; CREATE INDEX regular_assessment_by_ledger ON tax.regular_assessment(instance_id,revision,ledger_id)", "DROP INDEX tax.regular_assessment_by_ledger; CREATE INDEX regular_assessment_by_ledger ON tax.regular_assessment(instance_id,ledger_id,revision);"},
		{"missing_tax_source_by_person", "DROP INDEX tax.tax_source_by_person", "CREATE INDEX tax_source_by_person ON tax.source_record(instance_id,person_id,scope_id) INCLUDE(revision);"},
		{"missing_proof_by_enrollment", "DROP INDEX contribution.proof_by_enrollment", "CREATE INDEX proof_by_enrollment ON contribution.proof(instance_id,enrollment_id,revision);"},
		{"missing_change_ledger", "DELETE FROM public.goose_db_version WHERE version_id=167", "INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(167,true)"},
		{"missing_check_protection", "ALTER TABLE payroll.group_input_check DISABLE TRIGGER immutable_fact", "ALTER TABLE payroll.group_input_check ENABLE TRIGGER immutable_fact"},
		{"missing_lookup_ledger", "DELETE FROM public.goose_db_version WHERE version_id=169", "INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(169,true)"},
		{"missing_trial_lookup", "DROP INDEX payroll.candidate_trial_by_trial", "CREATE INDEX candidate_trial_by_trial ON payroll.candidate_trial(instance_id,trial_id);"},
		{"wrong_trial_lookup", "DROP INDEX payroll.candidate_trial_by_trial; CREATE INDEX candidate_trial_by_trial ON payroll.candidate_trial(trial_id,instance_id)", "DROP INDEX payroll.candidate_trial_by_trial; CREATE INDEX candidate_trial_by_trial ON payroll.candidate_trial(instance_id,trial_id);"},
		{"stale_trial_requirement", `CREATE TABLE public.saved_requirement AS SELECT pg_get_functiondef('payroll.require_trial_payer_adoption()'::regprocedure) AS ddl; ` + originalTrialCheck328, `DO $$ BEGIN EXECUTE (SELECT ddl FROM public.saved_requirement); END $$; DROP TABLE public.saved_requirement`},
		{"missing_seal_ledger", "DELETE FROM public.goose_db_version WHERE version_id=168", "INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(168,true)"},
		{"missing_seal_protection", "ALTER TABLE payroll.group_seal_member DISABLE TRIGGER immutable_fact", "ALTER TABLE payroll.group_seal_member ENABLE TRIGGER immutable_fact"},
		{"missing_task_ledger", "DELETE FROM public.goose_db_version WHERE version_id=166", "INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(166,true)"},
		{"missing_attempt_protection", "ALTER TABLE payroll.group_attempt DISABLE TRIGGER immutable_fact", "ALTER TABLE payroll.group_attempt ENABLE TRIGGER immutable_fact"},
		{"missing_task_current", "DROP INDEX payroll.group_task_open", "CREATE UNIQUE INDEX group_task_open ON payroll.group_task(instance_id,run_id) WHERE state IN ('RUNNING','PAUSED')"},
		{"missing_group_run_ledger", "DELETE FROM public.goose_db_version WHERE version_id=165", "INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(165,true)"},
		{"missing_roster_protection", "ALTER TABLE payroll.group_roster_segment DISABLE TRIGGER immutable_fact", "ALTER TABLE payroll.group_roster_segment ENABLE TRIGGER immutable_fact"},
		{"renamed_roster_source", "ALTER TABLE payroll.group_roster_segment RENAME COLUMN assignment_source TO removed", "ALTER TABLE payroll.group_roster_segment RENAME COLUMN removed TO assignment_source"},
		{"missing_group_current", "DROP INDEX payroll.group_run_current", "CREATE UNIQUE INDEX group_run_current ON payroll.group_run(instance_id,payer_id,group_id,period_id) WHERE NOT cancelled"},
		{"missing_assignment_by_person_ledger", "DELETE FROM public.goose_db_version WHERE version_id=164", "INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(164,true)"},
		{"missing_assignment_by_person_index", "DROP INDEX staffing.assignment_by_person", "CREATE INDEX assignment_by_person ON staffing.assignment(instance_id,person_id)"},
		{"wrong_assignment_by_person", "DROP INDEX staffing.assignment_by_person; CREATE INDEX assignment_by_person ON staffing.assignment(person_id,instance_id)", "DROP INDEX staffing.assignment_by_person; CREATE INDEX assignment_by_person ON staffing.assignment(instance_id,person_id)"},
		{"partial_assignment_by_person", "DROP INDEX staffing.assignment_by_person; CREATE INDEX assignment_by_person ON staffing.assignment(instance_id,person_id) WHERE record_number>0", "DROP INDEX staffing.assignment_by_person; CREATE INDEX assignment_by_person ON staffing.assignment(instance_id,person_id)"},
		{"reversed_assignment_by_person", "DROP INDEX staffing.assignment_by_person; CREATE INDEX assignment_by_person ON staffing.assignment(instance_id,person_id DESC)", "DROP INDEX staffing.assignment_by_person; CREATE INDEX assignment_by_person ON staffing.assignment(instance_id,person_id)"},
		{"missing_source_order_ledger", "DELETE FROM public.goose_db_version WHERE version_id=163", "INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(163,true)"},
		{"missing_source_order_index", "DROP INDEX tax.tax_source_order", "CREATE INDEX tax_source_order ON tax.source_record(instance_id,id,ordinal)"},
		{"wrong_source_order", "DROP INDEX tax.tax_source_order; CREATE INDEX tax_source_order ON tax.source_record(instance_id,ordinal,id)", "DROP INDEX tax.tax_source_order; CREATE INDEX tax_source_order ON tax.source_record(instance_id,id,ordinal)"},
		{"partial_source_order", "DROP INDEX tax.tax_source_order; CREATE INDEX tax_source_order ON tax.source_record(instance_id,id,ordinal) WHERE ordinal>0", "DROP INDEX tax.tax_source_order; CREATE INDEX tax_source_order ON tax.source_record(instance_id,id,ordinal)"},
		{"reversed_source_order", "DROP INDEX tax.tax_source_order; CREATE INDEX tax_source_order ON tax.source_record(instance_id,id,ordinal DESC)", "DROP INDEX tax.tax_source_order; CREATE INDEX tax_source_order ON tax.source_record(instance_id,id,ordinal)"},
		{"missing_deduction_ledger", "DELETE FROM public.goose_db_version WHERE version_id=162", "INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(162,true)"},
		{"unchecked_deduction_length", "ALTER TABLE tax.regular_assessment DROP CONSTRAINT deduction_digest_length", "ALTER TABLE tax.regular_assessment ADD CONSTRAINT deduction_digest_length CHECK(octet_length(deduction_digest)=32)"},
		{"nullable_deduction_digest", "ALTER TABLE tax.regular_assessment ALTER COLUMN deduction_digest DROP NOT NULL", "ALTER TABLE tax.regular_assessment ALTER COLUMN deduction_digest SET NOT NULL"},
		{"defaulted_deduction_source", "ALTER TABLE tax.regular_assessment ALTER COLUMN deduction_at_upgrade SET DEFAULT false", "ALTER TABLE tax.regular_assessment ALTER COLUMN deduction_at_upgrade DROP DEFAULT"},
		{"missing_replay_ledger", "DELETE FROM public.goose_db_version WHERE version_id=161", "INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(161,true)"},
		{"wrong_replay_slot", "ALTER TABLE access.session RENAME COLUMN replay_until TO fake_until", "ALTER TABLE access.session RENAME COLUMN fake_until TO replay_until"},
		{"replay_precision", "ALTER TABLE access.session ALTER COLUMN replay_until TYPE timestamptz(0)", "ALTER TABLE access.session ALTER COLUMN replay_until TYPE timestamptz(6)"},
		{"unwritable_replay", "REVOKE UPDATE(replay_until) ON access.session FROM chnhcm_app", "GRANT UPDATE(replay_until) ON access.session TO chnhcm_app"},
		{"weak_replay_check", "ALTER TABLE access.session RENAME CONSTRAINT session_replay_window TO saved_window; ALTER TABLE access.session ADD CONSTRAINT session_replay_window CHECK(true)", "ALTER TABLE access.session DROP CONSTRAINT session_replay_window; ALTER TABLE access.session RENAME CONSTRAINT saved_window TO session_replay_window"},
		{"wrong_replay_check", "ALTER TABLE access.session RENAME CONSTRAINT session_replay_window TO fake_check", "ALTER TABLE access.session RENAME CONSTRAINT fake_check TO session_replay_window"},
		{"missing_bonus_edition", "DELETE FROM public.goose_db_version WHERE version_id=160", "INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(160,true)"},
		{"missing_bonus_register_key", "ALTER TABLE payroll.bonus_register DROP CONSTRAINT bonus_register_pkey", "ALTER TABLE payroll.bonus_register ADD PRIMARY KEY(instance_id,edition)"},
		{"missing_bonus_segment_key", "ALTER TABLE payroll.bonus_statement_segment DROP CONSTRAINT bonus_statement_segment_pkey", "ALTER TABLE payroll.bonus_statement_segment ADD PRIMARY KEY(instance_id,pair_id,previous_side,position)"},
		{"missing_award_scope_count", "ALTER TABLE compensation.bonus_revision_outbox RENAME COLUMN bonus_scope_size TO lost_size", "ALTER TABLE compensation.bonus_revision_outbox RENAME COLUMN lost_size TO bonus_scope_size"},
		{"missing_bonus_scope_count", "ALTER TABLE payroll.settlement_receipt RENAME COLUMN bonus_scope_size TO lost_size", "ALTER TABLE payroll.settlement_receipt RENAME COLUMN lost_size TO bonus_scope_size"},
		{"missing_bonus_scope_candidate", "ALTER TABLE payroll.bonus_review_scope RENAME COLUMN original_candidate TO lost_id", "ALTER TABLE payroll.bonus_review_scope RENAME COLUMN lost_id TO original_candidate"},
		{"missing_bonus_review_group", "ALTER TABLE payroll.bonus_review_scope RENAME COLUMN group_id TO absent_group", "ALTER TABLE payroll.bonus_review_scope RENAME COLUMN absent_group TO group_id"},
		{"missing_bonus_source", "ALTER TABLE tax.bonus_source RENAME COLUMN signature TO absent_signature", "ALTER TABLE tax.bonus_source RENAME COLUMN absent_signature TO signature"},
		{"missing_bonus_segment", "ALTER TABLE payroll.bonus_statement_segment RENAME COLUMN assignment_source TO absent_source", "ALTER TABLE payroll.bonus_statement_segment RENAME COLUMN absent_source TO assignment_source"},
		{"mutable_bonus_document", "ALTER TABLE contribution.bonus_source DISABLE TRIGGER immutable_fact", "ALTER TABLE contribution.bonus_source ENABLE TRIGGER immutable_fact"},
		{"writable_bonus_register", "GRANT UPDATE(edition) ON payroll.bonus_register TO chnhcm_app", "REVOKE UPDATE(edition) ON payroll.bonus_register FROM chnhcm_app"},
		{"missing_transfer_version", "DELETE FROM public.goose_db_version WHERE version_id=159", "INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(159,true)"},
		{"missing_transfer_proof", "ALTER TABLE tax.tax_identity RENAME COLUMN housing_average_2024_proof TO absent_proof", "ALTER TABLE tax.tax_identity RENAME COLUMN absent_proof TO housing_average_2024_proof"},
		{"unpaired_transfer_proof", "ALTER TABLE tax.tax_identity RENAME CONSTRAINT housing_average_2024_evidence TO absent_pair", "ALTER TABLE tax.tax_identity RENAME CONSTRAINT absent_pair TO housing_average_2024_evidence"},
		{"writable_transfer_proof", "GRANT UPDATE(housing_average_2024_proof) ON tax.tax_identity TO chnhcm_app", "REVOKE UPDATE(housing_average_2024_proof) ON tax.tax_identity FROM chnhcm_app"},
		{"missing_adoption_version", "DELETE FROM public.goose_db_version WHERE version_id=140", "INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(140,true)"},
		{"missing_additional_version", "DELETE FROM public.goose_db_version WHERE version_id=139", "INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(139,true)"},
		{"mutable_trial_payer", "ALTER TABLE payroll.trial_payer_adoption DISABLE TRIGGER immutable_fact", "ALTER TABLE payroll.trial_payer_adoption ENABLE TRIGGER immutable_fact"},
		{"incomplete_trial_payer", "ALTER TABLE payroll.trial_payer_adoption DISABLE TRIGGER complete_adoption", "ALTER TABLE payroll.trial_payer_adoption ENABLE TRIGGER complete_adoption"},
		{"writable_trial_payer", "GRANT UPDATE(entity_revision) ON payroll.trial_payer_adoption TO chnhcm_app", "REVOKE UPDATE(entity_revision) ON payroll.trial_payer_adoption FROM chnhcm_app"},
		{"disabled_parent_immutable_fact", `ALTER TABLE payroll.trial_attribution_segment DISABLE TRIGGER immutable_fact`, `ALTER TABLE payroll.trial_attribution_segment ENABLE TRIGGER immutable_fact`},
		{"disabled_parent_mark_adoption", `ALTER TABLE payroll.trial_attribution_segment DISABLE TRIGGER mark_adoption`, `ALTER TABLE payroll.trial_attribution_segment ENABLE TRIGGER mark_adoption`},
		{"disabled_parent_require_adoption", `ALTER TABLE payroll.trial_attribution_segment DISABLE TRIGGER require_adoption`, `ALTER TABLE payroll.trial_attribution_segment ENABLE TRIGGER require_adoption`},
		{"missing_adoption_writer", `ALTER TABLE payroll.trial_attribution_segment RENAME COLUMN adoption_writer TO old_writer`, `ALTER TABLE payroll.trial_attribution_segment RENAME COLUMN old_writer TO adoption_writer`},
		{"default_adoption_writer", `ALTER TABLE payroll.trial_attribution_segment ALTER COLUMN adoption_writer SET DEFAULT pg_current_xact_id()`, `ALTER TABLE payroll.trial_attribution_segment ALTER COLUMN adoption_writer DROP DEFAULT`},
		{"weak_adoption_order", `ALTER TABLE payroll.trial_payer_adoption RENAME CONSTRAINT adoption_order TO saved_check; ALTER TABLE payroll.trial_payer_adoption ADD CONSTRAINT adoption_order CHECK(true)`, `ALTER TABLE payroll.trial_payer_adoption DROP CONSTRAINT adoption_order; ALTER TABLE payroll.trial_payer_adoption RENAME CONSTRAINT saved_check TO adoption_order`},
		{"weak_adoption_period", `ALTER TABLE payroll.trial_payer_adoption RENAME CONSTRAINT adoption_period TO saved_check; ALTER TABLE payroll.trial_payer_adoption ADD CONSTRAINT adoption_period CHECK(true)`, `ALTER TABLE payroll.trial_payer_adoption DROP CONSTRAINT adoption_period; ALTER TABLE payroll.trial_payer_adoption RENAME CONSTRAINT saved_check TO adoption_period`},
		{"weak_adoption_source", `ALTER TABLE payroll.trial_payer_adoption RENAME CONSTRAINT adoption_source TO saved_check; ALTER TABLE payroll.trial_payer_adoption ADD CONSTRAINT adoption_source CHECK(true)`, `ALTER TABLE payroll.trial_payer_adoption DROP CONSTRAINT adoption_source; ALTER TABLE payroll.trial_payer_adoption RENAME CONSTRAINT saved_check TO adoption_source`},
		{"empty_immutable", `CREATE TABLE public.saved_immutable AS SELECT pg_get_functiondef('payroll.immutable_fact()'::regprocedure) AS ddl;
CREATE OR REPLACE FUNCTION payroll.immutable_fact() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NEW; END $$`, `DO $$ BEGIN EXECUTE (SELECT ddl FROM public.saved_immutable); END $$; DROP TABLE public.saved_immutable`},
		{"empty_requirement", `CREATE TABLE public.saved_requirement AS SELECT pg_get_functiondef('payroll.require_trial_payer_adoption()'::regprocedure) AS ddl;
CREATE OR REPLACE FUNCTION payroll.require_trial_payer_adoption() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NULL; END $$`, `DO $$ BEGIN EXECUTE (SELECT ddl FROM public.saved_requirement); END $$; DROP TABLE public.saved_requirement`},
		{"missing_trial_payer_order", "ALTER TABLE payroll.trial_payer_adoption DROP CONSTRAINT adoption_order", "ALTER TABLE payroll.trial_payer_adoption ADD CONSTRAINT adoption_order CHECK(position BETWEEN 1 AND segment_count)"},
		{"missing_additional_key", "ALTER TABLE access.policy_version RENAME CONSTRAINT additional_job_key TO hidden_additional_key", "ALTER TABLE access.policy_version RENAME CONSTRAINT hidden_additional_key TO additional_job_key"},
		{"wrong_additional_key", "ALTER TABLE access.policy_version RENAME CONSTRAINT additional_job_key TO hidden_additional_key; ALTER TABLE access.policy_version ADD CONSTRAINT additional_job_key CHECK(scope_kind <> 'additional_job' OR scope_id IS NOT NULL)", "ALTER TABLE access.policy_version DROP CONSTRAINT additional_job_key; ALTER TABLE access.policy_version RENAME CONSTRAINT hidden_additional_key TO additional_job_key"},
		{"missing_additional_predecessor", "ALTER FUNCTION access.valid_pre_additional_job_permission(uuid,text,uuid,text,text[],text[]) RENAME TO hidden_additional_permission", "ALTER FUNCTION access.hidden_additional_permission(uuid,text,uuid,text,text[],text[]) RENAME TO valid_pre_additional_job_permission"},
		{"volatile_additional_permission", "ALTER FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]) VOLATILE", "ALTER FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]) IMMUTABLE"},
		{"duplicate_balance_position", "ALTER TABLE payroll.balance_member DROP CONSTRAINT balance_member_order", "ALTER TABLE payroll.balance_member ADD CONSTRAINT balance_member_order UNIQUE(instance_id,revision,position)"},
		{"negative_balance_position", "ALTER TABLE payroll.balance_member DROP CONSTRAINT balance_member_positive", "ALTER TABLE payroll.balance_member ADD CONSTRAINT balance_member_positive CHECK(position>0)"},
		{"missing_ledger_version", "DELETE FROM public.goose_db_version WHERE version_id=137", "INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(137,true)"},
		{"missing_deduction_limit", "ALTER TABLE tax.deduction_evidence RENAME COLUMN ceiling TO missing_limit", "ALTER TABLE tax.deduction_evidence RENAME COLUMN missing_limit TO ceiling"},
		{"writable_deduction_evidence", "GRANT INSERT(proof_id) ON tax.deduction_evidence TO chnhcm_app", "REVOKE INSERT(proof_id) ON tax.deduction_evidence FROM chnhcm_app"},
		{"mutable_deduction_evidence", "ALTER TABLE tax.deduction_evidence DISABLE TRIGGER immutable_fact", "ALTER TABLE tax.deduction_evidence ENABLE TRIGGER immutable_fact"},
		{"missing_tax_proof", "ALTER TABLE tax.applied_proof RENAME COLUMN event_id TO missing_event", "ALTER TABLE tax.applied_proof RENAME COLUMN missing_event TO event_id"},
		{"mutable_ledger", "ALTER TABLE tax.ledger_entry DISABLE TRIGGER immutable_fact", "ALTER TABLE tax.ledger_entry ENABLE TRIGGER immutable_fact"},
		{"missing_credit_version", "DELETE FROM public.goose_db_version WHERE version_id=136", "INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(136,true)"},
		{"missing_credit_date", "ALTER TABLE payment.local_credit RENAME COLUMN paid_on TO missing_day", "ALTER TABLE payment.local_credit RENAME COLUMN missing_day TO paid_on"},
		{"missing_credit_reference", "ALTER TABLE payment.local_credit_line DROP CONSTRAINT local_credit_line_pkey", "ALTER TABLE payment.local_credit_line ADD PRIMARY KEY(instance_id,reference)"},
		{"mutable_reversals", "ALTER TABLE payment.local_reversal DISABLE TRIGGER immutable_fact", "ALTER TABLE payment.local_reversal ENABLE TRIGGER immutable_fact"},
		{"missing_allocation_guard", "ALTER TABLE contribution.collection DISABLE TRIGGER immutable_regular", "ALTER TABLE contribution.collection ENABLE TRIGGER immutable_regular"},
		{"missing_adoption_proof", "ALTER TABLE contribution.adoption_line RENAME COLUMN proof_version TO original_proof", "ALTER TABLE contribution.adoption_line RENAME COLUMN original_proof TO proof_version"},
		{"missing_contribution_version", "DELETE FROM public.goose_db_version WHERE version_id=135", "INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(135,true)"},
		{"missing_statutory_primary", "ALTER TABLE access.statutory_scope DROP CONSTRAINT statutory_scope_pkey", "ALTER TABLE access.statutory_scope ADD PRIMARY KEY(instance_id,version_id)"},
		{"wrong_statutory_primary", "ALTER TABLE access.statutory_scope DROP CONSTRAINT statutory_scope_pkey, ADD PRIMARY KEY(instance_id,target_id)", "ALTER TABLE access.statutory_scope DROP CONSTRAINT statutory_scope_pkey, ADD PRIMARY KEY(instance_id,version_id)"},
		{"missing_statutory_foreign", "ALTER TABLE access.statutory_scope DROP CONSTRAINT statutory_scope_instance_id_kind_version_id_fkey", "ALTER TABLE access.statutory_scope ADD FOREIGN KEY(instance_id,kind,version_id) REFERENCES access.policy_version"},
		{"wrong_statutory_foreign", "ALTER TABLE access.statutory_scope DROP CONSTRAINT statutory_scope_instance_id_kind_version_id_fkey, ADD CONSTRAINT statutory_scope_instance_id_kind_version_id_fkey FOREIGN KEY(instance_id,kind,target_id) REFERENCES access.policy_version", "ALTER TABLE access.statutory_scope DROP CONSTRAINT statutory_scope_instance_id_kind_version_id_fkey, ADD FOREIGN KEY(instance_id,kind,version_id) REFERENCES access.policy_version"},
		{"wrong_statutory_reference", `CREATE TABLE access.wrong_policy_version(instance_id uuid,kind text,version_id uuid,PRIMARY KEY(instance_id,kind,version_id));
 ALTER TABLE access.statutory_scope DROP CONSTRAINT statutory_scope_instance_id_kind_version_id_fkey,
 ADD FOREIGN KEY(instance_id,kind,version_id) REFERENCES access.wrong_policy_version`,
			`ALTER TABLE access.statutory_scope DROP CONSTRAINT statutory_scope_instance_id_kind_version_id_fkey,
 ADD FOREIGN KEY(instance_id,kind,version_id) REFERENCES access.policy_version;
 DROP TABLE access.wrong_policy_version`},
		{"unvalidated_statutory_foreign", "ALTER TABLE access.statutory_scope DROP CONSTRAINT statutory_scope_instance_id_kind_version_id_fkey, ADD FOREIGN KEY(instance_id,kind,version_id) REFERENCES access.policy_version NOT VALID", "ALTER TABLE access.statutory_scope VALIDATE CONSTRAINT statutory_scope_instance_id_kind_version_id_fkey"},
		{"required_statutory_person", "ALTER TABLE access.statutory_scope ALTER COLUMN person_id SET NOT NULL", "ALTER TABLE access.statutory_scope ALTER COLUMN person_id DROP NOT NULL"},
		{"nullable_statutory_target", "ALTER TABLE access.statutory_scope ALTER COLUMN target_id DROP NOT NULL", "ALTER TABLE access.statutory_scope ALTER COLUMN target_id SET NOT NULL"},
		{"default_statutory_target", "ALTER TABLE access.statutory_scope ALTER COLUMN target_id SET DEFAULT gen_random_uuid()", "ALTER TABLE access.statutory_scope ALTER COLUMN target_id DROP DEFAULT"},
		{"generated_statutory_target", `ALTER TABLE access.statutory_scope DROP COLUMN target_id;
 ALTER TABLE access.statutory_scope ADD COLUMN target_id uuid GENERATED ALWAYS AS (version_id) STORED NOT NULL`,
			`ALTER TABLE access.statutory_scope DROP COLUMN target_id;
 ALTER TABLE access.statutory_scope ADD COLUMN target_id uuid NOT NULL`},
		{"ordinary_statutory_kind", replaceStatutoryKind("text"), originalKind},
		{"wrong_statutory_kind", replaceStatutoryKind("text GENERATED ALWAYS AS ('role'::text) STORED"), originalKind},
		{"null_statutory_kind", replaceStatutoryKind("text GENERATED ALWAYS AS (NULL::text) STORED"), originalKind},
		{"wrong_statutory_policy_check", `ALTER TABLE access.policy_version DROP CONSTRAINT statutory_scope_key;
 ALTER TABLE access.policy_version ADD CONSTRAINT statutory_scope_key CHECK (true)`,
			`ALTER TABLE access.policy_version DROP CONSTRAINT statutory_scope_key;
 ALTER TABLE access.policy_version ADD CONSTRAINT statutory_scope_key CHECK (scope_kind NOT IN ('tax_principal','contribution_principal','tax_withholding','tax_withholding_all','contribution_account','contribution_account_all') OR scope_id=version_id)`},
		{"wrong_statutory_person_check", `ALTER TABLE access.statutory_scope DROP CONSTRAINT statutory_scope_check;
 ALTER TABLE access.statutory_scope ADD CONSTRAINT statutory_scope_check CHECK (true)`,
			`ALTER TABLE access.statutory_scope DROP CONSTRAINT statutory_scope_check;
 ALTER TABLE access.statutory_scope ADD CONSTRAINT statutory_scope_check CHECK ((target_kind IN ('tax_withholding','contribution_account'))=(person_id IS NOT NULL))`},
		{"wrong_statutory_target_check", `ALTER TABLE access.statutory_scope DROP CONSTRAINT statutory_scope_target_kind_check;
 ALTER TABLE access.statutory_scope ADD CONSTRAINT statutory_scope_target_kind_check CHECK (true)`,
			`ALTER TABLE access.statutory_scope DROP CONSTRAINT statutory_scope_target_kind_check;
 ALTER TABLE access.statutory_scope ADD CONSTRAINT statutory_scope_target_kind_check CHECK (target_kind IN ('tax_principal','contribution_principal','tax_withholding','tax_withholding_all','contribution_account','contribution_account_all'))`},
		{"wrong_statutory_date_check", `ALTER TABLE access.statutory_scope DROP CONSTRAINT statutory_scope_business_at_check;
 ALTER TABLE access.statutory_scope ADD CONSTRAINT statutory_scope_business_at_check CHECK (true)`,
			`ALTER TABLE access.statutory_scope DROP CONSTRAINT statutory_scope_business_at_check;
 ALTER TABLE access.statutory_scope ADD CONSTRAINT statutory_scope_business_at_check CHECK (business_at BETWEEN DATE '0001-01-01' AND DATE '9999-12-31')`},
		{"missing_statutory_guard", "ALTER TABLE access.statutory_scope DISABLE TRIGGER immutable_statutory_scope", "ALTER TABLE access.statutory_scope ENABLE TRIGGER immutable_statutory_scope"},
		{"missing_statutory_column", "ALTER TABLE access.statutory_scope RENAME COLUMN person_id TO original_person_id", "ALTER TABLE access.statutory_scope RENAME COLUMN original_person_id TO person_id"},
		{"subject_grant_reader_without_ledger", `DELETE FROM public.goose_db_version WHERE version_id=111`, `INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(111,true)`},
		{"missing_award_offer_source", `ALTER TABLE compensation.award_accepted_offer_source RENAME TO hidden_offer_source`, `ALTER TABLE compensation.hidden_offer_source RENAME TO award_accepted_offer_source`},
		{"mutable_award_offer_confirmation", `ALTER TABLE compensation.award_offer_confirmation DISABLE TRIGGER immutable_offer_confirmation`, `ALTER TABLE compensation.award_offer_confirmation ENABLE TRIGGER immutable_offer_confirmation`},
		{"missing_accepted_revision", `ALTER TABLE compensation.award_accepted_offer_source RENAME COLUMN accepted_revision TO hidden_revision`, `ALTER TABLE compensation.award_accepted_offer_source RENAME COLUMN hidden_revision TO accepted_revision`},
		{"report_scope_without_delete_seal", `DROP TRIGGER immutable_original ON analytics.hr_report_scope;
CREATE TRIGGER immutable_original BEFORE UPDATE ON analytics.hr_report_scope FOR EACH ROW EXECUTE FUNCTION analytics.protect_report_original()`, `DROP TRIGGER immutable_original ON analytics.hr_report_scope;
CREATE TRIGGER immutable_original BEFORE UPDATE OR DELETE ON analytics.hr_report_scope FOR EACH ROW EXECUTE FUNCTION analytics.protect_report_original()`},
		{"report_outcome_without_delete_seal", `DROP TRIGGER immutable_original ON analytics.hr_report_request_outcome;
CREATE TRIGGER immutable_original BEFORE UPDATE ON analytics.hr_report_request_outcome FOR EACH ROW EXECUTE FUNCTION analytics.protect_report_original()`, `DROP TRIGGER immutable_original ON analytics.hr_report_request_outcome;
CREATE TRIGGER immutable_original BEFORE UPDATE OR DELETE ON analytics.hr_report_request_outcome FOR EACH ROW EXECUTE FUNCTION analytics.protect_report_original()`},
		{"report_scope_with_conditional_seal", `DROP TRIGGER immutable_original ON analytics.hr_report_scope;
CREATE TRIGGER immutable_original BEFORE UPDATE OR DELETE ON analytics.hr_report_scope FOR EACH ROW WHEN (false) EXECUTE FUNCTION analytics.protect_report_original()`, `DROP TRIGGER immutable_original ON analytics.hr_report_scope;
CREATE TRIGGER immutable_original BEFORE UPDATE OR DELETE ON analytics.hr_report_scope FOR EACH ROW EXECUTE FUNCTION analytics.protect_report_original()`},
		{"report_outcome_with_partial_column_seal", `DROP TRIGGER immutable_original ON analytics.hr_report_request_outcome;
CREATE TRIGGER immutable_original BEFORE UPDATE OF applied OR DELETE ON analytics.hr_report_request_outcome FOR EACH ROW EXECUTE FUNCTION analytics.protect_report_original()`, `DROP TRIGGER immutable_original ON analytics.hr_report_request_outcome;
CREATE TRIGGER immutable_original BEFORE UPDATE OR DELETE ON analytics.hr_report_request_outcome FOR EACH ROW EXECUTE FUNCTION analytics.protect_report_original()`},
		{"award_offer_without_ledger", `DELETE FROM public.goose_db_version WHERE version_id=113`, `INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(113,true)`},
		{"missing_hr_service_ledger", `DELETE FROM public.goose_db_version WHERE version_id=118`, `INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(118,true)`},
		{"mutable_contract_service_original", `ALTER TABLE staffing.contract_hr_service DISABLE TRIGGER immutable_fact`, `ALTER TABLE staffing.contract_hr_service ENABLE TRIGGER immutable_fact`},
		{"missing_service_term_head_trigger", `ALTER TABLE staffing.assignment DISABLE TRIGGER initialize_hr_service_head`, `ALTER TABLE staffing.assignment ENABLE TRIGGER initialize_hr_service_head`},
		{"hr_request_closure_without_ledger", `DELETE FROM public.goose_db_version WHERE version_id=119`, `INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(119,true)`},
		{"hr_management_without_ledger", `DELETE FROM public.goose_db_version WHERE version_id=116`, `INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(116,true)`},
		{"unsealed_hr_management_members", `ALTER TABLE organization.hr_management_member DISABLE TRIGGER seal_hr_management_member`, `ALTER TABLE organization.hr_management_member ENABLE TRIGGER seal_hr_management_member`},
		{"mutable_hr_management_revision", `ALTER TABLE organization.hr_management_revision DISABLE TRIGGER immutable_hr_management_revision`, `ALTER TABLE organization.hr_management_revision ENABLE TRIGGER immutable_hr_management_revision`},
		{"group_settlement_without_ledger", `DELETE FROM public.goose_db_version WHERE version_id=114`, `INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(114,true)`},
		{"service_selection_without_ledger", `DELETE FROM public.goose_db_version WHERE version_id=117`, `INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(117,true)`},
		{"mutable_service_selection", `ALTER TABLE access.hr_service_selection DISABLE TRIGGER immutable_fact`, `ALTER TABLE access.hr_service_selection ENABLE TRIGGER immutable_fact`},
		{"missing_pay_source_scope_constraint",
			`ALTER TABLE access.policy_version RENAME CONSTRAINT policy_version_scope_kind_check TO hidden_scope_kind;
			 ALTER TABLE access.policy_version ADD CONSTRAINT policy_version_scope_kind_check CHECK (scope_kind NOT IN ('compplan','graderate','grade'))`,
			`ALTER TABLE access.policy_version DROP CONSTRAINT policy_version_scope_kind_check;
			 ALTER TABLE access.policy_version RENAME CONSTRAINT hidden_scope_kind TO policy_version_scope_kind_check`},
		{"pay_source_policy_without_hr_service",
			`ALTER TABLE access.policy_version RENAME CONSTRAINT policy_version_scope_kind_check TO hidden_scope_kind;
			 ALTER TABLE access.policy_version ADD CONSTRAINT policy_version_scope_kind_check CHECK (scope_kind IN
			  ('instance','enterprise','bu','department','position','defined_position','position_catalog','person','employer',
			   'payroll_member','payroll_group','payroll_attribution','assignment_population','compplan','graderate','grade'))`,
			`ALTER TABLE access.policy_version DROP CONSTRAINT policy_version_scope_kind_check;
			 ALTER TABLE access.policy_version RENAME CONSTRAINT hidden_scope_kind TO policy_version_scope_kind_check`},
		{"missing_group_settlement_predecessor", `ALTER FUNCTION access.valid_pre_group_settlement_permission(uuid,text,uuid,text,text[],text[]) RENAME TO hidden_predecessor`, `ALTER FUNCTION access.hidden_predecessor(uuid,text,uuid,text,text[],text[]) RENAME TO valid_pre_group_settlement_permission`},
		{"missing_publication_date", `ALTER TABLE worktime.publication_date RENAME COLUMN actual_date TO missing_day`, `ALTER TABLE worktime.publication_date RENAME COLUMN missing_day TO actual_date`},
		{"missing_submitted_name_presence", `ALTER TABLE staffing.job_source RENAME COLUMN submitted_name_en_present TO hidden_presence`, `ALTER TABLE staffing.job_source RENAME COLUMN hidden_presence TO submitted_name_en_present`},
		{"missing_position_submission_fields", `ALTER VIEW staffing.position_submission_fields RENAME TO hidden_submission_fields`, `ALTER VIEW staffing.hidden_submission_fields RENAME TO position_submission_fields`},
		{"submitted_names_without_ledger", `DELETE FROM public.goose_db_version WHERE version_id=110`, `INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(110,true)`},
		{"publication_without_ledger", `DELETE FROM public.goose_db_version WHERE version_id=89`, `INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(89,true)`},
		{"missing_classification_login", `ALTER TABLE staffing.job_family_source RENAME COLUMN operator_login TO missing_login`, `ALTER TABLE staffing.job_family_source RENAME COLUMN missing_login TO operator_login`},
		{"unexpected_repacked_classification_history", `ALTER TABLE staffing.job_function_source ADD COLUMN snapshot text`, `ALTER TABLE staffing.job_function_source DROP COLUMN snapshot`},
		{"missing_classification_member_ordinal", `ALTER TABLE staffing.job_function_source_member RENAME COLUMN ordinal TO missing_order`, `ALTER TABLE staffing.job_function_source_member RENAME COLUMN missing_order TO ordinal`},
		{"unsealed_family_members", `ALTER TABLE staffing.job_family_source_member DISABLE TRIGGER sealed_member`, `ALTER TABLE staffing.job_family_source_member ENABLE TRIGGER sealed_member`},
		{"classification_columns_without_ledger", `DELETE FROM public.goose_db_version WHERE version_id=99`, `INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(99,true)`},
		{"missing_purpose_target", `ALTER TABLE organization.legal_purpose_member RENAME COLUMN target_id TO missing_target`, `ALTER TABLE organization.legal_purpose_member RENAME COLUMN missing_target TO target_id`},
		{"purpose_columns_without_ledger", `DELETE FROM public.goose_db_version WHERE version_id=94`, `INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(94,true)`},
		{"plan_component_rate_revision", `ALTER TABLE compensation.plan_component_rate RENAME COLUMN adopted_revision TO old_revision`, `ALTER TABLE compensation.plan_component_rate RENAME COLUMN old_revision TO adopted_revision`},
		{"scope_version_member_seal", `ALTER TABLE configuration.plan_scope_version DISABLE TRIGGER complete_plan_scope_member`, `ALTER TABLE configuration.plan_scope_version ENABLE TRIGGER complete_plan_scope_member`},
		{"award_original_quote_order", `ALTER TABLE compensation.award_original_quote_step DISABLE TRIGGER member_insert`, `ALTER TABLE compensation.award_original_quote_step ENABLE TRIGGER member_insert`},
		{"bonus_roster_source", `ALTER TABLE compensation.bonus_service_month RENAME COLUMN source_version TO missing_source`, `ALTER TABLE compensation.bonus_service_month RENAME COLUMN missing_source TO source_version`},
		{"missing_document_country_revision", `ALTER TABLE personnel.document_payload RENAME COLUMN issuing_country_revision TO missing_revision`, `ALTER TABLE personnel.document_payload RENAME COLUMN missing_revision TO issuing_country_revision`},
		{"document_columns_without_ledger", `DELETE FROM public.goose_db_version WHERE version_id=87`, `INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(87,true)`},
		{"mutable_management_mandate", `ALTER TABLE access.management_mandate DISABLE TRIGGER immutable_management_mandate`, `ALTER TABLE access.management_mandate ENABLE TRIGGER immutable_management_mandate`},
		{"mutable_bonus_close", `ALTER TABLE compensation.bonus_cycle_closure DISABLE TRIGGER immutable_fact`, `ALTER TABLE compensation.bonus_cycle_closure ENABLE TRIGGER immutable_fact`},
		{"missing_raise_increment", `ALTER TABLE compensation.raise_increment RENAME COLUMN monthly_cents TO missing_cents`, `ALTER TABLE compensation.raise_increment RENAME COLUMN missing_cents TO monthly_cents`},
		{"unsealed_raise_charge", `ALTER TABLE compensation.raise_pool_charge DISABLE TRIGGER complete_members`, `ALTER TABLE compensation.raise_pool_charge ENABLE TRIGGER complete_members`},
		{"mutable_raise_roster", `ALTER TABLE compensation.raise_line DISABLE TRIGGER immutable_fact`, `ALTER TABLE compensation.raise_line ENABLE TRIGGER immutable_fact`},
		{"mutable_grant_revision", `ALTER TABLE compensation.bonus_grant_revision DISABLE TRIGGER immutable_fact`, `ALTER TABLE compensation.bonus_grant_revision ENABLE TRIGGER immutable_fact`},
		{"mutable_cash_return", `ALTER TABLE payment.payroll_recovery DISABLE TRIGGER immutable_fact`, `ALTER TABLE payment.payroll_recovery ENABLE TRIGGER immutable_fact`},
		{"mutable_sealed_result", `ALTER TABLE payroll.sealed_result DISABLE TRIGGER immutable_sealed_result`, `ALTER TABLE payroll.sealed_result ENABLE TRIGGER immutable_sealed_result`},
		{"missing_bank_record", `ALTER TABLE payment.observation RENAME TO missing_observation`, `ALTER TABLE payment.missing_observation RENAME TO observation`},
		{"missing_deletion_audit", `ALTER TABLE personnel.address_type_stop_deletion DISABLE TRIGGER immutable_deletion`, `ALTER TABLE personnel.address_type_stop_deletion ENABLE TRIGGER immutable_deletion`},
		{"missing_deletion_ledger", `DELETE FROM public.goose_db_version WHERE version_id=71`, `INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(71,true)`},
		{"missing_export_count", `ALTER TABLE access.security_event RENAME COLUMN export_rows TO absent_rows`, `ALTER TABLE access.security_event RENAME COLUMN absent_rows TO export_rows`},
		{"missing_operation_ledger", `DELETE FROM public.goose_db_version WHERE version_id=66`, `INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(66,true)`},
		{"mutable_management_receipt", `ALTER TABLE access.management_receipt DISABLE TRIGGER immutable_management_receipt`, `ALTER TABLE access.management_receipt ENABLE TRIGGER immutable_management_receipt`},
		{"missing_first_business_predecessor", `ALTER FUNCTION access.valid_pre_first_business_permission(uuid,text,uuid,text,text[],text[]) RENAME TO t07_hidden_first`, `ALTER FUNCTION access.t07_hidden_first(uuid,text,uuid,text,text[],text[]) RENAME TO valid_pre_first_business_permission`},
		{"mutable_direct_hire_scope", `ALTER TABLE access.direct_hire_scope DISABLE TRIGGER immutable_direct_hire`, `ALTER TABLE access.direct_hire_scope ENABLE TRIGGER immutable_direct_hire`},
		{"mutable_person_policy_revision", `ALTER TABLE access.person_policy_revision DISABLE TRIGGER immutable_person_policy`, `ALTER TABLE access.person_policy_revision ENABLE TRIGGER immutable_person_policy`},
		{"missing_management_root", `ALTER TABLE access.management_root RENAME TO t04_hidden_root`, `ALTER TABLE access.t04_hidden_root RENAME TO management_root`},
		{"missing_address_period", `ALTER TABLE personnel.address_type RENAME COLUMN valid_during TO hidden_period`, `ALTER TABLE personnel.address_type RENAME COLUMN hidden_period TO valid_during`},
		{"missing_address_revision_link", `ALTER TABLE personnel.address_type_revision RENAME COLUMN previous_revision TO hidden_previous`, `ALTER TABLE personnel.address_type_revision RENAME COLUMN hidden_previous TO previous_revision`},
		{"missing_plan_rate_uses", `ALTER TABLE compensation.plan_rate_use RENAME TO hidden_uses`, `ALTER TABLE compensation.hidden_uses RENAME TO plan_rate_use`},
		{"missing_grade_rate_periods", `ALTER TABLE compensation.grade_rate_period RENAME TO hidden_periods`, `ALTER TABLE compensation.hidden_periods RENAME TO grade_rate_period`},
		{"unrecorded_compensation_migrations", `DELETE FROM public.goose_db_version WHERE version_id IN (59,60)`, `INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(59,true),(60,true)`},
		{"mutable_address_type_revision", `ALTER TABLE personnel.address_type_revision DISABLE TRIGGER immutable_revision`, `ALTER TABLE personnel.address_type_revision ENABLE TRIGGER immutable_revision`},
		{"mutable_bonus_close", `ALTER TABLE compensation.bonus_cycle_closure DISABLE TRIGGER immutable_fact`, `ALTER TABLE compensation.bonus_cycle_closure ENABLE TRIGGER immutable_fact`},
		{"mutable_grant_revision", `ALTER TABLE access.grant_revision DISABLE TRIGGER immutable_revision`, `ALTER TABLE access.grant_revision ENABLE TRIGGER immutable_revision`},
		{"missing_f_reserved_versions", `DELETE FROM public.goose_db_version WHERE version_id IN (32,33)`, `INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(32,true),(33,true)`},
		{"missing_person_profile_table", `ALTER TABLE personnel.document_payload RENAME TO t07_hidden_documents`, `ALTER TABLE personnel.t07_hidden_documents RENAME TO document_payload`},
		{"first_hire_rule_period", `ALTER TABLE staffing.hire_rule_source DROP CONSTRAINT hire_rule_period_unique`,
			`ALTER TABLE staffing.hire_rule_source ADD CONSTRAINT hire_rule_period_unique EXCLUDE USING gist(instance_id WITH =, relationship WITH =, period WITH &&)`},
		{"first_hire_rule_seal", `ALTER TABLE staffing.hire_rule_source DISABLE TRIGGER immutable_source`, `ALTER TABLE staffing.hire_rule_source ENABLE TRIGGER immutable_source`},
		{"readiness_receipt_seal", `ALTER TABLE organization.legal_purpose_terminal DISABLE TRIGGER immutable_terminal`, `ALTER TABLE organization.legal_purpose_terminal ENABLE TRIGGER immutable_terminal`},
		{"readiness_binding_seal", `ALTER TABLE organization.legal_purpose_member DISABLE TRIGGER sealed_member`, `ALTER TABLE organization.legal_purpose_member ENABLE TRIGGER sealed_member`},
		{"readiness_policy_event", `ALTER TABLE staffing.assignment_policy_outbox RENAME TO t07_hidden_policy_event`, `ALTER TABLE staffing.t07_hidden_policy_event RENAME TO assignment_policy_outbox`},
		{"staffing_contract", `UPDATE staffing.storage_contract SET contract='task-owned-mismatch'`, `UPDATE staffing.storage_contract SET contract='staffing-unified-quota-1'`},
		{"immutable_reference_check", `ALTER TABLE staffing.grade_source DISABLE TRIGGER immutable_source`, `ALTER TABLE staffing.grade_source ENABLE TRIGGER immutable_source`},
		{"quota_source", `ALTER TABLE staffing.quota_source DISABLE TRIGGER immutable_source`, `ALTER TABLE staffing.quota_source ENABLE TRIGGER immutable_source`},
		{"quota_control", `ALTER TABLE staffing.quota_control DISABLE TRIGGER immutable_control`, `ALTER TABLE staffing.quota_control ENABLE TRIGGER immutable_control`},
		{"unsealed_grade_timeline", `ALTER TABLE staffing.grade_source_record DISABLE TRIGGER sealed_member`, `ALTER TABLE staffing.grade_source_record ENABLE TRIGGER sealed_member`},
		{"mutable_ladder_operands", `ALTER TABLE staffing.grade_ladder_command_grade DISABLE TRIGGER immutable_operand`, `ALTER TABLE staffing.grade_ladder_command_grade ENABLE TRIGGER immutable_operand`},
		{"missing_grade_history", `ALTER VIEW staffing.grade_source_history RENAME TO t07_missing_grade_history`, `ALTER VIEW staffing.t07_missing_grade_history RENAME TO grade_source_history`},
		{"missing_ladder_timeline", `ALTER VIEW staffing.grade_ladder_timeline RENAME TO t07_missing_ladder_timeline`, `ALTER VIEW staffing.t07_missing_ladder_timeline RENAME TO grade_ladder_timeline`},
		{"unreadable_grade_timeline", `REVOKE SELECT ON staffing.grade_timeline FROM chnhcm_app`, `GRANT SELECT ON staffing.grade_timeline TO chnhcm_app`},
		{"unsealed_quota_history", `ALTER TABLE staffing.quota_source_record DISABLE TRIGGER sealed_source_record`, `ALTER TABLE staffing.quota_source_record ENABLE TRIGGER sealed_source_record`},
		{"mutable_allocation_receipt", `ALTER TABLE staffing.quota_terminal_change DISABLE TRIGGER immutable_change`, `ALTER TABLE staffing.quota_terminal_change ENABLE TRIGGER immutable_change`},
		{"quota_outbox", `ALTER TABLE staffing.quota_outbox DISABLE TRIGGER immutable_event`, `ALTER TABLE staffing.quota_outbox ENABLE TRIGGER immutable_event`},
		{"quota_projection", `ALTER TABLE staffing.quota_record RENAME TO t07_missing_quota_record`, `ALTER TABLE staffing.t07_missing_quota_record RENAME TO quota_record`},
		{"quota_terminal", `ALTER TABLE staffing.quota_terminal DISABLE TRIGGER immutable_terminal`, `ALTER TABLE staffing.quota_terminal ENABLE TRIGGER immutable_terminal`},
		{"member_reference_check", `ALTER TABLE staffing.job_grade_member DISABLE TRIGGER member_references`, `ALTER TABLE staffing.job_grade_member ENABLE TRIGGER member_references`},
		{"staffing_table", `ALTER TABLE staffing.job RENAME TO t07_hidden_job`, `ALTER TABLE staffing.t07_hidden_job RENAME TO job`},
		{"job_missing_request_field", `ALTER TABLE staffing.job_source RENAME input_action TO hidden_action`, `ALTER TABLE staffing.job_source RENAME hidden_action TO input_action`},
		{"position_old_event", `ALTER TABLE staffing.position_outbox ADD COLUMN event text`, `ALTER TABLE staffing.position_outbox DROP COLUMN event`},
		{"unsealed_job_members", `ALTER TABLE staffing.job_source_member DISABLE TRIGGER publication_seal`, `ALTER TABLE staffing.job_source_member ENABLE TRIGGER publication_seal`},
		{"hierarchy_legacy_receipt", `ALTER TABLE staffing.position_hierarchy_terminal ADD COLUMN result text`, `ALTER TABLE staffing.position_hierarchy_terminal DROP COLUMN result`},
		{"hierarchy_missing_actor_presence", `ALTER TABLE staffing.position_hierarchy_version RENAME operator_login_present TO hidden_presence`, `ALTER TABLE staffing.position_hierarchy_version RENAME hidden_presence TO operator_login_present`},
		{"hierarchy_seal", `ALTER TABLE staffing.position_hierarchy_edge DISABLE TRIGGER sealed_version`, `ALTER TABLE staffing.position_hierarchy_edge ENABLE TRIGGER sealed_version`},
		{"reporting_enterprise_unique", `ALTER TABLE staffing.position_hierarchy DROP CONSTRAINT position_hierarchy_enterprise_unique;
		 CREATE INDEX position_hierarchy_enterprise_unique ON staffing.position_hierarchy(instance_id,enterprise_id)`,
			`DROP INDEX staffing.position_hierarchy_enterprise_unique;
			 ALTER TABLE staffing.position_hierarchy ADD CONSTRAINT position_hierarchy_enterprise_unique UNIQUE(instance_id,enterprise_id)`},
		{"legacy_job_evidence", `ALTER TABLE staffing.job_function_legacy DISABLE TRIGGER immutable_legacy`, `ALTER TABLE staffing.job_function_legacy ENABLE TRIGGER immutable_legacy`},
		{"function_revision", `ALTER TABLE staffing.job_function_revision DISABLE TRIGGER immutable_revision`, `ALTER TABLE staffing.job_function_revision ENABLE TRIGGER immutable_revision`},
		{"position_table", `ALTER TABLE staffing.position RENAME TO t07_hidden_position`, `ALTER TABLE staffing.t07_hidden_position RENAME TO position`},
		{"position_revision", `ALTER TABLE staffing.position_revision DISABLE TRIGGER immutable_revision`, `ALTER TABLE staffing.position_revision ENABLE TRIGGER immutable_revision`},
		{"unrecorded_trial_save_order", `DELETE FROM public.goose_db_version WHERE version_id=82`, `INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(82,true)`},
		{"offer_query", `ALTER TABLE recruiting.offer_query RENAME TO missing_offer_query`, `ALTER TABLE recruiting.missing_offer_query RENAME TO offer_query`},
		{"missing_first", `DELETE FROM public.goose_db_version WHERE version_id=1`, `INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(1,true)`},
		{"missing_second", `DELETE FROM public.goose_db_version WHERE version_id=2`, `INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(2,true)`},
		{"geoarea_assigned_code", `ALTER INDEX organization.geoarea_assigned_code RENAME TO t07_hidden_code`, `ALTER INDEX organization.t07_hidden_code RENAME TO geoarea_assigned_code`},
		{"legacy_tree_sparse_set", `DELETE FROM public.goose_db_version WHERE version_id IN (9,11,12)`, `INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(9,true),(11,true),(12,true)`},
		{"unknown_applied", `INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(999,true)`, `DELETE FROM public.goose_db_version WHERE version_id=999`},
		{"latest_first_unapplied", `INSERT INTO public.goose_db_version(version_id,is_applied) VALUES(1,false)`, `DELETE FROM public.goose_db_version WHERE version_id=1 AND NOT is_applied`},
		{"collision_enterprise14", `ALTER TABLE organization.enterprise_profile RENAME TO t07_hidden_enterprise`, `ALTER TABLE organization.t07_hidden_enterprise RENAME TO enterprise_profile`},
		{"collision_legalentity15", `ALTER TABLE organization.legal_entity RENAME TO t07_hidden_legalentity`, `ALTER TABLE organization.t07_hidden_legalentity RENAME TO legal_entity`},
		{"assignment_policy_legacy_column", `ALTER TABLE staffing.assignment_policy_member ADD COLUMN fact text`, `ALTER TABLE staffing.assignment_policy_member DROP COLUMN fact`},
		{"service_head_without_version", `ALTER TABLE staffing.hr_service_head RENAME version TO hidden_version`, `ALTER TABLE staffing.hr_service_head RENAME hidden_version TO version`},
		{"assignment_policy_missing_mode", `ALTER TABLE staffing.assignment_policy_member RENAME assignment_mode TO hidden_mode`, `ALTER TABLE staffing.assignment_policy_member RENAME hidden_mode TO assignment_mode`},
		{"missing_ledger", `ALTER TABLE public.goose_db_version RENAME TO t07_hidden_versions`, `ALTER TABLE public.t07_hidden_versions RENAME TO goose_db_version`},
		{"previous_layout", `UPDATE organization.storage_contract SET contract='m02-compact-1'`, `UPDATE organization.storage_contract SET contract='m02-compact-5'`},
		{"previous_no_index_layout", `UPDATE organization.storage_contract SET contract='m02-compact-2'`, `UPDATE organization.storage_contract SET contract='m02-compact-5'`},
		{"previous_read_rule_layout", `UPDATE organization.storage_contract SET contract='m02-compact-3'`, `UPDATE organization.storage_contract SET contract='m02-compact-5'`},
		{"previous_no_query_layout", `UPDATE organization.storage_contract SET contract='m02-compact-4'`, `UPDATE organization.storage_contract SET contract='m02-compact-5'`},
		{"wrong_contract", `UPDATE organization.storage_contract SET contract='task-owned-mismatch'`, `UPDATE organization.storage_contract SET contract='m02-compact-5'`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f.exec(tc.setup)
			r, e := bootstrap.Open(f.ctx, dsn, f.instance)
			if e == nil {
				r.Close()
				t.Error("incomplete/current-mismatched storage opened business runtime")
			}
			if e = f.runtime.Ready(f.ctx); e == nil {
				t.Error("readiness accepted incomplete storage")
			}
			if e = bootstrap.CheckCurrentStorage(f.ctx, f.admin); e == nil {
				t.Error("offline tool admission accepted incomplete or previous storage")
			}
			if e = bootstrap.Migrate(f.ctx, f.admin, migrations.Files); e == nil {
				t.Error("migrator accepted incomplete/different current storage")
			}
			f.exec(tc.restore)
			must(t, f.runtime.Ready(f.ctx))
		})
	}
	// The first prefix keeps the 00011 catalog, including its original code constraints.
	removeLaterExtensions := func() {
		restoreGrantPredecessor(f)
		if f.scalar("SELECT (SELECT count(*) FROM organization.geoarea WHERE country_code='MO') + (SELECT count(*) FROM organization.geoarea_package WHERE country_code='MO')") != 0 {
			t.Fatal("prefix fixture contains Macau catalog data")
		}
		f.exec(`ALTER TABLE organization.geoarea DROP CONSTRAINT geoarea_check3, DROP CONSTRAINT geoarea_country_code_check,
 ADD CHECK (country_code IN ('CN','HK','TW')), ADD UNIQUE (instance_id,country_id,scheme,normalized_code);
 ALTER TABLE organization.geoarea_package DROP CONSTRAINT geoarea_package_country_code_check, ADD CHECK (country_code IN ('CN','HK','TW'));
 DROP INDEX organization.geoarea_assigned_code;
 DELETE FROM public.goose_db_version WHERE version_id>=23;`)
		f.exec(`ALTER TABLE access.subject_grant DROP CONSTRAINT location_single_address_fields; DELETE FROM public.goose_db_version WHERE version_id=16;`)
		removeEmptyLegalEntity206(t, f)
		if f.scalar("SELECT count(*) FROM organization.location") != 0 {
			t.Fatal("prefix fixture would remove Location facts")
		}
		f.exec(`DELETE FROM access.subject_grant WHERE action LIKE 'location.%';
 DROP TABLE organization.location_selection_block,organization.location_selection_draft,organization.location_read,organization.location_terminal,organization.location,organization.location_history,organization.location_shape,organization.location_dictionary CASCADE;
 DROP FUNCTION organization.location_stamp_head(),organization.location_append_guard(),organization.location_head_guard(),organization.location_closure_guard(),organization.location_terminal_guard();
 DELETE FROM public.goose_db_version WHERE version_id=13;`)
	}
	removeLaterExtensions()
	// Reconstruct only the task-owned pre-index schema. The business runtime
	// stays closed until the ordinary upgrader installs all reference indexes.
	treeMigration, err := migrations.Files.ReadFile("00012_department_tree_parent_index.sql")
	must(t, err)
	treeParts := strings.Split(string(treeMigration), "-- +goose Down")
	if len(treeParts) != 2 {
		t.Fatal("tree index migration reverse fixture")
	}
	removeEnterprise304Extension(f)
	f.exec(treeParts[1])
	f.exec("DELETE FROM public.goose_db_version WHERE version_id=12")
	if e := bootstrap.CheckCurrentStorage(f.ctx, f.admin); e == nil {
		t.Fatal("business runtime admitted pending tree parent index")
	}
	must(t, bootstrap.Migrate(f.ctx, f.admin, migrations.Files))
	var treeIndex bool
	must(t, f.admin.QueryRow(f.ctx, "SELECT to_regclass('organization.department_tree_parent') IS NOT NULL").Scan(&treeIndex))
	if !treeIndex {
		t.Fatal("tree parent index was not installed")
	}
	restoreGrantPredecessor(f)
	removeEnterprise304Extension(f)
	removeLaterExtensions()
	f.exec(treeParts[1])
	f.exec("DELETE FROM public.goose_db_version WHERE version_id=12")
	// Remove the empty country extension only in this disposable fixture, before
	// reconstructing its pre-index baseline. Existing BU facts remain untouched.
	f.exec(`DELETE FROM access.subject_grant WHERE action LIKE 'country.%' OR action LIKE 'geoarea.%';
 DROP TABLE organization.geoarea_package,organization.geoarea_read,organization.geoarea_terminal,organization.geoarea,organization.geoarea_history,organization.geoarea_shape,organization.geoarea_dictionary CASCADE;
 DROP FUNCTION organization.geoarea_stamp_head(),organization.geoarea_append_guard(),organization.geoarea_head_guard(),organization.geoarea_closure_guard(),organization.geoarea_terminal_guard();
 DROP TABLE organization.country_package, organization.country_terminal, organization.country_region, organization.country_history, organization.country_shape, organization.country_dictionary CASCADE;
 DROP FUNCTION organization.country_stamp_head(),organization.country_append_guard(),organization.country_head_guard(),organization.country_closure_guard(),organization.country_terminal_guard();
 DELETE FROM public.goose_db_version WHERE version_id IN (9,10,11);
 ALTER TABLE access.subject_grant DROP CONSTRAINT IF EXISTS country_resource_fields;
 DO $$ DECLARE c record; BEGIN
 FOR c IN SELECT conname,pg_get_constraintdef(oid) def FROM pg_constraint WHERE conrelid='access.subject_grant'::regclass AND contype='c' LOOP
 IF position('country.%' IN c.def)>0 OR c.conname IN ('subject_grant_scope_kind_check','subject_grant_action_check','subject_grant_check2') THEN
 EXECUTE format('ALTER TABLE access.subject_grant DROP CONSTRAINT %I',c.conname);
 END IF; END LOOP; END $$;
 ALTER TABLE access.subject_grant ADD CONSTRAINT subject_grant_scope_kind_check CHECK(scope_kind IN ('enterprise','bu','department')), ADD CONSTRAINT subject_grant_action_check CHECK(action NOT LIKE 'country.%'), ADD CONSTRAINT subject_grant_check2 CHECK(action NOT LIKE 'country.%');`)
	draftMigration, err := migrations.Files.ReadFile("00008_department_selection_drafts.sql")
	must(t, err)
	draftParts := strings.Split(string(draftMigration), "-- +goose Down")
	if len(draftParts) != 2 {
		t.Fatal("draft migration reverse fixture")
	}
	f.exec(draftParts[1])
	f.exec("DELETE FROM public.goose_db_version WHERE version_id=8")
	readMigration, err := migrations.Files.ReadFile("00007_source_read_segments.sql")
	must(t, err)
	parts := strings.Split(string(readMigration), "-- +goose Down")
	if len(parts) != 2 {
		t.Fatal("read migration has no single reverse fixture")
	}
	f.exec(parts[1])
	f.exec(`DELETE FROM public.goose_db_version WHERE version_id=7;
DROP INDEX organization.bu_history_dictionary_reference;
DROP INDEX organization.bu_terminal_dictionary_reference;
DROP INDEX organization.department_history_dictionary_reference;
DROP INDEX organization.department_terminal_dictionary_reference;
DELETE FROM public.goose_db_version WHERE version_id=6`)
	if r, e := bootstrap.Open(f.ctx, dsn, f.instance); e == nil {
		r.Close()
		t.Fatal("business runtime admitted pending reference indexes")
	}
	must(t, bootstrap.Migrate(f.ctx, f.admin, migrations.Files))
	var indexes int
	must(t, f.admin.QueryRow(f.ctx, `SELECT count(*) FROM pg_indexes WHERE schemaname='organization' AND indexname IN ('bu_history_dictionary_reference','bu_terminal_dictionary_reference','department_history_dictionary_reference','department_terminal_dictionary_reference')`).Scan(&indexes))
	if indexes != 4 {
		t.Fatal("reference indexes were not installed", indexes)
	}
	// Current complete installation remains repeatable, including latest-state
	// interpretation of Goose rows, without changing a source or a terminal.
	must(t, bootstrap.Migrate(f.ctx, f.admin, migrations.Files))
	must(t, bootstrap.Initialize(f.ctx, f.admin, bootstrap.InitInput{Instance: f.instance, EnterpriseCode: "LOCAL", EnterpriseName: "本地验证企业", Start: "2020-01-01", Login: "admin", Password: f.password}))
	r, e := bootstrap.Open(f.ctx, dsn, f.instance)
	must(t, e)
	r.Close()
	for table, n := range businessSnapshot(t, f) {
		if before[table] != n {
			t.Fatal("admission altered business history", table)
		}
	}
}

func TestT07FreshInstallMidMigrationFailureClosesBusiness(t *testing.T) {
	f := fresh(t) // Container belongs solely to this test; create extra EMPTY databases.
	for index, object := range []string{"access.session", "organization.bu_history"} {
		t.Run(object, func(t *testing.T) {
			name := fmt.Sprintf("t07_install_%d", index)
			_, e := f.admin.Exec(f.ctx, "CREATE DATABASE "+name)
			must(t, e)
			config := f.admin.Config().Copy()
			config.ConnConfig.Database = name
			pool, e := pgxpool.NewWithConfig(f.ctx, config)
			must(t, e)
			defer pool.Close()
			// A test-owned event trigger fails an actual middle DDL statement. The
			// embedded migrations remain byte-for-byte the product migrations.
			_, e = pool.Exec(f.ctx, `CREATE FUNCTION public.t07_fail_ddl() RETURNS event_trigger LANGUAGE plpgsql AS $$ DECLARE d record; BEGIN FOR d IN SELECT * FROM pg_event_trigger_ddl_commands() LOOP IF d.object_identity='`+object+`' THEN RAISE EXCEPTION 'T07 controlled install interruption'; END IF; END LOOP; END $$; CREATE EVENT TRIGGER t07_fail_ddl ON ddl_command_end EXECUTE FUNCTION public.t07_fail_ddl()`)
			must(t, e)
			e = bootstrap.Migrate(f.ctx, pool, migrations.Files)
			if e == nil || !strings.Contains(e.Error(), "T07 controlled install interruption") {
				t.Fatal("missing controlled middle DDL failure", e)
			}
			var versions int
			var access, organization bool
			must(t, pool.QueryRow(f.ctx, `SELECT (SELECT count(*) FROM public.goose_db_version WHERE is_applied AND version_id>0),to_regclass('access.principal') IS NOT NULL,to_regclass('organization.business_unit') IS NOT NULL`).Scan(&versions, &access, &organization))
			if versions != index || access != (index == 1) || organization {
				t.Fatal("unexpected per-file rollback boundary", versions, access, organization)
			}
			if r, e := bootstrap.Open(f.ctx, pool.Config().ConnString(), foundation.NewID()); e == nil {
				r.Close()
				t.Fatal("partial install exposed business runtime")
			}
			_, e = pool.Exec(f.ctx, `DROP EVENT TRIGGER t07_fail_ddl; DROP FUNCTION public.t07_fail_ddl()`)
			must(t, e)
			if index == 0 {
				must(t, bootstrap.Migrate(f.ctx, pool, migrations.Files))
				must(t, bootstrap.Migrate(f.ctx, pool, migrations.Files))
				t.Log("00001 failure rolled back its entire schema; zero applied files; removing fault permits repeat current installation")
			} else {
				if e := bootstrap.Migrate(f.ctx, pool, migrations.Files); e == nil {
					t.Fatal("partial development install was silently reconstructed")
				}
				t.Log("00002 failure rolled back organization; 00001 remains applied; runtime and further migration fail closed; use a new isolated database")
			}
		})
	}
}
