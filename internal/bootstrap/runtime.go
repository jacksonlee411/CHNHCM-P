package bootstrap

import (
	accessapp "chnhcm.local/chnhcm/internal/contexts/access/application"
	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	reportdb "chnhcm.local/chnhcm/internal/contexts/analytics/infra/postgres"
	report "chnhcm.local/chnhcm/internal/contexts/analytics/public"
	benefitdb "chnhcm.local/chnhcm/internal/contexts/benefits/infra/postgres"
	compdb "chnhcm.local/chnhcm/internal/contexts/compensation/infra/postgres"
	comp "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	configdb "chnhcm.local/chnhcm/internal/contexts/configuration/infra/postgres"
	contribdb "chnhcm.local/chnhcm/internal/contexts/contribution/infra/postgres"
	costdb "chnhcm.local/chnhcm/internal/contexts/cost/infra/postgres"
	costport "chnhcm.local/chnhcm/internal/contexts/cost/public"
	orgapp "chnhcm.local/chnhcm/internal/contexts/organization/application"
	countryapp "chnhcm.local/chnhcm/internal/contexts/organization/application/country"
	departmentapp "chnhcm.local/chnhcm/internal/contexts/organization/application/department"
	enterpriseapp "chnhcm.local/chnhcm/internal/contexts/organization/application/enterprise"
	geoareaapp "chnhcm.local/chnhcm/internal/contexts/organization/application/geoarea"
	legalentityapp "chnhcm.local/chnhcm/internal/contexts/organization/application/legalentity"
	locationapp "chnhcm.local/chnhcm/internal/contexts/organization/application/location"
	orgdb "chnhcm.local/chnhcm/internal/contexts/organization/infra/postgres"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	paymentdb "chnhcm.local/chnhcm/internal/contexts/payment/infra/postgres"
	paydb "chnhcm.local/chnhcm/internal/contexts/payroll/infra/postgres"
	pay "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	persondb "chnhcm.local/chnhcm/internal/contexts/personnel/infra/postgres"
	person "chnhcm.local/chnhcm/internal/contexts/personnel/public"
	recruitdb "chnhcm.local/chnhcm/internal/contexts/recruiting/infra/postgres"
	recruit "chnhcm.local/chnhcm/internal/contexts/recruiting/public"
	staffingapp "chnhcm.local/chnhcm/internal/contexts/staffing/application"
	"chnhcm.local/chnhcm/internal/contexts/staffing/application/hireprep"
	staffingdb "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	staffing "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	workdb "chnhcm.local/chnhcm/internal/contexts/worktime/infra/postgres"
	"chnhcm.local/chnhcm/internal/foundation"
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"time"
)

type Runtime struct {
	bonusRevision      func(context.Context, foundation.Credentials, string, comp.BonusCommand) (pay.BonusStatementResult, error)
	bonusStatement     pay.BonusStatementReader
	regular            regularServices
	benefits           benefitServices
	HRReports          report.Reports
	settlement         settlementServices
	Payroll            pay.Service
	Compensation       comp.ConfigurationService
	Offers             recruit.Offers
	OfferTargets       func(context.Context, foundation.Credentials, hireprep.TargetSearch) ([]org.EligibleEntity, error)
	OfferArrangement   func(context.Context, foundation.Credentials, hireprep.ArrangementQuery) (hireprep.ArrangementMode, error)
	Hires              hireprep.Hires
	FirstHireRules     hireprep.Rules
	LegalPurposes      org.LegalPurposes
	Replenishments     staffing.Replenishments
	AssignmentPolicies staffing.AssignmentPolicies
	Personnel          person.Service
	Staffing           staffing.Service
	Pool               *pgxpool.Pool
	Access             access.Service
	Management         access.Management
	Organization       org.Service
	Department         org.DepartmentService
	Country            org.CountryService
	LegalEntity        org.LegalEntityService
	Enterprise         org.EnterpriseService
	Location           org.LocationService
	HRCatalog          org.HRManagementCatalog
	GeoArea            org.GeoAreaService
	Instance           string
	draftCleanupCancel context.CancelFunc
	draftCleanupDone   chan struct{}
}

// Keep the pool bounded; request deadlines include connection queue time.
const APIConnectionLimit int32 = 12

func Open(ctx context.Context, dsn, instance string) (*Runtime, error) {
	return openRuntime(ctx, dsn, instance, nil)
}

// OpenForDiagnostics installs the offline runner's observer before any pool
// consumer or cleanup goroutine starts. Product entry points use Open.
func OpenForDiagnostics(ctx context.Context, dsn, instance string, tracer pgx.QueryTracer) (*Runtime, error) {
	return openRuntime(ctx, dsn, instance, tracer)
}

func openRuntime(ctx context.Context, dsn, instance string, tracer pgx.QueryTracer) (*Runtime, error) {
	if !foundation.ValidID(instance) {
		return nil, errors.New("CHNHCM_INSTANCE_ID must be a UUID")
	}
	c, e := pgxpool.ParseConfig(dsn)
	if e != nil {
		return nil, errors.New("invalid database connection configuration")
	}
	c.ConnConfig.RuntimeParams["timezone"] = "UTC"
	c.ConnConfig.RuntimeParams["application_name"] = "chnhcm"
	c.MaxConns = APIConnectionLimit
	c.ConnConfig.Tracer = tracer
	p, e := pgxpool.NewWithConfig(ctx, c)
	if e != nil {
		return nil, errors.New("database configuration unavailable")
	}
	if e = p.Ping(ctx); e != nil {
		p.Close()
		return nil, errors.New("database unavailable")
	}
	if e = checkStorage(ctx, p); e != nil {
		p.Close()
		return nil, e
	}
	directory, e := loadBonusDirectory(instance, os.Getenv("CHNHCM_BONUS_AUTHORITY_FILE"))
	if e != nil {
		p.Close()
		return nil, e
	}
	a := &accessdb.Store{Pool: p, Instance: instance}
	o := &orgdb.Store{Pool: p, Instance: instance, Guard: a.Guard, CatalogGuard: a.CatalogGuard}
	a.EnterpriseID = o.ManagementEnterpriseID
	a.HRServiceDirectory = o.HRServiceGrantDirectory
	st := &staffingdb.Store{Pool: p, Instance: instance, Guard: a.Guard, Organization: o, PositionDirectory: o}
	st.QuotaPolicies = st.PublishedQuotaPolicies

	o.Staffing = st
	st.HRServiceDirectory = o
	o.HRServiceUsage = st
	people := &persondb.Store{Pool: p, Authorize: a.Personnel, AuthorizeDirectory: a.PersonnelDirectory, ProfileCatalog: o}
	a.GrantPeople = people.GrantPeople
	a.GrantTerms = st.GrantTerms
	recruitment := &recruitdb.Store{Pool: p, Instance: instance, Guard: a.Guard, Allowed: a.OfferAllowed, Enterprise: o, Employers: o, Person: func(ctx context.Context, c foundation.Credentials, id string) (string, error) {
		found, _, e := people.RecognizedPeople(ctx, c, []string{id}, "")
		if e != nil {
			return "", e
		}
		if len(found) != 1 {
			return "", foundation.Fail(404, "OFFER_PERSON", "人员不可用")
		}
		return found[0].Name, nil
	}, Arrangement: st.CheckOfferArrangement, LockPosition: st.LockUsagePosition}
	st.OfferHandoffs = recruitment
	st.OfferAllowed = a.OfferAllowed
	st.Reservations = recruitment
	st.Usage = st.PublishedPositionUsage
	st.HirePeople = people
	st.HirePurposes = o
	st.EmploymentAllowed = a.EmploymentAllowed
	st.AdditionalIdentity = people.CandidateDirectory
	st.AdditionalTargets = a.AdditionalJobTargets
	st.EmploymentQuery = a.EmploymentQuery
	o.EmploymentUses = st.EmploymentPurposeUses
	personalCosts := &benefitdb.Store{Instance: instance}
	a.AfterLogout = func(ctx context.Context, principal access.Principal) {
		if err := personalCosts.ClearQueries(ctx, p, principal.SessionID); err != nil {
			slog.Warn("revoked benefit query cleanup failed")
		}
		if err := recruitment.DropSession(ctx, principal.SessionID); err != nil {
			slog.Warn("revoked offer query cleanup failed")
		}
		if err := people.DropSession(ctx, instance, principal.SessionID); err != nil {
			slog.Warn("revoked person query cleanup failed")
		}
		if err := o.DropSessionDraft(ctx, principal.ID, principal.SessionID); err != nil {
			slog.Warn("revoked session draft cleanup failed; expiry sweep retains ownership")
		}
		if err := st.DropSession(ctx, principal.SessionID); err != nil {
			slog.Warn("revoked staffing selection cleanup failed")
		}
	}
	compensation := &compdb.Store{DepartmentDirectory: o.PayDepartments, RosterPeople: st.PayRosterPeople, People: people.RecognizedPeople, Pool: p, Instance: instance, Guard: a.Guard, Enterprise: o, Grades: st, Assignments: st, ServicePayAssignment: st.ServicePayAssignment, PayAccessControl: a, LegalEntities: o, ServiceDirectory: o, ServiceSources: st, Scopes: &configdb.Store{Instance: instance}}
	compensation.HireOffers, compensation.AcceptedQuotes = st, recruitment
	a.PayDirectories = map[string]access.ScopeDirectory{"departments": o.PayDepartments, "grades": st.PayGrades, "plans": compensation.PayPlans}
	a.DepartmentLineage = o.PayDepartmentLineage
	taxes := &taxdb.Store{PayrollPosts: st, Instance: instance, StatutoryPrincipals: o.StatutoryTargets}
	contributions := &contribdb.Store{
		PurposeInapplicable: org.IsStatutoryPurposeInapplicable,
		Instance:            instance, People: persondb.StatutoryIdentities{Instance: instance},
		Posts: st, Purpose: o.CheckStatutoryPurpose, Principal: o.CheckStatutoryPrincipal, EnterpriseID: o.ManagementEnterpriseID,
	}
	a.StatutoryTargets = func(ctx context.Context, kind string, ids []string, period foundation.Period) ([]access.Target, error) {
		switch kind {
		case "tax_principal", "contribution_principal":
			return o.StatutoryTargets(ctx, kind, ids, period)
		case "tax_withholding":
			return taxes.StatutoryTargets(ctx, kind, ids, period)
		case "contribution_account":
			return contributions.StatutoryTargets(ctx, kind, ids, period)
		default:
			return nil, foundation.Fail(400, "STATUTORY_TARGET", "请选择有效的税费范围")
		}
	}
	times := &workdb.Store{Instance: instance}
	payroll := &paydb.Store{PayrollPosts: st, PayrollPurpose: o.CheckPayrollPurpose, Tax: taxes, Contributions: contributions, Times: times, Benefits: personalCosts, BenefitAssignments: personalCosts, Purposes: o, Payers: o.PayrollPayers, Pool: p, Instance: instance, Guard: a.Guard, Enterprise: o, PayAccess: a, Assignments: st, PayPeople: st, PayPeriods: st, Feed: compensation, People: people.RecognizedPeople, CandidateDirectory: people.CandidateDirectory}
	payroll.BonusAuthority = directory
	payroll.ExternalIssuers = a.ExternalIssuers
	book := directory.book
	payroll.BonusEdition = book.Edition
	if e = payroll.InstallBonusRegister(ctx, book.Edition, len(book.Appointments), len(book.Originals), len(book.Withdrawals), directory.issuers, directory.prefix); e != nil {
		p.Close()
		return nil, errBonusRegister
	}
	directory.book = bonusRegister{}
	payroll.BonusTax = taxes
	payroll.BonusContributions = contributions
	payroll.PersonBonuses = compensation.PersonBonuses
	payroll.BonusPurpose = o.CheckStatutoryPurpose
	compensation.CheckBonus = payroll.CheckBonusChange
	compensation.RecheckBonus = payroll.RecheckBonusChange
	compensation.CanCheckBonus = payroll.CanCheckBonus
	wirePayrollInputAccess(payroll)
	a.PayrollDirectory = payroll.AttributionDirectory
	a.PaySourceTargets = func(ctx context.Context, enterprise string, ids []string, day string) ([]access.Target, error) {
		items, err := compensation.ManagementTargets(ctx, enterprise, ids, day)
		if err != nil {
			return nil, err
		}
		grades, err := st.GradeManagementTargets(ctx, enterprise, ids, day)
		return append(items, grades...), err
	}
	a.Targets = func(ctx context.Context, ids []string) ([]access.Target, error) {
		objects, err := o.ManagementTargets(ctx, ids)
		if err != nil {
			return nil, err
		}
		positions, err := st.ManagementTargets(ctx, ids)
		if err != nil {
			return nil, err
		}
		pay, err := payroll.ManagementTargets(ctx, ids)
		return append(append(objects, positions...), pay...), err
	}

	payments := &paymentdb.Store{Instance: instance}
	payroll.PaymentIssued = payments.InstructionIssued
	regular := regularServices{guard: a.StatutoryGuard, payroll: payroll, contributions: contributions, taxes: taxes, payments: payments, directory: taxdb.Directory{WagePeriods: payroll.WagePeriods, Originals: st,
		Principals: o.StatutoryTargets, Proposals: payroll.IncomeChoices,
		EnterpriseID: o.ManagementEnterpriseID, People: persondb.StatutoryIdentities{Instance: instance}, Posts: st, Purpose: o.CheckStatutoryPurpose, Principal: o.CheckStatutoryPrincipal,
	}}
	regular.wire()
	costs := &costdb.Store{Instance: instance}
	payroll.CostOccupied = func(ctx context.Context, v pay.Settlement) (bool, error) {
		history, err := costs.History(ctx, costport.Source{Person: v.Person, Period: v.Period, Result: v.ID})
		return len(history) != 0, err
	}
	compensation.BonusImpact = func(ctx context.Context, grant string, lock bool) (out comp.BonusImpact, err error) {
		use, err := payroll.BonusConsumption(ctx, grant)
		if err != nil {
			return out, err
		}
		if use.Original == "" {
			out.Status = "UNCONSUMED"
			return out, nil
		}
		out.Status, err = payments.SettlementPaymentStatus(ctx, use.Person, use.Period, use.Results, lock)
		return out, err
	}
	reports := &reportdb.Store{Directory: o.HRServiceGrantDirectory, Pool: p, Guard: a.Guard, Session: a.Session, Enterprise: o.ManagementEnterpriseID, Staffing: st, People: people, Units: o}
	runtime := &Runtime{bonusRevision: compensation.BonusStatement, bonusStatement: payroll, regular: regular, benefits: benefitServices{store: personalCosts, directory: a.BenefitEnrollmentPeople, persons: a.BenefitEnrollmentNames}, HRReports: reports, HRCatalog: o, settlement: settlementServices{payments: payments, costs: costs, tax: taxes, contribution: contributions, personalCosts: personalCosts, guard: a.Guard, enterprise: o, posts: st, times: times, payAccess: a}, Payroll: payroll, Compensation: compensation, Offers: recruitment, OfferTargets: st.OfferTargets, OfferArrangement: st.OfferArrangement, Hires: st, FirstHireRules: st, Personnel: people, LegalPurposes: o, AssignmentPolicies: st, Replenishments: st, Staffing: staffingapp.Service{Store: st, QuotaStore: st}, Pool: p, Instance: instance, Access: accessapp.Service{Port: a}, Management: a, Organization: orgapp.Service{Store: o}, Department: departmentapp.Service{Store: o}, Location: locationapp.Service{Store: o}, LegalEntity: legalentityapp.Service{Store: o}, Country: countryapp.Service{Store: o}, Enterprise: enterpriseapp.Service{Store: o}, GeoArea: geoareaapp.Service{Store: o}}
	if e = runtime.Ready(ctx); e != nil {
		p.Close()
		return nil, e
	}
	if e = compensation.ResumeBasePay(ctx); e != nil {
		p.Close()
		return nil, e
	}
	if e = o.ResetDrafts(ctx); e != nil {
		p.Close()
		return nil, e
	}
	runtime.startDraftCleanup(o, st, people, recruitment)
	return runtime, nil
}
func (r *Runtime) startDraftCleanup(store *orgdb.Store, staff *staffingdb.Store, people *persondb.Store, offers *recruitdb.Store) {
	ctx, cancel := context.WithCancel(context.Background())
	r.draftCleanupCancel = cancel
	r.draftCleanupDone = make(chan struct{})
	go func() {
		defer close(r.draftCleanupDone)
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				bounded, done := context.WithTimeout(ctx, 2*time.Second)
				err := store.SweepDrafts(bounded)
				if err == nil {
					err = people.Sweep(bounded)
				}
				if err == nil {
					err = staff.Sweep(bounded)
				}
				if err == nil {
					err = offers.Sweep(bounded)
				}
				if err == nil {
					err = r.benefits.store.ClearQueries(bounded, r.Pool, "")
				}
				done()
				if err != nil && ctx.Err() == nil {
					slog.Warn("expired selection draft cleanup failed")
				}
			}
		}
	}()
}
func (r *Runtime) Close() {
	if r.draftCleanupCancel != nil {
		r.draftCleanupCancel()
		<-r.draftCleanupDone
	}
	r.Pool.Close()
}
func (r *Runtime) Ready(ctx context.Context) error {
	if err := checkStorage(ctx, r.Pool); err != nil {
		return err
	}
	var ok bool
	e := r.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT FROM organization.enterprise_profile WHERE instance_id=$1) AND EXISTS(SELECT FROM access.principal WHERE instance_id=$1 AND state='active') AND EXISTS(SELECT FROM organization.storage_contract WHERE contract='m02-compact-5')`, r.Instance).Scan(&ok)
	if e != nil || !ok {
		return errors.New("runtime initialization incomplete")
	}
	return nil
}
func Migrate(ctx context.Context, pool *pgxpool.Pool, migrations fs.FS) error {
	var exists bool
	if e := pool.QueryRow(ctx, "SELECT to_regclass('public.goose_db_version') IS NOT NULL").Scan(&exists); e != nil {
		return e
	}
	if !exists {
		var initialized bool
		if e := pool.QueryRow(ctx, "SELECT to_regclass('organization.storage_contract') IS NOT NULL OR to_regclass('access.principal') IS NOT NULL").Scan(&initialized); e != nil {
			return e
		}
		if initialized {
			return errors.New("current database has no migration ledger; refusing to reconstruct it")
		}
	}
	if exists {
		var applied int
		if e := pool.QueryRow(ctx, "SELECT count(*) FROM public.goose_db_version WHERE is_applied AND version_id>0").Scan(&applied); e != nil {
			return e
		}
		if applied > 0 {
			if e := checkStorage(ctx, pool, true); e != nil {
				return errors.New("refusing to migrate a different development model; use an isolated fresh database")
			}
		}
	}
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	locker, e := lock.NewPostgresSessionLocker()
	if e != nil {
		return e
	}
	// checkStorage admits only known release ledgers and their retry prefixes.
	// Goose fills the reserved versions without changing prior ledger rows.
	options := []goose.ProviderOption{goose.WithSessionLocker(locker), goose.WithAllowOutofOrder(true)}
	if _, err := fs.Stat(migrations, departmentManagementMigrationFile); err == nil {
		options = append(options, goose.WithGoMigrations(departmentManagementMigration(migrations, pool)), goose.WithExcludeNames([]string{departmentManagementMigrationFile}))
	}
	if _, err := fs.Stat(migrations, "00016_location_address.sql"); err == nil {
		options = append(options, goose.WithGoMigrations(locationAddressMigration()), goose.WithExcludeNames([]string{"00016_location_address.sql"}))
	}
	if _, err := fs.Stat(migrations, jobClassificationFile); err == nil {
		options = append(options, goose.WithGoMigrations(jobClassificationMigration(migrations)), goose.WithExcludeNames([]string{jobClassificationFile}))
	}
	for _, step := range []struct {
		name    string
		version int64
	}{{reportingMigrationFile, 26}, {positionQuotaFile, 27}, {quotaConvergenceFile, 28}} {
		if _, err := fs.Stat(migrations, step.name); err == nil {
			options = append(options, goose.WithGoMigrations(quotaLineageMigration(migrations, step.version)), goose.WithExcludeNames([]string{step.name}))
		}
	}
	for _, step := range []struct {
		name    string
		version int64
	}{{"00029_persons.sql", 29}, {"00030_person_primary_document.sql", 30}} {
		if _, err := fs.Stat(migrations, step.name); err == nil {
			options = append(options, goose.WithGoMigrations(personnelLineageMigration(migrations, step.name, step.version)), goose.WithExcludeNames([]string{step.name}))
		}
	}
	for _, step := range []struct {
		name    string
		version int64
	}{{compensationPlanFile, 60}, {accessManagementFile, 64}} {
		if _, err := fs.Stat(migrations, step.name); err == nil {
			options = append(options, goose.WithGoMigrations(managementLineageMigration(migrations, step.name, step.version)), goose.WithExcludeNames([]string{step.name}))
		}
	}
	// Only the combined release adopts the historical salary layout at 61.
	if _, err := fs.Stat(migrations, addressPeriodsFile); err == nil {
		options = append(options, goose.WithGoMigrations(addressPeriodsAfterBasePay(migrations)),
			goose.WithExcludeNames([]string{addressPeriodsFile}))
	}
	if _, err := fs.Stat(migrations, basePayFile); err == nil {
		options = append(options, goose.WithGoMigrations(adoptBasePay(migrations)),
			goose.WithExcludeNames([]string{basePayFile}))
	}
	if _, err := fs.Stat(migrations, raiseRelationsFile); err == nil {
		options = append(options, goose.WithGoMigrations(raiseRelationsMigration(migrations)),
			goose.WithExcludeNames([]string{raiseRelationsFile}))
	}
	provider, e := goose.NewProvider(goose.DialectPostgres, db, migrations, options...)
	if e != nil {
		return e
	}
	_, e = provider.Up(ctx)
	if e != nil {
		return e
	}
	if _, err := fs.Stat(migrations, accessManagementFile); err == nil {
		if err := initializeExistingManagement(ctx, pool); err != nil {
			return err
		}
	}
	if _, err := fs.Stat(migrations, "00034_person_address_family.sql"); err == nil {
		return persondb.DisposeDue(ctx, pool)
	}
	return nil
}

type FirstHireRuleInput struct {
	Version, From, Until  string
	HistoricalFixtureFrom string
}

// NewAccountFixture declares local samples only at the principal's creation.
type NewAccountFixture struct {
	PersonnelProfile string
	FirstHire        bool
	SensitiveProfile bool
}

type InitInput struct {
	FirstHireRuleOnly                                                bool
	NewAccountFixture                                                *NewAccountFixture
	EmploymentFixture                                                bool
	FirstHireRule                                                    *FirstHireRuleInput
	HireIdentityFixture                                              bool
	PersonalProfileFixture, SensitiveProfileFixture                  bool
	Instance, EnterpriseCode, EnterpriseName, Start, Login, Password string
	PersonnelProfile                                                 string
	ReadOnly, DevelopmentFixture                                     bool
}

func Initialize(ctx context.Context, pool *pgxpool.Pool, in InitInput) error {
	if in.FirstHireRuleOnly {
		if err := CheckCurrentStorage(ctx, pool); err != nil {
			return err
		}
	}
	tx, e := pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(484820101)"); e != nil {
		return e
	}
	if in.FirstHireRuleOnly {
		cfg := in.FirstHireRule
		if cfg == nil || cfg.Version == "" || cfg.From == "" || cfg.Version == staffingdb.HistoricalFixtureRule || cfg.HistoricalFixtureFrom != "" ||
			in.Login != "admin" || in.ReadOnly || in.DevelopmentFixture || in.NewAccountFixture != nil || in.PersonnelProfile != "" ||
			in.EmploymentFixture || in.HireIdentityFixture || in.PersonalProfileFixture || in.SensitiveProfileFixture {
			return errors.New("expected the original operator declaration and a formal first hire rule only")
		}
		if e = accessdb.RequireInitializedOperator(ctx, tx, in.Instance); e != nil {
			return errors.New("enterprise initialization incomplete")
		}
	}
	ent, e := orgdb.Initialize(ctx, tx, in.Instance, in.EnterpriseCode, in.EnterpriseName, in.Start)
	if e != nil {
		return e
	}
	subject, created, e := accessdb.Initialize(ctx, tx, in.Instance, ent, in.Login, in.Password, in.ReadOnly, in.DevelopmentFixture)
	if e != nil {
		return e
	}
	if in.FirstHireRuleOnly {
		// The original principal digest binds the enterprise ID. A new
		// enterprise cannot match it. Roll back any attempted bootstrap.
		if created {
			return errors.New("first hire rule requires an initialized enterprise and account")
		}
		cfg := in.FirstHireRule
		if e = staffingdb.InitializeFirstHireRule(ctx, tx, in.Instance, subject, cfg.Version, foundation.Period{From: cfg.From, Until: cfg.Until}); e != nil {
			return e
		}
		return tx.Commit(ctx)
	}
	if strings.ToLower(strings.TrimSpace(in.Login)) == "admin" {
		// Historical upgrade fixtures also call Initialize on pre-management schemas.
		var management bool
		if e = tx.QueryRow(ctx, "SELECT to_regclass('access.management_root') IS NOT NULL").Scan(&management); e != nil {
			return e
		}
		if management {
			if e = accessdb.InitializeManagement(ctx, tx, in.Instance, ent); e != nil {
				return e
			}
		}
	}
	if sample := in.NewAccountFixture; created && sample != nil {
		in.SensitiveProfileFixture = in.SensitiveProfileFixture || sample.SensitiveProfile
		in.PersonnelProfile = sample.PersonnelProfile
		in.PersonalProfileFixture = sample.PersonnelProfile != ""
		if sample.FirstHire {
			in.EmploymentFixture, in.HireIdentityFixture = true, true
		}
	}
	if cfg := in.FirstHireRule; cfg != nil {
		if in.EmploymentFixture && cfg.HistoricalFixtureFrom != "" {
			if e = staffingdb.InitializeFirstHireRule(ctx, tx, in.Instance, subject, staffingdb.HistoricalFixtureRule, foundation.Period{From: cfg.HistoricalFixtureFrom, Until: cfg.From}); e != nil {
				return e
			}
		}
		if e = staffingdb.InitializeFirstHireRule(ctx, tx, in.Instance, subject, cfg.Version, foundation.Period{From: cfg.From, Until: cfg.Until}); e != nil {
			return e
		}
	}
	if e = persondb.InitializeAddressTypes(ctx, tx, in.Instance); e != nil {
		return e
	}
	if e = initializeAccountFixtures(ctx, tx, in, subject); e != nil {
		return e
	}
	if e = orgdb.InitializeEnterpriseMaintenance(ctx, tx, in.Instance, access.OperatorSnapshot{SubjectID: subject, Login: &in.Login, Kind: "local_account", IdentityEvidence: "controlled_initialization"}); e != nil {
		return e
	}
	return tx.Commit(ctx)
}

func initializeAccountFixtures(ctx context.Context, tx pgx.Tx, in InitInput, subject string) error {
	if e := accessdb.InitializePersonnel(ctx, tx, in.Instance, subject, in.PersonnelProfile); e != nil {
		return e
	}
	if in.EmploymentFixture {
		if e := accessdb.InitializeEmployment(ctx, tx, in.Instance, subject); e != nil {
			return e
		}
	}
	if in.HireIdentityFixture {
		if e := accessdb.InitializeHireIdentity(ctx, tx, in.Instance, subject); e != nil {
			return e
		}
	}
	if in.SensitiveProfileFixture {
		if e := accessdb.InitializeSensitiveProfileFixture(ctx, tx, in.Instance, subject); e != nil {
			return e
		}
	}
	if in.PersonalProfileFixture {
		if e := accessdb.InitializePersonalProfileFixture(ctx, tx, in.Instance, subject); e != nil {
			return e
		}
	}
	return nil
}

// RestoreGrantArchive is used only by the offline storage verification tools.
func RestoreGrantArchive(ctx context.Context, tx pgx.Tx, body []byte) error {
	return accessdb.RestoreGrantArchive(ctx, tx, body)
}

type AccessChange struct{ Instance, Login, Operation, Action, GrantID string }

type LocalPasswordChange struct{ Instance, Login, PreviousPassword, Password string }

func ChangeLocalPassword(ctx context.Context, p *pgxpool.Pool, in LocalPasswordChange) error {
	return accessdb.ChangeLocalPassword(ctx, p, in.Instance, in.Login, in.PreviousPassword, in.Password)
}

func ChangeAccess(ctx context.Context, p *pgxpool.Pool, in AccessChange) error {
	return accessdb.Change(ctx, p, in.Instance, in.Login, in.Operation, in.Action, in.GrantID)
}

// ConfigureLocalRoles is restricted to the upgrader connection; secrets stay in caller memory.
func ConfigureLocalRoles(ctx context.Context, p *pgxpool.Pool, apiPassword string) error {
	for _, row := range []struct{ name, password, group string }{{"chnhcm_api", apiPassword, "chnhcm_app"}} {
		if len(row.password) < 24 {
			return errors.New("runtime database password too short")
		}
		var literal string
		if e := p.QueryRow(ctx, "SELECT quote_literal($1::text)", row.password).Scan(&literal); e != nil {
			return e
		}
		var exists bool
		if e := p.QueryRow(ctx, "SELECT EXISTS(SELECT FROM pg_roles WHERE rolname=$1)", row.name).Scan(&exists); e != nil {
			return e
		}
		verb := "CREATE"
		if exists {
			verb = "ALTER"
		}
		if _, e := p.Exec(ctx, verb+" ROLE "+row.name+" LOGIN NOREPLICATION PASSWORD "+literal); e != nil {
			return errors.New("runtime role configuration failed")
		}
		if _, e := p.Exec(ctx, "GRANT "+row.group+" TO "+row.name); e != nil {
			return e
		}
	}
	return nil
}
func ValidOrigin(origin string, insecure bool) bool {
	u, e := url.Parse(origin)
	if e != nil || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if u.Scheme == "https" && u.Host != "" {
		return true
	}
	return insecure && u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1") && !strings.Contains(origin, "\n")
}

// CheckCurrentStorage applies the runtime's exact layout admission to offline
// verification tools before they inspect or maintain a database. It never upgrades.
func CheckCurrentStorage(ctx context.Context, p *pgxpool.Pool) error {
	return checkStorage(ctx, p)
}

func checkStorage(ctx context.Context, p *pgxpool.Pool, pending ...bool) error {
	var staffingPresent, ok bool
	if err := p.QueryRow(ctx, "SELECT to_regclass('staffing.storage_contract') IS NOT NULL").Scan(&staffingPresent); err != nil {
		return errors.New("staffing storage contract unavailable")
	}
	var staffingContract string
	if staffingPresent {
		if err := p.QueryRow(ctx, "SELECT contract FROM staffing.storage_contract WHERE singleton").Scan(&staffingContract); err != nil {
			return errors.New("staffing storage contract unavailable")
		}
	}
	// A maximum version alone accepts holes in the migration ledger. Goose may
	// retain multiple rows for a version; use its latest state and require the
	// exact current applied set. Only the upgrader admits the same-model prefix
	// for explicit migrations; 00016 converts only location address representation.
	e := p.QueryRow(ctx, `SELECT EXISTS(SELECT FROM organization.storage_contract WHERE singleton AND contract='m02-compact-5') AND
     (SELECT (versions=ARRAY(SELECT generate_series(1,140)::bigint)||ARRAY[159::bigint,160::bigint,161::bigint,162::bigint,163::bigint,164::bigint,165::bigint,166::bigint,167::bigint,168::bigint,169::bigint]
          OR ($1 AND versions=ARRAY(SELECT generate_series(1,140)::bigint)||ARRAY[159::bigint,160::bigint,161::bigint,162::bigint,163::bigint,164::bigint,165::bigint,166::bigint,167::bigint,168::bigint])
          OR ($1 AND versions=ARRAY(SELECT generate_series(1,140)::bigint)||ARRAY[159::bigint,160::bigint,161::bigint,162::bigint,163::bigint,164::bigint,165::bigint,166::bigint,167::bigint])
          OR ($1 AND versions=ARRAY(SELECT generate_series(1,140)::bigint)||ARRAY[159::bigint,160::bigint,161::bigint,162::bigint,163::bigint,164::bigint,165::bigint,166::bigint])
          OR ($1 AND versions=ARRAY(SELECT generate_series(1,140)::bigint)||ARRAY[159::bigint,160::bigint,161::bigint,162::bigint,163::bigint,164::bigint,165::bigint])
          OR ($1 AND versions=ARRAY(SELECT generate_series(1,140)::bigint)||ARRAY[159::bigint,160::bigint,161::bigint,162::bigint,163::bigint,164::bigint])
          OR ($1 AND versions=ARRAY(SELECT generate_series(1,140)::bigint)||ARRAY[159::bigint,160::bigint,161::bigint,162::bigint,163::bigint])
          OR ($1 AND versions=ARRAY(SELECT generate_series(1,140)::bigint)||ARRAY[159::bigint,160::bigint,161::bigint,162::bigint])
          OR ($1 AND versions=ARRAY(SELECT generate_series(1,140)::bigint)||ARRAY[159::bigint,160::bigint,161::bigint])
          OR ($1 AND versions=ARRAY(SELECT generate_series(1,140)::bigint)||ARRAY[159::bigint,160::bigint])
          OR ($1 AND versions=ARRAY(SELECT generate_series(1,140)::bigint)||ARRAY[159::bigint])
          OR ($1 AND versions=ARRAY(SELECT generate_series(1,140)::bigint))
          OR ($1 AND versions=ARRAY(SELECT generate_series(1,139)::bigint))
          OR ($1 AND versions=ARRAY(SELECT generate_series(1,138)::bigint))
          OR ($1 AND versions=ARRAY(SELECT generate_series(1,137)::bigint))
          OR ($1 AND versions=ARRAY(SELECT generate_series(1,136)::bigint))
          OR ($1 AND versions=ARRAY(SELECT generate_series(1,135)::bigint))
          OR ($1 AND versions=ARRAY(SELECT generate_series(1,134)::bigint))
          OR ($1 AND versions=ARRAY(SELECT generate_series(1,133)::bigint))
          -- The upgrader accepts each released combination of department,
          -- service pay and report migrations with its own prerequisites.
          OR ($1 AND versions[1:114]=ARRAY(SELECT generate_series(1,114)::bigint)
              AND versions[115:] <@ ARRAY(SELECT generate_series(115,132)::bigint)
              AND (NOT 119=ANY(versions) OR 116=ANY(versions))
              AND (NOT 120=ANY(versions) OR 117=ANY(versions))
              AND (NOT 121=ANY(versions) OR 118=ANY(versions))
              AND (NOT 122=ANY(versions) OR (117=ANY(versions) AND 118=ANY(versions)))
              AND (NOT 123=ANY(versions) OR 121=ANY(versions))
              AND (NOT 124=ANY(versions) OR 123=ANY(versions))
              AND (NOT 125=ANY(versions) OR 122=ANY(versions))
              AND (NOT 126=ANY(versions) OR 125=ANY(versions))
              AND (NOT 127=ANY(versions) OR 120=ANY(versions))
              AND (NOT 128=ANY(versions) OR (89=ANY(versions) AND 127=ANY(versions)))
              AND (NOT 129=ANY(versions) OR 126=ANY(versions))
              AND (NOT 130=ANY(versions) OR (127=ANY(versions) AND 128=ANY(versions)))
              AND (NOT 131=ANY(versions) OR 130=ANY(versions))
              AND (NOT 132=ANY(versions) OR 128=ANY(versions)))
          OR ($1 AND versions IN (ARRAY(SELECT generate_series(1,111)::bigint), ARRAY(SELECT generate_series(1,112)::bigint), ARRAY(SELECT generate_series(1,113)::bigint)))
          OR ($1 AND (NOT (90=ANY(versions)) OR 85=ANY(versions))
            AND (other_versions=ARRAY(SELECT generate_series(1,89)::bigint) || ARRAY[91,92,93,94,95,98,99,100,101,104,105,106,107,108,109,110,111]::bigint[] OR
            -- Keep each released job and position stage with the independently delivered F, classification and purpose migrations.
            (other_versions[1:88]=ARRAY(SELECT generate_series(1,88)::bigint)
              AND ARRAY(SELECT v FROM unnest(array_remove(array_remove(other_versions[89:],97::bigint),91::bigint)) v
                        WHERE v <> ALL(ARRAY[89,94,95,99,100,104]::bigint[]) ORDER BY v)
                  IN (ARRAY[]::bigint[],ARRAY[93]::bigint[],ARRAY[93,98]::bigint[],ARRAY[93,98,105]::bigint[],ARRAY[93,98,105,110]::bigint[]))
            OR
            -- Independent releases and their retry states retain the dependency
            -- chains 80 -> 82 -> 86 -> 88 (access/payroll) and 83 -> 85 -> 87 (raises and personnel).
            (other_versions[1:79]=ARRAY(SELECT generate_series(1,79)::bigint)
              AND other_versions[80:] <@ ARRAY[80,81,82,83,84,85,86,87,88,89,91,92,93,94,95,97,98,99,100,101,104,105,106,107,108,109,110,111]::bigint[]
              AND (NOT (97=ANY(other_versions)) OR other_versions[1:88]=ARRAY(SELECT generate_series(1,88)::bigint))
              AND (NOT (91=ANY(other_versions)) OR other_versions[1:88]=ARRAY(SELECT generate_series(1,88)::bigint))
              AND (NOT (98=ANY(other_versions)) OR (93=ANY(other_versions) AND other_versions[1:88]=ARRAY(SELECT generate_series(1,88)::bigint)))
              AND (NOT (105=ANY(other_versions)) OR 98=ANY(other_versions))
              AND (NOT (110=ANY(other_versions)) OR 105=ANY(other_versions))
              AND (NOT (99=ANY(other_versions)) OR other_versions[1:88]=ARRAY(SELECT generate_series(1,88)::bigint))
              AND (NOT (94=ANY(other_versions)) OR other_versions[1:88]=ARRAY(SELECT generate_series(1,88)::bigint))
              AND (NOT (93=ANY(other_versions)) OR 88=ANY(other_versions))
              AND (NOT (95=ANY(other_versions)) OR 87=ANY(other_versions))
              AND (NOT (82=ANY(other_versions)) OR 80=ANY(other_versions))
              AND (NOT (86=ANY(other_versions)) OR 82=ANY(other_versions))
              AND (NOT (88=ANY(other_versions)) OR 86=ANY(other_versions))
              AND (NOT (85=ANY(other_versions)) OR 83=ANY(other_versions))
              AND (NOT (87=ANY(other_versions)) OR 85=ANY(other_versions))
              AND (NOT (107=ANY(other_versions)) OR 88=ANY(other_versions))
              AND (NOT (108=ANY(other_versions)) OR 107=ANY(other_versions))
              AND (NOT (109=ANY(other_versions)) OR 88=ANY(other_versions))
              AND (NOT (111=ANY(other_versions)) OR 109=ANY(other_versions)))
            OR
            -- Released A and C ledgers, including intermediate states of their upgrades.
            other_versions=ARRAY(SELECT generate_series(1,75)::bigint) || ARRAY[77::bigint]
            OR (cardinality(other_versions) BETWEEN 73 AND 75
                AND other_versions=ARRAY(SELECT generate_series(1,cardinality(other_versions)-1)::bigint) || ARRAY[76::bigint])
            -- The payroll branch retained its 00071 baseline before receiving role dates (00072).
            OR other_versions=ARRAY(SELECT generate_series(1,71)::bigint) || ARRAY[73::bigint]
            OR other_versions=ARRAY(SELECT generate_series(1,71)::bigint) || ARRAY[73::bigint,74::bigint]
            OR other_versions=ARRAY(SELECT generate_series(1,71)::bigint) || ARRAY[73::bigint,74::bigint,75::bigint]
            OR other_versions=ARRAY(SELECT generate_series(1,71)::bigint) || ARRAY[73::bigint,74::bigint,75::bigint,77::bigint]
            OR (cardinality(other_versions) BETWEEN 2 AND 79 AND other_versions=ARRAY(SELECT generate_series(1,cardinality(other_versions))::bigint))
            OR other_versions=ARRAY(SELECT generate_series(1,66)::bigint) || ARRAY[69::bigint]
            OR other_versions=ARRAY(SELECT generate_series(1,67)::bigint) || ARRAY[69::bigint]
            OR other_versions=ARRAY(SELECT generate_series(1,68)::bigint) || ARRAY[70::bigint]
            -- Catalog deletion shipped on 66 plus 69. The upgrader may already have filled 67 or 68.
            OR other_versions=ARRAY(SELECT generate_series(1,66)::bigint) || ARRAY[69::bigint,71::bigint]
            OR other_versions=ARRAY(SELECT generate_series(1,67)::bigint) || ARRAY[69::bigint,71::bigint]
            OR other_versions=ARRAY(SELECT generate_series(1,69)::bigint) || ARRAY[71::bigint]
            -- The audit release shipped 66 on 64 before address revision links at 65.
            OR other_versions=ARRAY(SELECT generate_series(1,64)::bigint) || ARRAY[66::bigint]
            -- The security installation reached 64 before the salary release at 63.
            OR (other_versions=ARRAY(SELECT generate_series(1,62)::bigint) || ARRAY[64::bigint]
                AND NOT EXISTS (SELECT FROM unnest(`+basePayRelations+`) rel WHERE to_regclass(rel) IS NOT NULL))
            -- Address-type releases 61 and 62 shipped on 58. A retry may already contain 59.
            OR (other_last IN (61,62) AND 61=ANY(other_versions)
                AND array_remove(array_remove(other_versions,61::bigint),62::bigint) IN
                    (ARRAY(SELECT generate_series(1,58)::bigint), ARRAY(SELECT generate_series(1,59)::bigint))
                AND (59=ANY(other_versions) OR to_regnamespace('compensation') IS NULL)
                AND to_regnamespace('configuration') IS NULL)
            -- e shipped 32 (then 33) on 28. A retry may already have installed 29 or 30.
            OR (other_versions=ARRAY(SELECT generate_series(1,person_prefix)::bigint) || ARRAY(SELECT generate_series(32,least(other_last,33))::bigint)
                AND person_prefix BETWEEN 28 AND 30 AND other_last IN (32,33)
                AND (person_prefix>=29 OR to_regclass('personnel.person') IS NULL)
                AND (person_prefix>=30 OR to_regclass('personnel.current_document_number') IS NULL)
                AND to_regclass('personnel.document_payload') IS NULL)
            -- f applied 36, then 38, on 31+34. Allow only known backfill and retry steps.
            OR (other_last IN (36,38) AND array_remove(other_versions,38::bigint) IN (ARRAY(SELECT generate_series(1,31)::bigint) || ARRAY[34::bigint,36::bigint], ARRAY(SELECT generate_series(1,32)::bigint) || ARRAY[34::bigint,36::bigint], ARRAY(SELECT generate_series(1,34)::bigint) || ARRAY[36::bigint])
                AND to_regclass('staffing.hire_rule_source') IS NULL
                AND (other_last=36 OR to_regclass('staffing.employment_primary') IS NULL))
            OR (other_last=38 AND other_versions=ARRAY(SELECT generate_series(1,36)::bigint) || ARRAY[38::bigint]
                AND to_regclass('staffing.employment_primary') IS NULL)
            -- f shipped 34 on 31. A retry may already have installed 32.
            OR (other_last=34 AND other_versions=ARRAY(SELECT generate_series(1,cardinality(other_versions)-1)::bigint) || ARRAY[34::bigint]
                AND cardinality(other_versions) IN (32,33)
                AND (32=ANY(other_versions) OR to_regclass('organization.legal_purpose_source') IS NULL)
                AND to_regclass('organization.legal_purpose_terminal') IS NULL)
          )))
          -- Old statutory originals and their typed successors are mutually exclusive.
          AND NOT EXISTS (SELECT FROM (VALUES ('tax.assessment','gross_cents'),('contribution.obligation','employer_cents')) b(rel,other)
            CROSS JOIN LATERAL (VALUES ('fact','jsonb',75=ANY(versions) AND NOT 92=ANY(versions)),
              ('previous_revision','uuid',92=ANY(versions)),('assignment_id','uuid',92=ANY(versions)),
              ('authority_id','uuid',92=ANY(versions)),('region','text',92=ANY(versions)),('evidence','text',92=ANY(versions)),
              ('basis_kind','text',92=ANY(versions)),('operator_name','text',92=ANY(versions)),
              ('amount_cents','bigint',92=ANY(versions)),(b.other,'bigint',92=ANY(versions)),
              ('authority_use_count','integer',92=ANY(versions))) c(name,typ,required)
            LEFT JOIN pg_attribute a ON a.attrelid=to_regclass(b.rel) AND a.attname=c.name AND NOT a.attisdropped
            WHERE CASE WHEN c.required THEN a.atttypid IS DISTINCT FROM c.typ::regtype ELSE a.attname IS NOT NULL END)
          AND NOT EXISTS (SELECT FROM unnest(ARRAY['tax.assessment','contribution.obligation']) b(rel)
            WHERE (92=ANY(versions)) <> (to_regclass(rel||'_authority_use') IS NOT NULL)
               OR (92=ANY(versions)) <> EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass(rel) AND tgname='complete_authority_uses' AND tgenabled='O')
               OR (92=ANY(versions)) <> EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass(rel||'_authority_use') AND tgname='immutable_authority_use' AND tgenabled='O'))
          AND NOT EXISTS (SELECT FROM unnest(ARRAY['tax.assessment_authority_use','contribution.obligation_authority_use']) b(rel)
            CROSS JOIN (VALUES ('instance_id','uuid'),('revision','uuid'),('position','integer'),('use_count','integer'),
                ('purpose_version','uuid'),('declaration_revision','uuid')) c(name,typ)
            LEFT JOIN pg_attribute a ON a.attrelid=to_regclass(b.rel) AND a.attname=c.name AND NOT a.attisdropped
            WHERE CASE WHEN 92=ANY(versions) THEN a.atttypid IS DISTINCT FROM c.typ::regtype OR NOT a.attnotnull ELSE a.attname IS NOT NULL END)
          AND NOT EXISTS (SELECT FROM (VALUES ('payment.attempt','lines',75,'line_count','payment.attempt_line'),
            ('payment.command_receipt','fact',75,'history_count','payment.receipt_observation'),
            ('payment.settlement_inbox','payees',77,'payee_count','payment.settlement_payee'),
            ('cost.journal','fact',75,'entry_count','cost.journal_entry'),
            ('cost.command_receipt','fact',75,'journal_id','cost.posting_receipt'),
            ('cost.settlement_inbox','amounts',77,'amount_count','cost.settlement_amount')) b(rel,legacy,origin,col,detail)
            WHERE (origin=ANY(versions) AND NOT 101=ANY(versions))<>EXISTS(SELECT FROM pg_attribute
               WHERE attrelid=to_regclass(rel) AND attname=legacy AND NOT attisdropped AND atttypid='jsonb'::regtype)
               OR (101=ANY(versions))<>EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass(rel) AND attname=col AND NOT attisdropped
                  AND atttypid=CASE WHEN col='journal_id' THEN 'uuid'::regtype ELSE 'integer'::regtype END)
               OR (col<>'journal_id' AND (101=ANY(versions))<>EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass(detail) AND tgname='immutable_fact' AND tgenabled='O')))
          AND NOT EXISTS (SELECT FROM (VALUES
            ('payment.receipt_line','credited_cents','bigint'),('payment.receipt_line','returned_cents','bigint'),
            ('payment.receipt_observation','attempt_id','uuid'),('payment.receipt_observation','recovery_id','uuid'),
            ('payment.attempt_line','line_id','uuid'),('payment.settlement_payee','cents','bigint'),
            ('cost.settlement_amount','item','text'),('cost.journal_entry','previous_journal','uuid'),
            ('cost.journal_entry','delta_cents','bigint'),('cost.command_receipt','posting_journal_id','uuid')
            ) c(rel,col,typ) WHERE (101=ANY(versions))<>EXISTS (SELECT FROM pg_attribute
                WHERE attrelid=to_regclass(rel) AND attname=col AND atttypid=typ::regtype AND NOT attisdropped))
          AND NOT EXISTS (SELECT FROM unnest(ARRAY['payment.attempt','payment.settlement_inbox','payment.command_receipt',
                'cost.journal','cost.settlement_inbox']) t(rel) WHERE (101=ANY(versions))<>EXISTS
            (SELECT FROM pg_trigger WHERE tgrelid=to_regclass(rel) AND tgname='complete_members' AND tgenabled='O'
              AND tgdeferrable AND tginitdeferred))
          AND NOT EXISTS (SELECT FROM (VALUES ('payroll.inbox','envelope',70,'payroll.received_delivery'),
            ('payroll.adoption','mappings',70,'payroll.adoption_basis'),('payroll.bonus_adoption','fact',78,'payroll.adopted_bonus'))
            r(rel,col,origin,typed) WHERE (origin=ANY(versions) AND NOT 106=ANY(versions))<>EXISTS
              (SELECT FROM pg_attribute WHERE attrelid=to_regclass(rel) AND attname=col AND atttypid='jsonb'::regtype AND NOT attisdropped)
            OR (106=ANY(versions))<>EXISTS (SELECT FROM pg_trigger WHERE tgrelid=to_regclass(typed) AND tgname='immutable_fact' AND tgenabled='O'))
          AND NOT EXISTS (SELECT FROM (VALUES ('payroll.received_delivery_part','plan_source','uuid'),
            ('payroll.adopted_mapping','revision','uuid'),('payroll.adopted_bonus','amount_cents','bigint')) c(rel,col,typ)
            WHERE (106=ANY(versions))<>EXISTS (SELECT FROM pg_attribute WHERE attrelid=to_regclass(rel) AND attname=col AND atttypid=typ::regtype AND NOT attisdropped))
          AND NOT EXISTS (SELECT FROM (VALUES ('payroll.group_revision','details','payroll.group_original'),
            ('payroll.membership_revision','details','payroll.membership_original'),('payroll.setup_receipt','result','payroll.membership_share'))
            r(rel,col,typed) WHERE (73=ANY(versions) AND NOT 107=ANY(versions))<>EXISTS (SELECT FROM pg_attribute WHERE attrelid=to_regclass(rel)
              AND attname=col AND atttypid='jsonb'::regtype AND NOT attisdropped) OR (107=ANY(versions))<>(to_regclass(typed) IS NOT NULL))
          AND NOT EXISTS (SELECT FROM (VALUES ('payroll.trial','result',70,'payroll.trial_original'),
            ('payroll.settlement_candidate','fact',75,'payroll.candidate_trial'),('payroll.sealed_result','fact',75,'payroll.seal_original'),
            ('payroll.payslip','fact',75,'payroll.slip_original'),('payroll.settlement_receipt','fact',75,'payroll.candidate_net'))
            r(rel,col,origin,typed) WHERE (origin=ANY(versions) AND NOT 108=ANY(versions))<>EXISTS (SELECT FROM pg_attribute WHERE attrelid=to_regclass(rel)
              AND attname=col AND atttypid='jsonb'::regtype AND NOT attisdropped) OR (108=ANY(versions))<>(to_regclass(typed) IS NOT NULL))
          AND NOT EXISTS (SELECT FROM (VALUES ('access.assignment_input','input_selection_owner'),
            ('access.query_target','complete_query_selection')) safeguard(rel,name)
            WHERE (109=ANY(versions))<>EXISTS (SELECT FROM pg_trigger WHERE tgrelid=to_regclass(rel)
              AND tgname=name AND tgenabled='O' AND tgdeferrable AND tginitdeferred))
          AND (111=ANY(versions))=(to_regprocedure('access.read_subject_grants(uuid,uuid)') IS NOT NULL)
          AND NOT EXISTS (SELECT FROM unnest(ARRAY['quote_amount','quote_currency','quote_frequency']) col
            WHERE (112=ANY(versions))<>EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('recruiting.published_terms')
                AND attname=col AND atttypid='text'::regtype AND NOT attisdropped))
          AND NOT EXISTS (SELECT FROM (VALUES ('recruiting.published_terms','complete_offer_quote'),
                ('access.offer_grant','offer_grant_scoped_action')) c(rel,name)
            WHERE (112=ANY(versions))<>EXISTS(SELECT FROM pg_constraint
                WHERE conrelid=to_regclass(rel) AND conname=name AND contype='c' AND convalidated))
          AND (NOT (113=ANY(versions)) OR (102=ANY(versions) AND 112=ANY(versions)))
          AND NOT EXISTS (SELECT FROM (VALUES
            ('compensation.award_accepted_offer_source','offer_id','uuid'),
            ('compensation.award_accepted_offer_source','handoff_version','uuid'),
            ('compensation.award_accepted_offer_source','hire_action','uuid'),
            ('compensation.award_accepted_offer_source','hire_revision','uuid'),
            ('compensation.award_accepted_offer_source','accepted_revision','uuid'),
            ('compensation.award_accepted_offer_source','confirmation_revision','uuid'),
            ('compensation.award_offer_confirmation','difference','text'),
            ('compensation.award_offer_confirmation','reason','text')) source(rel,col,typ)
            WHERE (113=ANY(versions))<>EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass(rel)
              AND attname=col AND atttypid=typ::regtype AND NOT attisdropped))
          AND NOT EXISTS (
            SELECT FROM (VALUES ('compensation.award_accepted_offer_source','immutable_offer_source'),
                                ('compensation.award_offer_confirmation','immutable_offer_confirmation')) fact(rel,guard)
            WHERE (113=ANY(versions))<>(to_regclass(rel) IS NOT NULL)
               OR (113=ANY(versions))<>EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass(rel)
                  AND tgname=guard AND tgenabled='O' AND tgfoid=to_regprocedure('compensation.immutable_fact()')))
          AND (58=ANY(versions) AND NOT 109=ANY(versions))=EXISTS (SELECT FROM pg_attribute
            WHERE attrelid=to_regclass('access.grant_revision') AND attname='command' AND atttypid='jsonb'::regtype AND NOT attisdropped)
          AND NOT EXISTS (SELECT FROM (VALUES ('access.salary_selection','plan_mode','text'),
            ('access.assignment_input','valid_from_present','boolean'),('access.assignment_input','valid_until_present','boolean'),
            ('access.assignment_input','salary_selection_present','boolean'),('access.assignment_input','payroll_selection_present','boolean'),('access.attribution_selection','payer_id','uuid'),
            ('access.attribution_group','id','uuid'),('access.assignment_input','expected_revision','bigint'),
            ('access.grant_assignment','attribution_selection_id','uuid'),('access.management_mandate','salary_selection_id','uuid'),
            ('access.management_mandate','attribution_selection_id','uuid'),('access.query_target','salary_selection_id','uuid')) b(rel,col,typ)
            WHERE (109=ANY(versions))<>EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass(rel) AND attname=col AND atttypid=typ::regtype AND NOT attisdropped))
          AND NOT EXISTS (
              SELECT FROM (VALUES ('job',17),('position',21)) k(name,first_version)
              CROSS JOIN (VALUES ('','head'),('_source','snapshot'),('_source','operation'),('_source','operator'),
                  ('_revision','fact'),('_read','fact'),('_terminal','result'),('_selection','query'),('_outbox','event')) c(suffix,field)
              LEFT JOIN pg_attribute a ON a.attrelid=to_regclass('staffing.'||k.name||c.suffix) AND a.attname=c.field AND NOT a.attisdropped
              WHERE CASE WHEN k.first_version=ANY(versions) AND NOT 105=ANY(versions)
                         THEN a.attname IS NULL OR a.atttypid<>'jsonb'::regtype OR NOT a.attnotnull
                         ELSE a.attname IS NOT NULL END)
          AND NOT EXISTS (
              SELECT FROM (VALUES ('job'),('position')) k(name)
              CROSS JOIN (VALUES ('_source_member'),('_requested_grade'),('_publication'),('_record_details'),('_current_record'),
                  ('_publication_event'),('_receipt'),('_selection_criteria'),('_submission_details'),('_published_head')) r(suffix)
              WHERE (105=ANY(versions))<>(to_regclass('staffing.'||k.name||r.suffix) IS NOT NULL))
          AND NOT EXISTS (
              SELECT FROM (VALUES ('job'),('position')) k(name)
              CROSS JOIN (VALUES ('_source','catalog_operation_fields'),('_source','catalog_operator_fields'),
                  ('_revision','_revision_fields'),('_terminal','catalog_receipt_fields'),('_selection','catalog_selection_fields')) f(rel,func)
              LEFT JOIN pg_proc p ON p.oid=to_regprocedure('staffing.'||
                  CASE WHEN f.func='_revision_fields' THEN k.name||f.func ELSE f.func END||'(jsonb)')
              WHERE CASE WHEN 105=ANY(versions) THEN p.oid IS NULL OR EXISTS (
                  SELECT FROM unnest(p.proargnames,p.proallargtypes,p.proargmodes) fields(name,kind,mode)
                  LEFT JOIN pg_attribute a ON a.attrelid=to_regclass('staffing.'||k.name||f.rel) AND a.attname=fields.name AND NOT a.attisdropped
                  WHERE fields.mode='t' AND (a.attname IS NULL OR a.atttypid<>fields.kind))
                  ELSE p.oid IS NOT NULL END)
          AND NOT EXISTS (
              SELECT FROM (VALUES ('job'),('position')) k(name)
              CROSS JOIN (VALUES ('_source','timeline_recorded','boolean'),('_source_member','ordinal','integer'),
                  ('_source_member','revision','uuid'),('_requested_grade','grade_id','uuid'),('_outbox','event_type','text'),
                  ('_outbox','event_action','text'),('_read','revision','uuid')) c(rel,col,kind)
              LEFT JOIN pg_attribute a ON a.attrelid=to_regclass('staffing.'||k.name||c.rel) AND a.attname=c.col AND NOT a.attisdropped
              WHERE CASE WHEN 105=ANY(versions) THEN a.attname IS NULL OR a.atttypid<>c.kind::regtype ELSE a.attname IS NOT NULL END)
          AND NOT EXISTS (
              SELECT FROM (VALUES ('job'),('position')) k(name)
              CROSS JOIN (VALUES ('submitted_name_en','text',false),('submitted_name_en_present','boolean',true)) c(col,kind,required)
              LEFT JOIN pg_attribute a ON a.attrelid=to_regclass('staffing.'||k.name||'_source')
                  AND a.attname=c.col AND NOT a.attisdropped
              WHERE (110=ANY(versions) AND a.attname IS NULL)
                 OR ((to_regclass('staffing.'||k.name||'_submission_fields') IS NOT NULL)<>(a.attname IS NOT NULL))
                 OR (a.attname IS NOT NULL AND (NOT 105=ANY(versions) OR a.atttypid<>c.kind::regtype OR a.attnotnull<>c.required)))
          AND ((to_regclass('staffing.job_submission_fields') IS NULL)=(to_regclass('staffing.position_submission_fields') IS NULL))
          AND NOT EXISTS (
              SELECT FROM (VALUES ('job'),('position')) k(name)
              WHERE (110=ANY(versions))<>EXISTS(SELECT FROM pg_constraint
                  WHERE conrelid=to_regclass('staffing.'||k.name||'_source') AND conname=k.name||'_submitted_name_presence'
                      AND contype='c' AND convalidated)
                 OR (110=ANY(versions) AND to_regclass('staffing.'||k.name||'_submission_fields') IS NULL))
          AND NOT EXISTS (
              SELECT FROM (VALUES ('job'),('position')) k(name)
              CROSS JOIN (VALUES ('_source_member','immutable_member'),('_source_member','publication_seal'),
                  ('_requested_grade','immutable_member'),('_requested_grade','publication_seal'),('_outbox','publication_seal')) tr(rel,trig)
              WHERE (105=ANY(versions))<>EXISTS(SELECT FROM pg_trigger t WHERE t.tgrelid=to_regclass('staffing.'||k.name||tr.rel)
                  AND t.tgname=tr.trig AND t.tgenabled='O' AND NOT t.tgisinternal))
          AND NOT EXISTS (
              SELECT FROM (VALUES
                ('version','operator','jsonb',true,true),('outbox','event','jsonb',true,true),('terminal','result','jsonb',true,true),
                ('version','operator_subject_id','uuid',false,false),('version','operator_display_name','text',false,false),
                ('version','operator_login','text',false,false),('version','operator_kind','text',false,false),
                ('version','operator_identity_evidence','text',false,false),
                ('version','operator_display_name_present','boolean',false,true),('version','operator_login_present','boolean',false,true),
                ('outbox','event_type','text',false,false),('outbox','original_purpose','text',false,false),
                ('terminal','outcome','text',false,true),('terminal','hierarchy_id','uuid',false,false),
                ('terminal','source_id','uuid',false,false),('terminal','action','text',false,false),
                ('terminal','failure_status','integer',false,false),('terminal','failure_code','text',false,false),
                ('terminal','failure_message','text',false,false),('terminal','failure_field','text',false,false),
                ('terminal','original_purpose','text',false,false)) col(tbl,name,kind,legacy,required)
              LEFT JOIN pg_attribute a ON a.attrelid=to_regclass('staffing.position_hierarchy_' || col.tbl)
                AND a.attname=col.name AND NOT a.attisdropped
              WHERE CASE WHEN 22=ANY(versions) AND col.legacy<>(98=ANY(versions))
                         THEN a.attname IS NULL OR a.atttypid<>col.kind::regtype OR a.attnotnull<>col.required
                         ELSE a.attname IS NOT NULL END)
          AND (98=ANY(versions))=EXISTS(SELECT FROM pg_constraint WHERE
                conrelid=to_regclass('staffing.position_hierarchy_terminal') AND conname='hierarchy_receipt_source' AND convalidated)
          AND NOT EXISTS (
            SELECT FROM unnest(ARRAY['job_family','job_function']) d(tbl)
            CROSS JOIN (VALUES ('','head'),('_source','snapshot'),('_source','operation'),('_source','operator'),
                    ('_revision','fact'),('_read','fact'),('_selection','query'),('_outbox','event'),('_terminal','result')) legacy(suffix,col)
            LEFT JOIN pg_attribute a ON a.attrelid=to_regclass('staffing.'||d.tbl||legacy.suffix) AND a.attname=legacy.col AND NOT a.attisdropped
            WHERE CASE WHEN to_regclass('staffing.'||d.tbl) IS NOT NULL AND NOT 99=ANY(versions)
                THEN a.atttypid IS DISTINCT FROM 'jsonb'::regtype ELSE a.attname IS NOT NULL END)
          AND NOT EXISTS (
            SELECT FROM unnest(ARRAY['job_family','job_function']) d(tbl)
            CROSS JOIN (VALUES ('_source','member_count','integer'),('_source','created_xid','xid8'),('_source','action','text'),
                ('_source','operator_display_name','text'),('_source_member','record_id','uuid'),('_source_member','revision','uuid'),
                ('_source_member','ordinal','integer'),('_revision','effective_date','date'),('_revision','name_en','text'),
                ('_terminal','outcome','text'),('_selection','search_term','text')) col(suffix,name,typ)
            WHERE (99=ANY(versions)) <> EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('staffing.'||d.tbl||col.suffix)
                    AND attname=col.name AND atttypid=col.typ::regtype AND NOT attisdropped))
          -- Each transport reader declares the complete named SQL shape written by the application.
          AND NOT EXISTS (
            SELECT FROM (VALUES ('_revision','record'),('_source','operator'),('_source','command'),
                ('_terminal','receipt'),('_selection','query')) f(suffix,shape)
            LEFT JOIN pg_proc p ON p.oid=to_regprocedure('staffing.classification_'||f.shape||'_fields(jsonb)')
            WHERE (99=ANY(versions))<>(p.oid IS NOT NULL) OR EXISTS (
                SELECT FROM unnest(ARRAY['job_family','job_function']) d(tbl)
                CROSS JOIN unnest(p.proargnames,p.proallargtypes,p.proargmodes) col(name,typ,mode)
                LEFT JOIN pg_attribute a ON a.attrelid=to_regclass('staffing.'||d.tbl||f.suffix)
                    AND a.attname=col.name AND NOT a.attisdropped
                WHERE col.mode='t' AND a.atttypid IS DISTINCT FROM col.typ))
          AND NOT EXISTS (
            SELECT FROM unnest(ARRAY['job_family','job_function']) d(tbl)
            CROSS JOIN (VALUES ('_read','_source_member'),('_source_member','_source'),('_source_member','_revision')) f(suffix,target)
            WHERE (99=ANY(versions))<>EXISTS (SELECT FROM pg_constraint WHERE contype='f' AND convalidated
                AND conrelid=to_regclass('staffing.'||d.tbl||f.suffix) AND confrelid=to_regclass('staffing.'||d.tbl||f.target)))
          AND NOT EXISTS (
            SELECT FROM unnest(ARRAY['record','source','receipt','draft','member','identity','timeline','current','read','event']) v(name)
            WHERE (99=ANY(versions)) <> (to_regclass('staffing.classification_'||v.name) IS NOT NULL))
          AND NOT EXISTS (
            SELECT FROM unnest(ARRAY['job_family','job_function']) d(tbl)
            CROSS JOIN (VALUES ('_source_member','immutable_member','immutable_fact'),('_source_member','sealed_member','classification_seal_member'),
                ('_source','complete_members','classification_complete_source')) t(suffix,name,fn)
            WHERE (99=ANY(versions)) <> EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('staffing.'||d.tbl||t.suffix)
                AND tgname=t.name AND tgenabled='O' AND tgfoid=to_regprocedure('staffing.'||t.fn||'()')))
          AND NOT EXISTS (
              SELECT FROM (VALUES ('fact','jsonb',true),('person_category','text',false),
                ('assignment_purpose','text',false),('assignment_mode','text',false)) col(name,kind,legacy)
              LEFT JOIN pg_attribute a ON a.attrelid=to_regclass('staffing.assignment_policy_member')
                AND a.attname=col.name AND NOT a.attisdropped
              WHERE CASE WHEN 32=ANY(versions) AND col.legacy<>(93=ANY(versions))
                         THEN a.attname IS NULL OR a.atttypid<>col.kind::regtype OR NOT a.attnotnull
                         ELSE a.attname IS NOT NULL END)
          AND (93=ANY(versions)) = EXISTS(SELECT FROM pg_constraint
              WHERE conrelid=to_regclass('staffing.assignment_policy_member') AND conname='assignment_policy_values' AND convalidated)
          -- tgtype 25 is the AFTER ROW trigger for UPDATE and DELETE.
          AND (NOT (97=ANY(versions)) OR 91=ANY(versions))
          AND NOT EXISTS (SELECT FROM (VALUES ('grade',18),('grade_ladder',19)) base(rel,version)
           CROSS JOIN (VALUES ('','head'),('_source','snapshot'),('_source','operator'),('_source','operation'),('_revision','fact'),
                              ('_read','fact'),('_terminal','result'),('_outbox','event'),('_selection','query')) old(suffix,col)
           WHERE base.version=ANY(versions) AND (97=ANY(versions))=EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('staffing.'||rel||suffix)
            AND attname=col AND atttypid='jsonb'::regtype AND NOT attisdropped))
          AND NOT EXISTS (SELECT FROM (VALUES ('grade'),('grade_ladder')) base(rel)
           CROSS JOIN (VALUES ('_source_record','immutable_member'),('_source_record','sealed_member'),('_command_grade','immutable_operand'),
                              ('_command_grade','sealed_member')) guard(suffix,trig)
           WHERE (97=ANY(versions)) <> EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('staffing.'||rel||suffix)
             AND tgname=trig AND tgenabled='O' AND (trig<>'sealed_member' OR (tgtype=4 AND tgnewtable='inserted_members'))
             AND tgfoid=CASE WHEN trig='sealed_member' THEN to_regprocedure('staffing.seal_grade_source_member()')
             ELSE to_regprocedure('staffing.immutable_fact()') END))
          AND NOT EXISTS (SELECT FROM (VALUES ('grade'),('grade_ladder')) base(rel)
           CROSS JOIN (VALUES ('_command_grade','submitted_spelling','text'),('_read','revision','uuid'),('_revision','effective_date','date'),('_revision','name','text'),('_source','created_xid','xid8'),
             ('_terminal','selected_revision','uuid'),('_source','input_action','text'),('_outbox','event_type','text'),('_selection','filter_field','text')) required(suffix,col,typ)
           WHERE (97=ANY(versions)) <> EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('staffing.'||rel||suffix)
             AND attname=col AND atttypid=typ::regtype AND NOT attisdropped))
          AND NOT EXISTS (SELECT FROM (VALUES ('grade_current'),('grade_ladder_current'),('grade_current_record'),
             ('grade_ladder_current_record'),('grade_timeline'),('grade_ladder_timeline'),('grade_source_history'),('grade_receipt_history'),('grade_revision_history'),('grade_selection_query')) required(rel)
             WHERE (97=ANY(versions)) <> EXISTS(SELECT FROM pg_class WHERE oid=to_regclass('staffing.'||rel) AND relkind='v'))
          AND NOT EXISTS (SELECT FROM (VALUES ('grade_timeline'),('grade_ladder_timeline')) required(rel)
             WHERE 97=ANY(versions) AND has_table_privilege('chnhcm_app',to_regclass('staffing.'||rel),'SELECT') IS DISTINCT FROM true)
          AND NOT EXISTS (SELECT FROM (VALUES ('grade'),('grade_ladder')) base(rel)
             WHERE (97=ANY(versions)) <> EXISTS(SELECT FROM pg_constraint WHERE contype='f' AND convalidated AND condeferrable
               AND conrelid=to_regclass('staffing.'||rel||'_read') AND confrelid=to_regclass('staffing.'||rel||'_source_record')
               AND cardinality(conkey)=5))
          AND NOT EXISTS (SELECT FROM (VALUES ('quota_source','snapshot'),('quota_source','operator'),('quota_outbox','event'),('quota_terminal','result')) old(rel,col)
            WHERE 28=ANY(versions) AND (91=ANY(versions))=EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('staffing.'||rel)
            AND attname=col AND atttypid='jsonb'::regtype AND NOT attisdropped))
          AND NOT EXISTS (SELECT FROM (VALUES ('quota_source_record','immutable_record'),('quota_terminal_change','immutable_change'),
            ('quota_original_record','immutable_original'),('quota_original_source','immutable_original')) required(rel,trig)
            WHERE (91=ANY(versions)) <> EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('staffing.'||rel) AND tgname=trig
            AND tgenabled='O' AND tgfoid=to_regprocedure('staffing.immutable_fact()')))
          AND NOT EXISTS (SELECT FROM (VALUES ('quota_source_record','sealed_source_record'),('quota_terminal_change','sealed_receipt_change')) required(rel,trig)
            WHERE (91=ANY(versions)) <> EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('staffing.'||rel) AND tgname=trig
            AND tgenabled='O' AND tgfoid=to_regprocedure('staffing.seal_quota_detail()')))
          AND NOT EXISTS (SELECT FROM (VALUES ('quota_source','position_source','uuid'),('quota_source','operator_subject','uuid'),
            ('quota_source','operator_name','text'),('quota_source_record','amount','bigint'),('quota_source_record','effective_date','date'),
            ('quota_original_record','period','daterange'),('quota_outbox','event_type','text'),('quota_outbox','target_id','uuid'),
            ('quota_terminal','result_kind','text'),('quota_terminal_change','ordinal','integer')) required(rel,col,typ)
            WHERE 91=ANY(versions) AND NOT EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('staffing.'||rel)
            AND attname=col AND atttypid=typ::regtype AND NOT attisdropped))
          AND (91=ANY(versions))=(to_regclass('staffing.quota_source_history') IS NOT NULL AND to_regclass('staffing.quota_receipt') IS NOT NULL)
          AND (88=ANY(versions))=EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('access.management_mandate')
            AND tgname='immutable_management_mandate' AND tgtype=25 AND tgenabled='O' AND tgfoid=to_regprocedure('access.protect_management_mandate()'))
          AND (86=ANY(versions))=EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('access.management_mandate') AND tgname='population_mandate' AND tgenabled='O')
          AND (86=ANY(versions))=(to_regprocedure('access.valid_pre_population_permission(uuid,text,uuid,text,text[],text[])') IS NOT NULL)
          AND (115=ANY(versions))=(to_regclass('organization.department_management_period') IS NOT NULL)
          AND (115=ANY(versions))=(to_regprocedure('organization.department_management_bu_at(uuid,uuid,date,uuid)') IS NOT NULL)
          AND NOT EXISTS(SELECT FROM unnest(ARRAY['department_management_cutover','department_management_policy']) name
              WHERE (115=ANY(versions))<>(to_regclass('organization.'||name) IS NOT NULL)
                 OR (115=ANY(versions))<>EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('organization.'||name)
                     AND tgname='immutable_fact' AND tgfoid=to_regprocedure('organization.immutable_history()') AND tgenabled='O'))
          AND NOT EXISTS (SELECT FROM unnest(ARRAY['hr_management_item','hr_management_revision','hr_management_publication','hr_management_member','hr_management_head']) rel
            WHERE (116=ANY(versions)) <> (to_regclass('organization.' || rel) IS NOT NULL))
          AND (NOT (116=ANY(versions)) OR NOT EXISTS (
            SELECT FROM unnest(ARRAY['hr_management_item','hr_management_revision','hr_management_publication','hr_management_member']) rel
            WHERE NOT EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('organization.' || rel)
              AND tgname='immutable_' || rel AND tgtype=27 AND tgenabled='O' AND tgfoid=to_regprocedure('organization.immutable_history()'))))
          AND (126=ANY(versions))=EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('payroll.trial_element_eligibility')
              AND tgname='immutable_fact' AND tgtype=27 AND tgenabled='O' AND tgfoid=to_regprocedure('payroll.immutable_fact()'))
          AND (126=ANY(versions))=EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('payroll.membership_share')
              AND attname='eligibility' AND atttypid='text'::regtype AND NOT attisdropped)
          AND NOT EXISTS (SELECT FROM unnest(ARRAY['calculation_program','calculation_program_revision','calculation_program_receipt',
              'calculation_rounding','calculation_rule','calculation_basis_reference','calculation_band','calculation_month',
              'calculation_calendar_exclusion','calculation_payer_option','calculation_payer_receipt','once_input','once_input_revision','once_input_attribution',
              'once_input_receipt','once_input_batch','once_input_batch_item','once_input_batch_outcome','trial_calculation',
              'trial_calculation_value','trial_calculation_basis_line','trial_configuration','trial_calculation_decision',
              'benefit_deduction_receipt','benefit_deduction_adoption','trial_benefit_deduction']) rel
              WHERE (129=ANY(versions))<>(to_regclass('payroll.'||rel) IS NOT NULL)
                 OR (129=ANY(versions))<>EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('payroll.'||rel)
                    AND tgname='immutable_fact' AND tgtype=27 AND tgenabled='O' AND tgfoid=to_regprocedure('payroll.immutable_fact()')))
          AND (129=ANY(versions))=(to_regclass('payroll.calculation_program_period') IS NOT NULL)
          AND (129=ANY(versions))=(to_regclass('payroll.calculation_payer_period') IS NOT NULL)
          AND (129=ANY(versions))=(to_regclass('payroll.once_input_current') IS NOT NULL)
          AND (129=ANY(versions))=EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('payroll.once_input_attribution')
            AND attname='prior_effect_calendar_revision' AND atttypid='uuid'::regtype AND NOT attnotnull AND NOT attisdropped)
          AND (129=ANY(versions))=(to_regprocedure('payroll.trial_base_original_result(uuid,uuid)') IS NOT NULL)
          AND (129=ANY(versions))=EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('payroll.calculation_rule')
            AND attname='source_component_id' AND atttypid='uuid'::regtype AND NOT attisdropped)
          AND (129=ANY(versions))=EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('payroll.trial_calculation_decision')
            AND attname='adopted_amount_affected' AND atttypid='boolean'::regtype AND attnotnull AND NOT attisdropped)
          AND (125=ANY(versions))=(to_regclass('analytics.hr_report_request_outcome') IS NOT NULL)
          AND (125=ANY(versions))=EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('analytics.hr_report_request_outcome')
              AND tgname='immutable_original' AND tgtype=27 AND tgqual IS NULL AND tgattr=''::int2vector
              AND tgfoid=to_regprocedure('analytics.protect_report_original()') AND tgenabled='O')
          AND NOT EXISTS (SELECT FROM unnest(ARRAY['hr_report','hr_report_member','hr_report_receipt','hr_report_export','hr_report_scope']) AS tbl(name)
            WHERE (122=ANY(versions))<>(to_regclass('analytics.'||tbl.name) IS NOT NULL)
               OR (122=ANY(versions))<>EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('analytics.'||tbl.name)
                  AND tgname='immutable_original' AND tgenabled='O' AND tgtype=27 AND tgqual IS NULL AND tgattr=''::int2vector
                  AND tgfoid=to_regprocedure('analytics.protect_report_original()')))
          AND (119=ANY(versions))=(to_regclass('organization.hr_management_request_closure') IS NOT NULL)
          AND (119=ANY(versions))=EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('organization.hr_management_request_closure') AND tgname='immutable_hr_management_request_closure' AND tgenabled='O')
          AND (116=ANY(versions))=EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('organization.hr_management_member') AND tgname='seal_hr_management_member' AND tgenabled='O')
          AND (114=ANY(versions))=(to_regprocedure('access.valid_pre_group_settlement_permission(uuid,text,uuid,text,text[],text[])') IS NOT NULL)
          AND NOT EXISTS (SELECT FROM unnest(ARRAY['hr_service_head','hr_service_member','hr_service_revision','hr_service_catalog_adoption','hr_service_not_applied','contract_hr_service']) rel
            WHERE (118=ANY(versions))<>(to_regclass('staffing.'||rel) IS NOT NULL))
          AND NOT EXISTS (SELECT FROM (VALUES
              ('hr_service_head','employment_id','uuid'),('hr_service_head','version','uuid'),
              ('hr_service_head','owner_id','uuid'),('hr_service_head','is_term','boolean'),
              ('hr_service_member','revision','uuid'),('hr_service_revision','period','daterange'),
              ('hr_service_catalog_adoption','publication','uuid'),('hr_service_catalog_adoption','period','daterange'),
              ('contract_hr_service','service_revision','uuid'),('contract_hr_service','service_publication','uuid')
            ) field(rel,col,typ) WHERE (118=ANY(versions))<>EXISTS(SELECT FROM pg_attribute
              WHERE attrelid=to_regclass('staffing.'||rel) AND attname=col AND atttypid=typ::regtype AND NOT attisdropped))
          AND NOT EXISTS (SELECT FROM unnest(ARRAY['hr_service_revision','hr_service_not_applied','hr_service_catalog_adoption','contract_hr_service']) rel
            WHERE (118=ANY(versions))<>EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('staffing.'||rel)
              AND tgname='immutable_fact' AND tgtype=27 AND tgenabled='O' AND tgfoid=to_regprocedure('staffing.immutable_fact()')))
          AND NOT EXISTS (SELECT FROM unnest(ARRAY['employment','assignment']) rel
            WHERE (118=ANY(versions))<>EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('staffing.'||rel)
              AND tgname='initialize_hr_service_head' AND tgtype=5 AND tgenabled='O' AND tgfoid=to_regprocedure('staffing.initialize_hr_service_head()')))
          AND (124=ANY(versions))=(to_regclass('compensation.bonus_roster_hr_service') IS NOT NULL)
          AND (124=ANY(versions))=(to_regclass('compensation.bonus_roster_hr_service_source') IS NOT NULL)
          AND (124=ANY(versions))=(to_regprocedure('compensation.bonus_roster_fields(compensation.bonus_roster)') IS NOT NULL)
          AND (NOT (124=ANY(versions)) OR to_regprocedure('compensation.bonus_roster_basis(compensation.bonus_roster)') IS NOT NULL)
          AND (123=ANY(versions))=(to_regclass('compensation.allowance_hr_service_subject') IS NOT NULL)
          AND (121=ANY(versions))=(to_regclass('compensation.award_hr_service_adoption') IS NOT NULL)
          AND (121=ANY(versions))=EXISTS(SELECT FROM pg_proc WHERE pronamespace=to_regnamespace('compensation')
            AND proname='award_hr_service_original' AND pronargs=1 AND proargtypes[0]=to_regtype('compensation.award_revision')
            AND prorettype='jsonb'::regtype)
          AND NOT EXISTS (SELECT FROM (VALUES
            (121,'award_hr_service_adoption','immutable_award_hr_service'),
            (123,'allowance_hr_service_subject','immutable_allowance_hr_service'),
            (124,'bonus_roster_hr_service','immutable_bonus_hr_service'),
            (124,'bonus_roster_hr_service_source','immutable_bonus_hr_service_source')) expected(version,rel,trig)
            WHERE (expected.version=ANY(versions))<>EXISTS(SELECT FROM pg_trigger
              WHERE tgrelid=to_regclass('compensation.'||expected.rel) AND tgname=expected.trig
                AND tgenabled='O' AND tgtype=27 AND tgqual IS NULL AND tgattr=''::int2vector
                AND tgfoid=to_regprocedure('compensation.immutable_fact()')))
          AND (120=ANY(versions))=(to_regprocedure('access.valid_pre_pay_source_permission(uuid,text,uuid,text,text[],text[])') IS NOT NULL)
          AND (127=ANY(versions))=(to_regprocedure('access.valid_pre_payroll_input_permission(uuid,text,uuid,text,text[],text[])') IS NOT NULL)
          AND (130=ANY(versions))=(to_regprocedure('access.valid_pre_benefit_enrollment_permission(uuid,text,uuid,text,text[],text[])') IS NOT NULL)
          AND NOT EXISTS (SELECT FROM (VALUES
            ('source_record','instance_id:uuid! id:uuid! revision:uuid! previous:uuid category:text! operation:text! authority_id:uuid! period:daterange! subject_id:uuid! recorded_at:timestamptz!'),
            ('source_purpose_use','instance_id:uuid! revision:uuid! purpose_role:text! period:daterange! entity_version:uuid! entity_revision:uuid! purpose_version:uuid! declaration_revision:uuid!'),
            ('policy','instance_id:uuid! revision:uuid! kind:text! region:text! published:date! reference:text! lower_cents:bigint! upper_cents:bigint! employee_bps:int! employer_bps:int!'),
            ('agency_account','instance_id:uuid! revision:uuid! employer_id:uuid! region:text! scheme:text! code:text! name:text! unit_bps:int!'),
            ('enrollment','instance_id:uuid! revision:uuid! account_id:uuid! account_version:uuid! person_id:uuid! employment_id:uuid! assignment_id:uuid! assignment_source:uuid! kind:text! eligibility:text! income_source:uuid! income_year:int! declared_cents:bigint!'),
            ('proof','instance_id:uuid! revision:uuid! enrollment_id:uuid! enrollment_version:uuid! origin:text! event_id:text! line_id:text! source_version:text! status:text! business_day:date! amount_cents:bigint!'),
            ('command_receipt','instance_id:uuid! subject_id:uuid! request_id:uuid! action:text! object_id:uuid! revision:uuid! digest:bytea! recorded_at:timestamptz!'),
            ('regular_assessment','instance_id:uuid! revision:uuid! person_version:uuid!'),
            ('assignment_use','instance_id:uuid! revision:uuid! assignment_id:uuid! assignment_source:uuid! employment_id:uuid! employer_id:uuid! bu_id:uuid location_id:uuid period:daterange! entity_version:uuid! entity_revision:uuid! purpose_version:uuid! declaration_revision:uuid! bindings:uuid[]!'),
            ('obligation_account','instance_id:uuid! id:uuid! authority_id:uuid! person_id:uuid! region:text! kind:text! month:date! currency:text! account_id:uuid!'),
            ('obligation_line','instance_id:uuid! summary_revision:uuid! obligation_id:uuid! revision:uuid! previous:uuid enrollment_version:uuid! policy_version:uuid! base_version:uuid! proof_version:uuid base_cents:bigint! employee_cents:bigint! employer_cents:bigint! delta_cents:bigint! employer_delta_cents:bigint! payroll_cents:bigint! collected_cents:bigint! reserved_cents:bigint!'),
            ('collection','instance_id:uuid! id:uuid! obligation_id:uuid! revision:uuid! source_kind:text! movement_id:uuid! source_line:uuid! original_id:uuid cents:bigint!'),
            ('reservation_review','instance_id:uuid! reservation_id:uuid! revision:uuid!'),
            ('regular_adoption','instance_id:uuid! result_id:uuid! revision:uuid! proposal_id:uuid! proposal_version:uuid! assignment_id:uuid! pay_line:uuid! reversal:boolean!'),
            ('adoption_line','instance_id:uuid! result_id:uuid! obligation_id:uuid! revision:uuid! allocation_id:uuid carried:boolean! proof_version:uuid payroll_cents:bigint! collected_cents:bigint! reserved_cents:bigint!')
          ) spec(rel,cols)
          CROSS JOIN LATERAL (SELECT to_regclass('contribution.'||spec.rel) AS oid) r
          WHERE (135=ANY(versions))<>(r.oid IS NOT NULL)
            OR (135=ANY(versions))<>EXISTS(SELECT FROM pg_trigger WHERE tgrelid=r.oid
              AND tgname='immutable_regular' AND tgenabled='O' AND tgtype=27 AND tgqual IS NULL AND tgattr=''::int2vector
              AND tgfoid=to_regprocedure('payroll.immutable_fact()'))
            OR (135=ANY(versions))<>EXISTS(SELECT FROM pg_constraint WHERE conrelid=r.oid AND contype='p' AND convalidated)
            OR (135=ANY(versions) AND EXISTS(SELECT FROM unnest(string_to_array(spec.cols,' ')) AS col(def)
              WHERE NOT EXISTS(SELECT FROM pg_attribute WHERE attrelid=r.oid AND NOT attisdropped
                AND attname=split_part(col.def,':',1) AND atttypid=to_regtype(rtrim(split_part(col.def,':',2),'!'))
                AND attnotnull=(right(col.def,1)='!') AND attgenerated='' AND attidentity=''
                AND atthasdef=(attname='recorded_at')
                AND (attname<>'recorded_at' OR EXISTS(SELECT FROM pg_attrdef d
                  WHERE d.adrelid=attrelid AND d.adnum=attnum AND pg_get_expr(d.adbin,d.adrelid)='clock_timestamp()'))))))
          AND (135=ANY(versions))=EXISTS(SELECT FROM pg_constraint WHERE conrelid=to_regclass('contribution.source_purpose_use')
            AND contype='c' AND convalidated AND replace(pg_get_expr(conbin,conrelid),'::text','') =
              $expr$(purpose_role = ANY (ARRAY['contribution', 'employer']))$expr$)
          AND NOT EXISTS (SELECT FROM (VALUES
            ('source_record','instance_id,id,previous','source_record','instance_id,id,revision'),
            ('source_purpose_use','instance_id,revision','source_record','instance_id,revision'),
            ('policy','instance_id,revision','source_record','instance_id,revision'),
            ('agency_account','instance_id,revision','source_record','instance_id,revision'),
            ('enrollment','instance_id,revision','source_record','instance_id,revision'),
            ('enrollment','instance_id,account_id,account_version','source_record','instance_id,id,revision'),
            ('proof','instance_id,revision','source_record','instance_id,revision'),
            ('proof','instance_id,enrollment_id,enrollment_version','source_record','instance_id,id,revision'),
            ('regular_assessment','instance_id,revision','obligation','instance_id,revision'),
            ('assignment_use','instance_id,revision','regular_assessment','instance_id,revision'),
            ('obligation_line','instance_id,obligation_id,previous','obligation_line','instance_id,obligation_id,revision'),
            ('obligation_line','instance_id,summary_revision','regular_assessment','instance_id,revision'),
            ('obligation_line','instance_id,obligation_id','obligation_account','instance_id,id'),
            ('obligation_line','instance_id,enrollment_version','enrollment','instance_id,revision'),
            ('obligation_line','instance_id,policy_version','policy','instance_id,revision'),
            ('obligation_line','instance_id,proof_version','proof','instance_id,revision'),
            ('collection','instance_id,obligation_id,revision','obligation_line','instance_id,obligation_id,revision'),
            ('collection','instance_id,obligation_id,original_id','collection','instance_id,obligation_id,id'),
            ('reservation_review','instance_id,reservation_id','collection','instance_id,id'),
            ('reservation_review','instance_id,revision','obligation_line','instance_id,revision'),
            ('regular_adoption','instance_id,result_id','settlement_outbox','instance_id,result_id'),
            ('regular_adoption','instance_id,revision','regular_assessment','instance_id,revision'),
            ('adoption_line','instance_id,result_id','regular_adoption','instance_id,result_id'),
            ('adoption_line','instance_id,obligation_id,revision','obligation_line','instance_id,obligation_id,revision'),
            ('adoption_line','instance_id,obligation_id,allocation_id','collection','instance_id,obligation_id,id'),
            ('adoption_line','instance_id,proof_version','proof','instance_id,revision')
          ) fk(rel,cols,ref,targets)
          WHERE 135=ANY(versions) AND NOT EXISTS (
            SELECT FROM pg_constraint c JOIN pg_index i ON i.indexrelid=c.conindid
            WHERE c.conrelid=to_regclass('contribution.'||fk.rel)
              AND c.confrelid=to_regclass('contribution.'||fk.ref)
              AND c.contype='f' AND c.convalidated AND NOT c.condeferrable
              AND c.confdeltype='a' AND c.confupdtype='a' AND c.confmatchtype='s'
              AND i.indrelid=c.confrelid AND i.indisvalid AND i.indisready AND i.indisunique
              AND (SELECT string_agg(a.attname,',' ORDER BY x.n) FROM unnest(c.conkey) WITH ORDINALITY x(att,n)
                   JOIN pg_attribute a ON a.attrelid=c.conrelid AND a.attnum=x.att AND NOT a.attisdropped)=fk.cols
              AND (SELECT string_agg(a.attname,',' ORDER BY x.n) FROM unnest(c.confkey) WITH ORDINALITY x(att,n)
                   JOIN pg_attribute a ON a.attrelid=c.confrelid AND a.attnum=x.att AND NOT a.attisdropped)=fk.targets
              AND (SELECT count(*) FROM pg_trigger tr WHERE tr.tgconstraint=c.oid AND tr.tgenabled='O' AND tr.tgisinternal)=4))
          AND NOT EXISTS (SELECT FROM (VALUES
            ('source_record','p','instance_id,revision',false),
            ('source_purpose_use','p','instance_id,revision,purpose_role,period',false),
            ('source_record','u','instance_id,id,revision',false),
            ('source_record','u','instance_id,id,previous',true),
            ('policy','p','instance_id,revision',false),
            ('agency_account','p','instance_id,revision',false),
            ('enrollment','p','instance_id,revision',false),
            ('proof','p','instance_id,revision',false),
            ('proof','u','instance_id,origin,event_id,line_id,source_version',false),
            ('command_receipt','p','instance_id,subject_id,request_id',false),
            ('regular_assessment','p','instance_id,revision',false),
            ('assignment_use','p','instance_id,revision,assignment_id,period',false),
            ('obligation_account','p','instance_id,id',false),
            ('obligation_account','u','instance_id,authority_id,person_id,region,kind,month,currency',false),
            ('obligation_line','p','instance_id,revision',false),
            ('obligation_line','u','instance_id,base_version',false),
            ('obligation_line','u','instance_id,summary_revision,obligation_id',false),
            ('obligation_line','u','instance_id,obligation_id,revision',false),
            ('obligation_line','u','instance_id,obligation_id,previous',true),
            ('collection','p','instance_id,id',false),
            ('collection','u','instance_id,obligation_id,id',false),
            ('collection','u','instance_id,source_kind,movement_id,source_line,obligation_id',false),
            ('collection','u','instance_id,original_id',false),
            ('reservation_review','p','instance_id,reservation_id,revision',false),
            ('regular_adoption','p','instance_id,result_id',false),
            ('adoption_line','p','instance_id,result_id,obligation_id',false)
          ) k(rel,kind,cols,nd)
          WHERE 135=ANY(versions) AND NOT EXISTS (
            SELECT FROM pg_constraint c JOIN pg_index i ON i.indexrelid=c.conindid
            WHERE c.conrelid=to_regclass('contribution.'||k.rel)
              AND c.contype::text=k.kind AND c.convalidated AND NOT c.condeferrable
              AND i.indisvalid AND i.indisready AND i.indisunique AND i.indnullsnotdistinct=k.nd
              AND (SELECT string_agg(a.attname,',' ORDER BY x.n) FROM unnest(c.conkey) WITH ORDINALITY x(att,n)
                   JOIN pg_attribute a ON a.attrelid=c.conrelid AND a.attnum=x.att AND NOT a.attisdropped)=k.cols))
          AND NOT EXISTS (SELECT FROM (VALUES
            (136,'payment.local_credit','instance_id:uuid event_id:text revision:text attempt_id:uuid person_id:uuid paid_on:date recorded_at:timestamptz'),
            (136,'payment.local_credit_line','instance_id:uuid event_id:text attempt_id:uuid line_id:uuid assignment_id:uuid payer_id:uuid cents:bigint reference:text'),
            (136,'payment.local_reversal','instance_id:uuid reversal_id:text event_id:text attempt_id:uuid line_id:uuid reference:text reversed_on:date cents:bigint recorded_at:timestamptz'),
            (136,'payment.reversal_observation','instance_id:uuid reversal_id:text observation_id:uuid'),
            (137,'tax.withholding_scope','instance_id:uuid id:uuid authority_id:uuid'),
            (137,'tax.source_record','instance_id:uuid id:uuid revision:uuid previous:uuid? kind:text action:text scope_id:uuid person_id:uuid? period:daterange recorded_at:timestamptz operator_id:uuid ordinal:bigint'),
            (137,'tax.withholding_registration','instance_id:uuid revision:uuid region:text registration_no:text'),
            (137,'tax.source_purpose_use','instance_id:uuid revision:uuid period:daterange entity_version:uuid entity_revision:uuid purpose_version:uuid declaration_revision:uuid'),
            (137,'tax.tax_identity','instance_id:uuid revision:uuid assignment_id:uuid assignment_source:uuid registration_revision:uuid residence:text expense_method:text evidence:text'),
            (137,'tax.tax_policy','instance_id:uuid revision:uuid region:text published:date reference:text monthly_expense:bigint'),
            (137,'tax.rate_bracket','instance_id:uuid revision:uuid position:integer ceiling:bigint rate_bps:bigint quick:bigint'),
            (137,'tax.deduction_evidence','instance_id:uuid proof_id:text revision:text person_id:uuid category:text item:text beneficiary:text period:daterange share_bps:integer ceiling:bigint enjoyed:bigint verified:boolean issued_at:timestamptz recorded_at:timestamptz ordinal:bigint'),
            (137,'tax.deduction','instance_id:uuid revision:uuid category:text item:text beneficiary:text proof_id:text proof_revision:text share_bps:integer monthly_cents:bigint'),
            (137,'tax.ledger','instance_id:uuid id:uuid person_id:uuid scope_id:uuid income_year:integer income_class:text currency:text'),
            (137,'tax.opening','instance_id:uuid revision:uuid ledger_id:uuid origin:text no_prior:boolean through_month:date?'),
            (137,'tax.opening_month','instance_id:uuid revision:uuid month:date source_line:text employed:boolean income:bigint exempt:bigint expenses:bigint special:bigint additional:bigint other_amount:bigint relief:bigint withheld:bigint'),
            (137,'tax.regular_assessment','instance_id:uuid revision:uuid ledger_id:uuid ledger_version:bigint opening_revision:uuid identity_revision:uuid registration_revision:uuid policy_revision:uuid proposal_id:uuid proposal_revision:uuid contribution_revision:uuid period_id:uuid previous_result:uuid? member_id:uuid planned_date:date planned_order:bigint basis_digest:bytea current_gross:bigint current_personal:bigint current_tax:bigint current_net:bigint income:bigint exempt:bigint expenses:bigint special:bigint additional:bigint other_amount:bigint relief:bigint withheld:bigint taxable:bigint theoretical:bigint difference:bigint deducted:bigint floor_cents:bigint ceiling:bigint rate_bps:bigint quick:bigint'),
            (137,'tax.income_line','instance_id:uuid revision:uuid source_id:uuid source_revision:uuid assignment_id:uuid payer_id:uuid cents:bigint'),
            (137,'tax.applied_proof','instance_id:uuid revision:uuid obligation_id:uuid obligation_revision:uuid account_id:uuid kind:text month:date proof_revision:uuid origin:text event_id:text line_id:text source_version:text business_day:date paid_on:date? status:text paid:bigint ceiling:bigint'),
            (137,'tax.promise','instance_id:uuid id:uuid revision:uuid result_id:uuid recorded_at:timestamptz'),
            (137,'tax.promise_payee','instance_id:uuid commitment_id:uuid assignment_id:uuid payer_id:uuid cents:bigint line_id:uuid'),
            (137,'tax.income_evidence','instance_id:uuid event_id:text line_id:text revision:text person_id:uuid authority_id:uuid result_id:uuid payment_event:text paid_on:date gross:bigint personal:bigint withheld:bigint net:bigint recorded_at:timestamptz'),
            (137,'tax.ledger_entry','instance_id:uuid ledger_id:uuid sequence:bigint id:uuid commitment_id:uuid income_date:date income_order:bigint event_id:text line_id:text payment_event:text payment_revision:text payment_request:uuid recorded_at:timestamptz'),
            (137,'tax.payment_use','instance_id:uuid recognition_id:uuid line_id:uuid reference:text assignment_id:uuid payer_id:uuid cents:bigint'),
            (137,'tax.promise_release','instance_id:uuid commitment_id:uuid result_id:uuid recorded_at:timestamptz'),
            (137,'tax.command_receipt','instance_id:uuid subject_id:uuid request_id:uuid digest:bytea action:text kind:text original_id:uuid revision:uuid recorded_at:timestamptz'),
            (137,'tax.deduction_basis','instance_id:uuid revision:uuid deduction_revision:uuid'),
            (137,'tax.deduction_use','instance_id:uuid revision:uuid deduction_revision:uuid month:date opening_revision:uuid? assessment_revision:uuid? cents:bigint share_bps:integer'),
            (137,'tax.source_assignment_use','instance_id:uuid revision:uuid assignment_id:uuid source_id:uuid employer_id:uuid period:daterange entity_version:uuid entity_revision:uuid bu_id:uuid? location_id:uuid? binding_1:uuid? binding_2:uuid? purpose_version:uuid declaration_revision:uuid'),
            (137,'tax.assignment_use','instance_id:uuid revision:uuid assignment_id:uuid source_id:uuid employer_id:uuid period:daterange entity_version:uuid entity_revision:uuid bu_id:uuid? location_id:uuid? binding_1:uuid? binding_2:uuid? purpose_version:uuid declaration_revision:uuid'),
            (138,'payroll.income_proposal','instance_id:uuid id:uuid revision:uuid person_id:uuid period_id:uuid assignment_id:uuid authority_id:uuid previous_result:uuid? planned_date:date planned_order:bigint contribution_revision:uuid contribution_assignment:uuid gross:bigint personal:bigint subject_id:uuid recorded_at:timestamptz'),
            (138,'payroll.income_trial','instance_id:uuid proposal_id:uuid position:integer assignment_id:uuid trial_id:uuid'),
            (138,'payroll.income_member','instance_id:uuid id:uuid proposal_id:uuid trial_id:uuid line_number:integer kind:text source_id:uuid source_revision:uuid assignment_id:uuid payer_id:uuid period:daterange item:text cents:bigint'),
            (160,'payroll.bonus_review_scope','instance_id:uuid source_kind:text source_id:uuid position:integer original_result:uuid? original_candidate:uuid? assignment_id:uuid proposed:boolean payer_id:uuid? definition_id:uuid? group_id:uuid?'),
            (160,'payroll.bonus_register','instance_id:uuid edition:bigint appointments:integer originals:integer withdrawals:integer digest:bytea recorded_at:timestamptz'),
            (160,'payroll.bonus_statement','instance_id:uuid pair_id:uuid candidate_id:uuid statement_hash:text tax_original:uuid contribution_original:uuid prior_tax_original:uuid? prior_contribution_original:uuid?'),
            (160,'payroll.bonus_statement_segment','instance_id:uuid pair_id:uuid previous_side:boolean position:integer assignment_id:uuid assignment_source:text record_number:integer active:daterange bu:text location:text tax_uses:uuid[] contribution_uses:uuid[]'),
            (160,'tax.bonus_source','instance_id:uuid revision:uuid original_id:uuid source_version:integer pair_id:uuid counterpart_id:uuid statement_hash:text appointment_id:uuid issuer_id:uuid trusted_from:timestamptz trusted_until:timestamptz issued_at:timestamptz expires_at:timestamptz public_key:bytea signature:bytea'),
            (160,'contribution.bonus_source','instance_id:uuid revision:uuid original_id:uuid source_version:integer pair_id:uuid counterpart_id:uuid statement_hash:text appointment_id:uuid issuer_id:uuid trusted_from:timestamptz trusted_until:timestamptz issued_at:timestamptz expires_at:timestamptz public_key:bytea signature:bytea employer_reference:text'),
            (138,'payroll.regular_candidate','instance_id:uuid candidate_id:uuid proposal_id:uuid proposal_revision:uuid tax_revision:uuid tax_member:uuid contribution_revision:uuid deduction_line:uuid'),
            (138,'payroll.regular_seal','instance_id:uuid result_id:uuid proposal_id:uuid commitment_id:uuid recorded_at:timestamptz'),
            (138,'payroll.regular_allocation','instance_id:uuid result_id:uuid obligation_id:uuid obligation_revision:uuid allocation_id:uuid carried:boolean cents:bigint'),
            (138,'payroll.personal_cost_entry','instance_id:uuid id:uuid result_id:uuid cost_id:uuid month:date purpose:text sequence:bigint adoption_id:uuid original_id:uuid? reversed_id:uuid? cents:bigint'),
            (138,'payroll.regular_reversal','instance_id:uuid original_id:uuid successor_id:uuid subject_id:uuid recorded_at:timestamptz'),
            (138,'payroll.regular_receipt','instance_id:uuid subject_id:uuid request_id:uuid digest:bytea kind:text action:text original_id:uuid revision:uuid recorded_at:timestamptz'),
            (138,'payroll.balance_definition','instance_id:uuid id:uuid revision:uuid previous:uuid? operation:text period:daterange code:text name:text dimension:text currency:text stage:text subject_id:uuid recorded_at:timestamptz'),
            (138,'payroll.balance_member','instance_id:uuid revision:uuid member:text sign:integer position:integer'),
            (138,'payroll.balance_batch','instance_id:uuid id:uuid person_id:uuid payer_id:uuid month:date sequence:bigint kind:text source_id:uuid previous:uuid? subject_id:uuid recorded_at:timestamptz'),
            (138,'payroll.balance_attribution','instance_id:uuid batch_id:uuid assignment_id:uuid assignment_source:text period:daterange payer_id:uuid definition_id:uuid definition_revision:uuid group_id:uuid group_revision:uuid membership_revision:uuid percent:numeric'),
            (140,'payroll.trial_payer_adoption','instance_id:uuid trial_id:uuid attribution:integer position:integer segment_count:integer period:daterange membership_revision:uuid? share_position:integer? share_use:integer? group_revision:uuid? group_use:integer? entity_version:uuid? entity_revision:uuid? purpose_version:uuid? declaration:uuid? first_binding:uuid? second_binding:uuid?'),
            (138,'payroll.balance_entry','instance_id:uuid batch_id:uuid position:integer definition_revision:uuid assignment_id:uuid? source_line:text member:text cents:bigint')
          ) spec(version,rel,cols)
          CROSS JOIN LATERAL (SELECT to_regclass(spec.rel) AS oid) r
          WHERE (spec.version=ANY(versions))<>(r.oid IS NOT NULL)
            OR ((spec.version=160 OR spec.rel IN ('tax.regular_assessment','payroll.balance_member','payroll.balance_attribution','payroll.trial_payer_adoption','tax.tax_identity')) AND r.oid IS NOT NULL AND
              (NOT has_table_privilege('chnhcm_app',r.oid,'SELECT') OR NOT has_table_privilege('chnhcm_app',r.oid,'INSERT')
                OR has_any_column_privilege('chnhcm_app',r.oid,'UPDATE') OR has_table_privilege('chnhcm_app',r.oid,'DELETE,TRUNCATE')))
            OR (spec.rel='tax.deduction_evidence' AND r.oid IS NOT NULL AND
              (NOT has_table_privilege('chnhcm_app',r.oid,'SELECT') OR has_any_column_privilege('chnhcm_app',r.oid,'INSERT,UPDATE')
                OR has_table_privilege('chnhcm_app',r.oid,'DELETE,TRUNCATE')))
            OR (spec.version=ANY(versions))<>EXISTS(SELECT FROM pg_trigger WHERE tgrelid=r.oid
              AND tgname='immutable_fact' AND tgenabled='O' AND tgtype=27 AND tgqual IS NULL AND tgattr=''::int2vector
              AND tgfoid=to_regprocedure('payroll.immutable_fact()'))
            OR (spec.version=ANY(versions) AND EXISTS(SELECT FROM unnest(string_to_array(spec.cols,' ')) AS col(def)
              WHERE NOT EXISTS(SELECT FROM pg_attribute WHERE attrelid=r.oid AND NOT attisdropped
                AND attname=split_part(col.def,':',1) AND atttypid=to_regtype(rtrim(split_part(col.def,':',2),'?'))
                AND attnotnull=(right(col.def,1)<>'?') AND attgenerated='' AND attidentity=CASE WHEN spec.rel IN ('tax.source_record','tax.deduction_evidence') AND attname='ordinal' THEN 'a'::"char" ELSE ''::"char" END
                AND atthasdef=(attname='recorded_at')
                AND (attname<>'recorded_at' OR EXISTS(SELECT FROM pg_attrdef d
                  WHERE d.adrelid=attrelid AND d.adnum=attnum AND pg_get_expr(d.adbin,d.adrelid)='clock_timestamp()'))))))
          AND NOT EXISTS (SELECT FROM (VALUES
            (136,'payment.local_credit','p','instance_id,event_id'),
            (136,'payment.local_credit','u','instance_id,attempt_id'),
            (136,'payment.local_credit','u','instance_id,event_id,attempt_id'),
            (136,'payment.local_credit_line','p','instance_id,reference'),
            (136,'payment.local_credit_line','u','instance_id,line_id'),
            (136,'payment.local_credit_line','u','instance_id,event_id,attempt_id,line_id,reference'),
            (136,'payment.local_reversal','p','instance_id,reversal_id'),
            (136,'payment.reversal_observation','p','instance_id,reversal_id'),
            (136,'payment.reversal_observation','u','instance_id,observation_id'),
            (137,'tax.withholding_scope','p','instance_id,id'),
            (137,'tax.withholding_scope','u','instance_id,authority_id'),
            (137,'tax.source_record','p','instance_id,revision'),
            (137,'tax.source_record','u','instance_id,id,revision'),
            (137,'tax.withholding_registration','p','instance_id,revision'),
            (137,'tax.source_purpose_use','p','instance_id,revision,period'),
            (137,'tax.tax_identity','p','instance_id,revision'),
            (137,'tax.tax_policy','p','instance_id,revision'),
            (137,'tax.rate_bracket','p','instance_id,revision,position'),
            (137,'tax.deduction_evidence','p','instance_id,proof_id,revision'),
            (137,'tax.deduction_evidence','u','instance_id,ordinal'),
            (137,'tax.deduction','p','instance_id,revision'),
            (137,'tax.ledger','p','instance_id,id'),
            (137,'tax.ledger','u','instance_id,person_id,scope_id,income_year,income_class,currency'),
            (137,'tax.opening','p','instance_id,revision'),
            (137,'tax.opening','u','instance_id,ledger_id,origin'),
            (137,'tax.opening_month','p','instance_id,revision,month'),
            (137,'tax.opening_month','u','instance_id,revision,source_line'),
            (137,'tax.regular_assessment','p','instance_id,revision'),
            (137,'tax.regular_assessment','u','instance_id,member_id'),
            (137,'tax.income_line','p','instance_id,revision,source_id'),
            (137,'tax.applied_proof','p','instance_id,revision,obligation_id'),
            (137,'tax.applied_proof','u','instance_id,revision,kind,month'),
            (137,'tax.applied_proof','u','instance_id,revision,origin,event_id,line_id'),
            (137,'tax.promise','p','instance_id,id'),
            (137,'tax.promise','u','instance_id,result_id'),
            (137,'tax.promise','u','instance_id,revision'),
            (137,'tax.promise_payee','u','instance_id,line_id'),
            (137,'tax.promise_payee','p','instance_id,commitment_id,assignment_id,payer_id'),
            (137,'tax.income_evidence','p','instance_id,event_id,line_id'),
            (137,'tax.income_evidence','u','instance_id,result_id'),
            (137,'tax.ledger_entry','p','instance_id,ledger_id,sequence'),
            (137,'tax.ledger_entry','u','instance_id,id'),
            (137,'tax.ledger_entry','u','instance_id,commitment_id'),
            (137,'tax.ledger_entry','u','instance_id,ledger_id,income_date,income_order'),
            (137,'tax.ledger_entry','u','instance_id,event_id,line_id'),
            (137,'tax.ledger_entry','u','instance_id,payment_event'),
            (137,'tax.ledger_entry','u','instance_id,payment_request'),
            (137,'tax.payment_use','p','instance_id,line_id'),
            (137,'tax.payment_use','u','instance_id,reference'),
            (137,'tax.promise_release','p','instance_id,commitment_id'),
            (137,'tax.promise_release','u','instance_id,result_id'),
            (137,'tax.command_receipt','p','instance_id,subject_id,request_id'),
            (137,'tax.deduction_basis','p','instance_id,revision,deduction_revision'),
            (137,'tax.deduction_use','p','instance_id,revision,deduction_revision,month'),
            (137,'tax.source_assignment_use','p','instance_id,revision,assignment_id,period'),
            (137,'tax.assignment_use','p','instance_id,revision,assignment_id,period'),
            (138,'payroll.income_proposal','p','instance_id,id'),
            (138,'payroll.income_proposal','u','instance_id,revision'),
            (138,'payroll.income_proposal','u','instance_id,id,revision'),
            (138,'payroll.income_trial','p','instance_id,proposal_id,position'),
            (138,'payroll.income_trial','u','instance_id,proposal_id,assignment_id'),
            (138,'payroll.income_trial','u','instance_id,proposal_id,trial_id'),
            (138,'payroll.income_member','p','instance_id,id'),
            (138,'payroll.income_member','u','instance_id,proposal_id,trial_id,line_number'),
            (160,'payroll.bonus_review_scope','p','instance_id,source_kind,source_id,position'),
            (160,'payroll.bonus_register','p','instance_id,edition'),
            (160,'payroll.bonus_statement_segment','p','instance_id,pair_id,previous_side,position'),
            (160,'payroll.bonus_statement','p','instance_id,pair_id'),
            (160,'payroll.bonus_statement','u','instance_id,candidate_id'),
            (160,'payroll.bonus_statement','u','instance_id,tax_original'),
            (160,'payroll.bonus_statement','u','instance_id,contribution_original'),
            (160,'tax.bonus_source','p','instance_id,revision'),
            (160,'tax.bonus_source','u','instance_id,original_id'),
            (160,'tax.bonus_source','u','instance_id,pair_id'),
            (160,'contribution.bonus_source','p','instance_id,revision'),
            (160,'contribution.bonus_source','u','instance_id,original_id'),
            (160,'contribution.bonus_source','u','instance_id,pair_id'),
            (138,'payroll.regular_candidate','p','instance_id,candidate_id'),
            (138,'payroll.regular_candidate','u','instance_id,deduction_line'),
            (138,'payroll.regular_seal','p','instance_id,result_id'),
            (138,'payroll.regular_seal','u','instance_id,proposal_id'),
            (138,'payroll.regular_seal','u','instance_id,commitment_id'),
            (138,'payroll.regular_allocation','p','instance_id,result_id,obligation_id'),
            (138,'payroll.regular_allocation','u','instance_id,result_id,allocation_id'),
            (138,'payroll.personal_cost_entry','p','instance_id,id'),
            (138,'payroll.personal_cost_entry','u','instance_id,result_id,cost_id'),
            (138,'payroll.personal_cost_entry','u','instance_id,cost_id,month,purpose,sequence'),
            (138,'payroll.personal_cost_entry','u','instance_id,reversed_id'),
            (138,'payroll.regular_reversal','p','instance_id,original_id'),
            (138,'payroll.regular_reversal','u','instance_id,successor_id'),
            (138,'payroll.regular_receipt','p','instance_id,subject_id,request_id'),
            (138,'payroll.balance_definition','p','instance_id,revision'),
            (138,'payroll.balance_definition','u','instance_id,id,revision'),
            (138,'payroll.balance_member','u','instance_id,revision,position'),
            (138,'payroll.balance_member','p','instance_id,revision,member'),
            (138,'payroll.balance_batch','p','instance_id,id'),
            (138,'payroll.balance_batch','u','instance_id,person_id,payer_id,sequence'),
            (138,'payroll.balance_batch','u','instance_id,payer_id,source_id'),
            (138,'payroll.balance_attribution','p','instance_id,batch_id,assignment_id,period,group_id,membership_revision'),
            (140,'payroll.trial_payer_adoption','p','instance_id,trial_id,attribution,position'),
            (138,'payroll.balance_entry','p','instance_id,batch_id,position'),
            (138,'payroll.balance_entry','u','instance_id,batch_id,definition_revision,source_line,member')
          ) k(version,rel,kind,cols)
          WHERE k.version=ANY(versions) AND NOT EXISTS (
            SELECT FROM pg_constraint c JOIN pg_index i ON i.indexrelid=c.conindid
            WHERE c.conrelid=to_regclass(k.rel)
              AND c.contype::text=k.kind AND c.convalidated AND NOT c.condeferrable
              AND i.indisvalid AND i.indisready AND i.indisunique AND NOT i.indnullsnotdistinct
              AND (SELECT string_agg(a.attname,',' ORDER BY x.n) FROM unnest(c.conkey) WITH ORDINALITY x(att,n)
                   JOIN pg_attribute a ON a.attrelid=c.conrelid AND a.attnum=x.att AND NOT a.attisdropped)=k.cols))
          AND NOT EXISTS (SELECT FROM (VALUES
            (136,'payment.local_credit','instance_id,attempt_id','payment.attempt','instance_id,id'),
            (136,'payment.local_credit_line','instance_id,event_id,attempt_id','payment.local_credit','instance_id,event_id,attempt_id'),
            (136,'payment.local_credit_line','instance_id,attempt_id,line_id','payment.attempt_line','instance_id,id,line_id'),
            (136,'payment.local_reversal','instance_id,event_id,attempt_id,line_id,reference','payment.local_credit_line','instance_id,event_id,attempt_id,line_id,reference'),
            (136,'payment.reversal_observation','instance_id,reversal_id','payment.local_reversal','instance_id,reversal_id'),
            (136,'payment.reversal_observation','instance_id,observation_id','payment.observation','instance_id,id'),
            (137,'tax.source_record','instance_id,id,previous','tax.source_record','instance_id,id,revision'),
            (137,'tax.source_record','instance_id,scope_id','tax.withholding_scope','instance_id,id'),
            (137,'tax.withholding_registration','instance_id,revision','tax.source_record','instance_id,revision'),
            (137,'tax.source_purpose_use','instance_id,revision','tax.source_record','instance_id,revision'),
            (137,'tax.tax_identity','instance_id,revision','tax.source_record','instance_id,revision'),
            (137,'tax.tax_identity','instance_id,registration_revision','tax.withholding_registration','instance_id,revision'),
            (137,'tax.tax_policy','instance_id,revision','tax.source_record','instance_id,revision'),
            (137,'tax.rate_bracket','instance_id,revision','tax.tax_policy','instance_id,revision'),
            (137,'tax.deduction','instance_id,revision','tax.source_record','instance_id,revision'),
            (137,'tax.ledger','instance_id,scope_id','tax.withholding_scope','instance_id,id'),
            (137,'tax.opening','instance_id,revision','tax.source_record','instance_id,revision'),
            (137,'tax.opening','instance_id,ledger_id','tax.ledger','instance_id,id'),
            (137,'tax.opening_month','instance_id,revision','tax.opening','instance_id,revision'),
            (137,'tax.regular_assessment','instance_id,revision','tax.assessment','instance_id,revision'),
            (137,'tax.regular_assessment','instance_id,ledger_id','tax.ledger','instance_id,id'),
            (137,'tax.regular_assessment','instance_id,opening_revision','tax.opening','instance_id,revision'),
            (137,'tax.regular_assessment','instance_id,identity_revision','tax.tax_identity','instance_id,revision'),
            (137,'tax.regular_assessment','instance_id,registration_revision','tax.withholding_registration','instance_id,revision'),
            (137,'tax.regular_assessment','instance_id,policy_revision','tax.tax_policy','instance_id,revision'),
            (137,'tax.income_line','instance_id,revision','tax.regular_assessment','instance_id,revision'),
            (137,'tax.applied_proof','instance_id,revision','tax.regular_assessment','instance_id,revision'),
            (137,'tax.promise','instance_id,revision','tax.regular_assessment','instance_id,revision'),
            (137,'tax.promise_payee','instance_id,commitment_id','tax.promise','instance_id,id'),
            (137,'tax.ledger_entry','instance_id,ledger_id','tax.ledger','instance_id,id'),
            (137,'tax.ledger_entry','instance_id,commitment_id','tax.promise','instance_id,id'),
            (137,'tax.ledger_entry','instance_id,event_id,line_id','tax.income_evidence','instance_id,event_id,line_id'),
            (137,'tax.payment_use','instance_id,recognition_id','tax.ledger_entry','instance_id,id'),
            (137,'tax.promise_release','instance_id,commitment_id','tax.promise','instance_id,id'),
            (137,'tax.deduction_basis','instance_id,revision','tax.regular_assessment','instance_id,revision'),
            (137,'tax.deduction_basis','instance_id,deduction_revision','tax.deduction','instance_id,revision'),
            (137,'tax.deduction_use','instance_id,opening_revision','tax.opening','instance_id,revision'),
            (137,'tax.deduction_use','instance_id,assessment_revision','tax.regular_assessment','instance_id,revision'),
            (137,'tax.deduction_use','instance_id,deduction_revision','tax.deduction','instance_id,revision'),
            (137,'tax.source_assignment_use','instance_id,revision','tax.source_record','instance_id,revision'),
            (137,'tax.assignment_use','instance_id,revision','tax.regular_assessment','instance_id,revision'),
            (138,'payroll.income_proposal','instance_id,period_id','payroll.pay_period','instance_id,id'),
            (138,'payroll.income_proposal','instance_id,previous_result','payroll.sealed_result','instance_id,id'),
            (138,'payroll.income_trial','instance_id,proposal_id','payroll.income_proposal','instance_id,id'),
            (138,'payroll.income_trial','instance_id,trial_id','payroll.trial','instance_id,id'),
            (138,'payroll.income_member','instance_id,proposal_id,trial_id','payroll.income_trial','instance_id,proposal_id,trial_id'),
            (160,'payroll.bonus_review_scope','instance_id,original_candidate','payroll.settlement_candidate','instance_id,id'),
            (160,'payroll.bonus_review_scope','instance_id,original_result','payroll.sealed_result','instance_id,id'),
            (160,'payroll.bonus_statement_segment','instance_id,pair_id','payroll.bonus_statement','instance_id,pair_id'),
            (160,'tax.bonus_source','instance_id,revision','tax.assessment','instance_id,revision'),
            (160,'contribution.bonus_source','instance_id,revision','contribution.obligation','instance_id,revision'),
            (138,'payroll.regular_candidate','instance_id,candidate_id','payroll.settlement_candidate','instance_id,id'),
            (138,'payroll.regular_candidate','instance_id,proposal_id,proposal_revision','payroll.income_proposal','instance_id,id,revision'),
            (138,'payroll.regular_seal','instance_id,result_id','payroll.sealed_result','instance_id,id'),
            (138,'payroll.regular_seal','instance_id,proposal_id','payroll.income_proposal','instance_id,id'),
            (138,'payroll.regular_allocation','instance_id,result_id','payroll.regular_seal','instance_id,result_id'),
            (138,'payroll.personal_cost_entry','instance_id,result_id','payroll.sealed_result','instance_id,id'),
            (138,'payroll.personal_cost_entry','instance_id,adoption_id','payroll.benefit_deduction_adoption','instance_id,id'),
            (138,'payroll.personal_cost_entry','instance_id,original_id','payroll.personal_cost_entry','instance_id,id'),
            (138,'payroll.personal_cost_entry','instance_id,reversed_id','payroll.personal_cost_entry','instance_id,id'),
            (138,'payroll.regular_reversal','instance_id,original_id','payroll.regular_seal','instance_id,result_id'),
            (138,'payroll.regular_reversal','instance_id,successor_id','payroll.sealed_result','instance_id,id'),
            (138,'payroll.balance_definition','instance_id,id,previous','payroll.balance_definition','instance_id,id,revision'),
            (138,'payroll.balance_member','instance_id,revision','payroll.balance_definition','instance_id,revision'),
            (138,'payroll.balance_batch','instance_id,previous','payroll.balance_batch','instance_id,id'),
            (138,'payroll.balance_attribution','instance_id,batch_id','payroll.balance_batch','instance_id,id'),
            (108,'payroll.candidate_trial','instance_id,candidate_id,member_count','payroll.candidate_original','instance_id,candidate_id,trials_count'),
            (140,'payroll.trial_payer_adoption','instance_id,trial_id,attribution','payroll.trial_attribution_segment','instance_id,trial_id,position1'),
            (140,'payroll.trial_payer_adoption','instance_id,membership_revision,share_position,share_use','payroll.share_payer_use','instance_id,revision,position1,position2'),
            (140,'payroll.trial_payer_adoption','instance_id,group_revision,group_use','payroll.group_payer_use','instance_id,revision,position1'),
            (138,'payroll.balance_entry','instance_id,batch_id','payroll.balance_batch','instance_id,id'),
            (138,'payroll.balance_entry','instance_id,definition_revision','payroll.balance_definition','instance_id,revision')
          ) fk(version,rel,cols,ref,targets)
          WHERE fk.version=ANY(versions) AND NOT EXISTS (
            SELECT FROM pg_constraint c JOIN pg_index i ON i.indexrelid=c.conindid
            WHERE c.conrelid=to_regclass(fk.rel) AND c.confrelid=to_regclass(fk.ref)
              AND c.contype='f' AND c.convalidated AND NOT c.condeferrable
              AND c.confdeltype='a' AND c.confupdtype='a' AND c.confmatchtype='s'
              AND i.indrelid=c.confrelid AND i.indisvalid AND i.indisready AND i.indisunique
              AND (SELECT string_agg(a.attname,',' ORDER BY x.n) FROM unnest(c.conkey) WITH ORDINALITY x(att,n)
                   JOIN pg_attribute a ON a.attrelid=c.conrelid AND a.attnum=x.att AND NOT a.attisdropped)=fk.cols
              AND (SELECT string_agg(a.attname,',' ORDER BY x.n) FROM unnest(c.confkey) WITH ORDINALITY x(att,n)
                   JOIN pg_attribute a ON a.attrelid=c.confrelid AND a.attnum=x.att AND NOT a.attisdropped)=fk.targets
              AND (SELECT count(*) FROM pg_trigger tr WHERE tr.tgconstraint=c.oid AND tr.tgenabled='O' AND tr.tgisinternal)=4))
          AND (138=ANY(versions))=EXISTS (SELECT FROM pg_constraint
            WHERE conrelid=to_regclass('payroll.balance_member') AND contype='c' AND convalidated
              AND pg_get_expr(conbin,conrelid) IN ('("position" > 0)','(position > 0)'))
          AND (137=ANY(versions))=EXISTS (SELECT FROM pg_constraint c JOIN pg_index i ON i.indexrelid=c.conindid
            WHERE c.conrelid=to_regclass('tax.source_record') AND c.contype='u' AND c.convalidated AND NOT c.condeferrable
              AND i.indisvalid AND i.indisready AND i.indisunique AND i.indnullsnotdistinct
              AND (SELECT string_agg(a.attname,',' ORDER BY x.n) FROM unnest(c.conkey) WITH ORDINALITY x(att,n)
                   JOIN pg_attribute a ON a.attrelid=c.conrelid AND a.attnum=x.att AND NOT a.attisdropped)='instance_id,id,previous')
          AND (136=ANY(versions))=coalesce((SELECT p.prosrc LIKE '%payment.local_credit_line%' AND p.prosrc LIKE '%payment.reversal_observation%'
            FROM pg_proc p WHERE p.oid=to_regprocedure('payment.command_result(uuid,uuid,uuid)')),false)
          AND NOT EXISTS(SELECT FROM (VALUES ('housing_average_2024_cents','bigint'),('housing_average_2024_proof','text')) v(name,kind)
            WHERE (159=ANY(versions))<>EXISTS(SELECT FROM pg_attribute a WHERE a.attrelid=to_regclass('tax.tax_identity')
              AND a.attname=v.name AND a.atttypid=to_regtype(v.kind) AND NOT a.attisdropped AND NOT a.attnotnull AND NOT a.atthasdef
              AND a.attgenerated='' AND a.attidentity=''))
          AND NOT EXISTS(SELECT FROM unnest(ARRAY['group_seal','group_seal_member']) v(name)
            WHERE (168=ANY(versions))<>(to_regclass('payroll.'||v.name) IS NOT NULL)
               OR (168=ANY(versions) AND NOT EXISTS(SELECT FROM pg_trigger t
                 WHERE t.tgrelid=to_regclass('payroll.'||v.name) AND t.tgname='immutable_fact' AND t.tgenabled='O'
                   AND t.tgfoid=to_regprocedure('payroll.immutable_fact()') AND t.tgtype=27)))
          AND NOT EXISTS(SELECT FROM unnest(ARRAY['group_input_check','group_change','group_change_cause','group_comparison','group_archive']) v(name)
            WHERE (167=ANY(versions))<>(to_regclass('payroll.'||v.name) IS NOT NULL)
               OR (167=ANY(versions) AND NOT EXISTS(SELECT FROM pg_trigger t
                 WHERE t.tgrelid=to_regclass('payroll.'||v.name) AND t.tgname='immutable_fact' AND t.tgenabled='O'
                   AND t.tgfoid=to_regprocedure('payroll.immutable_fact()') AND t.tgtype=27)))
          AND NOT EXISTS(SELECT FROM unnest(ARRAY['group_task','group_task_item','group_attempt','group_adoption','group_task_receipt']) v(name)
            WHERE (166=ANY(versions))<>(to_regclass('payroll.'||v.name) IS NOT NULL)
               OR (166=ANY(versions) AND v.name IN ('group_attempt','group_task_receipt') AND NOT EXISTS(SELECT FROM pg_trigger t
                 WHERE t.tgrelid=to_regclass('payroll.'||v.name) AND t.tgname='immutable_fact' AND t.tgenabled='O'
                   AND t.tgfoid=to_regprocedure('payroll.immutable_fact()') AND t.tgtype=27)))
          AND (166=ANY(versions))=EXISTS(SELECT FROM pg_index i WHERE i.indexrelid=to_regclass('payroll.group_task_open')
            AND i.indrelid=to_regclass('payroll.group_task') AND i.indisunique AND i.indisvalid AND i.indisready AND i.indislive
            AND pg_get_indexdef(i.indexrelid)=format('CREATE UNIQUE INDEX group_task_open ON %s USING btree (instance_id, run_id) WHERE (state = ANY (ARRAY[''RUNNING''::text, ''PAUSED''::text]))',i.indrelid::regclass))
          AND (166=ANY(versions))=EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('payroll.group_attempt')
            AND attname='subject_id' AND atttypid='uuid'::regtype AND attnotnull AND NOT attisdropped)
          AND NOT EXISTS(SELECT FROM unnest(ARRAY['group_run','group_roster','group_roster_member','group_roster_segment','group_roster_receipt']) v(name)
            WHERE (165=ANY(versions))<>(to_regclass('payroll.'||v.name) IS NOT NULL)
               OR (165=ANY(versions) AND v.name<>'group_run' AND NOT EXISTS(SELECT FROM pg_trigger t
                 WHERE t.tgrelid=to_regclass('payroll.'||v.name) AND t.tgname='immutable_fact' AND t.tgenabled='O'
                   AND t.tgfoid=to_regprocedure('payroll.immutable_fact()') AND t.tgtype=27)))
          AND (165=ANY(versions))=EXISTS(SELECT FROM pg_index i WHERE i.indexrelid=to_regclass('payroll.group_run_current')
            AND i.indrelid=to_regclass('payroll.group_run') AND i.indisunique AND i.indisvalid AND i.indisready AND i.indislive
            AND pg_get_indexdef(i.indexrelid)=format('CREATE UNIQUE INDEX group_run_current ON %s USING btree (instance_id, payer_id, group_id, period_id) WHERE (NOT cancelled)',i.indrelid::regclass))
          AND (165=ANY(versions))=EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('payroll.group_roster_segment')
            AND attname='assignment_source' AND atttypid='uuid'::regtype AND attnotnull AND NOT attisdropped)
          AND (169=ANY(versions))=(to_regclass('payroll.candidate_trial_by_trial') IS NOT NULL)
          AND (NOT (169=ANY(versions)) OR EXISTS(SELECT FROM pg_index i
            WHERE i.indexrelid=to_regclass('payroll.candidate_trial_by_trial') AND i.indrelid=to_regclass('payroll.candidate_trial')
              AND i.indisvalid AND i.indisready AND i.indislive AND NOT i.indisunique
              AND i.indpred IS NULL AND i.indexprs IS NULL AND i.indnatts=i.indnkeyatts AND i.indnkeyatts=2
              AND pg_get_indexdef(i.indexrelid)=format('CREATE INDEX candidate_trial_by_trial ON %s USING btree (instance_id, trial_id)',i.indrelid::regclass)))
          AND (167=ANY(versions))=(to_regclass('tax.regular_assessment_by_ledger') IS NOT NULL)
          AND (NOT (167=ANY(versions)) OR EXISTS(SELECT FROM pg_index i
            WHERE i.indexrelid=to_regclass('tax.regular_assessment_by_ledger') AND i.indrelid=to_regclass('tax.regular_assessment')
              AND i.indisvalid AND i.indisready AND i.indislive AND NOT i.indisunique
              AND i.indpred IS NULL AND i.indexprs IS NULL AND i.indnatts=i.indnkeyatts AND i.indnkeyatts=3
              AND pg_get_indexdef(i.indexrelid)=format('CREATE INDEX regular_assessment_by_ledger ON %s USING btree (instance_id, ledger_id, revision)',i.indrelid::regclass)))
          AND (167=ANY(versions))=(to_regclass('tax.tax_source_by_person') IS NOT NULL)
          AND (NOT (167=ANY(versions)) OR EXISTS(SELECT FROM pg_index i
            WHERE i.indexrelid=to_regclass('tax.tax_source_by_person') AND i.indrelid=to_regclass('tax.source_record')
              AND i.indisvalid AND i.indisready AND i.indislive AND NOT i.indisunique
              AND i.indpred IS NULL AND i.indexprs IS NULL AND i.indnatts=4 AND i.indnkeyatts=3
              AND pg_get_indexdef(i.indexrelid)=format('CREATE INDEX tax_source_by_person ON %s USING btree (instance_id, person_id, scope_id) INCLUDE (revision)',i.indrelid::regclass)))
          AND (167=ANY(versions))=(to_regclass('contribution.proof_by_enrollment') IS NOT NULL)
          AND (NOT (167=ANY(versions)) OR EXISTS(SELECT FROM pg_index i
            WHERE i.indexrelid=to_regclass('contribution.proof_by_enrollment') AND i.indrelid=to_regclass('contribution.proof')
              AND i.indisvalid AND i.indisready AND i.indislive AND NOT i.indisunique
              AND i.indpred IS NULL AND i.indexprs IS NULL AND i.indnatts=i.indnkeyatts AND i.indnkeyatts=3
              AND pg_get_indexdef(i.indexrelid)=format('CREATE INDEX proof_by_enrollment ON %s USING btree (instance_id, enrollment_id, revision)',i.indrelid::regclass)))
          AND (164=ANY(versions))=(to_regclass('staffing.assignment_by_person') IS NOT NULL)
          AND (NOT (164=ANY(versions)) OR EXISTS(SELECT FROM pg_index i
            WHERE i.indexrelid=to_regclass('staffing.assignment_by_person') AND i.indrelid=to_regclass('staffing.assignment')
              AND i.indisvalid AND i.indisready AND i.indislive AND NOT i.indisunique
              AND i.indpred IS NULL AND i.indexprs IS NULL AND i.indnatts=i.indnkeyatts AND i.indnkeyatts=2
              AND pg_get_indexdef(i.indexrelid)=format('CREATE INDEX assignment_by_person ON %s USING btree (instance_id, person_id)',i.indrelid::regclass)))
          AND (163=ANY(versions))=(to_regclass('tax.tax_source_order') IS NOT NULL)
          AND (NOT (163=ANY(versions)) OR EXISTS(SELECT FROM pg_index i
            WHERE i.indexrelid=to_regclass('tax.tax_source_order') AND i.indrelid=to_regclass('tax.source_record')
              AND i.indisvalid AND i.indisready AND i.indislive AND NOT i.indisunique
              AND i.indpred IS NULL AND i.indexprs IS NULL AND i.indnatts=i.indnkeyatts AND i.indnkeyatts=3
              AND pg_get_indexdef(i.indexrelid)=format('CREATE INDEX tax_source_order ON %s USING btree (instance_id, id, ordinal)',i.indrelid::regclass)))
          AND NOT EXISTS(SELECT FROM (VALUES ('deduction_digest','bytea'),('deduction_at_upgrade','boolean')) v(name,kind)
            LEFT JOIN pg_attribute a ON a.attrelid=to_regclass('tax.regular_assessment') AND a.attname=v.name AND NOT a.attisdropped
            WHERE (162=ANY(versions))<>(a.attnum IS NOT NULL)
               OR a.atttypid<>to_regtype(v.kind) OR NOT a.attnotnull OR a.atthasdef OR a.attgenerated<>'' OR a.attidentity<>'')
          AND (162=ANY(versions))=EXISTS(SELECT FROM pg_constraint c WHERE c.conrelid=to_regclass('tax.regular_assessment')
               AND c.conname='deduction_digest_length' AND c.contype='c' AND c.convalidated
               AND pg_get_expr(c.conbin,c.conrelid,true)='octet_length(deduction_digest) = 32')
          AND NOT EXISTS(SELECT FROM (VALUES ('replay_activity','uuid'),('replay_authenticated','timestamptz'),
                     ('replay_observed','timestamptz'),('replay_until','timestamptz')) v(name,kind)
            LEFT JOIN pg_attribute a ON a.attrelid=to_regclass('access.session') AND a.attname=v.name AND NOT a.attisdropped
            WHERE (161=ANY(versions))<>(a.attnum IS NOT NULL)
               OR a.atttypid<>to_regtype(v.kind) OR a.attnotnull OR a.atthasdef OR a.attgenerated<>'' OR a.attidentity<>''
               OR (v.kind='timestamptz' AND a.atttypmod<>6)
               OR a.attnum IS NOT NULL AND NOT has_column_privilege('chnhcm_app',a.attrelid,a.attnum,'UPDATE'))
          AND (161=ANY(versions))=EXISTS(SELECT FROM pg_constraint c WHERE c.conrelid=to_regclass('access.session')
               AND c.conname='session_replay_window' AND c.contype='c' AND c.convalidated
               AND pg_get_expr(c.conbin,c.conrelid,true)='num_nonnulls(replay_activity, replay_authenticated, replay_observed, replay_until) = 0 OR num_nonnulls(replay_activity, replay_authenticated, replay_observed, replay_until) = 4 AND created_at <= replay_authenticated AND replay_authenticated <= replay_observed AND replay_observed < replay_until AND replay_until <= idle_expires_at')
          AND (160=ANY(versions))=EXISTS(SELECT FROM pg_attribute a WHERE a.attrelid=to_regclass('compensation.bonus_revision_outbox')
              AND a.attname='bonus_scope_size' AND a.atttypid='integer'::regtype AND NOT a.attisdropped AND NOT a.attnotnull
              AND NOT a.atthasdef AND a.attgenerated='' AND a.attidentity='')
          AND (160=ANY(versions) OR NOT EXISTS(SELECT FROM pg_attribute a WHERE a.attrelid=to_regclass('compensation.bonus_revision_outbox')
              AND a.attname='bonus_scope_size' AND NOT a.attisdropped))
          AND (160=ANY(versions))=EXISTS(SELECT FROM pg_attribute a WHERE a.attrelid=to_regclass('payroll.settlement_receipt')
              AND a.attname='bonus_scope_size' AND a.atttypid='integer'::regtype AND NOT a.attisdropped AND NOT a.attnotnull
              AND NOT a.atthasdef AND a.attgenerated='' AND a.attidentity='')
          AND (160=ANY(versions) OR NOT EXISTS(SELECT FROM pg_attribute a WHERE a.attrelid=to_regclass('payroll.settlement_receipt')
              AND a.attname='bonus_scope_size' AND NOT a.attisdropped))
          AND (160=ANY(versions))=EXISTS(SELECT FROM pg_index i WHERE i.indexrelid=to_regclass('compensation.bonus_grant_person_period')
            AND i.indrelid=to_regclass('compensation.bonus_grant') AND i.indisvalid AND i.indisready AND i.indpred IS NULL
            AND (SELECT string_agg(a.attname,',' ORDER BY x.n) FROM unnest(i.indkey) WITH ORDINALITY x(att,n)
                 JOIN pg_attribute a ON a.attrelid=i.indrelid AND a.attnum=x.att AND NOT a.attisdropped)='instance_id,person_id,effective_date,id')
          AND (160=ANY(versions))=EXISTS(SELECT FROM pg_constraint c WHERE c.conrelid=to_regclass('payroll.bonus_statement')
            AND c.confrelid=to_regclass('payroll.settlement_candidate') AND c.contype='f' AND c.convalidated AND c.condeferrable AND c.condeferred
            AND pg_get_constraintdef(c.oid) LIKE 'FOREIGN KEY (instance_id, candidate_id) REFERENCES payroll.settlement_candidate(instance_id, id)%')
          AND (159=ANY(versions))=EXISTS(SELECT FROM pg_constraint c
            WHERE c.conrelid=to_regclass('tax.tax_identity') AND c.conname='housing_average_2024_evidence' AND c.contype='c' AND c.convalidated
            AND pg_get_expr(c.conbin,c.conrelid,true)='housing_average_2024_cents IS NULL AND housing_average_2024_proof IS NULL OR housing_average_2024_cents IS NOT NULL AND housing_average_2024_cents > 0 AND housing_average_2024_proof IS NOT NULL AND length(btrim(housing_average_2024_proof)) >= 1 AND length(btrim(housing_average_2024_proof)) <= 500')
          AND (159=ANY(versions) OR NOT EXISTS(SELECT FROM pg_attribute a WHERE a.attrelid=to_regclass('tax.tax_identity')
            AND a.attname IN ('housing_average_2024_cents','housing_average_2024_proof') AND NOT a.attisdropped))
          AND (140=ANY(versions))=EXISTS(SELECT FROM pg_attribute
            WHERE attrelid=to_regclass('payroll.trial_attribution_segment') AND attname='adoption_writer'
              AND atttypid='xid8'::regtype AND NOT attisdropped AND NOT attnotnull AND NOT atthasdef
              AND attgenerated='' AND attidentity='')
          AND (108=ANY(versions))=EXISTS(SELECT FROM pg_trigger
            WHERE tgrelid=to_regclass('payroll.trial_attribution_segment') AND tgname='immutable_fact'
              AND tgenabled='O' AND tgtype=27 AND tgqual IS NULL AND tgattr=''::int2vector
              AND tgfoid=to_regprocedure('payroll.immutable_fact()'))
          AND (NOT 108=ANY(versions) OR EXISTS(SELECT FROM pg_proc p
            WHERE p.oid=to_regprocedure('payroll.immutable_fact()') AND p.provolatile='v'
              AND p.prolang=(SELECT oid FROM pg_language WHERE lanname='plpgsql')
              AND NOT p.prosecdef AND p.proconfig IS NULL AND p.prorettype='trigger'::regtype
              AND p.prosrc=$immutable$
BEGIN RAISE EXCEPTION 'immutable payroll fact' USING ERRCODE='55000'; END $immutable$))
          AND NOT EXISTS (SELECT FROM (VALUES
            ('payroll.candidate_trial','exclude_bonus_adoption',5,'payroll.exclude_bonus_adoption()',
             'f408f708091e30ab727ee763fccc7cb5064a329600479dca2ec1e7d73ef2c5c5'),
            ('payroll.trial_attribution_segment','mark_adoption',7,'payroll.mark_trial_payer_writer()',
             '345c280a21980c10aded643fb98f5bacb1a2453b244bab82c8a20fab15fe86ea'),
            ('payroll.trial_attribution_segment','require_adoption',5,'payroll.require_trial_payer_adoption()',
             CASE WHEN 169=ANY(versions) THEN 'a7eb92723635dc576502a7f7b05308af8c17c76841058dbb72dc02939a45fcca'
                  ELSE 'b36d33042585e866ed4cfadda06b6467c967c5864e7608b2e41489a8418c46f0' END),
            ('payroll.trial_payer_adoption','complete_adoption',5,'payroll.complete_trial_payer_adoption()',
             '406b2810055cb3321629b6274dd861bd6bdc910078f6fa79bb458288491c3ca0')
          ) v(rel,trig,kind,proc,body) WHERE (140=ANY(versions))<>EXISTS (
            SELECT FROM pg_trigger t JOIN pg_proc p ON p.oid=t.tgfoid
            WHERE tgrelid=to_regclass(v.rel) AND tgname=v.trig AND tgtype=v.kind AND tgenabled='O'
              AND tgqual IS NULL AND tgattr=''::int2vector AND tgnargs=0 AND NOT tgisinternal
              AND tgdeferrable=(v.kind=5) AND tginitdeferred=(v.kind=5) AND p.oid=to_regprocedure(v.proc)
              AND p.prolang=(SELECT oid FROM pg_language WHERE lanname='plpgsql') AND p.provolatile='v'
              AND NOT p.prosecdef AND p.proconfig IS NULL AND p.prorettype='trigger'::regtype
              AND encode(sha256(convert_to(p.prosrc,'UTF8')),'hex')=v.body))
          AND NOT EXISTS (SELECT FROM (VALUES
            ('adoption_order','((position>=1)AND(position<=segment_count))'),
            ('adoption_period','((NOTisempty(period))AND(NOTlower_inf(period))AND(NOTupper_inf(period))ANDisfinite(lower(period))ANDisfinite(upper(period)))'),
            ('adoption_source','((num_nonnulls(membership_revision,group_revision,entity_version)=1)
              AND((membership_revision IS NULL)=(share_position IS NULL))
              AND((membership_revision IS NULL)=(share_use IS NULL))
              AND((group_revision IS NULL)=(group_use IS NULL))
              AND((entity_version IS NULL)=(entity_revision IS NULL))
              AND((entity_version IS NULL)=(purpose_version IS NULL))
              AND((entity_version IS NULL)=(declaration IS NULL))
              AND((entity_version IS NOT NULL)OR(first_binding IS NULL))
              AND((first_binding IS NOT NULL)OR(second_binding IS NULL)))')
          ) v(name,expr) WHERE (140=ANY(versions))<>EXISTS (
            SELECT FROM pg_constraint WHERE conrelid=to_regclass('payroll.trial_payer_adoption')
              AND conname=v.name AND contype='c' AND convalidated
              AND replace(replace(pg_get_expr(conbin,conrelid),'"position"','position'),' ','')=
                  regexp_replace(v.expr,'[[:space:]]','','g')))
          AND (139=ANY(versions))=(to_regprocedure('access.valid_pre_additional_job_permission(uuid,text,uuid,text,text[],text[])') IS NOT NULL)
          AND (139=ANY(versions))=EXISTS(SELECT FROM pg_constraint WHERE conrelid=to_regclass('access.policy_version')
            AND conname='additional_job_key' AND contype='c' AND convalidated
            AND replace(pg_get_expr(conbin,conrelid),'::text','') =
              $expr$((scope_kind <> 'additional_job') OR ((scope_id IS NOT NULL) AND (scope_id = version_id)))$expr$)
          AND (139=ANY(versions))=EXISTS(SELECT FROM pg_proc p WHERE p.oid=to_regprocedure('access.valid_permission(uuid,text,uuid,text,text[],text[])')
            AND p.prolang=(SELECT oid FROM pg_language WHERE lanname='sql') AND p.provolatile='i'
            AND NOT p.prosecdef AND NOT p.proisstrict AND p.proconfig IS NULL AND p.prorettype='boolean'::regtype
            AND p.prosrc=$permission$
 SELECT CASE WHEN scope_kind='additional_job' OR action LIKE 'assignment.additional.%'
 THEN COALESCE(scope_kind='additional_job' AND scope_id IS NOT NULL AND cardinality(write_fields)=0
   AND CASE action
     WHEN 'assignment.additional.job' THEN cardinality(read_fields)=4 AND read_fields @> ARRAY['arrangement','basis','department','job']
     WHEN 'assignment.additional.target' THEN cardinality(read_fields)=2 AND read_fields @> ARRAY['arrangement','basis']
     ELSE false END, false)
 ELSE access.valid_pre_additional_job_permission(instance_id,scope_kind,scope_id,action,read_fields,write_fields)
 END
$permission$)
          AND (134=ANY(versions))=(to_regprocedure('access.valid_pre_regular_payroll_permission(uuid,text,uuid,text,text[],text[])') IS NOT NULL)
          AND (134=ANY(versions))=(to_regclass('access.statutory_scope') IS NOT NULL)
          AND (134=ANY(versions))=EXISTS(SELECT FROM pg_constraint WHERE conrelid=to_regclass('access.policy_version')
            AND conname='statutory_scope_key' AND contype='c' AND convalidated
            AND replace(pg_get_expr(conbin,conrelid),'::text','') =
              $expr$((scope_kind <> ALL (ARRAY['tax_principal', 'contribution_principal', 'tax_withholding', 'tax_withholding_all', 'contribution_account', 'contribution_account_all'])) OR (scope_id = version_id))$expr$)
          AND (134=ANY(versions))=EXISTS (
            SELECT FROM pg_attribute a JOIN pg_attrdef d ON d.adrelid=a.attrelid AND d.adnum=a.attnum
            WHERE a.attrelid=to_regclass('access.statutory_scope') AND a.attname='kind' AND NOT a.attisdropped
              AND a.attgenerated='s' AND pg_get_expr(d.adbin,d.adrelid)=$expr$'scope'::text$expr$)
          AND NOT EXISTS (SELECT FROM (VALUES
            ($expr$(target_kind = ANY (ARRAY['tax_principal', 'contribution_principal', 'tax_withholding', 'tax_withholding_all', 'contribution_account', 'contribution_account_all']))$expr$),
            ($expr$((target_kind = ANY (ARRAY['tax_withholding', 'contribution_account'])) = (person_id IS NOT NULL))$expr$),
            ($expr$((business_at >= '0001-01-01'::date) AND (business_at <= '9999-12-31'::date))$expr$)
          ) v(expr) WHERE (134=ANY(versions))<>EXISTS (
            SELECT FROM pg_constraint WHERE conrelid=to_regclass('access.statutory_scope')
              AND contype='c' AND convalidated AND replace(pg_get_expr(conbin,conrelid),'::text','')=v.expr))
          AND (134=ANY(versions))=EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('access.statutory_scope')
            AND tgname='immutable_statutory_scope' AND tgenabled='O' AND tgtype=27 AND tgqual IS NULL AND tgattr=''::int2vector
            AND tgfoid=to_regprocedure('access.protect_security_event()'))
          AND (134=ANY(versions))=EXISTS (
            SELECT FROM pg_constraint c JOIN pg_index i ON i.indexrelid=c.conindid
            WHERE c.conrelid=to_regclass('access.statutory_scope') AND c.contype='p'
              AND c.convalidated AND NOT c.condeferrable AND i.indisvalid AND i.indisready AND i.indisprimary
              AND i.indisunique AND i.indrelid=c.conrelid
              AND (SELECT string_agg(a.attname,',' ORDER BY k.n) FROM unnest(c.conkey) WITH ORDINALITY k(att,n)
                   JOIN pg_attribute a ON a.attrelid=c.conrelid AND a.attnum=k.att AND NOT a.attisdropped)='instance_id,version_id')
          AND (134=ANY(versions))=EXISTS (
            SELECT FROM pg_constraint c JOIN pg_index i ON i.indexrelid=c.conindid
            WHERE c.conrelid=to_regclass('access.statutory_scope') AND c.contype='f'
              AND c.confrelid=to_regclass('access.policy_version') AND c.convalidated AND NOT c.condeferrable
              AND c.confupdtype='a' AND c.confdeltype='a' AND c.confmatchtype='s'
              AND i.indrelid=c.confrelid AND i.indisvalid AND i.indisready AND i.indisunique
              AND NOT EXISTS(SELECT FROM pg_trigger t WHERE t.tgconstraint=c.oid AND t.tgenabled NOT IN ('O','A'))
              AND (SELECT string_agg(a.attname,',' ORDER BY k.n) FROM unnest(c.conkey) WITH ORDINALITY k(att,n)
                   JOIN pg_attribute a ON a.attrelid=c.conrelid AND a.attnum=k.att AND NOT a.attisdropped)='instance_id,kind,version_id'
              AND (SELECT string_agg(a.attname,',' ORDER BY k.n) FROM unnest(c.confkey) WITH ORDINALITY k(att,n)
                   JOIN pg_attribute a ON a.attrelid=c.confrelid AND a.attnum=k.att AND NOT a.attisdropped)='instance_id,kind,version_id')
          AND NOT EXISTS (SELECT FROM (VALUES ('instance_id','uuid',true),('version_id','uuid',true),('kind','text',false),
            ('target_kind','text',true),('target_id','uuid',true),('business_at','date',true),('person_id','uuid',false)) v(n,typ,required)
            WHERE (134=ANY(versions))<>EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('access.statutory_scope')
              AND attname=v.n AND atttypid=to_regtype(v.typ) AND NOT attisdropped AND attnotnull=v.required AND (v.n='kind' OR (attgenerated='' AND NOT atthasdef AND attidentity=''))))
          AND (133=ANY(versions))=(to_regprocedure('access.valid_pre_first_business_permission(uuid,text,uuid,text,text[],text[])') IS NOT NULL)
          AND NOT EXISTS (SELECT FROM (VALUES ('direct_hire_scope','immutable_direct_hire'),('person_policy_revision','immutable_person_policy')) v(rel,trig)
            WHERE (133=ANY(versions))<>(to_regclass('access.'||v.rel) IS NOT NULL)
              OR (133=ANY(versions))<>EXISTS (SELECT FROM pg_trigger WHERE tgrelid=to_regclass('access.'||v.rel)
                AND tgname=v.trig AND tgenabled='O' AND tgtype=27 AND tgqual IS NULL AND tgattr=''::int2vector
                AND tgfoid=to_regprocedure('access.protect_security_event()')))
          AND (131=ANY(versions))=(to_regprocedure('access.valid_pre_benefit_employer_amount_permission(uuid,text,uuid,text,text[],text[])') IS NOT NULL)
          AND (NOT (120=ANY(versions)) OR EXISTS (SELECT FROM pg_constraint
            WHERE conrelid=to_regclass('access.policy_version') AND conname='policy_version_scope_kind_check' AND contype='c' AND convalidated
              AND replace(pg_get_expr(conbin,conrelid),'::text','') =
                '(scope_kind = ANY (ARRAY[''instance'', ''enterprise'', ''bu'', ''department'', ''position'', ''defined_position'', '
                || '''position_catalog'', ''person'', ''employer'', ''payroll_member'', ''payroll_group'', '
                || '''payroll_attribution'', ''assignment_population'', ''hr_service'', ''compplan'', ''graderate'', ''grade'''
                || CASE WHEN 127=ANY(versions) THEN ', ''payroll_source_assignment''' ELSE '' END
                || CASE WHEN 130=ANY(versions) THEN ', ''benefit_enrollment_person''' ELSE '' END
                || CASE WHEN 133=ANY(versions) THEN ', ''direct_hire''' ELSE '' END
                || CASE WHEN 134=ANY(versions) THEN ', ''tax_principal'', ''contribution_principal'', ''tax_withholding'', ''tax_withholding_all'', ''contribution_account'', ''contribution_account_all''' ELSE '' END
                || CASE WHEN 139=ANY(versions) THEN ', ''additional_job''' ELSE '' END || ']))'))
          AND (117=ANY(versions))=(to_regclass('access.hr_service_selection') IS NOT NULL)
          AND (117=ANY(versions))=(to_regprocedure('access.hr_service_selection_value(uuid,uuid,boolean)') IS NOT NULL)
          AND (117=ANY(versions))=(to_regprocedure('access.valid_pre_hr_service_permission(uuid,text,uuid,text,text[],text[])') IS NOT NULL)
          AND (117=ANY(versions))=(to_regprocedure('access.original_pre_hr_service_command(uuid,uuid)') IS NOT NULL)
          AND NOT EXISTS(SELECT FROM unnest(ARRAY['access.grant_revision','access.management_mandate','access.hr_service_selection']) r
            WHERE (117=ANY(versions))<>EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass(r) AND tgname='hr_service_binding'
              AND tgfoid=to_regprocedure('access.check_hr_service_selection()') AND tgenabled='O' AND tgdeferrable AND tginitdeferred))
          AND (117=ANY(versions))=EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('access.hr_service_selection')
            AND tgname='immutable_fact' AND tgfoid=to_regprocedure('access.freeze_scope_original()') AND tgenabled='O')
          AND NOT EXISTS(SELECT FROM unnest(ARRAY['area_id','area_record_id','area_revision','area_source_version',
            'subarea_id','subarea_record_id','subarea_revision','subarea_source_version']) n WHERE (117=ANY(versions))<>
            EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('access.hr_service_selection') AND attname=n AND atttypid='uuid'::regtype AND NOT attisdropped))
          AND NOT EXISTS (SELECT FROM unnest(ARRAY['access.grant_assignment','access.management_mandate']) rel
            WHERE (80=ANY(versions) AND NOT 109=ANY(versions)) <> EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass(rel) AND attname='attribution' AND atttypid='jsonb'::regtype AND NOT attisdropped))
          AND NOT EXISTS (
            SELECT FROM (VALUES ('fact','jsonb',true),('purpose_role','text',false),('member_kind','text',false),
              ('basis','text',false),('target_id','uuid',false),('require_bu','boolean',false),('require_location','boolean',false)) col(name,typ,legacy)
            LEFT JOIN pg_attribute a ON a.attrelid=to_regclass('organization.legal_purpose_member') AND a.attname=col.name AND NOT a.attisdropped
            WHERE CASE WHEN 32=ANY(versions) AND col.legacy<>(94=ANY(versions))
                       THEN a.atttypid IS DISTINCT FROM col.typ::regtype ELSE a.attname IS NOT NULL END)
          AND (94=ANY(versions))=EXISTS(SELECT FROM pg_constraint WHERE conrelid=to_regclass('organization.legal_purpose_member')
            AND conname='legal_purpose_member_target' AND contype='c' AND convalidated)
          AND (81=ANY(versions))=(to_regclass('recruiting.offer_query') IS NOT NULL)
          AND NOT EXISTS(SELECT FROM (VALUES
              (95,'personnel.address_place_parent','parent_source','uuid'),(95,'personnel.history_query_version','included','boolean'),
              (95,'personnel.source','verification_material_digest','bytea'),(95,'personnel.profile_item_payload','issued_in','xid8'),
              (100,'recruiting.published_terms','arrival_day','date'),(100,'recruiting.offer_legal_binding','binding_id','uuid'),
              (104,'staffing.appointment_member','roster_line','uuid'),(104,'staffing.assignment_segment','grade_id','uuid'),
              (104,'staffing.assignment_segment','place_id','uuid'),(104,'staffing.assignment_segment','adopted_seats','integer'),
              (104,'staffing.duty_observation_revision','paper_observed_through','date'),
              (104,'staffing.employment_action_revision','operator_display_name','text')
          ) field(ver,rel,col,typ) WHERE (ver=ANY(versions)) <> EXISTS(SELECT FROM pg_attribute
              WHERE attrelid=to_regclass(rel) AND attname=col AND atttypid=typ::regtype AND NOT attisdropped))
          AND NOT EXISTS(SELECT FROM (VALUES (95,'personnel.address_place_parent'),(95,'personnel.history_query_source'),
              (100,'recruiting.published_terms'),(100,'recruiting.offer_legal_binding'),(100,'recruiting.offer_segment'),
              (104,'staffing.appointment_member'),(104,'staffing.action_placement'),(104,'staffing.action_legal_period')) tab(ver,rel)
              WHERE (ver=ANY(versions)) <> EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass(rel) AND tgname='seal_original' AND tgenabled='O'))
          AND NOT EXISTS(SELECT FROM unnest(ARRAY['staffing.assignment_placement_details','staffing.duty_revision_details',
              'staffing.employment_revision_details']) rel WHERE (104=ANY(versions)) <> (to_regclass(rel) IS NOT NULL))
          AND NOT EXISTS(SELECT FROM (VALUES ('staffing.appointment_version','members',39),
              ('staffing.assignment_segment','adoption',37),('staffing.assignment_segment','grade_ref',47),
              ('staffing.assignment_segment','location_ref',42),('staffing.duty_observation_revision','fact',53),
              ('staffing.employment_action_revision','adoption',42),('staffing.employment_action_revision','operator_snapshot',42)) m(rel,col,introduced)
              WHERE (m.introduced=ANY(versions) AND NOT 104=ANY(versions)) <> EXISTS(SELECT FROM pg_attribute
                WHERE attrelid=to_regclass(m.rel) AND attname=m.col AND atttypid='jsonb'::regtype AND NOT attisdropped))
          AND NOT EXISTS(SELECT FROM unnest(ARRAY['staffing.appointment_member','staffing.action_hire_evidence','staffing.action_legal_period',
              'staffing.action_legal_binding','staffing.action_placement','staffing.action_transfer_evidence','staffing.action_location_evidence',
              'staffing.action_secondary_evidence','staffing.action_promotion_evidence','staffing.action_probation_evidence',
              'staffing.action_manager_evidence','staffing.action_exit_evidence']) rel
              WHERE (104=ANY(versions)) <> (to_regclass(rel) IS NOT NULL))
          AND NOT EXISTS(SELECT FROM (VALUES ('recruiting.offer','terms',50),('recruiting.offer_segment','adoption',50)) m(rel,col,introduced)
              WHERE (m.introduced=ANY(versions) AND NOT 100=ANY(versions)) <> EXISTS(SELECT FROM pg_attribute
                WHERE attrelid=to_regclass(m.rel) AND attname=m.col AND atttypid='jsonb'::regtype AND NOT attisdropped))
          AND NOT EXISTS(SELECT FROM unnest(ARRAY['recruiting.published_terms','recruiting.offer_legal_period','recruiting.offer_legal_binding']) rel
              WHERE (100=ANY(versions)) <> (to_regclass(rel) IS NOT NULL))
          AND (100=ANY(versions))=EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('recruiting.offer_segment')
              AND attname='policy_revision' AND atttypid='text'::regtype AND NOT attisdropped)
          AND NOT EXISTS (
            SELECT FROM (VALUES ('attributes','jsonb',true),('issuing_country_adoption','jsonb',true),
              ('document_name','text',false),('issuing_country','text',false),('issuer','text',false),
              ('issue_date','date',false),('expiry_date','date',false),('issuing_country_id','uuid',false),
              ('issuing_country_source_version','uuid',false),('issuing_country_record_id','uuid',false),
              ('issuing_country_revision','uuid',false),('issuing_country_adoption_date','date',false)) col(name,typ,legacy)
            LEFT JOIN pg_attribute a ON a.attrelid=to_regclass('personnel.document_payload') AND a.attname=col.name AND NOT a.attisdropped
            WHERE CASE WHEN 31=ANY(versions) AND col.legacy<>(87=ANY(versions))
                       THEN a.atttypid IS DISTINCT FROM col.typ::regtype ELSE a.attname IS NOT NULL END)
          AND NOT EXISTS (SELECT FROM (VALUES ('personnel.identity_payload','basic',31,'former_name','text'),
            ('personnel.identity_payload','nationality_adoption',31,'nationality_revision','uuid'),
            ('personnel.source','decision',29,'assigned_number','text'),('personnel.source','verification',29,'verification_confirmed','boolean'),
            ('personnel.terminal','fault',29,'fault_status','integer'),('personnel.profile_item_payload','fields',34,'account_number','text'),
            ('personnel.profile_item_payload','adoptions',34,'street','text'),('personnel.history_query','scope',68,'through_version','uuid'))
            m(rel,legacy,introduced,current_col,typ)
            WHERE ((m.introduced=ANY(versions) OR (m.introduced=29 AND to_regclass('personnel.person') IS NOT NULL))
                   AND NOT 95=ANY(versions)) <> EXISTS(SELECT FROM pg_attribute
              WHERE attrelid=to_regclass(m.rel) AND attname=m.legacy AND atttypid='jsonb'::regtype AND NOT attisdropped)
            OR (95=ANY(versions)) <> EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass(m.rel)
              AND attname=m.current_col AND atttypid=m.typ::regtype AND NOT attisdropped))
          AND NOT EXISTS (SELECT FROM unnest(ARRAY['personnel.address_place_adoption','personnel.address_place_parent',
            'personnel.history_query_source','personnel.history_query_version_set','personnel.history_query_version']) rel
            WHERE (95=ANY(versions)) <> (to_regclass(rel) IS NOT NULL))
          AND (89=ANY(versions))=(to_regclass('worktime.publication_date') IS NOT NULL)
          AND (89=ANY(versions))=EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('worktime.publication_date')
            AND tgname='immutable_publication_date' AND tgenabled='O')
          AND (128=ANY(versions))=EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('worktime.publication')
            AND attname='status' AND atttypid='text'::regtype AND attnotnull AND NOT attisdropped)
          AND (NOT (89=ANY(versions)) OR (128=ANY(versions))=EXISTS(SELECT FROM pg_attribute
            WHERE attrelid=to_regclass('worktime.publication') AND attname='days' AND NOT attnotnull AND NOT attisdropped))
          AND (132=ANY(versions))=(to_regclass('benefits.people_query') IS NOT NULL)
          AND (132=ANY(versions))=(to_regclass('benefits.closed_request') IS NOT NULL)
          AND (132=ANY(versions))=EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('benefits.closed_request')
            AND tgname='immutable_closed_request' AND tgtype=27 AND tgenabled='O' AND tgfoid=to_regprocedure('benefits.immutable_source()'))
          AND (132=ANY(versions))=EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('benefits.closed_request')
            AND attname='target_id' AND atttypid='uuid'::regtype AND attnotnull AND NOT attisdropped)
          AND (132=ANY(versions))=EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('benefits.people_query')
            AND attname='session_id' AND atttypid='uuid'::regtype AND attnotnull AND NOT attisdropped)
          AND (128=ANY(versions))=(to_regclass('worktime.publication_coverage') IS NOT NULL)
          AND (128=ANY(versions))=EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('worktime.publication_coverage')
            AND tgname='immutable_publication_coverage' AND tgtype=27 AND tgenabled='O' AND tgfoid=to_regprocedure('payroll.immutable_fact()'))
          AND NOT EXISTS (SELECT FROM (VALUES
            ('plan_option','immutable_option'),('enrollment','immutable_enrollment'),('enrollment_revision','immutable_enrollment_revision'),
            ('cost','immutable_cost'),('cost_revision','immutable_cost_revision'),('command_receipt','immutable_command_receipt')) rel(name,trig)
            WHERE (128=ANY(versions))<>(to_regclass('benefits.'||rel.name) IS NOT NULL)
               OR (128=ANY(versions))<>EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('benefits.'||rel.name)
                  AND tgname=rel.trig AND tgtype=27 AND tgenabled='O' AND tgfoid=to_regprocedure('benefits.immutable_source()')))
          AND NOT EXISTS (SELECT FROM (VALUES ('instance_id','uuid'),('revision','uuid'),('date_count','integer'),
            ('ordinal','integer'),('actual_date','date')) col(name,typ)
            LEFT JOIN pg_attribute a ON a.attrelid=to_regclass('worktime.publication_date') AND a.attname=col.name AND NOT a.attisdropped
            WHERE 89=ANY(versions) AND a.atttypid IS DISTINCT FROM col.typ::regtype)
          AND NOT EXISTS (SELECT FROM (VALUES
            ('fact','jsonb',true),('assignment_source','uuid',false),('person_id','uuid',false),
            ('previous_revision','uuid',false),('absence_revision','uuid',false),('unit','text',false),
            ('days','integer',false),('operator_name','text',false),('published_second','timestamptz',false),
            ('published_nanosecond','integer',false),('date_count','integer',false)) col(name,typ,legacy)
            LEFT JOIN pg_attribute a ON a.attrelid=to_regclass('worktime.publication') AND a.attname=col.name AND NOT a.attisdropped
            WHERE CASE WHEN 75=ANY(versions) AND col.legacy<>(89=ANY(versions))
                  THEN a.atttypid IS DISTINCT FROM col.typ::regtype ELSE a.attname IS NOT NULL END)
          AND NOT EXISTS (SELECT FROM (VALUES
            ('compensation.grade_rate_revision','fact','jsonb',59),('compensation.grade_rate_revision','start_date','date',96),
            ('compensation.grade_rate_revision','valid_through','date',96),('compensation.grade_rate_revision','active','boolean',96),
            ('compensation.grade_rate_revision','form','text',96),('compensation.grade_rate_revision','grade_source_version','uuid',96),
            ('compensation.grade_rate_revision','amount','numeric',96),('compensation.plan_revision','fact','jsonb',60),
            ('compensation.plan_revision','start_date','date',96),('compensation.plan_revision','active','boolean',96),
            ('compensation.plan_revision','name','text',96),('compensation.plan_revision','scope_version','uuid',96),
            ('compensation.plan_revision','has_components','boolean',96),('compensation.plan_version','operator','jsonb',60),
            ('compensation.plan_version','operator_subject','uuid',96),('compensation.plan_version','operator_name','text',96),
            ('compensation.plan_version','operator_login','text',96),('compensation.plan_version','operator_kind','text',96),
            ('compensation.plan_version','operator_evidence','text',96),('compensation.grade_rate_version','operator','jsonb',59),
            ('compensation.grade_rate_version','operator_subject','uuid',96),('compensation.grade_rate_version','operator_name','text',96),
            ('compensation.grade_rate_version','operator_login','text',96),('compensation.grade_rate_version','operator_kind','text',96),
            ('compensation.grade_rate_version','operator_evidence','text',96),('compensation.grade_rate_receipt','result','jsonb',59),
            ('compensation.grade_rate_receipt','outcome','text',96),('compensation.grade_rate_receipt','object_id','uuid',96),
            ('compensation.grade_rate_receipt','has_fields','boolean',96),('compensation.grade_rate_receipt','failure_code','text',96),
            ('compensation.plan_receipt','result','jsonb',60),('compensation.plan_receipt','outcome','text',96),
            ('compensation.plan_receipt','object_id','uuid',96),('compensation.plan_receipt','has_fields','boolean',96),
            ('compensation.plan_receipt','failure_code','text',96),('compensation.grade_rate_outbox','event','jsonb',59),
            ('compensation.plan_outbox','event','jsonb',60),('configuration.plan_scope_version','policy','jsonb',60),
            ('configuration.plan_scope_version','mode','text',96),('configuration.plan_scope_version','observed_from','date',96),
            ('configuration.plan_scope_version','has_members','boolean',96),('configuration.plan_recommendation_revision','entries','jsonb',74),
            ('configuration.plan_recommendation_revision','has_entries','boolean',96)
            ) col(rel,name,typ,introduced) LEFT JOIN pg_attribute a ON a.attrelid=to_regclass(col.rel) AND a.attname=col.name AND NOT a.attisdropped
            -- The original management-only 59 has no compensation schema.
            -- Its ledger and management objects are validated below.
            WHERE CASE WHEN col.introduced=ANY(versions)
                        AND (col.introduced<>59 OR to_regnamespace('compensation') IS NOT NULL)
                        AND (col.introduced=96 OR NOT 96=ANY(versions))
                       THEN a.atttypid IS DISTINCT FROM col.typ::regtype ELSE a.attname IS NOT NULL END)
          AND NOT EXISTS (SELECT FROM unnest(ARRAY['compensation.plan_component','compensation.plan_component_rate',
              'compensation.plan_basis_member','compensation.grade_rate_receipt_field','compensation.plan_receipt_field',
              'configuration.plan_scope_member','configuration.plan_recommendation_entry']) rel
            WHERE (96=ANY(versions)) <> (to_regclass(rel) IS NOT NULL) OR EXISTS (
              SELECT FROM unnest(ARRAY['member_insert','immutable_fact']) trig WHERE (96=ANY(versions)) <>
              EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass(rel) AND tgname=trig AND tgenabled='O')))
          AND `+compensationAwardBonusColumns+`
          AND (82=ANY(versions))=EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('payroll.trial') AND attname='save_order' AND atttypid='bigint'::regtype AND NOT attisdropped)
          AND ((76=ANY(versions) AND NOT 109=ANY(versions))=EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('access.query_target') AND attname='pay_scope' AND atttypid='jsonb'::regtype AND NOT attisdropped)
            AND (76=ANY(versions) AND NOT 109=ANY(versions))=EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('access.management_mandate') AND attname='pay_scope' AND atttypid='jsonb'::regtype AND NOT attisdropped)
            AND (76=ANY(versions))=(to_regprocedure('access.valid_pre_pay_scope_permission(uuid,text,uuid,text,text[],text[])') IS NOT NULL))
          AND NOT EXISTS (SELECT FROM (VALUES
            ('worktime.publication','immutable_publication'),('payroll.time_adoption','immutable_time_adoption'),
            ('tax.assessment','immutable_assessment'),('tax.commitment','immutable_commitment'),
            ('contribution.obligation','immutable_obligation'),('contribution.deduction','immutable_deduction'),
            ('payroll.sealed_result','immutable_sealed_result'),('payroll.formal_allowance','immutable_formal_allowance'),
            ('payroll.payable','immutable_payable'),('payroll.payslip','immutable_payslip'),
            ('payment.attempt','immutable_fact'),('payment.observation','immutable_fact'),
            ('cost.journal','immutable_fact'),('cost.posting_receipt','immutable_fact')) required(rel,trig)
            WHERE (75=ANY(versions)) <> (to_regclass(rel) IS NOT NULL) OR
            (75=ANY(versions)) <> EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass(rel) AND tgname=trig AND tgenabled='O'))
          AND NOT EXISTS (SELECT FROM unnest(ARRAY['payroll.settlement_outbox','tax.settlement_outbox','contribution.settlement_outbox','payment.settlement_inbox','cost.settlement_inbox']) rel
            WHERE (77=ANY(versions)) <> (to_regclass(rel) IS NOT NULL) OR
                  (77=ANY(versions)) <> EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass(rel) AND tgname='immutable_fact' AND tgenabled='O'))
          AND NOT EXISTS (SELECT FROM unnest(ARRAY['compensation.bonus_cycle','compensation.bonus_line','compensation.bonus_roster','compensation.bonus_allocation','compensation.bonus_funding','compensation.bonus_grant','compensation.bonus_outbox','compensation.bonus_receipt','payroll.bonus_adoption','payroll.bonus_consumption']) rel
 WHERE (78=ANY(versions)) <> (to_regclass(rel) IS NOT NULL) OR (78=ANY(versions)) <> EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass(rel) AND tgname='immutable_fact' AND tgenabled='O'))
          AND NOT EXISTS (SELECT FROM unnest(ARRAY['compensation.bonus_grant_revision','compensation.bonus_revision_outbox','compensation.bonus_pool_transfer','payment.payroll_recovery']) rel
            WHERE (79=ANY(versions)) <> (to_regclass(rel) IS NOT NULL) OR (79=ANY(versions)) <> EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass(rel) AND tgname='immutable_fact' AND tgenabled='O'))
          AND ((84=ANY(versions))=(to_regclass('compensation.bonus_cycle_closure') IS NOT NULL)
            AND (84=ANY(versions))=EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('compensation.bonus_cycle_closure') AND tgname='immutable_fact' AND tgenabled='O')
            AND (84=ANY(versions))=EXISTS(SELECT FROM pg_constraint WHERE conrelid=to_regclass('compensation.bonus_allocation') AND conname='bonus_exit_evidence' AND convalidated))
          AND NOT EXISTS (SELECT FROM (VALUES
            ('raise_cycle',83,'policy','jsonb'),('raise_line',83,'basis','jsonb'),('raise_receipt',83,'fact','jsonb'),
            ('raise_allocation',85,'parts','jsonb'),('raise_allocation',85,'costs','jsonb'),
            ('raise_cycle',90,'name','text'),('raise_cycle',90,'fiscal_from','date'),('raise_cycle',90,'fiscal_through','date'),
            ('raise_cycle',90,'effective_date','date'),('raise_cycle',90,'open_date','date'),('raise_cycle',90,'close_date','date'),
            ('raise_line',90,'assignment_source','uuid'),('raise_line',90,'base_award_id','uuid'),('raise_line',90,'base_revision','uuid'),
            ('raise_line',90,'monthly_cents','bigint'),('raise_line',90,'plan_id','uuid'),('raise_line',90,'issue','text'),
            ('raise_receipt',90,'cycle_id','uuid'),('raise_receipt',90,'line_id','uuid'),('raise_receipt',90,'allocation_version','integer'),
            ('raise_receipt',90,'award_id','uuid'),('raise_receipt',90,'revision','uuid'),('raise_allocation',90,'increment_count','integer'),('raise_allocation',90,'pool_count','integer'),
            ('raise_increment',90,'ordinal','bigint'),('raise_increment',90,'reason','text'),('raise_increment',90,'reference','text'),
            ('raise_increment',90,'monthly_cents','bigint'),('raise_pool_charge',90,'reference','text'),('raise_pool_charge',90,'cents','bigint')
          ) col(rel,introduced,name,typ)
            LEFT JOIN pg_attribute a ON a.attrelid=to_regclass('compensation.'||col.rel) AND a.attname=col.name AND NOT a.attisdropped
            WHERE CASE WHEN col.introduced=ANY(versions) AND (col.introduced=90 OR NOT 90=ANY(versions))
                 THEN a.atttypid IS DISTINCT FROM col.typ::regtype ELSE a.attname IS NOT NULL END)
          AND (90=ANY(versions))=EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('compensation.raise_allocation')
            AND tgname='complete_members' AND tgenabled='O' AND tgdeferrable AND tginitdeferred)
          AND NOT EXISTS (SELECT FROM unnest(ARRAY['compensation.raise_increment','compensation.raise_pool_charge']) rel
            WHERE (90=ANY(versions)) <> (to_regclass(rel) IS NOT NULL) OR EXISTS (
              SELECT FROM unnest(ARRAY['complete_members','immutable_fact']) trig WHERE (90=ANY(versions)) <>
                EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass(rel) AND tgname=trig AND tgenabled='O')))
          AND NOT EXISTS (SELECT FROM unnest(ARRAY['compensation.raise_allocation','compensation.raise_budget_entry']) rel
            WHERE (85=ANY(versions)) <> (to_regclass(rel) IS NOT NULL) OR (85=ANY(versions)) <> EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass(rel) AND tgname='immutable_fact' AND tgenabled='O'))
          AND NOT EXISTS (SELECT FROM unnest(ARRAY['compensation.raise_cycle','compensation.raise_line','compensation.raise_pool','compensation.raise_receipt']) rel
            WHERE (83=ANY(versions)) <> (to_regclass(rel) IS NOT NULL) OR (83=ANY(versions)) <> EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass(rel) AND tgname='immutable_fact' AND tgenabled='O'))
 AND (75=ANY(versions))=(to_regprocedure('access.valid_pre_settlement_permission(uuid,text,uuid,text,text[],text[])') IS NOT NULL)
          AND ((72=ANY(versions))=(to_regclass('access.role_period') IS NOT NULL))
          AND ((74=ANY(versions))=(to_regclass('configuration.plan_recommendation_period') IS NOT NULL)
            AND (74=ANY(versions))=EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('configuration.plan_recommendation_revision') AND tgname='immutable_recommendation' AND tgenabled='O'))
          AND ((73=ANY(versions))=(to_regclass('payroll.pay_period') IS NOT NULL)
            AND (73=ANY(versions))=(to_regclass('payroll.group_period') IS NOT NULL)
            AND (73=ANY(versions))=(to_regclass('payroll.membership_period') IS NOT NULL)
            AND (73=ANY(versions))=(to_regclass('compensation.allowance_outbox') IS NOT NULL)
            AND (73=ANY(versions))=(to_regclass('payroll.trial_batch') IS NOT NULL)
            AND (73=ANY(versions))=EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('payroll.input') AND attname='source_id' AND NOT attisdropped)
            AND (73=ANY(versions))=EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('payroll.calendar_revision') AND tgname='immutable_calendar_revision' AND tgenabled='O'))
          AND ((71=ANY(versions))=(to_regclass('personnel.address_type_stop_deletion') IS NOT NULL)
            AND (71=ANY(versions))=(to_regprocedure('access.valid_pre_catalog_deletion_permission(uuid,text,uuid,text,text[],text[])') IS NOT NULL)
            AND (71<>ALL(versions) OR EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('personnel.address_type_stop_deletion') AND tgname='immutable_deletion' AND tgenabled='O')))
          AND (CASE WHEN 65=ANY(versions) THEN
            EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('personnel.address_type_revision') AND attname='previous_revision' AND atttypid='uuid'::regtype AND NOT attisdropped)
            AND (SELECT count(*)=3 FROM pg_constraint WHERE conrelid=to_regclass('personnel.address_type_revision') AND convalidated
              AND conname IN ('address_type_previous_revision','address_type_distinct_previous','address_type_single_successor'))
            ELSE NOT EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('personnel.address_type_revision') AND attname='previous_revision' AND NOT attisdropped)
              AND NOT EXISTS(SELECT FROM pg_constraint WHERE conrelid=to_regclass('personnel.address_type_revision')
                AND conname IN ('address_type_previous_revision','address_type_distinct_previous','address_type_single_successor')) END)
          AND (CASE WHEN 70=ANY(versions) THEN
               to_regclass('compensation.delivery_outbox') IS NOT NULL AND to_regclass('payroll.adoption') IS NOT NULL
               AND to_regclass('payroll.trial') IS NOT NULL AND to_regclass('payroll.basic_scheme') IS NOT NULL
               AND EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('payroll.adoption') AND tgname='immutable_adoption' AND tgenabled='O') AND EXISTS(SELECT FROM pg_constraint WHERE conrelid=to_regclass('payroll.input') AND contype='x' AND convalidated)
               ELSE to_regnamespace('payroll') IS NULL AND to_regclass('compensation.award_delivery') IS NULL END)
          AND ((68=ANY(versions))=(to_regclass('personnel.history_query') IS NOT NULL))
          AND (CASE WHEN 67=ANY(versions) THEN EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('compensation.award_comparison') AND tgname='immutable_comparison' AND tgenabled='O') ELSE to_regclass('compensation.award_comparison') IS NULL END)
          AND (CASE WHEN 69=ANY(versions) THEN (to_regclass('access.query_permission') IS NOT NULL AND to_regclass('access.base_pay_grant') IS NULL
            AND EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('access.query_target') AND attname='selected_version' AND atttypid='uuid'::regtype AND NOT attisdropped)
            AND EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('access.query_target') AND tgname='immutable_query_target' AND tgenabled='O')
            AND EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('access.grant_revision') AND tgname='check_query_binding' AND tgenabled='O')
            AND (SELECT count(*)=2 FROM pg_constraint WHERE (conrelid,conname) IN ((to_regclass('access.person_grant'),'directory_grants_moved'),(to_regclass('access.employment_grant'),'employment_query_grants_moved')) AND convalidated))
            ELSE to_regclass('access.query_target') IS NULL END)
          AND (CASE WHEN 66=ANY(versions) THEN
            (SELECT count(*)=4 FROM pg_attribute WHERE attrelid=to_regclass('access.security_event') AND NOT attisdropped
              AND (attname,atttypid) IN (('session_ref','uuid'::regtype),('export_object_type','text'::regtype),
                 ('export_fields','text[]'::regtype),('export_rows','integer'::regtype)))
            AND (SELECT count(*)=3 FROM pg_constraint WHERE conrelid=to_regclass('access.security_event')
              AND conname IN ('security_event_kind','security_event_operation_summary','security_event_session_ref') AND convalidated)
            AND EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('access.security_event') AND tgname='immutable_security_event'
              AND tgfoid=to_regprocedure('access.protect_security_event()') AND tgenabled='O')
            ELSE NOT EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('access.security_event') AND NOT attisdropped
              AND attname IN ('session_ref','export_object_type','export_fields','export_rows')) END)
          AND (NOT (57=ANY(versions)) OR (EXISTS(SELECT FROM pg_index WHERE indexrelid=to_regclass('staffing.manager_start_per_purpose') AND NOT indisunique AND indisvalid)
            AND EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('staffing.assignment_publication') AND tgname='check_reporting_starts' AND tgenabled='O' AND tgfoid=to_regprocedure('staffing.check_reporting_starts()'))))
          AND (NOT (56=ANY(versions)) OR to_regclass('staffing.probation_receipt_assignment') IS NOT NULL)
          AND (NOT (55=ANY(versions)) OR (to_regclass('staffing.hired_offer') IS NOT NULL AND to_regclass('recruiting.hire_handoff') IS NOT NULL AND (NOT 100=ANY(versions))=(to_regclass('recruiting.offer_revised_terms') IS NOT NULL) AND to_regclass('recruiting.handoff_cancellation') IS NOT NULL))
          AND (NOT (54=ANY(versions)) OR (to_regclass('staffing.employment_contract') IS NOT NULL AND to_regclass('staffing.contract_process') IS NOT NULL AND to_regclass('access.contract_fixture') IS NOT NULL))
          AND (NOT (53=ANY(versions)) OR (to_regclass('staffing.duty_application') IS NOT NULL AND to_regclass('staffing.duty_observation_revision') IS NOT NULL AND to_regclass('access.duty_fixture') IS NOT NULL))
          AND (NOT (52=ANY(versions)) OR (to_regclass('staffing.position_succession') IS NOT NULL AND to_regclass('access.employment_succession_fixture') IS NOT NULL))
          AND (NOT (51=ANY(versions)) OR (to_regclass('staffing.transfer_exchange') IS NOT NULL AND to_regclass('staffing.transfer_exchange_revision') IS NOT NULL))
          AND (NOT (50=ANY(versions)) OR (to_regclass('recruiting.offer_segment') IS NOT NULL AND to_regclass('recruiting.position_intake') IS NOT NULL AND to_regclass('access.offer_grant') IS NOT NULL))
          AND (NOT (49=ANY(versions)) OR (to_regclass('staffing.position_intake') IS NOT NULL AND to_regclass('staffing.position_replenishment') IS NOT NULL AND to_regclass('staffing.position_replenishment_closed') IS NOT NULL))
          AND (NOT (48=ANY(versions)) OR (to_regclass('staffing.manager_agreement') IS NOT NULL AND to_regclass('staffing.employment_exit') IS NOT NULL AND to_regclass('staffing.assignment_exit') IS NOT NULL AND to_regclass('access.employment_lifecycle_fixture') IS NOT NULL))
          AND (NOT (47=ANY(versions)) OR (to_regclass('staffing.promotion_transfer') IS NOT NULL AND to_regclass('access.employment_promotion_fixture') IS NOT NULL))
          AND (NOT (46=ANY(versions)) OR (to_regclass('staffing.relationship_probation_fact') IS NOT NULL
             AND to_regclass('access.employment_probation_fixture') IS NOT NULL))
          AND (NOT (45=ANY(versions)) OR (
             to_regclass('staffing.assignment_issued_positive_number') IS NOT NULL
             AND to_regclass('access.employment_parallel_fixture') IS NOT NULL
             AND EXISTS(SELECT FROM information_schema.columns WHERE table_schema='staffing' AND table_name='assignment' AND column_name='period' AND is_nullable='NO')))
          AND (NOT (44=ANY(versions)) OR (
             to_regclass('staffing.employment_revision_publication') IS NOT NULL AND to_regclass('access.employment_history_fixture') IS NOT NULL
             AND EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('staffing.assignment_publication') AND tgname='revision_publication' AND tgenabled='O')))
          AND (NOT (102=ANY(versions)) OR 73=ANY(versions))
          AND (NOT (103=ANY(versions)) OR (79=ANY(versions) AND 84=ANY(versions)))
          AND (NOT (96=ANY(versions)) OR 74=ANY(versions))
          AND (NOT (43=ANY(versions)) OR to_regclass('access.employment_register_fixture') IS NOT NULL)
          AND (NOT (42=ANY(versions)) OR (
               EXISTS(SELECT FROM pg_constraint WHERE conrelid=to_regclass('staffing.assignment_segment') AND conname='assignment_source_period' AND contype='x' AND convalidated)
               AND EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('staffing.assignment_member') AND tgname='sealed_source' AND tgenabled='O')
               AND to_regclass('staffing.assignment_head') IS NOT NULL))
          AND (NOT (41=ANY(versions)) OR (
               EXISTS(SELECT FROM pg_constraint WHERE conrelid=to_regclass('staffing.assignment') AND conname='assignment_record' AND convalidated AND confrelid=to_regclass('staffing.employment_record'))
               AND EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('staffing.employment_record') AND tgname='immutable_fact' AND tgenabled='O')))
          AND (NOT (39=ANY(versions)) OR (to_regclass('staffing.hire_single_decision') IS NOT NULL AND to_regclass('staffing.hire_roster_line') IS NOT NULL AND EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('staffing.appointment_version') AND tgname='immutable_fact' AND tgenabled='O')))
          AND (NOT (37=ANY(versions)) OR (to_regclass('staffing.employment_primary') IS NOT NULL AND EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('staffing.employment_action') AND tgname='immutable_fact' AND tgenabled='O')))
          AND (NOT (35=ANY(versions)) OR (
               EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('staffing.hire_rule_source')
                 AND tgname='immutable_source' AND tgenabled='O' AND tgfoid=to_regprocedure('staffing.immutable_fact()'))
               AND EXISTS(SELECT FROM pg_constraint WHERE conrelid=to_regclass('staffing.hire_rule_source')
                 AND conname='hire_rule_period_unique' AND contype='x' AND convalidated)))
          AND (NOT (33=ANY(versions)) OR NOT EXISTS(
                 SELECT FROM (VALUES ('organization.legal_purpose_terminal'),('staffing.assignment_policy_terminal')) r(name)
                 WHERE NOT EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass(r.name) AND tgname='immutable_terminal' AND tgenabled='O')))
          AND (NOT (32=ANY(versions)) OR (
               NOT EXISTS(SELECT FROM (VALUES ('organization.legal_purpose'),('staffing.assignment_policy')) owner(prefix)
                   CROSS JOIN (VALUES ('_source','immutable_source'),('_member','immutable_member'),('_member','sealed_member'),('_outbox','immutable_event')) guard(suffix,name)
                   WHERE NOT EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass(owner.prefix || guard.suffix) AND tgname=guard.name AND tgenabled='O'))
               AND (58=ANY(versions) OR EXISTS(SELECT FROM pg_constraint WHERE conrelid=to_regclass('access.subject_grant') AND conname='readiness_rule_scope'))))
          AND CASE
             WHEN cardinality(versions)>=28 THEN $2='staffing-unified-quota-1'
             WHEN cardinality(versions) IN (26,27) AND $2='staffing-job-classification-1' THEN
                to_regprocedure('access.person_policy_for_use(uuid)') IS NOT NULL AND to_regclass('personnel.person') IS NOT NULL
                AND (cardinality(versions)=26 OR to_regclass('personnel.current_document_number') IS NOT NULL)
             WHEN cardinality(versions)=27 THEN $2 IN ('staffing-quota-1','staffing-allocation-1')
             WHEN cardinality(versions)=26 THEN $2 IN ('staffing-classification-reporting-1','staffing-quota-1')
             WHEN cardinality(versions)=25 THEN $2='staffing-job-classification-1'
             WHEN cardinality(versions)=24 THEN $2 IN ('staffing-job-function-1','staffing-reporting-1')
             WHEN cardinality(versions)>=22 THEN $2='staffing-hierarchy-1'
             WHEN cardinality(versions)=21 THEN $2='staffing-position-1'
             WHEN cardinality(versions)=20 THEN $2='staffing-grade-ladder-2'
             WHEN cardinality(versions)=19 THEN $2='staffing-grade-ladder-1'
             WHEN cardinality(versions)=18 THEN $2='staffing-grade-1'
             WHEN cardinality(versions)=17 THEN $2='staffing-job-foundation-1'
             ELSE $2='' END
         FROM (SELECT array_agg(version_id ORDER BY version_id) versions,
            array_agg(version_id ORDER BY version_id) FILTER (WHERE version_id NOT IN (90,96,102,103,113)) other_versions,
            max(version_id) FILTER (WHERE version_id NOT IN (90,96,102,103,113)) other_last,
                    max(version_id) FILTER (WHERE version_id<=31) person_prefix FROM
       (SELECT DISTINCT ON (version_id) version_id,is_applied FROM public.goose_db_version ORDER BY version_id,id DESC) latest
       WHERE is_applied AND version_id>0) ledger)
       AND CASE WHEN EXISTS(SELECT FROM public.goose_db_version WHERE version_id=64 AND is_applied) THEN management.complete
                WHEN management.present THEN $1 AND management.complete AND EXISTS(SELECT FROM public.goose_db_version WHERE version_id=59 AND is_applied)
                ELSE $1 END
       AND (NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=29 AND is_applied) OR (
           to_regprocedure('access.person_policy_for_use(uuid)') IS NOT NULL AND
           NOT EXISTS(SELECT FROM unnest(ARRAY['person','number','source','counter','terminal','identity_payload','evidence_payload','contact_payload','material','outbox','query','hold','disposition']) name WHERE to_regclass('personnel.'||name) IS NULL)))
       AND (NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=30 AND is_applied) OR to_regclass('personnel.current_document_number') IS NOT NULL OR to_regclass('personnel.document_occupied') IS NOT NULL)
       AND (NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=40 AND is_applied) OR
          (to_regclass('personnel.bank_account') IS NOT NULL AND to_regclass('personnel.person_bank_number') IS NOT NULL
           AND to_regclass('personnel.person_health_summary') IS NOT NULL AND to_regprocedure('access.person_data_purposes_for_use(uuid)') IS NOT NULL))
       AND (NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=38 AND is_applied) OR
           (to_regclass('personnel.person_highest_degree') IS NOT NULL AND to_regclass('personnel.person_highest_education') IS NOT NULL AND to_regclass('access.person_qualification_fixture') IS NOT NULL))
       AND (NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=36 AND is_applied) OR
           (to_regclass('access.hire_identity_fixture') IS NOT NULL AND EXISTS(SELECT FROM pg_constraint WHERE conrelid=to_regclass('access.person_grant') AND conname='person_grant_hire_action' AND convalidated)))
       AND (NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=34 AND is_applied) OR
           (to_regclass('personnel.person_address_primary') IS NOT NULL AND to_regclass('access.person_address_family_fixture') IS NOT NULL))
       AND (NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=31 AND is_applied) OR (
           to_regclass('personnel.document_payload') IS NOT NULL AND to_regclass('personnel.document_occupied') IS NOT NULL AND to_regclass('personnel.document_primary') IS NOT NULL
           AND to_regclass('personnel.contact_channel_primary') IS NOT NULL AND to_regclass('access.person_profile_fixture') IS NOT NULL
           AND EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('access.person_grant') AND attname='item_id' AND NOT attisdropped)))
       AND (NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=63 AND is_applied) OR (CASE WHEN EXISTS(SELECT FROM public.goose_db_version WHERE version_id=69 AND is_applied) THEN `+directedSalaryLayout+` ELSE `+basePayLayout+` END))
       AND (NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=62 AND is_applied) OR (
           EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('personnel.address_type') AND attname='valid_during' AND atttypid='daterange'::regtype AND attgenerated='s' AND NOT attisdropped)
           AND EXISTS(SELECT FROM pg_constraint WHERE conrelid=to_regclass('personnel.address_type') AND conname='address_type_period_bounds' AND convalidated)
           AND EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('personnel.address_type_revision') AND attname='dated' AND NOT attisdropped)))
       AND (NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=61 AND is_applied)
            OR ($1 AND `+legacyBasePay61+`) OR (
           to_regclass('personnel.address_type_choices') IS NOT NULL AND to_regclass('personnel.address_type_revision') IS NOT NULL
           AND to_regclass('personnel.address_type_not_applied') IS NOT NULL
           AND EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('personnel.address_type_revision') AND tgname='immutable_revision' AND tgenabled='O')
           AND EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('personnel.profile_item_payload') AND attname='address_type_revision' AND NOT attisdropped)))
       AND (NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=60 AND is_applied) OR (
           to_regclass('configuration.plan_scope_version') IS NOT NULL AND to_regclass('compensation.plan') IS NOT NULL
           AND to_regclass('compensation.plan_period') IS NOT NULL AND to_regclass('compensation.plan_version') IS NOT NULL
           AND to_regclass('compensation.plan_revision') IS NOT NULL AND to_regclass('compensation.plan_rate_use') IS NOT NULL
           AND to_regclass('compensation.plan_receipt') IS NOT NULL AND to_regclass('compensation.plan_outbox') IS NOT NULL))
       AND (NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=59 AND is_applied)
         OR ($1 AND management.complete AND to_regnamespace('compensation') IS NULL AND to_regnamespace('configuration') IS NULL
             AND NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id>59 AND is_applied)) OR (
           to_regclass('compensation.grade_rate') IS NOT NULL AND to_regclass('compensation.grade_rate_outbox') IS NOT NULL
           AND to_regclass('compensation.grade_rate_revision') IS NOT NULL AND to_regclass('compensation.grade_rate_period') IS NOT NULL
           AND to_regclass('compensation.grade_rate_version') IS NOT NULL AND to_regclass('compensation.grade_rate_receipt') IS NOT NULL))
       AND (NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=58 AND is_applied) OR (
           to_regclass('access.bound_permission') IS NOT NULL AND to_regprocedure('access.valid_permission(uuid,text,uuid,text,text[],text[])') IS NOT NULL
           AND NOT EXISTS(SELECT FROM (VALUES
             ('grant_assignment','immutable_assignment','protect_assignment_terms'),
             ('grant_revision','validate_binding','check_binding'),
             ('grant_revision','immutable_revision','protect_security_event'),
             ('policy_version','immutable_definition','protect_policy_version')) expected(rel,trig,fn)
             WHERE NOT EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('access.'||rel) AND tgname=trig
               AND tgenabled='O' AND tgfoid=to_regprocedure('access.'||fn||'()')))))
       AND (NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=14 AND is_applied) OR to_regclass('organization.enterprise_profile') IS NOT NULL)
       AND (NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=15 AND is_applied) OR to_regclass('organization.legal_entity') IS NOT NULL)
       AND (NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=17 AND is_applied) OR (to_regclass('staffing.job_family') IS NOT NULL AND to_regclass('staffing.job') IS NOT NULL AND to_regclass('staffing.storage_contract') IS NOT NULL))
       AND (NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=18 AND is_applied) OR to_regclass('staffing.grade') IS NOT NULL)
       AND (NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=19 AND is_applied) OR (to_regclass('staffing.grade_ladder') IS NOT NULL AND to_regclass('staffing.job_grade_manifest') IS NOT NULL AND to_regclass('staffing.grade_ladder_grade_manifest') IS NOT NULL))
       AND CASE
         WHEN $2='staffing-allocation-1' OR ($2='staffing-quota-1' AND NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=27 AND is_applied)) THEN
           EXISTS (SELECT FROM pg_attribute WHERE attrelid=to_regclass('staffing.position_hierarchy') AND attname='purpose' AND NOT attisdropped)
         WHEN $2='staffing-reporting-1' OR $2<>'staffing-job-classification-1' AND EXISTS(SELECT FROM public.goose_db_version WHERE version_id=26 AND is_applied) THEN
           EXISTS (SELECT FROM pg_constraint c JOIN pg_index i ON i.indexrelid=c.conindid
             WHERE c.conrelid=to_regclass('staffing.position_hierarchy') AND c.contype='u' AND c.convalidated
               AND i.indisvalid AND i.indisready AND pg_get_constraintdef(c.oid)='UNIQUE (instance_id, enterprise_id)')
           AND NOT EXISTS (SELECT FROM pg_attribute WHERE attrelid=to_regclass('staffing.position_hierarchy') AND attname='purpose' AND NOT attisdropped)
         ELSE true END
       AND (NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=23 AND is_applied) OR to_regclass('organization.geoarea_assigned_code') IS NOT NULL)
       AND (NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=22 AND is_applied) OR
        (SELECT count(*)=8 FROM (VALUES ('position_hierarchy_node','immutable_node'),('position_hierarchy_node','sealed_version'),('position_hierarchy','immutable_root'),('position_hierarchy_version','immutable_version'),('position_hierarchy_edge','immutable_edge'),('position_hierarchy_edge','sealed_version'),('position_hierarchy_terminal','immutable_terminal'),('position_hierarchy_outbox','immutable_event')) expected(rel,trig)
         JOIN pg_trigger t ON t.tgrelid=to_regclass('staffing.'||expected.rel) AND t.tgname=expected.trig AND t.tgenabled='O' AND t.tgfoid=CASE expected.trig WHEN 'sealed_version' THEN to_regprocedure('staffing.reject_late_hierarchy_member()') ELSE to_regprocedure('staffing.immutable_fact()') END))
       AND (CASE
         WHEN $2 IN ('staffing-unified-quota-1','staffing-allocation-1') OR ($2='staffing-quota-1' AND NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=27 AND is_applied)) THEN
           to_regclass('staffing.quota') IS NOT NULL AND to_regclass('staffing.quota_record') IS NOT NULL
           AND (SELECT count(*)=3 FROM (VALUES ('quota_source','immutable_source'),('quota_outbox','immutable_event'),('quota_terminal','immutable_terminal')) x(rel,trig)
                JOIN pg_trigger t ON t.tgrelid=to_regclass('staffing.'||x.rel) AND t.tgname=x.trig AND t.tgenabled='O' AND t.tgfoid=to_regprocedure('staffing.immutable_fact()'))
           AND (($2='staffing-quota-1') = NOT EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('staffing.quota') AND attname='position_ref' AND attgenerated='s'))
           AND (($2<>'staffing-unified-quota-1') OR EXISTS(SELECT FROM pg_trigger WHERE tgrelid=to_regclass('staffing.quota_control') AND tgname='immutable_control' AND tgenabled='O' AND tgfoid=to_regprocedure('staffing.immutable_fact()')))
         WHEN $2='staffing-quota-1' THEN
        (SELECT count(*)=6 FROM (VALUES ('quota_source','immutable_source'),('quota_record','immutable_record'),('quota_record','sealed_record'),('quota_control','immutable_control'),('quota_outbox','immutable_event'),('quota_terminal','immutable_terminal')) expected(rel,trig)
         JOIN pg_trigger t ON t.tgrelid=to_regclass('staffing.'||expected.rel) AND t.tgname=expected.trig AND t.tgenabled='O'
         AND t.tgfoid=CASE expected.trig WHEN 'sealed_record' THEN to_regprocedure('staffing.seal_quota_records()') ELSE to_regprocedure('staffing.immutable_fact()') END) ELSE true END)
       AND (NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=25 AND is_applied) OR
       EXISTS (SELECT FROM pg_trigger WHERE tgrelid=to_regclass('staffing.job_function_legacy') AND tgname='immutable_legacy' AND tgenabled='O' AND tgfoid=to_regprocedure('staffing.immutable_fact()')))
       AND (NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=24 AND is_applied) OR
         CASE WHEN $2='staffing-reporting-1' THEN NOT EXISTS(SELECT FROM pg_class
           WHERE relnamespace=to_regnamespace('staffing') AND starts_with(relname,'job_function'))
         ELSE (NOT EXISTS(SELECT FROM unnest(ARRAY['job_function','job_function_read','job_function_selection']) AS required(name) WHERE to_regclass('staffing.'||name) IS NULL) AND
          (SELECT count(*)=4 FROM (VALUES ('job_function_source','immutable_source'),('job_function_revision','immutable_revision'),('job_function_terminal','immutable_terminal'),('job_function_outbox','immutable_event')) expected(table_name,trigger_name)
           JOIN pg_trigger t ON t.tgrelid=to_regclass('staffing.'||expected.table_name) AND t.tgname=expected.trigger_name
           WHERE t.tgenabled='O' AND t.tgfoid=to_regprocedure('staffing.immutable_fact()'))) END)
       AND (NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=21 AND is_applied) OR
         (NOT EXISTS(SELECT FROM unnest(ARRAY['position','position_read','position_selection']) AS required(name) WHERE to_regclass('staffing.'||name) IS NULL) AND
          (SELECT count(*)=4 FROM (VALUES ('position_source','immutable_source'),('position_revision','immutable_revision'),('position_terminal','immutable_terminal'),('position_outbox','immutable_event')) expected(table_name,trigger_name)
           JOIN pg_trigger t ON t.tgrelid=to_regclass('staffing.'||expected.table_name) AND t.tgname=expected.trigger_name
           WHERE t.tgenabled='O' AND t.tgfoid=to_regprocedure('staffing.immutable_fact()'))))
       AND (NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=20 AND is_applied) OR
         ((SELECT count(*)=6 FROM (VALUES ('grade_source','immutable_source'),('grade_revision','immutable_revision'),('job_grade_manifest','immutable_manifest'),('grade_ladder_grade_manifest','immutable_manifest'),('job_grade_member','immutable_member'),('grade_ladder_grade_member','immutable_member')) expected(table_name,trigger_name)
 JOIN pg_trigger t ON t.tgrelid=to_regclass('staffing.'||expected.table_name) AND t.tgname=expected.trigger_name
 WHERE t.tgenabled='O' AND t.tgfoid=to_regprocedure('staffing.immutable_fact()')) AND (SELECT count(*)=2 FROM pg_trigger WHERE tgrelid IN (to_regclass('staffing.job_grade_member'),to_regclass('staffing.grade_ladder_grade_member')) AND tgname='member_references' AND tgenabled='O' AND tgfoid=to_regprocedure('staffing.check_grade_member_references()'))))
 FROM (`+managementStorageSQL+`) management`, len(pending) > 0 && pending[0], staffingContract).Scan(&ok)
	if e != nil || !ok {
		return errors.New("current storage contract does not match this program")
	}
	return nil
}

func DisposeExpiredPersonnel(ctx context.Context, p *pgxpool.Pool) error {
	return persondb.DisposeDue(ctx, p)
}
