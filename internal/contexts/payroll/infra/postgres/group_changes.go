package postgres

import (
	"bytes"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"encoding/hex"
	"slices"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
)

// An input family is a reason to investigate. Authorization always comes
// from the live, complete, locked payroll roster. This index holds no pay
// figures and cannot replace the original settlement checks.
type groupPrior struct {
	id, issue   string
	wasSelected bool
	selected    p.GroupSelection
	inputs      inputMarks
}
type groupDelta struct {
	prior   map[string]*groupPrior
	now     checkedInputs
	reasons map[string][]string
	proof   string
}

func (s *Store) previousAttempts(ctx context.Context, u *unit, revision string) (map[string]*groupPrior, error) {
	// A refreeze can carry an attempt from an older revision. Its selection
	// belongs to the original task, even when that task predates this roster.
	var before map[string]*groupPrior
	e := dbtx.IndexedRead(ctx, u.tx, func() error {
		var err error
		before, err = s.readPreviousAttempts(ctx, u, revision)
		return err
	})
	return before, e
}

func (s *Store) readPreviousAttempts(ctx context.Context, u *unit, revision string) (map[string]*groupPrior, error) {
	rows, e := u.tx.Query(ctx, `SELECT d.person_id::text,a.attempt::text,a.issue,
 coalesce(a.proposal_id::text,''),coalesce(a.proposal_revision::text,''),coalesce(a.tax_revision::text,''),coalesce(a.tax_member::text,''),
 coalesce(m.family,''),m.stamp,i.selected_proposal IS NOT NULL
 FROM payroll.group_adoption d
 JOIN LATERAL (
   SELECT instance_id,task_id,attempt,person_id,issue,proposal_id,proposal_revision,tax_revision,tax_member
   FROM payroll.group_attempt
   WHERE (instance_id,person_id,attempt)=(d.instance_id,d.person_id,d.attempt) OFFSET 0
 ) a ON true
 JOIN LATERAL (
   SELECT selected_proposal FROM payroll.group_task_item
   WHERE (instance_id,task_id,person_id)=(a.instance_id,a.task_id,a.person_id) OFFSET 0
 ) i ON true
 LEFT JOIN LATERAL (
   SELECT family,stamp FROM payroll.group_input_check
   WHERE (instance_id,attempt)=(a.instance_id,a.attempt) OFFSET 0
 ) m ON true
 WHERE d.instance_id=$1 AND d.revision=$2`, s.Instance, revision)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	before := map[string]*groupPrior{}
	for rows.Next() {
		var item groupPrior
		var k string
		var stamp []byte
		v := &item.selected
		e = rows.Scan(&v.Person, &item.id, &item.issue, &v.Proposal, &v.Revision, &v.Assessment, &v.Member, &k, &stamp, &item.wasSelected)
		if e != nil {
			return nil, e
		}
		old := before[v.Person]
		if old == nil {
			item.inputs = inputMarks{}
			before[v.Person] = &item
			old = &item
		}
		if old.id != item.id {
			return nil, missing()
		}
		if k != "" {
			old.inputs[k] = stamp
		}
	}
	return before, rows.Err()
}

func (s *Store) changedGroup(ctx context.Context, u *unit, from, period, month string, pop groupPopulation) (groupDelta, error) {
	var delta groupDelta
	before, e := s.previousAttempts(ctx, u, from)
	if e != nil {
		return delta, e
	}
	now, e := s.adoptedInputs(ctx, u, from, period, month, pop.members)
	if e != nil {
		return delta, e
	}
	var applied, newPay map[string]bool
	inspected := false
	reasons := map[string][]string{}
	heads := map[string]string{}
	for _, m := range pop.members {
		old := before[m.Person]
		if old == nil {
			reasons[m.Person] = []string{"NEW"}
			continue
		}
		heads[m.Person] = old.id
		diff := now[m.Person].changes(old.inputs)
		if len(old.inputs) == 0 {
			diff = []string{"ORIGINAL"}
		}
		if old.issue != "" && old.wasSelected {
			diff = append(diff, "SELECTION")
		}
		if len(diff) == 0 {
			continue
		}
		if len(old.inputs) != 0 && old.issue == "" && !slices.Contains(diff, "PROGRAM") && !slices.Contains(diff, "ROSTER") && !slices.Contains(diff, "PRIOR") && !slices.Contains(diff, "TRIAL") {
			if slices.Contains(diff, "WAGES") {
				if newPay == nil {
					newPay, e = s.newerGroupPay(ctx, u, from, month)
					if e != nil {
						return delta, e
					}
				}
				if newPay[m.Person] {
					reasons[m.Person] = diff
					continue
				}
			}
			if len(diff) == 1 && diff[0] == "RULE" {
				if !inspected {
					applied, e = s.changedMappings(ctx, u, from)
					if e != nil {
						return delta, e
					}
					inspected = true
				}
				if stale, known := applied[m.Person]; known {
					if stale {
						reasons[m.Person] = diff
					}
					continue
				}
			}
			still, e := s.checkUnchanged(ctx, u, pop, period, month, m, old.selected)
			if e != nil {
				return delta, e
			}
			if still {
				continue
			}
		}
		reasons[m.Person] = diff
	}
	proof := hex.EncodeToString(hashGroupInputs([]any{from, heads, now}))
	return groupDelta{prior: before, now: now, reasons: reasons, proof: proof}, nil
}

func (s *Store) checkUnchanged(ctx context.Context, u *unit, pop groupPopulation, period, month string, m p.RosterPerson, selected p.GroupSelection) (bool, error) {
	// A revision from another period, or a newly published but unused
	// definition, cannot invalidate the original solely by its presence.
	item := groupItem{RosterPerson: m, input: selected}
	v := groupAttempt{item: item}
	local := *u
	local.segment = &payrollSegment{month: month, period: period, span: monthPeriod(month), calendars: pop.calendars}
	head, e := s.settlementHead(ctx, &local, m.Person, period)
	if e != nil {
		return false, e
	}
	if head.ID != "" {
		_, ok, e := s.retainedWage(ctx, &local, item, head)
		return ok, e
	}
	if e = s.adoptEvaluated(ctx, &local, &v, head, m.Segments[0].PayDate); e != nil {
		if IsIncomeSourceChanged(e) {
			return false, nil
		}
		return false, e
	}
	return v.issue == "", nil
}

func (s *Store) reviewChanges(ctx context.Context, u *unit, out *p.GroupRoster, pop groupPopulation, retry string) error {
	d, e := s.changedGroup(ctx, u, out.Current, out.Period, out.Month, pop)
	if e != nil {
		return e
	}
	// A paused replacement can mix carried results and newly hired people
	// who have no attempt yet. They remain in the work list as NEW.
	if out.Task.State == "DONE" && len(d.prior) != len(pop.members) {
		return missing()
	}
	if !d.includeTaxRetry(retry) {
		retry = ""
	}
	out.Impact = &p.GroupImpact{Proof: d.proof, Count: len(d.reasons), RetryPerson: retry}
	for i := range out.Members {
		v := &out.Members[i]
		v.Causes = d.reasons[v.Person]
	}
	task, e := s.taskHead(ctx, u, out.Current)
	if e != nil {
		return e
	}
	if task.Task != out.Task.Task || !task.canCheckChanges() || task.Step != out.Task.Step {
		return staleTask()
	}
	return nil
}

func (s *Store) applyChanges(ctx context.Context, u *unit, task currentTask, d groupDelta) error {
	var people, states, oldPeople, ids, familyPeople, families []string
	var stamps [][]byte
	for person, prev := range d.prior {
		if d.now[person] == nil {
			continue
		}
		if len(d.reasons[person]) == 0 {
			state := "CALCULATED"
			if prev.issue != "" {
				state = "INCOMPLETE"
			}
			people = append(people, person)
			states = append(states, state)
			continue
		}
		oldPeople = append(oldPeople, person)
		ids = append(ids, prev.id)
		stamps = append(stamps, hashGroupInputs(d.now[person]))
		for _, why := range d.reasons[person] {
			familyPeople = append(familyPeople, person)
			families = append(families, why)
		}
	}
	tag, e := u.tx.Exec(ctx, `UPDATE payroll.group_task_item i SET state=p.status
 FROM unnest($3::uuid[],$4::text[]) AS p(person_id,status)
 WHERE i.instance_id=$1 AND i.task_id=$2 AND i.person_id=p.person_id AND i.state='WAITING' AND i.selected_proposal IS NULL`, s.Instance, task.Task, people, states)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != int64(len(people)) {
		return conflict("只能为待重算人员选择评估")
	}
	tag, e = u.tx.Exec(ctx, `INSERT INTO payroll.group_change(instance_id,task_id,person_id,previous_attempt,input_stamp)
 SELECT $1,$2,t.* FROM unnest($3::uuid[],$4::uuid[],$5::bytea[]) AS t`, s.Instance, task.Task, oldPeople, ids, stamps)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != int64(len(ids)) {
		return missing()
	}
	_, e = u.tx.Exec(ctx, `INSERT INTO payroll.group_change_cause(instance_id,task_id,person_id,family)
 SELECT $1,$2,t.* FROM unnest($3::uuid[],$4::text[]) AS t`, s.Instance, task.Task, familyPeople, families)
	return e
}

func (s *Store) checkReplacement(ctx context.Context, u *unit, task currentTask, period, month string, work []groupItem) error {
	var members []p.RosterPerson
	var ids []string
	for _, m := range work {
		members = append(members, m.RosterPerson)
		ids = append(ids, m.Person)
	}
	// Follow only the claimed people and keep a missing adoption visible.
	expected := map[string][]byte{}
	e := dbtx.IndexedRead(ctx, u.tx, func() error {
		rows, e := u.tx.Query(ctx, `SELECT c.person_id::text,c.input_stamp,d.attempt IS NOT DISTINCT FROM c.previous_attempt
 FROM (SELECT DISTINCT person_id FROM unnest($4::uuid[]) AS people(person_id)) p
 JOIN LATERAL (
   SELECT instance_id,person_id,input_stamp,previous_attempt FROM payroll.group_change
   WHERE (instance_id,task_id,person_id)=($1,$2,p.person_id) OFFSET 0
 ) c ON true
 LEFT JOIN LATERAL (
   SELECT attempt FROM payroll.group_adoption
   WHERE (instance_id,revision,person_id)=(c.instance_id,$3,c.person_id) OFFSET 0
 ) d ON true`, s.Instance, task.Task, task.revision, ids)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			var marker []byte
			var same bool
			if e = rows.Scan(&id, &marker, &same); e != nil {
				return e
			}
			if !same {
				return staleTask()
			}
			expected[id] = marker
		}
		return rows.Err()
	})
	if e != nil {
		return e
	}
	if len(expected) == 0 {
		return nil
	}
	marks, e := s.adoptedInputs(ctx, u, task.revision, period, month, members)
	if e != nil {
		return e
	}
	for id, h := range expected {
		if !bytes.Equal(h, hashGroupInputs(marks[id])) {
			return conflict("重算依据又有变化，请重新核对变动")
		}
	}
	return nil
}

// A refreeze that only adds or removes someone must not replace other
// people's results. The previous roster is reachable only within this run.
func (s *Store) carryAttempts(ctx context.Context, u *unit, head rosterVersion, task currentTask, period, month string, pop groupPopulation) error {
	// A new roster can supersede a snapshot that was never calculated.
	// Keep the last real adoption for each current person, even if they
	// were absent in an intervening snapshot. No cancelled run is crossed.
	tag, e := u.tx.Exec(ctx, `WITH RECURSIVE ancestors(revision,depth) AS (
 SELECT previous,1 FROM payroll.group_roster WHERE instance_id=$1 AND run_id=$2 AND revision=$3 AND previous IS NOT NULL
 UNION ALL
 SELECT r.previous,a.depth+1 FROM ancestors a JOIN payroll.group_roster r ON r.revision=a.revision
 WHERE r.instance_id=$1 AND r.run_id=$2 AND r.previous IS NOT NULL
 )
 INSERT INTO payroll.group_adoption(instance_id,revision,person_id,attempt)
 SELECT DISTINCT ON (d.person_id) m.instance_id,m.revision,d.person_id,d.attempt
 FROM ancestors a JOIN payroll.group_adoption d ON d.instance_id=$1 AND d.revision=a.revision
 JOIN payroll.group_roster_member m ON m.instance_id=$1 AND m.revision=$3 AND m.person_id=d.person_id
 ORDER BY d.person_id,a.depth`, s.Instance, head.Run, head.Revision)
	if e != nil || tag.RowsAffected() == 0 {
		return e
	}
	d, e := s.changedGroup(ctx, u, head.Revision, period, month, pop)
	if e != nil {
		return e
	}
	return s.applyChanges(ctx, u, task, d)
}

// The account or the employer may authorize another payroll clerk after
// the run. Authority is live and is never stored as a payroll input.
// An explicit retry can target only a tax gap on the same checked roster.
func (d *groupDelta) includeTaxRetry(id string) bool {
	if id == "" {
		return true
	}
	old := d.prior[id]
	if old == nil || old.issue != "TAX" || d.now[id] == nil {
		return false
	}
	d.reasons[id] = append(d.reasons[id], "RETRY")
	d.proof = hex.EncodeToString(hashGroupInputs([]string{d.proof, id}))
	return true
}
