package postgres

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"

	d "chnhcm.local/chnhcm/internal/contexts/compensation/domain"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

const bonusCycleSelect = `SELECT c.id::text,compensation.bonus_policy(c),closed.recorded_at FROM compensation.bonus_cycle c
 LEFT JOIN compensation.bonus_cycle_closure closed ON (closed.instance_id,closed.cycle_id)=(c.instance_id,c.id)
 WHERE c.instance_id=$1 AND c.enterprise_id=$2`

func (s *Store) bonusCycle(ctx context.Context, u *unit, id string) (v c.BonusCycle, e error) {
	if !f.ValidID(id) {
		return v, unavailable()
	}
	e = u.tx.QueryRow(ctx, bonusCycleSelect+" AND c.id=$3", s.Instance, u.enterprise.ID, id).Scan(&v.ID, &v.BonusPolicy, &v.ClosedAt)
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
		rows, err := u.tx.Query(ctx, bonusCycleSelect+" ORDER BY c.effective_date DESC,c.name,c.id", s.Instance, u.enterprise.ID)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (v c.BonusCycle, e error) {
			e = r.Scan(&v.ID, &v.BonusPolicy, &v.ClosedAt)
			return
		})
		return err
	})
	if e != nil {
		return nil, e
	}
	return
}

const bonusLineDispositions = ` FROM compensation.bonus_line l
 LEFT JOIN LATERAL (SELECT version,state,cents,reason,department_pool FROM compensation.bonus_allocation WHERE instance_id=l.instance_id AND line_id=l.id ORDER BY version DESC LIMIT 1) a ON true
 LEFT JOIN compensation.bonus_grant g ON (g.instance_id,g.line_id)=(l.instance_id,l.id)`

const bonusCycleLines = " WHERE l.instance_id=$1 AND l.cycle_id=$2"

const bonusLineSelect = `SELECT l.id::text,l.person_id::text,r.version,r.basis,coalesce(a.version,0),coalesce(a.state,'DRAFT'),coalesce(a.cents,0),coalesce(a.reason,''),coalesce(g.id::text,''),coalesce(l.participant_assignment::text,''),coalesce(a.department_pool::text,''),coalesce(gr.fact,compensation.bonus_original_grant(g))` + bonusLineDispositions + `
 JOIN LATERAL (SELECT version,compensation.bonus_roster_basis(q) AS basis FROM compensation.bonus_roster q WHERE instance_id=l.instance_id AND line_id=l.id ORDER BY version DESC LIMIT 1) r ON true
 LEFT JOIN LATERAL (SELECT compensation.bonus_revised_grant(q) AS fact FROM compensation.bonus_grant_revision q WHERE instance_id=g.instance_id AND grant_id=g.id ORDER BY version DESC LIMIT 1) gr ON true` + bonusCycleLines

func scanBonusLine(r pgx.Row) (v c.BonusLine, e error) {
	e = r.Scan(&v.ID, &v.Person, &v.Version, &v.Basis, &v.Allocation, &v.State, &v.Amount, &v.Reason, &v.Grant, &v.Participant, &v.Pool, &v.CurrentGrant)
	v.CloseIssue = d.BonusCloseIssue(v.State, v.Grant, v.Reason, v.Basis.Issue)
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

// Only an explicit denial can hide a bonus line. Incomplete assignment
// data uses the same HTTP status but must abort the entire read.
var (
	errBonusFieldsHidden = denied()
	errBonusPostHidden   = unavailable()
)

func bonusBasisHidden(err error) bool {
	return errors.Is(err, errBonusFieldsHidden) || errors.Is(err, errBonusPostHidden)
}

func (s *Store) readBonusBasis(ctx context.Context, u *unit, cycle c.BonusCycle, b c.BonusBasis, historical bool) error {
	allowed, err := u.bonusAllowed(ctx, "performance")
	if err != nil {
		return err
	}
	if !allowed {
		return errBonusFieldsHidden
	}
	fields, e := u.decision(ctx, "compplan.read", nil)
	if e != nil {
		return e
	}
	for _, field := range []string{"scope", "components", "amount", "percentage"} {
		if !fields.Allowed || !has(fields.ReadFields, field) {
			return errBonusFieldsHidden
		}
	}
	checked := map[string]bool{}
	for _, post := range b.Posts {
		checked[post.Assignment] = true
		_, rights, allowed, e := s.ordinaryPayAccess(ctx, u, post.Assignment, cycle.Qualification, false)
		if e != nil {
			return e
		}
		if !allowed || historical && !rights.CanRead("history") {
			return errBonusPostHidden
		}
	}
	for _, month := range b.Service {
		if checked[month.Assignment] {
			continue
		}
		_, rights, allowed, err := s.ordinaryPayAccess(ctx, u, month.Assignment, month.Day, false)
		if err != nil {
			return err
		}
		if !allowed || historical && !rights.CanRead("history") {
			return errBonusPostHidden
		}
		checked[month.Assignment] = true
	}
	return nil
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
				balance, err := s.bonusAvailable(ctx, u, id, "")
				if err != nil {
					return err
				}
				v.Available = &balance
			}
		}
		if slices.Contains(v.Actions, "grant") && s.CanCheckBonus != nil {
			allowed, err := s.CanCheckBonus(ctx, u.guard, u.enterprise.ID)
			if err != nil {
				return err
			}
			if allowed {
				v.Actions = append(v.Actions, "statement")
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
			if bonusBasisHidden(err) {
				continue
			}
			if err != nil {
				return err
			}
			if line.CurrentGrant != nil {
				post, _, allowed, e := s.ordinaryPayAccess(ctx, u, line.CurrentGrant.Assignment, v.Cycle.Effective, false)
				if e != nil {
					return e
				}
				if !allowed {
					continue
				}
				line.CurrentGrant.RecordNumber = post.RecordNumber
				if slices.Contains(v.Actions, "grant") {
					if line.State == "GRANTED" {
						line.PayAssignments, err = s.bonusPayAssignments(ctx, u, v.Cycle, line)
						if err != nil {
							return err
						}
					}
					impact, e := s.BonusImpact(ctx, line.Grant, false)
					if e != nil {
						return e
					}
					line.Impact = &impact
				}
				if err = s.bonusChanges(ctx, u, v.Cycle, &line); err != nil {
					return err
				}
			}
			if err = s.rosterServiceSources(ctx, u, line.ID, line.Version, &line.Basis); err != nil {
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
		if v.Available != nil && v.Cycle.DepartmentPools {
			var departments []string
			for _, line := range v.Lines {
				for _, post := range line.Basis.Posts {
					if post.Department != "" {
						departments = append(departments, post.Department)
					}
				}
				if line.Pool != "" {
					departments = append(departments, line.Pool)
				}
			}
			labels, err := s.DepartmentDirectory(ctx, v.Cycle.Qualification, false)
			if err != nil {
				return err
			}
			names := map[string]string{}
			for _, dep := range labels {
				names[dep.ID] = dep.Name
			}
			slices.Sort(departments)
			for _, dep := range slices.Compact(departments) {
				amount, e := s.bonusAvailable(ctx, u, id, dep)
				if e != nil {
					return e
				}
				v.Pools = append(v.Pools, c.BonusPool{Department: dep, Name: names[dep], Available: amount})
			}
		}
		return nil
	})
	if e != nil {
		return c.BonusWorksheet{}, e
	}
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
		rows, err := u.tx.Query(ctx, `SELECT compensation.bonus_roster_basis(q) FROM compensation.bonus_roster q WHERE instance_id=$1 AND line_id=$2 ORDER BY version`, s.Instance, line)
		if err != nil {
			return err
		}
		v, err = pgx.CollectRows(rows, pgx.RowTo[c.BonusBasis])
		if err != nil {
			return err
		}
		for i, basis := range v {
			if err = s.readBonusBasis(ctx, u, cycle, basis, true); err != nil {
				return err
			}
			if err = s.rosterServiceSources(ctx, u, line, i+1, &v[i]); err != nil {
				return err
			}
		}
		return nil
	})
	if e != nil {
		return nil, e
	}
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
		if cycle.ClosedAt != nil {
			return f.Fail(409, "BONUS_CYCLE_CLOSED", "该周期已关闭")
		}
		var sources bonusServiceSources
		v, err = s.bonusBasis(ctx, u, cycle, in, &sources)
		if err != nil {
			return err
		}
		return s.projectBonusService(ctx, u, &v, sources, false)
	})
	if e != nil {
		return c.BonusBasis{}, e
	}
	return
}

var bonusDuty = map[string]string{"CLOSE": "manage", "EXIT": "manage", "CREATE": "manage", "FREEZE": "manage", "FUND": "budget", "RESERVE": "allocate", "RELEASE": "allocate", "GRANT": "grant", "CORRECT": "grant", "WITHDRAW": "grant", "TRANSFER": "budget", "RETURN": "budget"}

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
		if in.Action == "CORRECT" || in.Action == "WITHDRAW" {
			if err = u.requireBonus(ctx, duty); err != nil {
				return err
			}
			if err = u.requireBonus(ctx, "performance"); err != nil {
				return err
			}
		}
		replayed := false
		checkOriginal := func(v c.BonusReceipt) error {
			replayed = true
			original, ok := bonusDuty[v.Action]
			if !ok {
				return unavailable()
			}
			if err := u.requireBonus(ctx, original); err != nil {
				return err
			}
			if original != "budget" && v.Action != "CLOSE" {
				if err := u.requireBonus(ctx, "performance"); err != nil {
					return err
				}
			}
			var size int
			if e := s.readBonusReceipt(ctx, u, v, &size); e != nil {
				return e
			}
			if v.Action == "CORRECT" || v.Action == "WITHDRAW" {
				if s.RecheckBonus == nil || !f.ValidID(v.Revision) {
					return unavailable()
				}
				return s.RecheckBonus(ctx, u.guard, u.credentials, u.enterprise.ID, u.today, v.Revision, size)
			}
			return nil
		}
		out, err = dbtx.RecordedAuthorizedCommand(ctx, pgx.Identifier{"compensation", "bonus_receipt"}, s.Instance, u.guard.Principal().ID, key, id, in,
			"SELECT digest,compensation.bonus_command_result(r) FROM compensation.bonus_receipt r WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3",
			"SELECT compensation.insert_bonus_command_result($1,$2,$3,$4,$5)", checkOriginal, func() (c.BonusReceipt, error) {
				if err := u.requireBonus(ctx, duty); err != nil {
					return out, err
				}
				if in.Action == "CREATE" {
					return s.createBonus(ctx, u, in)
				}
				if err := u.lock(ctx, "bonus/cycle/"+s.Instance+"/"+id); err != nil {
					return out, err
				}
				cycle, err := s.bonusCycle(ctx, u, id)
				if err != nil {
					return out, err
				}
				out = c.BonusReceipt{Cycle: id, Action: in.Action}
				if cycle.ClosedAt != nil && in.Action != "CORRECT" && in.Action != "WITHDRAW" {
					return out, f.Fail(409, "BONUS_CYCLE_CLOSED", "该周期已关闭")
				}
				if in.Action == "CLOSE" {
					return out, s.closeBonus(ctx, u, cycle)
				}
				if in.Action == "TRANSFER" || in.Action == "RETURN" {
					return out, s.transferBonusPool(ctx, u, cycle, in)
				}
				if in.Action == "FUND" {
					if in.Amount <= 0 || in.Amount > 1e14 || strings.TrimSpace(in.Reference) == "" || len(in.Reference) > 160 {
						return out, d.Invalid("reference", "请填写拨付原号和正数额度")
					}
					if e := s.guardCycleFunding(ctx, u, strings.TrimSpace(in.Reference)); e != nil {
						return out, e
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
		if replayed {
			return nil
		}
		return s.readBonusReceipt(ctx, u, out, nil)
	})
	if e != nil {
		return c.BonusReceipt{}, e
	}
	return
}

// Called under the same cycle lock as line, grant and funding writes. Inspect
// every row here, including rows the caller cannot read on the worksheet.
func (s *Store) closeBonus(ctx context.Context, u *unit, cycle c.BonusCycle) error {
	const dispositions = `SELECT coalesce(a.state,'DRAFT'),coalesce(g.id::text,''),coalesce(a.reason,'')` + bonusLineDispositions + bonusCycleLines
	rows, err := u.tx.Query(ctx, dispositions, s.Instance, cycle.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var state, grant, reason string
		if err := rows.Scan(&state, &grant, &reason); err != nil {
			return err
		}
		if d.BonusCloseIssue(state, grant, reason, "") != "" {
			return f.Fail(409, "BONUS_CLOSE_INCOMPLETE", "周期内仍有未结案行，请核对名单及办理范围")
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = u.tx.Exec(ctx, "INSERT INTO compensation.bonus_cycle_closure(instance_id,cycle_id,operator_id) VALUES($1,$2,$3)", s.Instance, cycle.ID, u.guard.Principal().ID)
	return err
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
	_, err = u.tx.Exec(ctx, "SELECT compensation.insert_bonus_policy($1,$2,$3,$4)", s.Instance, out.Cycle, u.enterprise.ID, in.Policy)
	if err != nil {
		return out, err
	}
	cycle := c.BonusCycle{ID: out.Cycle, BonusPolicy: *in.Policy}
	ids, err := s.RosterPeople(ctx)
	if err != nil {
		return out, err
	}
	for _, person := range ids {
		var sources bonusServiceSources
		basis, err := s.findBonusBasis(ctx, u, cycle, c.BonusCommand{Person: person}, &sources)
		if err != nil {
			return out, err
		}
		if len(basis.Posts) == 0 {
			continue
		}
		participants := []string{""}
		if cycle.Participation == "ASSIGNMENT" {
			participants = nil
			for _, post := range basis.Posts {
				participants = append(participants, post.Assignment)
			}
		}
		for _, participant := range participants {
			if participant != "" {
				basis, err = s.bonusBasis(ctx, u, cycle, c.BonusCommand{Person: person, Selected: participant}, &sources)
				if err != nil {
					return out, err
				}
			}
			line := f.NewID()
			if _, err = u.tx.Exec(ctx, "INSERT INTO compensation.bonus_line(instance_id,id,cycle_id,person_id,participant_assignment) VALUES($1,$2,$3,$4,nullif($5,'')::uuid)", s.Instance, line, cycle.ID, person, participant); err != nil {
				return out, err
			}
			if err = s.storeBonusRoster(ctx, u, line, 1, basis, sources); err != nil {
				return out, err
			}
		}
	}
	return out, nil
}
func (s *Store) freezeBonus(ctx context.Context, u *unit, cycle c.BonusCycle, in c.BonusCommand) (out c.BonusReceipt, err error) {
	id := cycle.ID
	out = c.BonusReceipt{Cycle: id, Action: in.Action}
	var sources bonusServiceSources
	b, err := s.bonusBasis(ctx, u, cycle, in, &sources)
	if err != nil {
		return out, err
	}
	if in.Preview != nil {
		in.Preview.HRSources = nil
	} // Read-time projections have their own authorization.
	if in.Preview == nil || !reflect.DeepEqual(*in.Preview, b) {
		return out, f.Fail(409, "BONUS_PREVIEW_CHANGED", "名单依据已变化，请重新试算后采用")
	}
	lineID := f.NewID()
	participant := ""
	if cycle.Participation == "ASSIGNMENT" {
		participant = in.Selected
		if !f.ValidID(participant) {
			return out, d.Invalid("assignmentId", "请指定参评任职")
		}
	}
	_, err = u.tx.Exec(ctx, "INSERT INTO compensation.bonus_line(instance_id,id,cycle_id,person_id,participant_assignment) VALUES($1,$2,$3,$4,nullif($5,'')::uuid) ON CONFLICT(instance_id,cycle_id,person_id,participant_assignment) DO NOTHING", s.Instance, lineID, id, in.Person, participant)
	if err != nil {
		return out, err
	}
	err = u.tx.QueryRow(ctx, "SELECT id::text FROM compensation.bonus_line WHERE instance_id=$1 AND cycle_id=$2 AND person_id=$3 AND participant_assignment IS NOT DISTINCT FROM nullif($4,'')::uuid", s.Instance, id, in.Person, participant).Scan(&out.Line)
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
	if prior.Version != in.ExpectedRoster || prior.Allocation != in.ExpectedAllocation || prior.Grant != "" || prior.State == "EXITED" {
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
	err = s.storeBonusRoster(ctx, u, out.Line, out.Version, b, sources)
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
	if in.Action == "CORRECT" || in.Action == "WITHDRAW" {
		return s.reviseBonusGrant(ctx, u, cycle, line, in, nil)
	}
	if in.Action == "GRANT" && line.State == "GRANTED" && line.Version == in.ExpectedRoster && line.CurrentGrant != nil {
		grant := line.CurrentGrant
		// Two batches may confirm the same reservation. Once the grant changes,
		// a new request must refer to the current allocation.
		sameReservation := grant.Revision == "" && in.ExpectedAllocation == line.Allocation-1
		if sameReservation || in.ExpectedAllocation == line.Allocation {
			out.Grant, out.Revision = grant.ID, grant.Revision
			return out, nil
		}
	}
	if line.Version != in.ExpectedRoster || line.Allocation != in.ExpectedAllocation || line.Grant != "" || line.State == "EXITED" {
		return out, d.Conflict()
	}
	pool := line.Pool
	amount := in.Amount
	reason := in.Reason
	state := "RESERVED"
	if in.Action == "EXIT" {
		reason = strings.TrimSpace(reason)
		if reason == "" || len([]rune(reason)) > 500 {
			return out, d.Invalid("reason", "请填写退出依据（最多 500 字）")
		}
		switch line.State {
		case "RESERVED":
			if err := u.requireBonus(ctx, "allocate"); err != nil {
				return out, err
			}
		case "DRAFT", "RELEASED":
		default:
			return out, d.Conflict()
		}
		amount, state = 0, "EXITED"
	} else if in.Action == "RELEASE" {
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
		now, err := s.bonusBasis(ctx, u, cycle, c.BonusCommand{Person: line.Person, Selected: line.Basis.Selected, Coefficient: line.Basis.Coefficient, PerformanceRef: line.Basis.PerformanceRef}, nil)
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
			if line.State != "RESERVED" {
				pool = in.Pool
			} else if in.Pool != "" && in.Pool != pool {
				return out, d.Invalid("departmentPool", "请先释放原池预占")
			}
			if err = s.checkBonusAmount(ctx, u, cycle, line, pool, amount); err != nil {
				return out, err
			}
		}
	}
	version := line.Allocation + 1
	_, err = u.tx.Exec(ctx, "INSERT INTO compensation.bonus_allocation(instance_id,line_id,version,roster_version,state,cents,reason,operator_id,department_pool) VALUES($1,$2,$3,$4,$5,$6,$7,$8,nullif($9,'')::uuid)", s.Instance, line.ID, version, line.Version, state, amount, reason, u.guard.Principal().ID, pool)
	if err != nil || state != "GRANTED" {
		return out, err
	}
	if err = u.lock(ctx, bonusMonthLock(s.Instance, cycle.Effective)); err != nil {
		return out, err
	}
	g := c.BonusGrant{ID: f.NewID(), Cycle: id, Line: line.ID, RosterVersion: line.Version, Person: line.Person, Assignment: line.Basis.Selected, Component: cycle.Component, Effective: cycle.Effective, Name: cycle.Name, Cents: amount}
	if _, err = u.tx.Exec(ctx, "SELECT compensation.insert_bonus_original_grant($1,$2,$3,$4,$5,$6,$7)", s.Instance, g.ID, g.Line, version, g.Assignment, g.Effective, g); err != nil {
		return out, err
	}
	out.Grant = g.ID
	_, err = u.tx.Exec(ctx, "INSERT INTO compensation.bonus_outbox VALUES($1,$2)", s.Instance, g.ID)
	return out, err
}
func (s *Store) readBonusReceipt(ctx context.Context, u *unit, v c.BonusReceipt, scopeSize *int) error {
	cycle, err := s.bonusCycle(ctx, u, v.Cycle)
	if err != nil {
		return err
	}
	if v.Line == "" {
		return nil
	}
	var basis c.BonusBasis
	err = u.tx.QueryRow(ctx, "SELECT compensation.bonus_roster_basis(q) FROM compensation.bonus_roster q WHERE instance_id=$1 AND line_id=$2 AND version=$3", s.Instance, v.Line, v.Version).Scan(&basis)
	if err != nil {
		return err
	}
	if v.Grant == "" {
		return s.readBonusBasis(ctx, u, cycle, basis, false)
	}
	line, err := s.bonusLine(ctx, u, cycle.ID, v.Line)
	if err != nil {
		return err
	}
	if line.CurrentGrant == nil {
		return unavailable()
	}
	historical := line.CurrentGrant.Revision != v.Revision
	selected := basis.Selected
	if v.Revision != "" {
		var before string
		var count int
		err = u.tx.QueryRow(ctx, `SELECT coalesce(d.bonus_scope_size,0),v.assignment_id::text,CASE WHEN v.version=2 THEN g.assignment_id::text ELSE p.assignment_id::text END
 FROM compensation.bonus_grant_revision v JOIN compensation.bonus_grant g ON (g.instance_id,g.id)=(v.instance_id,v.grant_id)
 JOIN compensation.bonus_revision_outbox d ON (d.instance_id,d.revision_id)=(v.instance_id,v.id)
 LEFT JOIN compensation.bonus_grant_revision p ON (p.instance_id,p.grant_id,p.version)=(v.instance_id,v.grant_id,v.version-1)
 WHERE v.instance_id=$1 AND v.id=$2 AND v.grant_id=$3`, s.Instance, v.Revision, v.Grant).Scan(&count, &selected, &before)
		if errors.Is(err, pgx.ErrNoRows) {
			return unavailable()
		}
		if scopeSize != nil {
			*scopeSize = count
		}
		if err != nil {
			return err
		}
		_, rights, err := s.awardTerm(ctx, u, before, cycle.Effective, false)
		if err != nil {
			return err
		}
		if !rights.CanRead("history") {
			return unavailable()
		}
		historical = true
	}
	_, rights, err := s.awardTerm(ctx, u, selected, cycle.Effective, false)
	if err != nil {
		return err
	}
	if historical && !rights.CanRead("history") {
		return unavailable()
	}
	return s.readBonusBasis(ctx, u, cycle, basis, historical)
}
func (s *Store) BonusReceipt(ctx context.Context, cred f.Credentials, key string) (v c.BonusReceipt, e error) {
	if !f.ValidID(key) {
		return v, unavailable()
	}
	e = s.readSalaryWithActivity(ctx, cred, false, func(ctx context.Context, u *unit) error {
		if err := u.requireBonus(ctx, "read"); err != nil {
			return err
		}
		err := u.tx.QueryRow(ctx, "SELECT compensation.bonus_command_result(r) FROM compensation.bonus_receipt r WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3", s.Instance, u.guard.Principal().ID, key).Scan(&v)
		if errors.Is(err, pgx.ErrNoRows) {
			return unavailable()
		}
		if err != nil {
			return err
		}
		return s.readBonusReceipt(ctx, u, v, nil)
	})
	if e != nil {
		return c.BonusReceipt{}, e
	}
	return
}
func (s *Store) BonusGrants(ctx context.Context, assignment string, period f.Period) ([]c.BonusGrant, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, e
	}
	if _, e = tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(hashtextextended($1,0))", bonusMonthLock(s.Instance, period.From)); e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT coalesce(r.fact,compensation.bonus_original_grant(g)) FROM compensation.bonus_grant g JOIN compensation.bonus_outbox o ON (o.instance_id,o.grant_id)=(g.instance_id,g.id)
 LEFT JOIN LATERAL (SELECT compensation.bonus_revised_grant(v) AS fact,v.assignment_id FROM compensation.bonus_grant_revision v JOIN compensation.bonus_revision_outbox d ON (d.instance_id,d.revision_id)=(v.instance_id,v.id)
 WHERE v.instance_id=g.instance_id AND v.grant_id=g.id ORDER BY v.version DESC LIMIT 1) r ON true
 WHERE g.instance_id=$1 AND ($2='' OR coalesce(r.assignment_id,g.assignment_id)::text=$2) AND g.effective_date <@ daterange($3::date,$4::date,'[)') ORDER BY g.id`, s.Instance, assignment, period.From, period.Until)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, pgx.RowTo[c.BonusGrant])
}

// PersonBonuses is the feed for a single payroll series. Inspect the actual
// latest version first. A missing publication must not select an older grant.
func (s *Store) PersonBonuses(ctx context.Context, person string, span f.Period) ([]c.BonusGrant, error) {
	if !f.ValidID(person) {
		return nil, unavailable()
	}
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(hashtextextended($1,0))", bonusMonthLock(s.Instance, span.From)); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT coalesce(r.fact,compensation.bonus_original_grant(g)),o.grant_id IS NOT NULL AND (r.id IS NULL OR d.revision_id IS NOT NULL)
 FROM compensation.bonus_grant g
 LEFT JOIN compensation.bonus_outbox o ON (o.instance_id,o.grant_id)=(g.instance_id,g.id)
 LEFT JOIN LATERAL (SELECT v.id,compensation.bonus_revised_grant(v) AS fact FROM compensation.bonus_grant_revision v
 WHERE v.instance_id=g.instance_id AND v.grant_id=g.id ORDER BY v.version DESC LIMIT 1) r ON true
 LEFT JOIN compensation.bonus_revision_outbox d ON (d.instance_id,d.revision_id)=(g.instance_id,r.id)
 WHERE g.instance_id=$1 AND g.person_id=$2 AND g.effective_date>=$3 AND g.effective_date<$4 ORDER BY g.id`, s.Instance, person, span.From, span.Until)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (v c.BonusGrant, err error) {
		var ok bool
		if err = row.Scan(&v, &ok); err == nil && (!ok || v.Person != person || !span.Includes(v.Effective)) {
			err = d.Conflict()
		}
		return
	})
}
