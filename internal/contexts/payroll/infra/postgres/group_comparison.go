package postgres

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"maps"
	"reflect"
	"slices"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func comparisonExpired() error {
	return conflict("全量对照已过期，请重新核对名单和变动依据")
}

// Select everyone in roster order independently of the incremental index.
// Every segment rechecks the whole scope, including the already compared
// prefix. A replay must still identify the current task and source state.
func (s *Store) CompareGroup(ctx context.Context, cred f.Credentials, key string, in p.ComparisonRequest) (out p.ComparisonProgress, err error) {
	if !validGroupScope(in.GroupRunScope) || !f.ValidID(in.Task) || !f.ValidID(in.Step) || !f.ValidID(in.Revision) || !f.ValidID(key) || len(in.Proof) != 64 || in.Previous != "" && !f.ValidID(in.Previous) {
		return out, invalid("请核对要对照的名单版和核算任务")
	}
	payload := hashGroupInputs(in)
	err = s.within(ctx, cred, "run", func(ctx context.Context, u *unit) error {
		if e := dbtx.Lock(ctx, "payroll/group-comparison/"+s.Instance+"/"+u.subject+"/"+key); e != nil {
			return e
		}
		if e := s.lockGroup(ctx, in.GroupRunScope); e != nil {
			return e
		}
		month, e := s.periodMonth(ctx, u, in.Period)
		if e != nil {
			return e
		}
		live, e := s.liveRoster(ctx, u, in.GroupRunScope, month)
		if e != nil {
			return e
		}
		ok, e := s.taskRights(u, live)
		if e != nil {
			return e
		}
		if !ok {
			return forbidden()
		}
		versions, e := s.rosterVersions(ctx, u, in.GroupRunScope)
		if e != nil {
			return e
		}
		head := headVersion(versions)
		if head.Revision != in.Revision || !bytes.Equal(live.digest, head.digest) {
			return comparisonExpired()
		}
		task, e := s.taskHead(ctx, u, in.Revision)
		if e != nil {
			return e
		}
		if task.State != "DONE" || task.Task != in.Task || task.Step != in.Step || task.Calculated != head.people {
			return comparisonExpired()
		}
		pop := live.raw
		ctx = pop.ctx
		old, e := s.previousAttempts(ctx, u, in.Revision)
		if e != nil {
			return e
		}
		if len(old) != len(pop.members) {
			return missing()
		}
		stamp := func() ([]byte, error) {
			now, e := s.adoptedInputs(ctx, u, in.Revision, in.Period, month, pop.members)
			if e != nil {
				return nil, e
			}
			ids := make(map[string]string, len(old))
			for _, m := range pop.members {
				v := old[m.Person]
				if v == nil || v.issue != "" {
					return nil, missing()
				}
				ids[m.Person] = v.id
			}
			return hashGroupInputs([]any{in.Revision, ids, now}), nil
		}
		before, e := stamp()
		if e != nil {
			return e
		}
		out = p.ComparisonProgress{Total: head.people, Request: key, Proof: hex.EncodeToString(before)}
		if in.Proof != out.Proof {
			return comparisonExpired()
		}
		lookup := func(id string, prior bool) (bool, error) {
			var hash, original []byte
			var taskID string
			e := u.tx.QueryRow(ctx, `SELECT task_id::text,request_hash,inputs,checked,matched
     FROM payroll.group_comparison WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3`, s.Instance, u.subject, id).
				Scan(&taskID, &hash, &original, &out.Checked, &out.Matched)
			if errors.Is(e, pgx.ErrNoRows) && !prior {
				return false, nil
			}
			if errors.Is(e, pgx.ErrNoRows) {
				return false, comparisonExpired()
			}
			if e != nil {
				return false, e
			}
			if !prior && !bytes.Equal(hash, payload) {
				return false, conflict("请求号已用于其他对照")
			}
			if taskID != in.Task || !bytes.Equal(original, before) || out.Checked > out.Total {
				return false, comparisonExpired()
			}
			out.Complete = !out.Matched || out.Checked == out.Total
			return true, nil
		}
		if found, e := lookup(key, false); e != nil || found {
			return e
		}
		// A second group may have reused all formal results. Its input
		// proof can stay valid across seal. Replay existing receipts only:
		// a new comparison would alter the archived originals.
		if head.Seal != "" || head.Archived {
			return comparisonExpired()
		}
		if in.Previous != "" {
			if _, e = lookup(in.Previous, true); e != nil {
				return e
			}
			if out.Complete {
				return staleTask()
			}
		}
		end := min(out.Checked+groupSegmentSize, len(pop.members))
		items := make([]groupItem, 0, end-out.Checked)
		for _, m := range pop.members[out.Checked:end] {
			items = append(items, groupItem{RosterPerson: m})
		}
		b, e := s.segmentInputs(ctx, u, pop, items, in.Period, month)
		if e != nil {
			return e
		}
		writer, ok := u.guard.(a.PayrollItemWriter)
		if !ok {
			return missing()
		}
		stop := time.Now().Add(5 * time.Second)
		if deadline, ok := ctx.Deadline(); ok && deadline.Add(-4*time.Second).Before(stop) {
			stop = deadline.Add(-4 * time.Second)
		}
		for i, item := range items {
			if i > 0 && time.Now().After(stop) {
				break
			}
			original := old[item.Person].selected
			// Keep original access checks on the parent, even though the
			// independent wages and tax calculations must be discarded.
			originalUnit := *u
			originalUnit.segment = b
			prior := groupAttempt{item: item}
			prior.item.input = original
			h, e := s.settlementHead(ctx, u, item.Person, in.Period)
			if e != nil {
				return e
			}
			if h.ID != "" {
				// A complete recalculation of this person also has to retain the
				// exact payment. A second copy must never create a new assessment.
				_, ok, e := s.retainedWage(ctx, &originalUnit, prior.item, h)
				if e != nil {
					return e
				}
				if !ok {
					return comparisonExpired()
				}
				out.Checked++
				out.Matched = true
				continue
			}
			if e = s.adoptEvaluated(ctx, &originalUnit, &prior, h, item.Segments[0].PayDate); e != nil {
				if IsIncomeSourceChanged(e) {
					return comparisonExpired()
				}
				return e
			}
			if prior.issue != "" {
				return comparisonExpired()
			}
			e = writer.RunPayrollItem(ctx, func(inner context.Context, guard a.Guard) (bool, error) {
				tx, e := dbtx.Require(inner)
				if e != nil {
					return false, e
				}
				unit := *u
				unit.guard, unit.tx, unit.segment = guard, tx, b
				inner = withDeskPeriods(inner, &unit)
				lockedDeskPeriods(inner, &unit).groups = maps.Clone(pop.groups)
				fresh := groupAttempt{item: item, id: f.NewID(), terms: prior.terms}
				if e = s.computeMember(inner, &unit, &fresh); e != nil {
					return false, e
				}
				if fresh.issue != "" {
					return false, conflict("当前资料或评估权限不足，不能完成全量对照")
				}
				out.Matched, e = s.sameGroupResult(inner, &unit, prior.result, fresh.result)
				return false, e
			})
			if e != nil {
				return e
			}
			out.Checked++
			if !out.Matched {
				break
			}
		}
		after, e := stamp()
		if e != nil {
			return e
		}
		if !bytes.Equal(before, after) {
			return comparisonExpired()
		}
		out.Complete = !out.Matched || out.Checked == out.Total
		_, e = u.tx.Exec(ctx, `INSERT INTO payroll.group_comparison(instance_id,subject_id,request_id,task_id,previous,request_hash,inputs,checked,matched)
   VALUES($1,$2,$3,$4,nullif($5,'')::uuid,$6,$7,$8,$9)`, s.Instance, u.subject, key, in.Task, in.Previous, payload, before, out.Checked, out.Matched)
		return e
	})
	return committedResult(out, err)
}

func (s *Store) sameGroupResult(ctx context.Context, u *unit, old, next regularCandidate) (bool, error) {
	if old.contribution != next.contribution {
		return false, nil
	}
	read := func(ref regularCandidate) (proposalState, error) {
		v, e := s.proposal(ctx, ref.proposal, ref.revision)
		if e != nil {
			return v, e
		}
		v.ID, v.Revision, v.RecordedAt = "", "", ""
		v.Trials = nil
		for i := range v.Members {
			v.Members[i].Trial = ""
		}
		for i := range v.Original {
			trial := &v.Original[i]
			trial.ID, trial.Submission = "", ""
		}
		slices.SortFunc(v.Original, func(l, r p.Trial) int { return bytes.Compare([]byte(l.Assignment), []byte(r.Assignment)) })
		return v, nil
	}
	left, e := read(old)
	if e != nil {
		return false, e
	}
	right, e := read(next)
	if e != nil {
		return false, e
	}
	// Compare every payroll member below, including benefit deductions.
	// Only income lines are sent to the M11 line identity comparison.
	incomeIDs := func(v proposalState) []string {
		var out []string
		for i, m := range v.Members {
			if m.Kind != "benefit" {
				out = append(out, v.MemberIDs[i])
			}
		}
		return out
	}
	if len(left.MemberIDs) != len(left.Members) || len(right.MemberIDs) != len(right.Members) {
		return false, missing()
	}
	a, b := incomeIDs(left), incomeIDs(right)
	left.MemberIDs, right.MemberIDs = nil, nil
	if !reflect.DeepEqual(left, right) {
		return false, nil
	}
	op, e := s.RegularTax(ctx, u.guard)
	if e != nil {
		return false, e
	}
	compare, ok := op.(tax.PayrollComparison)
	if !ok {
		return false, missing()
	}
	return compare.EquivalentPayroll(ctx, old.assessment, next.assessment, a, b)
}
