package postgres

import (
	"context"
	"math/big"
	"slices"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Read just the dated ownership, before examining calendars or monetary inputs.
// Every live interval must have a continuous membership and a full allocation.
func (s *Store) attributions(ctx context.Context, u *unit, id string, span f.Period) ([]a.PayrollAttribution, error) {
	term, err := s.Assignments.PayAssignment(ctx, u.enterprise, u.subject, id, u.today, u.today, false)
	if err != nil {
		return nil, err
	}
	span.From = max(span.From, term.From)
	if term.Until != "" {
		span.Until = min(span.Until, term.Until)
	}
	if term.Cancelled || !span.Valid() {
		return nil, nil
	}
	windows, err := s.activeWindows(ctx, u, id, span)
	if err != nil {
		return nil, err
	}
	var out []a.PayrollAttribution
	for _, w := range windows {
		members, err := s.membershipWindows(ctx, u, id, w)
		if err != nil {
			return nil, err
		}
		next := w.From
		for _, m := range members {
			if next != m.span.From {
				return nil, nil
			}
			next = m.span.Until
			sum := new(big.Rat)
			for _, share := range m.m.Shares {
				percent, ok := new(big.Rat).SetString(share.Percent)
				if !ok || percent.Sign() <= 0 {
					return nil, nil
				}
				sum.Add(sum, percent)
				groups, err := s.groupWindows(ctx, u, share.Group, m.span)
				if err != nil {
					return nil, err
				}
				from := m.span.From
				for _, g := range groups {
					if from != g.span.From || share.Employer != g.group.Employer || g.group.Definition == "" {
						return nil, nil
					}
					from = g.span.Until
					out = append(out, a.PayrollAttribution{Payer: g.group.Employer, Definition: g.group.Definition, Group: g.group.ID})
				}
				if from != m.span.Until {
					return nil, nil
				}
			}
			if sum.Cmp(big.NewRat(100, 1)) != 0 {
				return nil, nil
			}
		}
		if next != w.Until {
			return nil, nil
		}
	}
	return out, nil
}

type membershipWindow struct {
	m    p.Membership
	span f.Period
}

func (s *Store) membershipWindows(ctx context.Context, u *unit, id string, span f.Period) ([]membershipWindow, error) {
	rows, e := u.tx.Query(ctx, `SELECT details,lower(period * daterange($3,$4,'[)'))::text,upper(period * daterange($3,$4,'[)'))::text
 FROM payroll.membership_period WHERE instance_id=$1 AND assignment_id=$2 AND purpose='REGULAR' AND period && daterange($3,$4,'[)') ORDER BY lower(period)`, s.Instance, id, span.From, span.Until)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (v membershipWindow, err error) {
		err = r.Scan(&v.m, &v.span.From, &v.span.Until)
		return
	})
}
func (s *Store) groupWindows(ctx context.Context, u *unit, id string, span f.Period) ([]groupWindow, error) {
	rows, e := u.tx.Query(ctx, `SELECT details,lower(period * daterange($3,$4,'[)'))::text,upper(period * daterange($3,$4,'[)'))::text
 FROM payroll.group_period WHERE instance_id=$1 AND group_id=$2 AND period && daterange($3,$4,'[)') ORDER BY lower(period)`, s.Instance, id, span.From, span.Until)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (v groupWindow, e error) {
		e = r.Scan(&v.group, &v.span.From, &v.span.Until)
		return
	})
}

func (u *unit) permitsAttributions(ctx context.Context, action, id string, facts []a.PayrollAttribution) (bool, error) {
	if len(facts) == 0 {
		return false, nil
	}
	for _, fact := range facts {
		d, e := u.guard.Decide(ctx, a.Intent{Kind: "payroll-target", EnterpriseID: u.enterprise, Action: "payroll." + action, PayrollAssignment: id, Attribution: &fact})
		if e != nil || !d.Allowed || action == "read" && !slices.Contains(d.ReadFields, "amount") {
			return false, e
		}
	}
	return true, nil
}
func (s *Store) periodPermit(ctx context.Context, u *unit, action, id string, span f.Period) (bool, error) {
	ok, err := u.permits(ctx, action, id, "")
	if err != nil || ok {
		return ok, err
	}
	entry, err := u.guard.Decide(ctx, a.Intent{Kind: "payroll-attribution-entry", EnterpriseID: u.enterprise, Action: "payroll." + action})
	if err != nil || !entry.Allowed {
		return false, err
	}
	facts, err := s.attributions(ctx, u, id, span)
	if err != nil {
		return false, err
	}
	return u.permitsAttributions(ctx, action, id, facts)
}

// Each original monetary line carries its adopted member, including split shares.
// A legacy original without this evidence remains accessible under its independent assignment rights.
func (u *unit) originalPermit(ctx context.Context, action string, t p.Trial) (bool, error) {
	ok, err := u.permits(ctx, action, t.Assignment, "")
	if err != nil || ok {
		return ok, err
	}
	var facts []a.PayrollAttribution
	if len(t.Attributions) > 0 {
		for _, part := range t.Attributions {
			facts = append(facts, a.PayrollAttribution{Payer: part.Payer, Definition: part.Definition, Group: part.Group})
		}
		return u.permitsAttributions(ctx, action, t.Assignment, facts)
	}
	for _, line := range t.Lines {
		if line.Member == nil {
			return false, nil
		}
		g := line.Member.Group
		facts = append(facts, a.PayrollAttribution{Payer: g.Employer, Definition: g.Definition, Group: g.ID})
	}
	return u.permitsAttributions(ctx, action, t.Assignment, facts)
}
func (u *unit) requireOriginal(ctx context.Context, t p.Trial, run bool) error {
	ok, e := u.originalPermit(ctx, "read", t)
	if e != nil {
		return e
	}
	if !ok {
		return missing()
	}
	if run {
		ok, e = u.originalPermit(ctx, "run", t)
		if e != nil {
			return e
		}
		if !ok {
			return forbidden()
		}
	}
	return nil
}

func (s *Store) requirePeriodRun(ctx context.Context, u *unit, id, month string) error {
	for _, action := range []string{"read", "run"} {
		ok, e := s.periodPermit(ctx, u, action, id, monthPeriod(month))
		if e != nil {
			return e
		}
		if !ok {
			return forbidden()
		}
	}
	return nil
}

// CanReadTimeSource runs in the source request's guarded transaction. An exact
// revision adopted in a payroll original follows that original's attribution.
func (s *Store) CanReadTimeSource(ctx context.Context, guard a.Guard, enterprise, id, month, kind, revision string) (bool, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return false, e
	}
	if _, e = tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(hashtextextended($1,0))", "payroll/config/"+s.Instance); e != nil {
		return false, e
	}
	u := &unit{guard: guard, tx: tx, subject: guard.Principal().ID, enterprise: enterprise, today: time.Now().In(f.Shanghai).Format(time.DateOnly)}
	if revision != "" {
		rows, e := tx.Query(ctx, `SELECT t.result FROM payroll.trial t JOIN payroll.pay_period p ON (p.instance_id,p.id)=(t.instance_id,t.period_id)
 WHERE t.instance_id=$1 AND t.assignment_id=$2 AND p.month=($3||'-01')::date AND t.result->>$4=$5`, s.Instance, id, month, kind+"Revision", revision)
		if e != nil {
			return false, e
		}
		trials, e := pgx.CollectRows(rows, pgx.RowTo[p.Trial])
		if e != nil {
			return false, e
		}
		for _, t := range trials {
			ok, e := u.originalPermit(ctx, "read", t)
			if ok || e != nil {
				return ok, e
			}
		}
		if len(trials) > 0 {
			return false, nil
		}
		current, e := s.Times.Current(ctx, id, month, kind)
		if e != nil || current == nil || current.Revision != revision {
			return false, e
		}
	}
	return s.periodPermit(ctx, u, "read", id, monthPeriod(month))
}
