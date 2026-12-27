package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func validGroupScope(q p.GroupRunScope) bool {
	return f.ValidID(q.Group) && f.ValidID(q.Payer) && f.ValidID(q.Period)
}

func headVersion(versions []rosterVersion) rosterVersion {
	if len(versions) > 0 && versions[0].current {
		return versions[0]
	}
	return rosterVersion{}
}

// Bind the preview to the prior active or most recent cancelled head as
// well as to the facts. A delayed first freeze cannot recreate a cancelled run.
func previewToken(digest []byte, versions []rosterVersion) []byte {
	h := sha256.New()
	h.Write(digest)
	if len(versions) > 0 {
		h.Write([]byte(versions[0].Revision))
		if versions[0].Cancelled {
			h.Write([]byte("cancelled"))
		}
	}
	return h.Sum(nil)
}

type checkedRoster struct {
	raw     groupPopulation
	visible []p.RosterPerson
	run     bool
	digest  []byte
}

func (r checkedRoster) complete() bool { return len(r.raw.members) == len(r.visible) }

func (s *Store) liveRoster(ctx context.Context, u *unit, q p.GroupRunScope, month string) (checkedRoster, error) {
	raw, err := s.runPopulation(ctx, u, q, month)
	if err != nil {
		return checkedRoster{}, err
	}
	raw.terms = make(map[string]st.PayAssignment, len(raw.members))
	visible, run, err := s.rosterAccess(u, raw, true)
	return checkedRoster{raw: raw, visible: visible, run: run, digest: rosterDigest(q, raw.members)}, err
}

// A previous census is never resolved against today's group membership.
// Current employment permissions are checked for the original assignment keys.
func (s *Store) checkOriginal(ctx context.Context, u *unit, q p.GroupRunScope, month string, v rosterVersion) (checkedRoster, error) {
	raw, e := s.originalRoster(ctx, u, q, v)
	if e != nil {
		return checkedRoster{}, e
	}
	ids := make([]string, len(raw.members))
	for i, m := range raw.members {
		ids[i] = m.Person
	}
	source, ok := s.BalancePosts.(st.StatutoryRoster)
	if !ok {
		return checkedRoster{}, missing()
	}
	inner, posts, e := source.PayPopulation(ctx, ids, monthPeriod(month), u.today)
	if e != nil {
		return checkedRoster{}, rightsFailure(e)
	}
	if len(posts) != len(ids) {
		return checkedRoster{}, missing()
	}
	for _, post := range posts {
		if post.Err != nil {
			return checkedRoster{}, rightsFailure(post.Err)
		}
	}
	raw.ctx = inner
	raw.terms = make(map[string]st.PayAssignment, len(raw.members))
	visible, run, e := s.rosterAccess(u, raw, true)
	return checkedRoster{raw: raw, visible: visible, run: run, digest: v.digest}, e
}

func (s *Store) GroupRoster(ctx context.Context, cred f.Credentials, q p.GroupRunQuery) (out p.GroupRoster, err error) {
	choice := q.Group == "" && q.Payer == "" && q.Revision == ""
	if q.Detail != "" && !f.ValidID(q.Detail) || q.Page < 1 || q.Page > 1000000 || !choice && !validGroupScope(q.GroupRunScope) || q.Revision != "" && !f.ValidID(q.Revision) || q.Period != "" && !f.ValidID(q.Period) {
		return out, invalid("请核对工资期、薪资责任主体、薪资组和名单版")
	}
	action := "read"
	if q.Passive {
		action = "refresh"
	}
	err = s.within(ctx, cred, action, func(ctx context.Context, u *unit) error {
		out = p.GroupRoster{GroupRunScope: q.GroupRunScope, Members: []p.RosterPerson{}, Page: q.Page}
		if choice {
			rows, e := u.tx.Query(ctx, "SELECT id::text,to_char(month,'YYYY-MM') FROM payroll.pay_period WHERE instance_id=$1 ORDER BY month DESC", s.Instance)
			if e != nil {
				return e
			}
			out.Periods, e = pgx.CollectRows(rows, pgx.RowToStructByPos[p.PayPeriod])
			if e != nil || len(out.Periods) == 0 {
				return e
			}
			if out.Period == "" {
				out.Period = out.Periods[0].ID
			}
		}
		var e error
		out.Month, e = s.periodMonth(ctx, u, out.Period)
		if e != nil {
			return e
		}
		if choice {
			out.Groups, e = s.rosterChoices(ctx, u, out.Month)
			return e
		}
		if q.Threshold != "" {
			if q.Revision != "" || q.History || q.Archives || q.CheckChanges || q.Evaluations {
				return invalid("请单独查询相邻两期的差异")
			}
			return s.groupVariance(ctx, u, q, &out)
		}
		versions, e := s.rosterVersions(ctx, u, q.GroupRunScope)
		if e != nil {
			return e
		}
		head := headVersion(versions)
		if q.Archives {
			if q.Revision != "" {
				return invalid("请先从归档恢复查阅")
			}
			for _, v := range versions {
				if !v.Archived || !v.last {
					continue
				}
				orig, e := s.checkOriginal(ctx, u, q.GroupRunScope, out.Month, v)
				if e != nil {
					return e
				}
				if !orig.complete() {
					continue
				}
				v.CanRestore = orig.run
				out.Versions = append(out.Versions, v.RunVersion)
			}
			return nil
		}
		if q.Revision != "" {
			for _, v := range versions {
				if v.Revision != q.Revision || v.Archived {
					continue
				}
				orig, e := s.checkOriginal(ctx, u, q.GroupRunScope, out.Month, v)
				if e != nil {
					return e
				}
				if len(orig.visible) == 0 {
					return missing()
				}
				out.Revision = q.Revision
				if orig.complete() {
					out.Versions = []p.RunVersion{v.RunVersion}
					if v.current {
						out.Current = v.Revision
					}
				}
				if e = s.rosterPage(ctx, u, &out, orig.visible); e != nil {
					return e
				}
				return s.groupOutcomes(orig.raw.ctx, u, &out, q.Detail, false, orig.raw)
			}
			return missing()
		}
		live, e := s.liveRoster(ctx, u, q.GroupRunScope, out.Month)
		if e != nil {
			return e
		}
		if live.complete() {
			previousRun := true
			// Two versions with different hashes must be checked independently,
			// even when the people counts and the authorized counts agree.
			for _, v := range versions {
				if v.Archived {
					continue
				}
				// Opening the full history is an explicit request. A normal
				// refresh needs the active version and one accessible link.
				if !q.History && !v.current && len(out.Versions) > 0 {
					break
				}
				previous := live
				if !bytes.Equal(v.digest, live.digest) {
					previous, e = s.checkOriginal(ctx, u, q.GroupRunScope, out.Month, v)
					if e != nil {
						return e
					}
				}
				if v.current {
					previousRun = previous.run
					if previous.complete() {
						out.Current = v.Revision
						out.CanCancel = head.Seal == "" && previous.run && (live.run || len(live.raw.members) == 0)
						if !bytes.Equal(v.digest, live.digest) {
							out.Changed = true
							out.Changes = compareRoster(previous.raw.members, live.raw.members)
						}
					}
				}
				if previous.complete() {
					v.CanArchive = v.last && (v.Cancelled || v.Seal != "") && previous.run
					out.Versions = append(out.Versions, v.RunVersion)
				}
			}
			if live.run && previousRun && head.Seal == "" {
				out.Preview = hex.EncodeToString(previewToken(live.digest, versions))
				out.CanFreeze = head.Revision == "" || out.Changed
			}
		}
		if e = s.rosterPage(ctx, u, &out, live.visible); e != nil {
			return e
		}
		canWork := false
		if head.Seal == "" && out.Current != "" && !out.Changed && live.run {
			canWork, e = s.taskRights(u, live)
			if e != nil {
				return e
			}
		}
		if e = s.groupOutcomes(live.raw.ctx, u, &out, q.Detail, canWork, live.raw); e != nil {
			return e
		}
		if q.CheckChanges && canWork && out.Task != nil && out.Task.CanCheck {
			if e = s.reviewChanges(live.raw.ctx, u, &out, live.raw, q.RetryPerson); e != nil {
				return e
			}
		}
		if out.Impact != nil && out.Impact.Count == 0 && out.Task.State == "DONE" && out.Task.Calculated == head.people {
			out.CanSeal, e = s.maySeal(u, live)
			if e != nil {
				return e
			}
		}
		if (out.CanStart || out.Impact != nil) && q.Evaluations {
			return s.groupEvaluations(live.raw.ctx, u, &out)
		}
		return nil
	})
	return committedResult(out, err)
}

func sameRosterSegment(a, b p.RosterSegment) bool {
	// Normalize omitted optional bindings, including an empty SQL array.
	if len(a.Bindings) == 0 {
		a.Bindings = nil
	}
	if len(b.Bindings) == 0 {
		b.Bindings = nil
	}
	l, _ := json.Marshal(a)
	r, _ := json.Marshal(b)
	return bytes.Equal(l, r)
}

func compareRoster(old, now []p.RosterPerson) []p.RosterChange {
	var out []p.RosterChange
	for i, j := 0, 0; i < len(old) || j < len(now); {
		switch {
		case j == len(now) || i < len(old) && old[i].Person < now[j].Person:
			out = append(out, p.RosterChange{Before: &old[i]})
			i++
		case i == len(old) || now[j].Person < old[i].Person:
			out = append(out, p.RosterChange{After: &now[j]})
			j++
		default:
			if !slices.EqualFunc(old[i].Segments, now[j].Segments, sameRosterSegment) || old[i].Issue != now[j].Issue {
				out = append(out, p.RosterChange{Before: &old[i], After: &now[j]})
			}
			i++
			j++
		}
	}
	return out
}

func (s *Store) lockGroup(ctx context.Context, q p.GroupRunScope) error {
	return dbtx.Lock(ctx, "payroll/group-run/"+s.Instance+"/"+q.Payer+"/"+q.Group+"/"+q.Period)
}

func (s *Store) ChangeRoster(ctx context.Context, cred f.Credentials, key string, in p.GroupRunCommand) (out p.RunVersion, err error) {
	q := in.GroupRunScope
	preview, e := hex.DecodeString(in.Preview)
	if !validGroupScope(q) || !f.ValidID(key) || in.Expected != "" && !f.ValidID(in.Expected) || e != nil || in.Action == "freeze" && len(preview) != sha256.Size || in.Action == "cancel" && (in.Expected == "" || len(preview) != 0) || in.Action != "freeze" && in.Action != "cancel" {
		return out, invalid("请核对名单、办理动作及请求号")
	}
	lookup := in.ReceiptOnly
	in.ReceiptOnly = false
	data, _ := json.Marshal(in)
	payload := sha256.Sum256(data)
	err = s.within(ctx, cred, "run", func(ctx context.Context, u *unit) error {
		if e := dbtx.Lock(ctx, "payroll/group-request/"+s.Instance+"/"+u.subject+"/"+key); e != nil {
			return e
		}
		if e := s.lockGroup(ctx, q); e != nil {
			return e
		}
		rev, initial, e := s.rosterReceipt(ctx, u, key)
		if e != nil {
			return e
		}
		if lookup && rev == "" {
			return conflict("没有找到这次办理的回执，请重新清点")
		}
		// Check a different payload against this subject's own receipt before
		// resolving anything about the new scope. Replays still need the
		// current rights for every original assignment.
		if rev != "" && !bytes.Equal(initial, payload[:]) {
			return conflict("该请求号已用于其他名单操作")
		}
		month, e := s.periodMonth(ctx, u, q.Period)
		if e != nil {
			return e
		}
		versions, e := s.rosterVersions(ctx, u, q)
		if e != nil {
			return e
		}
		if rev != "" {
			for _, v := range versions {
				if v.Revision != rev {
					continue
				}
				orig, e := s.checkOriginal(ctx, u, q, month, v)
				if e != nil {
					return e
				}
				if !orig.run {
					return forbidden()
				}
				out = v.RunVersion
				out.Seal = ""
				out.ArchiveVersion = ""
				out.Archived = false
				out.Cancelled = in.Action == "cancel"
				return nil
			}
			return missing()
		}
		live, e := s.liveRoster(ctx, u, q, month)
		if e != nil {
			return e
		}
		head := headVersion(versions)
		if !live.run && (in.Action == "freeze" || len(live.raw.members) != 0 || head.Revision == "") {
			return forbidden()
		}
		if head.Revision != "" && !bytes.Equal(live.digest, head.digest) {
			orig, e := s.checkOriginal(ctx, u, q, month, head)
			if e != nil {
				return e
			}
			if !orig.run {
				return forbidden()
			}
		}
		if head.Seal != "" {
			return sealedGroup()
		}
		if head.Revision != in.Expected {
			return conflict("名单已更新，请重新核对")
		}
		if head.Revision != "" {
			if e = s.stopGroupTask(ctx, u, head.Revision); e != nil {
				return e
			}
		}
		if in.Action == "cancel" {
			cmd, e := u.tx.Exec(ctx, "UPDATE payroll.group_run SET cancelled=true WHERE instance_id=$1 AND id=$2 AND current_revision=$3 AND NOT cancelled", s.Instance, head.Run, head.Revision)
			if e != nil {
				return e
			}
			if cmd.RowsAffected() != 1 {
				return conflict("名单已更新，请重新核对")
			}
			out = head.RunVersion
			out.Cancelled = true
		} else {
			if !bytes.Equal(preview, previewToken(live.digest, versions)) {
				return conflict("应算人员或计薪归属已变化，请重新清点")
			}
			if bytes.Equal(head.digest, live.digest) {
				return conflict("已冻结该名单，无需重复办理")
			}
			out, e = s.freezeRoster(ctx, u, q, head, live.raw.members, live.digest)
			if e != nil {
				return e
			}
		}
		_, e = u.tx.Exec(ctx, `INSERT INTO payroll.group_roster_receipt(instance_id,subject_id,request_id,action,payload,revision)
 VALUES($1,$2,$3,$4,$5,$6)`, s.Instance, u.subject, key, in.Action, payload[:], out.Revision)
		return e
	})
	return committedResult(out, err)
}
