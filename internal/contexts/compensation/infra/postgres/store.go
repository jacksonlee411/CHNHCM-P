package postgres

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/contexts/compensation/public"
	cfg "chnhcm.local/chnhcm/internal/contexts/configuration/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	pay "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	person "chnhcm.local/chnhcm/internal/contexts/personnel/public"
	recruiting "chnhcm.local/chnhcm/internal/contexts/recruiting/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	RecheckBonus         func(context.Context, access.Guard, foundation.Credentials, string, string, string, int) error
	CanCheckBonus        func(context.Context, access.Guard, string) (bool, error)
	CheckBonus           func(context.Context, access.Guard, foundation.Credentials, string, string, public.BonusGrant, public.BonusGrant, bool, func(int, func(context.Context) error)) (pay.BonusStatementResult, error)
	DepartmentDirectory  access.ScopeDirectory
	BonusImpact          func(context.Context, string, bool) (public.BonusImpact, error)
	RosterPeople         func(context.Context) ([]string, error)
	People               func(context.Context, foundation.Credentials, []string, string) ([]person.Summary, string, error)
	Pool                 *pgxpool.Pool
	Instance             string
	Guard                func(context.Context, pgx.Tx, foundation.Credentials) (access.Guard, error)
	Enterprise           org.EnterpriseFloor
	Grades               st.CompensationGrades
	Assignments          st.PayAssignments
	ServicePayAssignment func(ctx context.Context, guard access.Guard, enterprise, assignment, businessDay, currentDay string, writing bool) (st.PayAssignment, access.HRServiceFact, error)
	HireOffers           st.HireOfferSources
	AcceptedQuotes       recruiting.AcceptedQuoteSources
	PayAccessControl     access.BasePayAuthorizer
	LegalEntities        org.CompensationLegalEntities
	ServiceDirectory     interface {
		org.HRManagementDirectory
		org.HRManagementChoiceDirectory
	}
	ServiceSources st.HRServiceSources
	Scopes         cfg.Applicability
	Clock          func() time.Time
}

type unit struct {
	verifyBonus func(context.Context) error
	store       *Store
	tx          pgx.Tx
	credentials foundation.Credentials
	guard       access.Guard
	enterprise  org.Enterprise
	today       string
}

func (s *Store) within(ctx context.Context, credentials foundation.Credentials, write bool, fn func(context.Context, *unit) error) error {
	return s.withActivity(ctx, credentials, write, true, fn)
}
func (s *Store) withActivity(ctx context.Context, credentials foundation.Credentials, write, active bool, fn func(context.Context, *unit) error) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	opts := pgx.TxOptions{IsoLevel: pgx.ReadCommitted}
	if !write && active {
		// Touch the session before starting a consistent snapshot. Parallel menu
		// and detail reads must not update the same row in repeatable read.
		if err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
			g, e := s.Guard(ctx, tx, credentials)
			if e != nil {
				return e
			}
			return g.RecordSessionActivity(ctx)
		}); err != nil {
			return err
		}
	}
	if !write {
		opts.IsoLevel = pgx.RepeatableRead
	}
	return pgx.BeginTxFunc(ctx, s.Pool, opts, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout='3s'; SET LOCAL statement_timeout='10s'"); err != nil {
			return err
		}
		g, err := s.Guard(ctx, tx, credentials)
		if err != nil {
			return err
		}
		bound := dbtx.With(g.Bind(ctx), tx)
		ent, err := s.Enterprise.StaffingEnterprise(bound, write)
		if err != nil {
			return err
		}
		var now time.Time
		if s.Clock != nil {
			now = s.Clock()
		} else if err := tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
			return err
		}
		u := &unit{store: s, tx: tx, credentials: credentials, guard: g, enterprise: ent, today: now.In(foundation.Shanghai).Format(time.DateOnly)}
		if err = fn(bound, u); err != nil {
			var fault *foundation.Fault
			if errors.As(err, &fault) && fault.Status >= 400 && fault.Status < 500 {
				if cause := g.ValidateUse(); cause != nil {
					return cause
				}
			}
			if cause := g.UseError(); cause != nil {
				return cause
			}
			return err
		}
		if write && active {
			err = g.RecordSessionActivity(ctx)
		} else {
			err = g.ValidateUse()
		}
		if err == nil && u.verifyBonus != nil {
			err = u.verifyBonus(ctx)
		}
		return err
	})
}

func (u *unit) decision(ctx context.Context, action string, fields []string) (access.Decision, error) {
	return u.guard.Decide(ctx, access.Intent{Action: action, EnterpriseID: u.enterprise.ID, Fields: fields, Kind: "object"})
}
func unavailable() error { return foundation.Fail(404, "M09_UNAVAILABLE", "所选资料不可用") }
func denied() error {
	return foundation.Fail(403, "M09_FORBIDDEN", "当前权限不能办理此操作")
}
func (u *unit) require(ctx context.Context, action string, fields []string) (access.Decision, error) {
	d, err := u.decision(ctx, action, fields)
	if err != nil {
		return d, err
	}
	if !d.Allowed {
		return d, denied()
	}
	return d, nil
}
func has(fields []string, field string) bool { return slices.Contains(fields, field) }

func (u *unit) lock(ctx context.Context, key string) error {
	_, err := u.tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", key)
	return err
}
func optional(text string) any {
	if text == "" {
		return nil
	}
	return text
}
func fault(err error) (*foundation.Fault, bool) {
	var f *foundation.Fault
	ok := errors.As(err, &f)
	return f, ok
}

func (u *unit) requireRateRead(ctx context.Context) (access.Decision, error) {
	return u.requireObjectRead(ctx, rateCommands)
}
func (u *unit) rateWriteGrant(ctx context.Context, action string, fields []string) (access.Decision, error) {
	return u.objectWriteGrant(ctx, rateCommands, action, fields)
}

// Object discovery is hidden on a denied read. Session and infrastructure faults retain their meaning.
func (u *unit) requireObjectRead(ctx context.Context, entity commandOwner) (access.Decision, error) {
	result, err := u.decision(ctx, entity.permission+".read", nil)
	if err == nil && !result.Allowed {
		err = unavailable()
	}
	return result, err
}
func (u *unit) objectWriteGrant(ctx context.Context, entity commandOwner, action string, fields []string) (access.Decision, error) {
	read, err := u.requireObjectRead(ctx, entity)
	if err != nil {
		return read, err
	}
	for _, f := range fields {
		if !has(read.ReadFields, f) {
			return read, denied()
		}
	}
	return u.require(ctx, entity.permission+"."+strings.ToLower(action), fields)
}
