package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func balanceConflict() error { return conflict("请核对累计指标、原件版本及月份覆盖") }
func pageOf[T any](items []T, n int) p.RegularPage[T] {
	if n < 1 || n > 1000000 {
		n = 1
	}
	start := min((n-1)*20, len(items))
	end := min(start+20, len(items))
	return p.RegularPage[T]{Items: append([]T{}, items[start:end]...), Page: n, HasMore: end < len(items)}
}

func validBalance(v p.BalanceValue) bool {
	if !v.Valid() || !strings.HasSuffix(v.From, "-01") || v.Until != "" && !strings.HasSuffix(v.Until, "-01") || strings.TrimSpace(v.Code) == "" || strings.TrimSpace(v.Name) == "" || strings.TrimSpace(v.Code) != v.Code || v.Currency != "CNY" || (v.Dimension != "person" && v.Dimension != "assignment") {
		return false
	}
	if !slices.Contains([]string{"gross", "personal", "tax", "net"}, v.Stage) {
		return false
	}
	if len(v.Members) == 1 {
		return v.Members[0] == (p.BalanceMember{Member: strings.ToUpper(v.Stage), Sign: 1})
	}
	return v.Stage == "net" && len(v.Members) == 3 && slices.Contains(v.Members, p.BalanceMember{Member: "GROSS", Sign: 1}) && slices.Contains(v.Members, p.BalanceMember{Member: "TAX", Sign: -1}) && slices.Contains(v.Members, p.BalanceMember{Member: "PERSONAL", Sign: -1})
}
func balanceActions(action string) []string {
	actions := []string{"read", "accumulator.read"}
	if action != "" {
		actions = append(actions, "accumulator."+action)
	}
	return actions
}
func (u *unit) balancePermit(ctx context.Context, assignment, action string, facts []a.PayrollAttribution) (bool, error) {
	for _, act := range balanceActions(action) {
		ok, e := u.permitsAttributions(ctx, act, assignment, facts)
		if e != nil || !ok {
			return false, e
		}
	}
	return true, nil
}

// Definitions are shared by every payroll group in their effective interval.
// A partial grant may inspect definitions, but must not alter another group.
func (s *Store) definitionPermit(ctx context.Context, u *unit, span f.Period, write bool) (bool, error) {
	rows, e := u.tx.Query(ctx, `SELECT DISTINCT employer_id::text,definition_id::text,group_id::text FROM payroll.group_period
 WHERE instance_id=$1 AND period && daterange($2::date,nullif($3,'')::date,'[)') ORDER BY 1,2,3`, s.Instance, span.From, span.Until)
	if e != nil {
		return false, e
	}
	facts, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) (a.PayrollAttribution, error) {
		var v a.PayrollAttribution
		return v, r.Scan(&v.Payer, &v.Definition, &v.Group)
	})
	if e != nil {
		return false, e
	}
	if write {
		return u.balancePermit(ctx, "", "configure", facts)
	}
	for _, fact := range facts {
		if ok, e := u.balancePermit(ctx, "", "", []a.PayrollAttribution{fact}); e != nil || ok {
			return ok, e
		}
	}
	return false, nil
}

func (s *Store) balanceReceipt(ctx context.Context, u *unit, key, kind, action string, in any, save func() (string, string, error)) (string, string, error) {
	if !f.ValidID(key) {
		return "", "", invalid("请提供提交号")
	}
	if err := s.lockPayrollRequest(ctx, u, key, false); err != nil {
		return "", "", err
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return "", "", err
	}
	digest := sha256.Sum256(append([]byte(kind+"/"), raw...))
	var id, rev string
	var saved []byte
	err = u.tx.QueryRow(ctx, `SELECT original_id::text,revision::text,digest FROM payroll.regular_receipt WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3`, s.Instance, u.subject, key).Scan(&id, &rev, &saved)
	if err == nil {
		if !bytes.Equal(saved, digest[:]) {
			return "", "", balanceConflict()
		}
		return id, rev, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", "", err
	}
	id, rev, err = save()
	if err != nil {
		return "", "", err
	}
	_, err = u.tx.Exec(ctx, `INSERT INTO payroll.regular_receipt(instance_id,subject_id,request_id,digest,kind,action,original_id,revision) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, s.Instance, u.subject, key, digest[:], kind, action, id, rev)
	return id, rev, err
}
func (s *Store) definitionAt(ctx context.Context, u *unit, rev string) (p.BalanceDefinition, bool, bool, error) {
	var v p.BalanceDefinition
	var at time.Time
	var current, used bool
	e := u.tx.QueryRow(ctx, `SELECT d.id::text,d.revision::text,coalesce(d.previous::text,''),d.operation,d.recorded_at,
 lower(d.period)::text,coalesce(upper(d.period)::text,''),d.code,d.name,d.dimension,d.currency,d.stage,
 NOT EXISTS(SELECT FROM payroll.balance_definition n WHERE n.instance_id=d.instance_id AND n.previous=d.revision),
 EXISTS(SELECT FROM payroll.balance_entry b JOIN payroll.balance_definition o ON (o.instance_id,o.revision)=(b.instance_id,b.definition_revision)
 WHERE o.instance_id=d.instance_id AND o.id=d.id)
 FROM payroll.balance_definition d WHERE d.instance_id=$1 AND d.revision=$2`, s.Instance, rev).Scan(&v.ID, &v.Revision, &v.Previous, &v.Action, &at, &v.From, &v.Until, &v.Code, &v.Name, &v.Dimension, &v.Currency, &v.Stage, &current, &used)
	if errors.Is(e, pgx.ErrNoRows) {
		return v, false, false, missing()
	}
	if e != nil {
		return v, false, false, e
	}
	v.RecordedAt = at.UTC().Format(time.RFC3339Nano)
	rows, e := u.tx.Query(ctx, "SELECT member,sign FROM payroll.balance_member WHERE instance_id=$1 AND revision=$2 ORDER BY position", s.Instance, rev)
	if e != nil {
		return v, false, false, e
	}
	v.Members, e = pgx.CollectRows(rows, func(r pgx.CollectableRow) (p.BalanceMember, error) {
		var m p.BalanceMember
		return m, r.Scan(&m.Member, &m.Sign)
	})
	return v, current && v.Action != "delete", used, e
}
func (s *Store) visibleDefinition(ctx context.Context, u *unit, id, rev string) (p.BalanceDefinition, error) {
	v, current, used, e := s.definitionAt(ctx, u, rev)
	if e != nil {
		return v, e
	}
	ok, e := s.definitionPermit(ctx, u, v.Period, false)
	if e != nil {
		return v, e
	}
	if !ok || id != "" && v.ID != id {
		return p.BalanceDefinition{}, missing()
	}
	edit, e := s.definitionPermit(ctx, u, v.Period, true)
	v.Capabilities = map[string]p.Capability{"create": {Allowed: edit}, "correct": {Allowed: current && edit}, "delete": {Allowed: current && edit && !used}}
	return v, e
}
func (s *Store) BalanceDefinition(ctx context.Context, cred f.Credentials, id, rev string, passive bool) (v p.BalanceDefinition, err error) {
	if !f.ValidID(id) || !f.ValidID(rev) {
		return v, missing()
	}
	err = s.withSession(ctx, cred, "read", passive, func(ctx context.Context, u *unit) error {
		var e error
		v, e = s.visibleDefinition(ctx, u, id, rev)
		return e
	})
	return committedResult(v, err)
}
func (s *Store) BalanceDefinitions(ctx context.Context, cred f.Credentials, day, q string, history bool, n int) (out p.RegularPage[p.BalanceDefinition], err error) {
	if !f.ValidDate(day) {
		return out, invalid("请选择业务日期")
	}
	err = s.within(ctx, cred, "read", func(ctx context.Context, u *unit) error {
		rows, e := u.tx.Query(ctx, `SELECT d.revision::text FROM payroll.balance_definition d WHERE d.instance_id=$1
 AND ($2 OR (d.operation<>'delete' AND d.period @> $3::date AND NOT EXISTS(SELECT FROM payroll.balance_definition x WHERE x.instance_id=d.instance_id AND x.previous=d.revision)))
 AND strpos(lower(d.code||' '||d.name),lower($4))>0 ORDER BY d.code,d.recorded_at DESC,d.revision`, s.Instance, history, day, q)
		if e != nil {
			return e
		}
		ids, e := pgx.CollectRows(rows, pgx.RowTo[string])
		if e != nil {
			return e
		}
		var items []p.BalanceDefinition
		for _, id := range ids {
			v, e := s.visibleDefinition(ctx, u, "", id)
			if IsResultHidden(e) {
				continue
			}
			if e != nil {
				return e
			}
			items = append(items, v)
		}
		out = pageOf(items, n)
		return nil
	})
	return committedResult(out, err)
}
func (s *Store) DefineBalance(ctx context.Context, cred f.Credentials, key string, in p.BalanceDefinitionCommand) (out p.BalanceDefinition, err error) {
	if !slices.Contains([]string{"create", "correct", "delete"}, in.Action) || in.Action == "create" && (in.ID != "" || in.Expected != "") || in.Action != "create" && (!f.ValidID(in.ID) || !f.ValidID(in.Expected)) || in.Action == "delete" && !reflect.DeepEqual(in.BalanceValue, p.BalanceValue{}) || in.Action != "delete" && !validBalance(in.BalanceValue) {
		return out, balanceConflict()
	}
	err = s.within(ctx, cred, "accumulator-definition", func(ctx context.Context, u *unit) error {
		if in.Action != "delete" {
			ok, e := s.definitionPermit(ctx, u, in.Period, true)
			if e != nil {
				return e
			}
			if !ok {
				return forbidden()
			}
		}
		var prior p.BalanceDefinition
		var head, used bool
		if in.Expected != "" {
			var e error
			prior, head, used, e = s.definitionAt(ctx, u, in.Expected)
			if e != nil {
				return e
			}
			ok, e := s.definitionPermit(ctx, u, prior.Period, true)
			if e != nil {
				return e
			}
			if !ok || prior.ID != in.ID {
				return missing()
			}
		}
		id, rev, e := s.balanceReceipt(ctx, u, key, "balanceDefinition", in.Action, in, func() (string, string, error) {
			id, rev, v := in.ID, f.NewID(), in.BalanceValue
			if id == "" {
				id = f.NewID()
			} else {
				if !head {
					return "", "", balanceConflict()
				}
				if in.Action == "delete" {
					if used {
						return "", "", balanceConflict()
					}
					v = prior.BalanceValue
				} else {
					if prior.Code != v.Code || prior.Dimension != v.Dimension || prior.Stage != v.Stage || used && (prior.Period != v.Period || !sameMembers(prior.Members, v.Members)) {
						return "", "", balanceConflict()
					}
				}
			}
			if in.Action == "create" || v.Period != prior.Period {
				var skipped bool
				e := u.tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM payroll.balance_batch b WHERE b.instance_id=$1 AND b.kind='seal'
 AND b.month <@ daterange($2::date,nullif($3,'')::date,'[)') AND NOT EXISTS(
 SELECT FROM payroll.balance_entry l JOIN payroll.balance_definition d ON (d.instance_id,d.revision)=(l.instance_id,l.definition_revision)
 WHERE l.instance_id=b.instance_id AND l.batch_id=b.id AND d.id=$4))`, s.Instance, v.From, v.Until, id).Scan(&skipped)
				if e != nil {
					return "", "", e
				}
				if skipped {
					return "", "", balanceConflict()
				}
			}
			var exists bool
			e := u.tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM payroll.balance_definition d WHERE d.instance_id=$1 AND d.id<>$2 AND d.code=$3
 AND d.operation<>'delete' AND NOT EXISTS(SELECT FROM payroll.balance_definition n WHERE n.instance_id=d.instance_id AND n.previous=d.revision)
 AND (d.period && daterange($4::date,nullif($5,'')::date,'[)') OR d.stage<>$6 OR d.dimension<>$7))`, s.Instance, id, v.Code, v.From, v.Until, v.Stage, v.Dimension).Scan(&exists)
			if e != nil {
				return "", "", e
			}
			if exists {
				return "", "", balanceConflict()
			}
			_, e = u.tx.Exec(ctx, `INSERT INTO payroll.balance_definition(instance_id,id,revision,previous,operation,period,code,name,dimension,currency,stage,subject_id)
 VALUES($1,$2,$3,nullif($4,'')::uuid,$5,daterange($6::date,nullif($7,'')::date,'[)'),$8,$9,$10,$11,$12,$13)`, s.Instance, id, rev, in.Expected, in.Action, v.From, v.Until, v.Code, v.Name, v.Dimension, v.Currency, v.Stage, u.subject)
			if e != nil {
				return "", "", e
			}
			for i, m := range v.Members {
				_, e = u.tx.Exec(ctx, "INSERT INTO payroll.balance_member(instance_id,revision,member,sign,position) VALUES($1,$2,$3,$4,$5)", s.Instance, rev, m.Member, m.Sign, i+1)
				if e != nil {
					return "", "", e
				}
			}
			return id, rev, nil
		})
		if e != nil {
			return e
		}
		out, e = s.visibleDefinition(ctx, u, id, rev)
		return e
	})
	return committedResult(out, err)
}
func sameMembers(a, b []p.BalanceMember) bool {
	if len(a) != len(b) {
		return false
	}
	for _, v := range a {
		if !slices.Contains(b, v) {
			return false
		}
	}
	return true
}
