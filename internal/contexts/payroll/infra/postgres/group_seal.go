package postgres

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	contrib "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func sealedGroup() error { return conflict("本批已正式封存，请查阅原件") }
func staleSeal() error {
	return conflict("名单、核算进度或采用的资料已变化，请重新核对")
}

// A pay group can contain employees shared with other groups. A seal must
// cover every job and share, including those outside the initiating group.
func (s *Store) maySeal(u *unit, r checkedRoster) (bool, error) {
	allowed, e := s.taskRights(u, r)
	if e != nil || !allowed || !r.complete() || len(r.visible) == 0 {
		return false, e
	}
	for _, member := range r.raw.members {
		facts := map[string][]a.PayrollAttribution{}
		for _, v := range member.Segments {
			facts[v.Assignment] = append(facts[v.Assignment], a.PayrollAttribution{Payer: v.Payer, Definition: v.Definition, Group: v.Group})
		}
		for _, id := range slices.Sorted(maps.Keys(facts)) {
			if ok, e := u.rosterPermit(r.raw.ctx, "seal", id, facts[id]); e != nil || !ok {
				return false, e
			}
		}
	}
	return true, nil
}

func (s *Store) SealGroup(ctx context.Context, cred f.Credentials, key string, in p.GroupSealCommand) (out p.GroupSealReceipt, err error) {
	if !validGroupScope(in.GroupRunScope) || !f.ValidID(in.Task) || !f.ValidID(in.Step) || !f.ValidID(in.Revision) || !f.ValidID(key) || len(in.Proof) != 64 {
		return out, invalid("请核对要封存的名单版、任务及采用的资料")
	}
	lookup := in.ReceiptOnly
	in.ReceiptOnly = false
	payload := hashGroupInputs(in)
	err = s.sessionFor(ctx, cred, "settlement", false, 25*time.Minute, func(ctx context.Context, u *unit) error {
		if e := dbtx.Lock(ctx, "payroll/group-seal/"+s.Instance+"/"+u.subject+"/"+key); e != nil {
			return e
		}
		if e := s.lockGroup(ctx, in.GroupRunScope); e != nil {
			return e
		}
		month, e := s.periodMonth(ctx, u, in.Period)
		if e != nil {
			return e
		}
		versions, e := s.rosterVersions(ctx, u, in.GroupRunScope)
		if e != nil {
			return e
		}
		head := headVersion(versions)
		// A lookup must not disclose a successful submission to a clerk who
		// lost even one required post. A sealed revision is terminal, so
		// replay checks current rights on its original jobs, not a later census.
		var live checkedRoster
		if head.Seal != "" || lookup && head.Revision != "" {
			live, e = s.checkOriginal(ctx, u, in.GroupRunScope, month, head)
		} else {
			if reader, ok := s.Purposes.(org.PayrollQualifications); ok {
				ctx = reader.PayrollQualificationReads(ctx)
			}
			live, e = s.liveRoster(ctx, u, in.GroupRunScope, month)
		}
		if e != nil {
			return e
		}
		ok, e := s.maySeal(u, live)
		if e != nil {
			return e
		}
		if !ok {
			return forbidden()
		}
		var at time.Time
		var saved []byte
		e = u.tx.QueryRow(ctx, `SELECT id::text,run_id::text,revision::text,people,recorded_at,payload FROM payroll.group_seal
 WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3`, s.Instance, u.subject, key).Scan(&out.ID, &out.Run, &out.Revision, &out.People, &at, &saved)
		if e == nil {
			if lookup && (head.Revision != out.Revision || head.Run != out.Run || head.Seal != out.ID) {
				return missing()
			}
			if !bytes.Equal(saved, payload) {
				return conflict("请求号已用于其他封存操作")
			}
			if head.Revision != out.Revision || head.Seal != out.ID || head.Run != out.Run {
				return missing()
			}
			out.RecordedAt = at.UTC().Format(time.RFC3339Nano)
			return nil
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		if lookup {
			return missing()
		}
		if head.Seal != "" {
			return sealedGroup()
		}
		if head.Revision != in.Revision || !bytes.Equal(live.digest, head.digest) {
			return staleSeal()
		}
		task, e := s.taskHead(ctx, u, in.Revision)
		if e != nil {
			return e
		}
		if task.State != "DONE" || task.Task != in.Task || task.Step != in.Step || task.Calculated != head.people || task.Incomplete != 0 || head.people != len(live.raw.members) {
			return staleSeal()
		}
		ctx = live.raw.ctx
		if shared, ok := s.Contributions.(contrib.PayrollOriginals); ok {
			ctx = shared.WithSealOriginals(ctx)
		}
		work := make([]groupItem, len(live.raw.members))
		for i, m := range live.raw.members {
			work[i].RosterPerson = m
		}
		slices.SortFunc(work, func(x, y groupItem) int { return strings.Compare(x.Person, y.Person) })
		segment, e := s.loadGroupInputs(ctx, u, live.raw, work, in.Period, month, false)
		if e != nil {
			return e
		}
		delta, e := s.changedGroup(ctx, u, in.Revision, in.Period, month, live.raw)
		if e != nil {
			return e
		}
		if len(delta.reasons) != 0 || in.Proof != delta.proof || len(delta.prior) != len(work) {
			return staleSeal()
		}
		// Only the live, complete task may create a header. Nothing is visible
		// until all individual results, postings, original links and the final
		// session and authority checks have committed in the same transaction.
		out = p.GroupSealReceipt{ID: f.NewID(), Run: head.Run, Revision: head.Revision, People: head.people}
		e = u.tx.QueryRow(ctx, `INSERT INTO payroll.group_seal(instance_id,id,run_id,revision,task_id,step,subject_id,request_id,payload,people)
 SELECT g.instance_id,$2,g.id,g.current_revision,t.id,t.step,$7,$8,$9,$10
 FROM payroll.group_run g JOIN payroll.group_task t ON (t.instance_id,t.run_id,t.revision)=(g.instance_id,g.id,g.current_revision)
 WHERE g.instance_id=$1 AND g.id=$3 AND g.current_revision=$4 AND NOT g.cancelled AND t.id=$5 AND t.step=$6 AND t.state='DONE'
 RETURNING recorded_at`, s.Instance, out.ID, out.Run, out.Revision, in.Task, in.Step, u.subject, key, payload, out.People).Scan(&at)
		if errors.Is(e, pgx.ErrNoRows) {
			return staleSeal()
		}
		if e != nil {
			return e
		}
		out.RecordedAt = at.UTC().Format(time.RFC3339Nano)
		ids, attempts, results := []string{}, []string{}, []string{}
		// Read immutable trials in bounded sets. Each person has a fresh
		// period selection. Share only protected windows between blocks.
		groups := maps.Clone(live.raw.groups)
		for block := range slices.Chunk(work, 64) {
			shared, e := s.readSealProposals(ctx, u, in.Period, delta, block)
			if e != nil {
				return e
			}
			for _, v := range block {
				item := *u
				item.segment = segment
				inner := withDeskPeriods(shared, &item)
				lockedDeskPeriods(inner, &item).groups = groups
				prior := delta.prior[v.Person]
				result, e := s.sealOriginal(inner, &item, v, prior.selected)
				if e != nil {
					return e
				}
				if result.Person != v.Person || result.Period != in.Period || result.State != "SEALED" || !f.ValidID(result.ID) {
					return missing()
				}
				ids = append(ids, v.Person)
				attempts = append(attempts, prior.id)
				results = append(results, result.ID)
			}
		}
		tag, e := u.tx.Exec(ctx, `INSERT INTO payroll.group_seal_member(instance_id,seal_id,revision,person_id,attempt,result_id)
 SELECT r.instance_id,$2,d.revision,r.person_id,d.attempt,r.id FROM unnest($4::uuid[],$5::uuid[],$6::uuid[]) i(person,attempt,result)
 JOIN payroll.group_adoption d ON d.instance_id=$1 AND d.revision=$3 AND d.person_id=i.person AND d.attempt=i.attempt
 JOIN payroll.sealed_result r ON r.instance_id=d.instance_id AND r.id=i.result AND r.person_id=i.person AND r.period_id=$7`, s.Instance, out.ID, out.Revision, ids, attempts, results, in.Period)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != int64(out.People) {
			return staleSeal()
		}
		return nil
	})
	return committedResult(out, err)
}

func (s *Store) sealOriginal(ctx context.Context, u *unit, v groupItem, selected p.GroupSelection) (p.Settlement, error) {
	var empty p.Settlement
	head := u.segment.heads[v.Person]
	if head.ID != "" {
		v.input = selected
		_, ok, e := s.retainedWage(ctx, u, v, head)
		if e != nil {
			return empty, e
		}
		if !ok {
			return empty, staleSeal()
		}
		return head, nil
	}
	link := regularCandidate{proposal: selected.Proposal, revision: selected.Revision, assessment: selected.Assessment, member: selected.Member, deduction: f.NewID()}
	plan := s.sealPlan(ctx, u.tx, link.proposal, link.revision)
	if plan == nil || plan.person != v.Person {
		return empty, staleSeal()
	}
	assignment := plan.assignment
	ids := map[string]bool{}
	for _, m := range v.Segments {
		ids[m.Assignment] = true
	}
	if !ids[assignment] {
		return empty, staleSeal()
	}
	if e := s.requirePreparation(ctx, u, u.segment.month, head, slices.Sorted(maps.Keys(ids)), nil, false); e != nil {
		return empty, e
	}
	r, e := s.regularReview(ctx, u, assignment, v.Person, u.segment.period, head, link, true)
	if e != nil {
		return empty, e
	}
	if e = s.authorizeSettlement(ctx, u, r.Settlement, true, true); e != nil {
		return empty, e
	}
	link.contribution = r.plan.Contribution
	candidate, e := s.persistRegularCandidate(ctx, u, r, link, true)
	if e != nil {
		return empty, e
	}
	ready, e := s.candidateTrialsReady(ctx, u, candidate, true)
	if e != nil {
		return empty, e
	}
	if !ready {
		return empty, staleSeal()
	}
	return s.commitRegular(ctx, u, candidate, head, link, r)
}
