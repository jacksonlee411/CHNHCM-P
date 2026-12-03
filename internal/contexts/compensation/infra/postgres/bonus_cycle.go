package postgres

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"

	d "chnhcm.local/chnhcm/internal/contexts/compensation/domain"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func (s *Store) bonusCycle(ctx context.Context, u *unit, id string) (v c.BonusCycle, e error) {
	if !f.ValidID(id) {
		return v, unavailable()
	}
	e = u.tx.QueryRow(ctx, "SELECT id::text,policy FROM compensation.bonus_cycle WHERE instance_id=$1 AND enterprise_id=$2 AND id=$3", s.Instance, u.enterprise.ID, id).Scan(&v.ID, &v.BonusPolicy)
	if errors.Is(e, pgx.ErrNoRows) {
		return v, unavailable()
	}
	return
}
func (s *Store) BonusCycles(ctx context.Context, cred f.Credentials) (out []c.BonusCycle, e error) {
	out = []c.BonusCycle{}
	e = s.readSalary(ctx, cred, func(ctx context.Context, u *unit) error {
		if err := u.requireBonus(ctx, "read"); err != nil {
			return err
		}
		rows, err := u.tx.Query(ctx, "SELECT id::text,policy FROM compensation.bonus_cycle WHERE instance_id=$1 AND enterprise_id=$2 ORDER BY policy->>'effectiveDate' DESC,policy->>'name',id", s.Instance, u.enterprise.ID)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (v c.BonusCycle, e error) { e = r.Scan(&v.ID, &v.BonusPolicy); return })
		return err
	})
	return
}

const bonusLineSelect = `SELECT l.id::text,l.person_id::text,r.version,r.basis,coalesce(a.version,0),coalesce(a.state,'DRAFT'),coalesce(a.cents,0),coalesce(a.reason,''),coalesce(g.id::text,'')
 FROM compensation.bonus_line l JOIN LATERAL (SELECT version,basis FROM compensation.bonus_roster WHERE instance_id=l.instance_id AND line_id=l.id ORDER BY version DESC LIMIT 1) r ON true
 LEFT JOIN LATERAL (SELECT version,state,cents,reason FROM compensation.bonus_allocation WHERE instance_id=l.instance_id AND line_id=l.id ORDER BY version DESC LIMIT 1) a ON true
 LEFT JOIN compensation.bonus_grant g ON (g.instance_id,g.line_id)=(l.instance_id,l.id) WHERE l.instance_id=$1 AND l.cycle_id=$2`

func scanBonusLine(r pgx.Row) (v c.BonusLine, e error) {
	e = r.Scan(&v.ID, &v.Person, &v.Version, &v.Basis, &v.Allocation, &v.State, &v.Amount, &v.Reason, &v.Grant)
	return
}
func (s *Store) bonusLine(ctx context.Context, u *unit, cycle, id string) (v c.BonusLine, e error) {
	if !f.ValidID(id) {
		return v, unavailable()
	}
	v, e = scanBonusLine(u.tx.QueryRow(ctx, bonusLineSelect+" AND l.id=$3", s.Instance, cycle, id))
	if errors.Is(e, pgx.ErrNoRows) {
		return v, unavailable()
	}
	return
}
func (s *Store) readBonusBasis(ctx context.Context, u *unit, cycle c.BonusCycle, b c.BonusBasis, historical bool) error {
	if err := u.requireBonus(ctx, "performance"); err != nil {
		return err
	}
	fields, e := u.decision(ctx, "compplan.read", nil)
	if e != nil {
		return e
	}
	for _, field := range []string{"scope", "components", "amount", "percentage"} {
		if !fields.Allowed || !has(fields.ReadFields, field) {
			return denied()
		}
	}
	checked := map[string]bool{}
	for _, post := range b.Posts {
		checked[post.Assignment] = true
		_, rights, e := s.awardTerm(ctx, u, post.Assignment, cycle.Qualification, false)
		if e != nil {
			return e
		}
		if historical && !rights.CanRead("history") {
			return unavailable()
		}
	}
	for _, month := range b.Service {
		if checked[month.Assignment] {
			continue
		}
		_, rights, err := s.awardTerm(ctx, u, month.Assignment, month.Day, false)
		if err != nil {
			return err
		}
		if historical && !rights.CanRead("history") {
			return unavailable()
		}
		checked[month.Assignment] = true
	}
	return nil
}
func (s *Store) bonusAvailable(ctx context.Context, u *unit, id string) (value int64, e error) {
	e = u.tx.QueryRow(ctx, `SELECT (SELECT coalesce(sum(cents),0) FROM compensation.bonus_funding WHERE instance_id=$1 AND cycle_id=$2)-
 (SELECT coalesce(sum(cents),0) FROM (SELECT DISTINCT ON (a.line_id) a.cents FROM compensation.bonus_allocation a JOIN compensation.bonus_line l ON (l.instance_id,l.id)=(a.instance_id,a.line_id) WHERE l.instance_id=$1 AND l.cycle_id=$2 ORDER BY a.line_id,a.version DESC) current)`, s.Instance, id).Scan(&value)
	return
}
func (s *Store) BonusSheet(ctx context.Context, cred f.Credentials, id string, passive bool) (v c.BonusWorksheet, e error) {
	e = s.readSalaryWithActivity(ctx, cred, !passive, func(ctx context.Context, u *unit) error {
		v = c.BonusWorksheet{Lines: []c.BonusLine{}, Actions: []string{}}
		if err := u.requireBonus(ctx, "read"); err != nil {
			return err
		}
		var err error
		v.Cycle, err = s.bonusCycle(ctx, u, id)
		if err != nil {
			return err
		}
		for _, act := range bonusActions {
			ok, err := u.bonusAllowed(ctx, act)
			if err != nil {
				return err
			}
			if ok {
				v.Actions = append(v.Actions, act)
			}
			if act == "budget" && ok {
				balance, err := s.bonusAvailable(ctx, u, id)
				if err != nil {
					return err
				}
				v.Available = &balance
			}
		}
		rows, err := u.tx.Query(ctx, bonusLineSelect+" ORDER BY l.id", s.Instance, id)
		if err != nil {
			return err
		}
		lines, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (c.BonusLine, error) { return scanBonusLine(r) })
		if err != nil {
			return err
		}
		for _, line := range lines {
			err := s.readBonusBasis(ctx, u, v.Cycle, line.Basis, false)
			if failure, ok := fault(err); ok && (failure.Status == 403 || failure.Status == 404) {
				continue
			}
			if err != nil {
				return err
			}
			v.Lines = append(v.Lines, line)
		}
		ids := make([]string, 0, len(v.Lines))
		for _, l := range v.Lines {
			ids = append(ids, l.Person)
		}
		if len(ids) > 0 {
			names, _, err := s.People(ctx, cred, ids, "")
			if err != nil {
				return err
			}
			labels := map[string]string{}
			for _, n := range names {
				labels[n.ID] = n.Name + " · " + n.Number
			}
			visible := v.Lines[:0]
			for _, l := range v.Lines {
				if label, ok := labels[l.Person]; ok {
					l.Name = label
					visible = append(visible, l)
				}
			}
			v.Lines = visible
		}
		return nil
	})
	return
}
func (s *Store) BonusHistory(ctx context.Context, cred f.Credentials, id, line string) (v []c.BonusBasis, e error) {
	// The worksheet opens and rechecks this subordinate projection in the background.
	e = s.readSalaryWithActivity(ctx, cred, false, func(ctx context.Context, u *unit) error {
		if err := u.requireBonus(ctx, "read"); err != nil {
			return err
		}
		cycle, err := s.bonusCycle(ctx, u, id)
		if err != nil {
			return err
		}
		_, err = s.bonusLine(ctx, u, id, line)
		if err != nil {
			return err
		}
		rows, err := u.tx.Query(ctx, `SELECT basis FROM compensation.bonus_roster WHERE instance_id=$1 AND line_id=$2 ORDER BY version`, s.Instance, line)
		if err != nil {
			return err
		}
		v, err = pgx.CollectRows(rows, pgx.RowTo[c.BonusBasis])
		if err != nil {
			return err
		}
		for _, basis := range v {
			if err = s.readBonusBasis(ctx, u, cycle, basis, true); err != nil {
				return err
			}
		}
		return nil
	})
	return
}

func (s *Store) BonusPreview(ctx context.Context, cred f.Credentials, id string, in c.BonusCommand) (v c.BonusBasis, e error) {
	e = s.readSalary(ctx, cred, func(ctx context.Context, u *unit) error {
		for _, key := range []string{"read", "manage", "performance"} {
			if err := u.requireBonus(ctx, key); err != nil {
				return err
			}
		}
		cycle, err := s.bonusCycle(ctx, u, id)
		if err != nil {
			return err
		}
		v, err = s.bonusBasis(ctx, u, cycle, in)
		return err
	})
	return
}

var bonusDuty = map[string]string{"CREATE": "manage", "FREEZE": "manage", "FUND": "budget", "RESERVE": "allocate", "RELEASE": "allocate", "GRANT": "grant"}

func (s *Store) BonusAction(ctx context.Context, cred f.Credentials, id, key string, in c.BonusCommand) (out c.BonusReceipt, e error) {
	duty, ok := bonusDuty[in.Action]
	if !ok || (id == "") != (in.Action == "CREATE") {
		return out, d.Invalid("action", "奖金办理动作无效")
	}
	e = s.within(ctx, cred, true, func(ctx context.Context, u *unit) error {
		if err := u.requireBonus(ctx, "read"); err != nil {
			return err
		}
		var err error
		out, err = dbtx.CommandReceipt(ctx, pgx.Identifier{"compensation", "bonus_receipt"}, s.Instance, u.guard.Principal().ID, key, id, in, func() (c.BonusReceipt, error) {
			if err := u.requireBonus(ctx, duty); err != nil {
				return out, err
			}
			if in.Action == "CREATE" {
				return s.createBonus(ctx, u, in)
			}
			cycle, err := s.bonusCycle(ctx, u, id)
			if err != nil {
				return out, err
			}
			if err = u.lock(ctx, "bonus/cycle/"+s.Instance+"/"+id); err != nil {
				return out, err
			}
			out = c.BonusReceipt{Cycle: id, Action: in.Action}
			if in.Action == "FUND" {
				if in.Amount <= 0 || in.Amount > 1e14 || strings.TrimSpace(in.Reference) == "" || len(in.Reference) > 160 {
					return out, d.Invalid("reference", "请填写拨付原号和正数额度")
				}
				row, e := u.tx.Exec(ctx, "INSERT INTO compensation.bonus_funding VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING", s.Instance, id, strings.TrimSpace(in.Reference), in.Amount)
				if e == nil && row.RowsAffected() != 1 {
					return out, f.Fail(409, "BONUS_FUNDING", "拨付原号已经使用")
				}
				return out, e
			}
			if err = u.requireBonus(ctx, "performance"); err != nil {
				return out, err
			}
			if in.Action == "FREEZE" {
				return s.freezeBonus(ctx, u, cycle, in)
			}
			return s.allocateBonus(ctx, u, cycle, in)
		})
		if err != nil {
			return err
		}
		return s.readBonusReceipt(ctx, u, out)
	})
	return
}
func (s *Store) createBonus(ctx context.Context, u *unit, in c.BonusCommand) (out c.BonusReceipt, err error) {
	if in.Policy == nil {
		return out, d.Invalid("policy", "请填写周期制度")
	}
	if err := checkBonusPolicy(*in.Policy); err != nil {
		return out, err
	}
	if _, err := s.bonusRules(ctx, u, *in.Policy); err != nil {
		return out, err
	}
	if err := u.requireBonus(ctx, "performance"); err != nil {
		return out, err
	}
	out = c.BonusReceipt{Cycle: f.NewID(), Action: in.Action}
	_, err = u.tx.Exec(ctx, "INSERT INTO compensation.bonus_cycle VALUES($1,$2,$3,$4)", s.Instance, out.Cycle, u.enterprise.ID, in.Policy)
	if err != nil {
		return out, err
	}
	cycle := c.BonusCycle{ID: out.Cycle, BonusPolicy: *in.Policy}
	ids, err := s.RosterPeople(ctx)
	if err != nil {
		return out, err
	}
	for _, person := range ids {
		basis, err := s.bonusBasis(ctx, u, cycle, c.BonusCommand{Person: person})
		if fault, ok := fault(err); ok && fault.Status == 404 {
			continue
		}
		if err != nil {
			return out, err
		}
		line := f.NewID()
		if _, err = u.tx.Exec(ctx, "INSERT INTO compensation.bonus_line VALUES($1,$2,$3,$4)", s.Instance, line, cycle.ID, person); err != nil {
			return out, err
		}
		if _, err = u.tx.Exec(ctx, "INSERT INTO compensation.bonus_roster(instance_id,line_id,version,basis,operator_id) VALUES($1,$2,1,$3,$4)", s.Instance, line, basis, u.guard.Principal().ID); err != nil {
			return out, err
		}
	}
	return out, nil
}
func (s *Store) freezeBonus(ctx context.Context, u *unit, cycle c.BonusCycle, in c.BonusCommand) (out c.BonusReceipt, err error) {
	id := cycle.ID
	out = c.BonusReceipt{Cycle: id, Action: in.Action}
	b, err := s.bonusBasis(ctx, u, cycle, in)
	if err != nil {
		return out, err
	}
	if in.Preview == nil || !reflect.DeepEqual(*in.Preview, b) {
		return out, f.Fail(409, "BONUS_PREVIEW_CHANGED", "名单依据已变化，请重新试算后采用")
	}
	lineID := f.NewID()
	_, err = u.tx.Exec(ctx, "INSERT INTO compensation.bonus_line VALUES($1,$2,$3,$4) ON CONFLICT(instance_id,cycle_id,person_id) DO NOTHING", s.Instance, lineID, id, in.Person)
	if err != nil {
		return out, err
	}
	err = u.tx.QueryRow(ctx, "SELECT id::text FROM compensation.bonus_line WHERE instance_id=$1 AND cycle_id=$2 AND person_id=$3", s.Instance, id, in.Person).Scan(&out.Line)
	if err != nil {
		return out, err
	}
	prior, err := s.bonusLine(ctx, u, id, out.Line)
	if err != nil {
		if problem, ok := fault(err); !ok || problem.Status != 404 {
			return out, err
		}
	}
	if in.Line != "" && in.Line != out.Line {
		return out, d.Conflict()
	}
	if prior.ID != "" {
		if err = s.readBonusBasis(ctx, u, cycle, prior.Basis, true); err != nil {
			return out, err
		}
	}
	if prior.Version != in.ExpectedRoster || prior.Allocation != in.ExpectedAllocation || prior.Grant != "" {
		return out, d.Conflict()
	}
	if reflect.DeepEqual(b, prior.Basis) {
		out.Version = prior.Version
		return out, nil
	}
	if prior.State == "RESERVED" {
		return out, f.Fail(409, "BONUS_RESERVED", "请先核对并释放本行预占，再采用后继名单")
	}
	out.Version = prior.Version + 1
	_, err = u.tx.Exec(ctx, "INSERT INTO compensation.bonus_roster(instance_id,line_id,version,basis,operator_id) VALUES($1,$2,$3,$4,$5)", s.Instance, out.Line, out.Version, b, u.guard.Principal().ID)
	return out, err
}
func (s *Store) allocateBonus(ctx context.Context, u *unit, cycle c.BonusCycle, in c.BonusCommand) (out c.BonusReceipt, err error) {
	id := cycle.ID
	out = c.BonusReceipt{Cycle: id, Action: in.Action}
	line, err := s.bonusLine(ctx, u, id, in.Line)
	if err != nil {
		return out, err
	}
	if err = s.readBonusBasis(ctx, u, cycle, line.Basis, false); err != nil {
		return out, err
	}
	out.Line, out.Version = line.ID, line.Version
	if in.Action == "GRANT" && line.Grant != "" {
		out.Grant = line.Grant
		return out, nil
	}
	if line.Version != in.ExpectedRoster || line.Allocation != in.ExpectedAllocation || line.Grant != "" {
		return out, d.Conflict()
	}
	amount := in.Amount
	reason := in.Reason
	state := "RESERVED"
	if in.Action == "RELEASE" {
		if line.State != "RESERVED" {
			return out, d.Conflict()
		}
		amount = 0
		state = "RELEASED"
	} else {
		if u.today < cycle.Open || u.today > cycle.Close {
			return out, f.Fail(409, "BONUS_CLOSED", "当前不在周期分配期间")
		}
		if line.Basis.Issue != "" {
			return out, d.Invalid("lineId", line.Basis.Issue)
		}
		now, err := s.bonusBasis(ctx, u, cycle, c.BonusCommand{Person: line.Person, Selected: line.Basis.Selected, Coefficient: line.Basis.Coefficient, PerformanceRef: line.Basis.PerformanceRef})
		if err != nil {
			return out, err
		}
		if !reflect.DeepEqual(now, line.Basis) {
			return out, f.Fail(409, "BONUS_STALE", "名单依据已变化，请核对后继版本")
		}
		if in.Action == "GRANT" {
			if line.State != "RESERVED" {
				return out, d.Invalid("lineId", "请先保存分配预占")
			}
			amount = line.Amount
			reason = line.Reason
			state = "GRANTED"
		} else {
			if amount < 0 || amount > cycle.Cap || amount != line.Basis.Suggested && strings.TrimSpace(in.Reason) == "" {
				return out, d.Invalid("amount", "请核对最终金额、个人封顶及改额依据")
			}
			available, err := s.bonusAvailable(ctx, u, id)
			if err != nil {
				return out, err
			}
			if diff := amount - line.Amount - available; diff > 0 {
				allowed, err := u.bonusAllowed(ctx, "budget")
				if err != nil {
					return out, err
				}
				msg := "本周期可用预算不足"
				if allowed {
					msg = fmt.Sprintf("预算缺口 %d.%02d 元", diff/100, diff%100)
				}
				return out, f.Fail(409, "BONUS_BUDGET", msg)
			}
		}
	}
	version := line.Allocation + 1
	_, err = u.tx.Exec(ctx, "INSERT INTO compensation.bonus_allocation(instance_id,line_id,version,roster_version,state,cents,reason,operator_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8)", s.Instance, line.ID, version, line.Version, state, amount, reason, u.guard.Principal().ID)
	if err != nil || state != "GRANTED" {
		return out, err
	}
	g := c.BonusGrant{ID: f.NewID(), Cycle: id, Line: line.ID, RosterVersion: line.Version, Person: line.Person, Assignment: line.Basis.Selected, Component: cycle.Component, Effective: cycle.Effective, Name: cycle.Name, Cents: amount}
	if _, err = u.tx.Exec(ctx, "INSERT INTO compensation.bonus_grant VALUES($1,$2,$3,$4,$5,$6,$7)", s.Instance, g.ID, g.Line, version, g.Assignment, g.Effective, g); err != nil {
		return out, err
	}
	out.Grant = g.ID
	_, err = u.tx.Exec(ctx, "INSERT INTO compensation.bonus_outbox VALUES($1,$2)", s.Instance, g.ID)
	return out, err
}
func (s *Store) readBonusReceipt(ctx context.Context, u *unit, v c.BonusReceipt) error {
	cycle, err := s.bonusCycle(ctx, u, v.Cycle)
	if err != nil {
		return err
	}
	if v.Line == "" {
		return nil
	}
	var basis c.BonusBasis
	err = u.tx.QueryRow(ctx, "SELECT basis FROM compensation.bonus_roster WHERE instance_id=$1 AND line_id=$2 AND version=$3", s.Instance, v.Line, v.Version).Scan(&basis)
	if err != nil {
		return err
	}
	return s.readBonusBasis(ctx, u, cycle, basis, false)
}
func (s *Store) BonusReceipt(ctx context.Context, cred f.Credentials, key string) (v c.BonusReceipt, e error) {
	if !f.ValidID(key) {
		return v, unavailable()
	}
	e = s.readSalary(ctx, cred, func(ctx context.Context, u *unit) error {
		if err := u.requireBonus(ctx, "read"); err != nil {
			return err
		}
		err := u.tx.QueryRow(ctx, "SELECT fact FROM compensation.bonus_receipt WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3", s.Instance, u.guard.Principal().ID, key).Scan(&v)
		if errors.Is(err, pgx.ErrNoRows) {
			return unavailable()
		}
		if err != nil {
			return err
		}
		return s.readBonusReceipt(ctx, u, v)
	})
	return
}
func (s *Store) BonusGrants(ctx context.Context, assignment string, period f.Period) ([]c.BonusGrant, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT g.fact FROM compensation.bonus_grant g JOIN compensation.bonus_outbox o ON (o.instance_id,o.grant_id)=(g.instance_id,g.id)
 WHERE g.instance_id=$1 AND ($2='' OR g.assignment_id=nullif($2,'')::uuid) AND g.effective_date <@ daterange($3::date,$4::date,'[)') ORDER BY g.id`, s.Instance, assignment, period.From, period.Until)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, pgx.RowTo[c.BonusGrant])
}
