package postgres

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	d "chnhcm.local/chnhcm/internal/contexts/compensation/domain"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func (u *unit) raiseAllowed(ctx context.Context, action string) (bool, error) {
	g, e := u.decision(ctx, "raise."+action, nil)
	return g.Allowed && has(g.ReadFields, "amount"), e
}
func (u *unit) requireRaise(ctx context.Context, actions ...string) error {
	for _, action := range actions {
		ok, e := u.raiseAllowed(ctx, action)
		if e != nil {
			return e
		}
		if !ok {
			return denied()
		}
	}
	return nil
}
func (s *Store) raiseNames(ctx context.Context, cred f.Credentials, people []string) (map[string]string, error) {
	names, _, e := s.People(ctx, cred, people, "")
	if e != nil {
		return nil, e
	}
	out := make(map[string]string, len(names))
	for _, p := range names {
		out[p.ID] = p.Name + " · " + p.Number
	}
	return out, nil
}
func (s *Store) RaiseCandidates(ctx context.Context, cred f.Credentials, day, query string) (out []c.RaiseCandidate, err error) {
	if !f.ValidDate(day) {
		return nil, d.Invalid("effectiveDate", "请选择调薪生效日")
	}
	err = s.readSalary(ctx, cred, func(ctx context.Context, u *unit) error {
		if e := u.requireRaise(ctx, "read", "manage"); e != nil {
			return e
		}
		ids, e := s.RosterPeople(ctx)
		if e != nil {
			return e
		}
		names, e := s.raiseNames(ctx, cred, ids)
		if e != nil {
			return e
		}
		out = []c.RaiseCandidate{}
		for _, person := range ids {
			label, visible := names[person]
			if !visible {
				continue
			}
			if !strings.Contains(strings.ToLower(label), strings.ToLower(strings.TrimSpace(query))) {
				continue
			}
			posts, e := s.Assignments.PayPersonPosts(ctx, u.enterprise.ID, u.guard.Principal().ID, person, day, u.today)
			if e != nil {
				return e
			}
			for _, p := range posts {
				if !p.Active {
					continue
				}
				_, _, allowed, e := s.ordinaryPayAccess(ctx, u, p.Assignment, day, false)
				if e == nil && !allowed {
					continue
				}
				if e != nil {
					return e
				}
				out = append(out, c.RaiseCandidate{Person: person, Name: label, Assignment: p.Assignment, Number: p.RecordNumber})
			}
		}
		slices.SortFunc(out, func(a, b c.RaiseCandidate) int {
			return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Number, b.Number), cmp.Compare(a.Assignment, b.Assignment))
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return
}

const raiseCycleSelect = `SELECT id::text,name,fiscal_from::text,fiscal_through::text,effective_date::text,open_date::text,close_date::text
 FROM compensation.raise_cycle WHERE instance_id=$1 AND enterprise_id=$2`

func scanRaiseCycle(row pgx.Row) (v c.RaiseCycle, err error) {
	err = row.Scan(&v.ID, &v.Name, &v.FiscalFrom, &v.FiscalThrough, &v.Effective, &v.Open, &v.Close)
	return
}

const raiseReceiptResult = `jsonb_strip_nulls(jsonb_build_object('cycleId',cycle_id,'lineId',line_id,
 'version',allocation_version,'awardId',award_id,'revision',revision))`
const raiseReceiptWhere = " FROM compensation.raise_receipt WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3"
const raiseReceiptInsert = `INSERT INTO compensation.raise_receipt(instance_id,subject_id,request_id,digest,cycle_id,line_id,allocation_version,award_id,revision)
 SELECT $1,$2,$3,$4,r."cycleId",r."lineId",r.version,r."awardId",r.revision FROM jsonb_to_record($5::jsonb)
 AS r("cycleId" uuid,"lineId" uuid,version integer,"awardId" uuid,revision uuid)`

func (s *Store) saveRaiseReceipt(ctx context.Context, u *unit, key, resource string, input any, write func() (c.RaiseReceipt, error)) (c.RaiseReceipt, error) {
	return dbtx.RecordedCommand(ctx, pgx.Identifier{"compensation", "raise_receipt"},
		s.Instance, u.guard.Principal().ID, key, resource, input, "SELECT digest,"+raiseReceiptResult+raiseReceiptWhere, raiseReceiptInsert, write)
}

func (s *Store) raiseCycle(ctx context.Context, u *unit, id string) (cycle c.RaiseCycle, err error) {
	if !f.ValidID(id) {
		return cycle, unavailable()
	}
	cycle, err = scanRaiseCycle(u.tx.QueryRow(ctx, raiseCycleSelect+" AND id=$3", s.Instance, u.enterprise.ID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return cycle, unavailable()
	}
	return
}
func (s *Store) RaiseCycles(ctx context.Context, cred f.Credentials) (out []c.RaiseCycle, err error) {
	err = s.readSalary(ctx, cred, func(ctx context.Context, u *unit) error {
		if e := u.requireRaise(ctx, "read"); e != nil {
			return e
		}
		rows, e := u.tx.Query(ctx, raiseCycleSelect+" ORDER BY effective_date DESC,name,id", s.Instance, u.enterprise.ID)
		if e != nil {
			return e
		}
		out, e = pgx.CollectRows(rows, func(r pgx.CollectableRow) (c.RaiseCycle, error) { return scanRaiseCycle(r) })
		return e
	})
	if err != nil {
		return nil, err
	}
	return
}

func (s *Store) freezeRaise(ctx context.Context, u *unit, assignment, day string) (line c.RaiseLine, err error) {
	if !f.ValidID(assignment) {
		return line, d.Invalid("assignmentId", "请选择有效任职")
	}
	if err = u.lock(ctx, "base-pay/term/"+s.Instance+"/"+assignment); err != nil {
		return
	}
	post, _, err := s.awardTerm(ctx, u, assignment, day, true)
	if err != nil {
		return
	}
	if !post.Active {
		return line, d.Invalid("assignmentId", "所选任职在生效日无效")
	}
	line.ID = f.NewID()
	line.Person, line.Assignment, line.Number = post.Person, assignment, post.RecordNumber
	line.Basis.Source = post.Source
	row, e := scanAward(u.tx.QueryRow(ctx, awardSelect+`JOIN compensation.award_period p USING(instance_id,award_id,revision)
 WHERE p.instance_id=$1 AND p.assignment_id=$2 AND p.valid_period @> $3::date`, s.Instance, assignment, day))
	if errors.Is(e, pgx.ErrNoRows) {
		line.Basis.Issue = "待补生效日的原基本月薪"
		return line, nil
	}
	if e != nil {
		return line, e
	}
	line.Basis.Award, line.Basis.Revision, line.Basis.Plan = row.ID, row.Revision, row.adoption.Basis.PlanID
	if row.Frequency != "MONTH" || row.Currency != "CNY" {
		line.Basis.Issue = "原核定须为人民币月薪"
		return line, nil
	}
	if row.Day == day {
		line.Basis.Issue = "生效日已有独立核定"
		return line, nil
	}
	_, amount, e := d.Decimal("amount", row.Amount, 2)
	if e != nil {
		return line, e
	}
	line.Basis.Monthly = amount.Int64()
	return line, nil
}

func validateRaise(in c.CreateRaise) error {
	p := in.Policy
	if _, e := d.NewRaiseCalendar(p.FiscalFrom, p.FiscalThrough, p.Effective); e != nil {
		return e
	}
	if !d.ValidRaiseText(p.Name, 120) || !f.ValidDate(p.Open) || !f.ValidDate(p.Close) || p.Open > p.Close {
		return d.Invalid("policy", "请核对周期名称和开放期间")
	}
	if len(in.Pools) == 0 || len(in.Assignments) == 0 {
		return d.Invalid("assignments", "请登记拨付额度并选择调薪任职")
	}
	for _, p := range in.Pools {
		if !d.ValidRaiseText(p.Reference, 160) || (p.Measure != "FISCAL" && p.Measure != "ANNUAL") || p.Funded <= 0 || p.Funded > 1e14 {
			return d.Invalid("pools", "请核对拨付原号、正数额度和预算口径")
		}
	}
	return nil
}

// A customer's appropriation number identifies one payment of funds, even
// when two administrators open different kinds of compensation cycle.
func (s *Store) guardCycleFunding(ctx context.Context, u *unit, ref string) error {
	if e := u.lock(ctx, "compensation/funding/"+s.Instance+"/"+ref); e != nil {
		return e
	}
	var used bool
	e := u.tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM compensation.raise_pool WHERE instance_id=$1 AND reference=$2 UNION ALL SELECT FROM compensation.bonus_funding WHERE instance_id=$1 AND reference=$2)`, s.Instance, ref).Scan(&used)
	if e != nil {
		return e
	}
	if used {
		return f.Fail(409, "CYCLE_FUNDING_USED", "拨付原号已经使用")
	}
	return nil
}
func (s *Store) CreateRaise(ctx context.Context, cred f.Credentials, key string, in c.CreateRaise) (out c.RaiseReceipt, err error) {
	if e := validateRaise(in); e != nil {
		return out, e
	}
	err = s.within(ctx, cred, true, func(ctx context.Context, u *unit) error {
		if e := u.requireRaise(ctx, "read", "manage", "budget"); e != nil {
			return e
		}
		var e error
		out, e = s.saveRaiseReceipt(ctx, u, key, "create", in, func() (receipt c.RaiseReceipt, e error) {
			receipt.Cycle = f.NewID()
			p := in.Policy
			_, e = u.tx.Exec(ctx, `INSERT INTO compensation.raise_cycle(instance_id,id,enterprise_id,name,fiscal_from,fiscal_through,effective_date,open_date,close_date)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, s.Instance, receipt.Cycle, u.enterprise.ID, p.Name, p.FiscalFrom, p.FiscalThrough, p.Effective, p.Open, p.Close)
			if e != nil {
				return
			}
			pools := slices.Clone(in.Pools)
			slices.SortFunc(pools, func(a, b c.RaisePool) int { return cmp.Compare(a.Reference, b.Reference) })
			for _, p := range pools {
				if e := s.guardCycleFunding(ctx, u, p.Reference); e != nil {
					return receipt, e
				}
				cmd, e := u.tx.Exec(ctx, "INSERT INTO compensation.raise_pool VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING", s.Instance, receipt.Cycle, p.Reference, p.Measure, p.Funded)
				if e != nil {
					return receipt, e
				}
				if cmd.RowsAffected() != 1 {
					return receipt, f.Fail(409, "RAISE_FUNDING", "拨付原号已经使用")
				}
			}
			ids := slices.Clone(in.Assignments)
			slices.Sort(ids)
			if len(slices.Compact(slices.Clone(ids))) != len(ids) {
				return receipt, d.Invalid("assignments", "同一任职只能入选一次")
			}
			for _, id := range ids {
				line, e := s.freezeRaise(ctx, u, id, in.Policy.Effective)
				if e != nil {
					return receipt, e
				}
				names, e := s.raiseNames(ctx, cred, []string{line.Person})
				if e != nil {
					return receipt, e
				}
				if names[line.Person] == "" {
					return receipt, unavailable()
				}
				b := line.Basis
				_, e = u.tx.Exec(ctx, `INSERT INTO compensation.raise_line(instance_id,id,cycle_id,assignment_id,person_id,record_number,
 assignment_source,base_award_id,base_revision,monthly_cents,plan_id,issue) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
					s.Instance, line.ID, receipt.Cycle, line.Assignment, line.Person, line.Number, b.Source, optional(b.Award), optional(b.Revision), b.Monthly, optional(b.Plan), optional(b.Issue))
				if e != nil {
					return receipt, e
				}
			}
			return
		})
		return e
	})
	if err != nil {
		return c.RaiseReceipt{}, err
	}
	return
}

const raiseLineSelect = `SELECT id::text,assignment_id::text,person_id::text,record_number,assignment_source::text,coalesce(base_award_id::text,''),
 coalesce(base_revision::text,''),monthly_cents,coalesce(plan_id::text,''),coalesce(issue,'') FROM compensation.raise_line WHERE instance_id=$1 AND cycle_id=$2`

func scanRaiseLine(r pgx.Row) (v c.RaiseLine, e error) {
	e = r.Scan(&v.ID, &v.Assignment, &v.Person, &v.Number, &v.Basis.Source, &v.Basis.Award, &v.Basis.Revision, &v.Basis.Monthly, &v.Basis.Plan, &v.Basis.Issue)
	return
}
func (s *Store) visibleRaiseLine(ctx context.Context, u *unit, cred f.Credentials, cycle c.RaiseCycle, v *c.RaiseLine) (bool, error) {
	_, rights, allowed, e := s.ordinaryPayAccess(ctx, u, v.Assignment, cycle.Effective, false)
	if e != nil || !allowed {
		return false, e
	}
	v.CanReadOriginal = rights.CanRead("history")
	v.CanConfirm = v.Basis.Issue == "" && rights.Write("adjust", v.Basis.Plan, true, awardWriteFields("adjust", c.ConfirmAward{})...)
	if v.Basis.Revision != "" && !v.CanReadOriginal {
		row, e := s.lookupAward(ctx, u, v.Basis.Award, v.Basis.Revision)
		if e != nil {
			return false, e
		}
		if !row.Current {
			return false, nil
		}
	}
	names, e := s.raiseNames(ctx, cred, []string{v.Person})
	if e != nil {
		return false, e
	}
	v.Name = names[v.Person]
	if v.Name == "" {
		return false, nil
	}
	return true, nil
}
func (s *Store) raisePools(ctx context.Context, u *unit, id string) ([]c.RaisePool, error) {
	rows, e := u.tx.Query(ctx, "SELECT reference,measure,funded FROM compensation.raise_pool WHERE instance_id=$1 AND cycle_id=$2 ORDER BY reference", s.Instance, id)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[c.RaisePool])
}
func (s *Store) RaiseSheet(ctx context.Context, cred f.Credentials, id string) (out c.RaiseWorksheet, err error) {
	err = s.readSalary(ctx, cred, func(ctx context.Context, u *unit) error {
		if e := u.requireRaise(ctx, "read"); e != nil {
			return e
		}
		var e error
		out = c.RaiseWorksheet{Lines: []c.RaiseLine{}, Actions: []string{}}
		for _, action := range []string{"allocate", "confirm"} {
			ok, e := u.raiseAllowed(ctx, action)
			if e != nil {
				return e
			}
			if ok {
				out.Actions = append(out.Actions, action)
			}
		}
		out.Cycle, e = s.raiseCycle(ctx, u, id)
		if e != nil {
			return e
		}
		budget, e := u.raiseAllowed(ctx, "budget")
		if e != nil {
			return e
		}
		pools, e := s.raisePools(ctx, u, id)
		if e != nil {
			return e
		}
		for _, p := range pools {
			view := c.RaisePoolView{Reference: p.Reference, Measure: p.Measure}
			if budget {
				view.Funded = &p.Funded
				reserved, committed, e := s.raiseUsed(ctx, u, p.Reference)
				if e != nil {
					return e
				}
				available := p.Funded - reserved - committed
				view.Available, view.Reserved, view.Committed = &available, &reserved, &committed
			}
			out.Pools = append(out.Pools, view)
		}
		rows, e := u.tx.Query(ctx, raiseLineSelect+" ORDER BY person_id,record_number,id", s.Instance, id)
		if e != nil {
			return e
		}
		lines, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) (c.RaiseLine, error) { return scanRaiseLine(r) })
		if e != nil {
			return e
		}
		for _, line := range lines {
			visible, e := s.visibleRaiseLine(ctx, u, cred, out.Cycle, &line)
			if e == nil && !visible {
				continue
			}
			if e != nil {
				return e
			}
			a, e := s.raiseAllocation(ctx, u, line.ID)
			if e != nil {
				return e
			}
			line.Allocation = a.RaiseAllocation
			if len(a.Parts) > 0 {
				impact, _, e := raiseImpact(out.Cycle, line, pools, a.Parts)
				if e != nil {
					return e
				}
				line.Allocation.Impact = &impact
			}
			line.Basis.Plan = ""
			out.Lines = append(out.Lines, line)
		}
		return nil
	})
	if err != nil {
		return c.RaiseWorksheet{}, err
	}
	return
}
func (s *Store) readRaiseLine(ctx context.Context, u *unit, cred f.Credentials, cycle c.RaiseCycle, id string) (line c.RaiseLine, err error) {
	if !f.ValidID(id) {
		return line, unavailable()
	}
	line, err = scanRaiseLine(u.tx.QueryRow(ctx, raiseLineSelect+" AND id=$3", s.Instance, cycle.ID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return line, unavailable()
	}
	if err != nil {
		return
	}
	visible, err := s.visibleRaiseLine(ctx, u, cred, cycle, &line)
	if err == nil && !visible {
		err = unavailable()
	}
	return
}
func raiseImpact(cycle c.RaiseCycle, line c.RaiseLine, pools []c.RaisePool, parts []c.RaisePart) (impact c.RaiseImpact, charges map[string]int64, err error) {
	if line.Basis.Issue != "" {
		return impact, nil, d.Invalid("basis", line.Basis.Issue)
	}
	if len(parts) == 0 {
		return impact, nil, d.Invalid("parts", "请填写增资原因、月增额和拨付来源")
	}
	calendar, e := d.NewRaiseCalendar(cycle.FiscalFrom, cycle.FiscalThrough, cycle.Effective)
	if e != nil {
		return impact, nil, e
	}
	amounts := map[string]int64{}
	impact.Monthly = line.Basis.Monthly
	for _, part := range parts {
		if !d.ValidRaiseText(part.Reason, 160) || part.Increment <= 0 || part.Increment > 1e14 || !slices.ContainsFunc(pools, func(p c.RaisePool) bool { return p.Reference == part.Reference }) {
			return impact, nil, d.Invalid("parts", "请核对增资原因、正数月增额和本周期拨付来源")
		}
		impact.Monthly += part.Increment
		if impact.Monthly > 1e14 {
			return impact, nil, d.Invalid("parts", "调后月薪超出支持范围")
		}
		amounts[part.Reference] += part.Increment
	}
	charges = map[string]int64{}
	for _, p := range pools {
		amount := amounts[p.Reference]
		if amount == 0 {
			continue
		}
		fiscal, annual, e := calendar.Cost(amount)
		if e != nil {
			return impact, nil, e
		}
		impact.Fiscal += fiscal
		impact.Annual += annual
		charges[p.Reference] = fiscal
		if p.Measure == "ANNUAL" {
			charges[p.Reference] = annual
		}
	}
	return
}
func (s *Store) PreviewRaise(ctx context.Context, cred f.Credentials, id string, in c.RaiseDraft) (out c.RaiseImpact, err error) {
	err = s.readSalary(ctx, cred, func(ctx context.Context, u *unit) error {
		if e := u.requireRaise(ctx, "read"); e != nil {
			return e
		}
		cycle, e := s.raiseCycle(ctx, u, id)
		if e != nil {
			return e
		}
		line, e := s.readRaiseLine(ctx, u, cred, cycle, in.Line)
		if e != nil {
			return e
		}
		pools, e := s.raisePools(ctx, u, id)
		if e != nil {
			return e
		}
		out, _, e = raiseImpact(cycle, line, pools, in.Parts)
		return e
	})
	if err != nil {
		return c.RaiseImpact{}, err
	}
	return
}
func (s *Store) ReadRaiseReceipt(ctx context.Context, cred f.Credentials, key string) (out c.RaiseReceipt, err error) {
	if !f.ValidID(key) {
		return out, unavailable()
	}
	err = s.readSalary(ctx, cred, func(ctx context.Context, u *unit) error {
		if e := u.requireRaise(ctx, "read"); e != nil {
			return e
		}
		e := u.tx.QueryRow(ctx, "SELECT "+raiseReceiptResult+raiseReceiptWhere, s.Instance, u.guard.Principal().ID, key).Scan(&out)
		if errors.Is(e, pgx.ErrNoRows) {
			return unavailable()
		}
		if e != nil {
			return e
		}
		cycle, e := s.raiseCycle(ctx, u, out.Cycle)
		if e != nil {
			return e
		}
		if out.Line != "" {
			_, e = s.readRaiseLine(ctx, u, cred, cycle, out.Line)
			if e != nil {
				return e
			}
		}
		if out.Award != "" {
			_, e = s.readOriginal(ctx, u, out.Award, out.Revision, true)
		}
		return e
	})
	if err != nil {
		return c.RaiseReceipt{}, err
	}
	return
}
