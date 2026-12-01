package postgres

import (
	"context"
	"errors"
	"slices"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	person "chnhcm.local/chnhcm/internal/contexts/personnel/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	Pool        *pgxpool.Pool
	Instance    string
	Guard       func(context.Context, pgx.Tx, f.Credentials) (a.Guard, error)
	Enterprise  org.EnterpriseFloor
	PayAccess   a.BasePayAuthorizer
	Assignments st.PayAssignments
	Feed        c.DeliveryFeed
	People      func(context.Context, f.Credentials, []string, string) ([]person.Summary, string, error)
}
type unit struct {
	tx                         pgx.Tx
	access                     p.Access
	subject, enterprise, today string
}

func missing() error { return f.Fail(404, "M10_UNAVAILABLE", "所选工资资料不可用") }
func forbidden() error {
	return f.Fail(403, "M10_FORBIDDEN", "当前权限不能查看或办理此项工资业务")
}
func invalid(msg string) error  { return f.Fail(422, "M10_INPUT", msg) }
func conflict(msg string) error { return f.Fail(409, "M10_CONFLICT", msg) }
func hidden(err error) bool {
	var v *f.Fault
	return errors.As(err, &v) && (v.Status == 403 || v.Status == 404)
}
func (s *Store) within(ctx context.Context, cred f.Credentials, action string, fn func(context.Context, *unit) error) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		g, e := s.Guard(ctx, tx, cred)
		if e != nil {
			return e
		}
		ctx = dbtx.With(g.Bind(ctx), tx)
		ent, e := s.Enterprise.StaffingEnterprise(ctx, false)
		if e != nil {
			return e
		}
		u := &unit{tx: tx, subject: g.Principal().ID, enterprise: ent.ID, today: time.Now().In(f.Shanghai).Format(time.DateOnly)}
		for _, act := range []string{"read", "configure", "run"} {
			d, e := g.Decide(ctx, a.Intent{Action: "payroll." + act, Kind: "object", EnterpriseID: ent.ID})
			if e != nil {
				return e
			}
			switch act {
			case "read":
				u.access.Read = d.Allowed && slices.Contains(d.ReadFields, "amount")
			case "configure":
				u.access.Configure = d.Allowed
			case "run":
				u.access.Run = d.Allowed
			}
		}
		if !u.access.Read {
			u.access = p.Access{}
		}
		if action != "" && (!u.access.Read || action == "configure" && !u.access.Configure || action == "run" && !u.access.Run) {
			return forbidden()
		}
		// All payroll commands take locks in configuration -> term order. Readers share the configuration lock.
		lock := "SELECT pg_advisory_xact_lock_shared(hashtextextended($1,0))"
		if action == "configure" {
			lock = "SELECT pg_advisory_xact_lock(hashtextextended($1,0))"
		}
		if _, e = tx.Exec(ctx, lock, "payroll/config/"+s.Instance); e != nil {
			return e
		}
		if e = fn(ctx, u); e != nil {
			return e
		}
		// A passive permission check must not extend an idle session.
		if action == "" || action == "refresh" {
			return g.ValidateUse()
		}
		return g.RecordSessionActivity(ctx)
	})
}
func (s *Store) term(ctx context.Context, u *unit, id string, write bool) (out st.PayAssignment, rights a.BasePayRights, err error) {
	if !f.ValidID(id) {
		err = missing()
		return
	}
	if write {
		if _, err = u.tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "base-pay/term/"+s.Instance+"/"+id); err != nil {
			return
		}
	}
	out, err = s.Assignments.PayAssignment(ctx, u.enterprise, u.subject, id, u.today, u.today, false)
	if err != nil {
		return
	}
	rights, err = s.PayAccess.BasePayRights(ctx, u.subject, a.QueryTerm{
		Assignment: id, Person: out.Person, Employer: out.Employer,
		Department: out.CurrentDepartment, CurrentDepartment: out.CurrentDepartment,
	})
	if err != nil {
		return
	}
	if !rights.Allows("read", "") {
		err = missing()
		return
	}
	return
}
func (s *Store) Menu(ctx context.Context, cred f.Credentials, id string) (out p.Access, err error) {
	err = s.within(ctx, cred, "", func(ctx context.Context, u *unit) error {
		out = u.access
		if id != "" && out.Read {
			_, rights, e := s.term(ctx, u, id, false)
			if hidden(e) {
				out = p.Access{}
				return nil
			}
			if e != nil {
				return e
			}
			out.History = rights.Allows("history", "")
		}
		return nil
	})
	return
}
