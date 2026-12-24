package geoarea

import (
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/contexts/organization/application/recordhistory"
	"chnhcm.local/chnhcm/internal/contexts/organization/application/submission"
	d "chnhcm.local/chnhcm/internal/contexts/organization/domain/geoarea"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"context"
	"errors"
	"time"
)

func ptr(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}
func (s Service) Maintain(ctx context.Context, c access.Credentials, cmd org.GeoAreaCommand) (org.GeoAreaResult, error) {
	if cmd.Action == "CREATE" {
		return org.GeoAreaResult{}, fault("M02_FORBIDDEN_INPUT", "action", "固定资料只能通过初始化入口接入")
	}
	work, e := prepareMaintenance(ctx, cmd)
	if e != nil {
		return org.GeoAreaResult{}, e
	}
	return s.runMaintenance(ctx, c, work)
}

type maintenance func(Unit, *submission.Reply[org.GeoAreaResult]) error

func (s Service) runMaintenance(ctx context.Context, c access.Credentials, work maintenance) (org.GeoAreaResult, error) {
	reply, e := submission.Run(ctx, func(ctx context.Context, fn func(Unit) error) error { return s.Store.WithinGeoAreaWrite(ctx, c, fn) }, work)
	if e != nil {
		return org.GeoAreaResult{}, e
	}
	return reply.Result, reply.Rejection
}

// Prepare a single object's work. Its result remains provisional until
// runMaintenance confirms the enclosing transaction.
func prepareMaintenance(ctx context.Context, cmd org.GeoAreaCommand) (maintenance, error) {
	terminal, fields, e := metadata(cmd)
	if e != nil {
		return nil, e
	}
	return func(u Unit, reply *submission.Reply[org.GeoAreaResult]) error {
		// Fixed-package creation requires all structure fields, even on
		// recovery. Lock and inspect the original in this same transaction.
		if cmd.Action == "CREATE" {
			if err := requireCatalog(ctx, u); err != nil {
				return err
			}
		}
		p := u.Access().Principal()
		terminal.Digest = submission.BindDigest(p.InstanceID, p.ID, terminal.Digest)
		saved, e := submission.Lookup[org.GeoAreaResult, Terminal](ctx, u, terminal.ID)
		if e != nil {
			return e
		}
		if saved != nil {
			if cmd.Action == "CREATE" {
				if saved.DecodeError != nil {
					return saved.DecodeError
				}
				if saved.Result.Outcome == "not_applied" {
					reply.Result = saved.Result
					u.Confirm()
					return nil
				}
			}
			*reply = submission.Replay(ctx, u, saved, terminal.Digest, submission.ReplayPolicy[org.GeoAreaResult]{Outcome: func(r org.GeoAreaResult) string { return r.Outcome }, Read: func(ctx context.Context, v *Saved) error { return readSaved(ctx, u, v) }, MarkReplayed: func(r *org.GeoAreaResult) { r.Replayed = true }})
			return nil
		}
		deny := func(e error) error {
			var f *foundation.Fault
			if !errors.As(e, &f) || f.Status >= 500 {
				return e
			}
			reply.Rejection = e
			u.Confirm()
			return nil
		}
		readFields, e := readable(ctx, u, true)
		if e != nil {
			return deny(e)
		}
		if cmd.Action != "CREATE" {
			if _, e = require(ctx, u, action(cmd), fields); e != nil {
				return deny(e)
			}
			if e = published(ctx, u, terminal.ObjectID); e != nil {
				return deny(e)
			}
		}
		var adoption d.Adoption
		if cmd.Action == "CREATE" {
			adoption, e = adopt(ctx, u, origin(cmd.Import.Origin).Structure, cmd.Import.EffectiveDate, true)
			if e != nil {
				return deny(e)
			}
		}
		if e = u.Lock(ctx, terminal.ObjectID); e != nil {
			return e
		}
		before, e := u.Load(ctx, terminal.ObjectID, "")
		if e != nil {
			return e
		}
		if cmd.Action != "CREATE" && before.Timeline.ID == "" {
			return deny(missing())
		}
		reject := func(e error) error {
			var f *foundation.Fault
			if !errors.As(e, &f) || f.Status >= 500 {
				return e
			}
			terminal.Outcome = "rejected"
			terminal.ErrorCode = f.Code
			terminal.Result = org.GeoAreaResult{SubmissionID: terminal.ID, Outcome: "rejected", ErrorCode: ptr(f.Code)}
			if e = u.StoreTerminal(ctx, terminal); e != nil {
				return e
			}
			reply.Result = terminal.Result
			reply.Rejection = f
			u.Confirm()
			return nil
		}
		if cmd.Action == "CREATE" {
			if before.Timeline.ID != "" {
				return reject(fault("M02_CODE_CONFLICT", "code", "来源对象已存在，请使用原来源映射查回"))
			}
			before.Timeline = d.Timeline{ID: terminal.ObjectID, First: foundation.NewID(), Origin: origin(cmd.Import.Origin)}
		} else if before.Timeline.Source != expected(cmd) {
			return reject(fault("M02_SOURCE_CONFLICT", "", "来源已变化，请重新核对资料"))
		}
		candidate, e := candidate(ctx, before.Timeline, cmd, adoption)
		if e != nil {
			return reject(e)
		}
		if candidate.NoChange {
			selected := cmd.RecordID
			if selected == "" {
				selected = cmd.Add.AnchorRecordID
			}
			terminal.Outcome = "no_change"
			terminal.Result = org.GeoAreaResult{SubmissionID: terminal.ID, Outcome: "no_change", GeoAreaID: ptr(terminal.ObjectID), SourceVersion: ptr(before.Timeline.Source), SelectedRecordID: ptr(selected), Action: cmd.Action}
			if e = u.StoreTerminal(ctx, terminal); e != nil {
				return e
			}
			reply.Result = terminal.Result
			u.Confirm()
			return nil
		}
		now, e := u.Now(ctx)
		if e != nil {
			return e
		}
		operator, e := u.Access().OperatorSnapshot(ctx)
		if e != nil {
			return e
		}
		write := assemble(before, candidate, cmd, terminal, now, operator)
		e = u.Business(ctx, func() error { r, e := u.Persist(ctx, write); reply.Result = r; return e })
		if e != nil {
			return reject(e)
		}
		trimResult(&reply.Result, readFields)
		u.Confirm()
		return nil
	}, nil
}
func assemble(before State, candidate d.Candidate, cmd org.GeoAreaCommand, terminal Terminal, now time.Time, operator access.OperatorSnapshot) Write {
	t := before.Timeline
	t.Source = foundation.NewID()
	t.SourceNo++
	recordedAt := now.UTC().Truncate(time.Microsecond)
	summary := org.OperationSummary{OperationSourceVersion: t.Source, RecordedAt: recordedAt.Format(time.RFC3339Nano), Operator: org.OperatorSnapshot(operator)}
	history := recordhistory.Assemble[Revision](d.Kernel, before.Timeline.Records, candidate, cmd.RecordID, before.Summaries, summary)
	t.Records = history.Records
	op := Operation{ID: t.Source, Previous: before.Timeline.Source, Subject: operator.SubjectID, Submission: terminal.ID, Action: cmd.Action, EventID: foundation.NewID(), Number: t.SourceNo, RecordedAt: recordedAt, Operator: summary.Operator, Revisions: history.Revisions}
	terminal.Outcome = "accepted"
	terminal.Result = org.GeoAreaResult{
		SubmissionID: terminal.ID, Outcome: terminal.Outcome, GeoAreaID: ptr(t.ID), SourceVersion: ptr(t.Source),
		SelectedRecordID: ptr(history.Selected), TargetRecordID: ptr(history.Target.ID), TargetRevision: ptr(history.Target.Revision),
		EffectiveDate: ptr(history.Target.Date), Action: cmd.Action, RecordedAt: ptr(summary.RecordedAt),
	}
	op.Terminal = terminal
	return Write{Before: before.Timeline, After: State{Timeline: t, Summaries: history.Summaries}, Operation: op, authorized: true}
}
func (s Service) Resolve(ctx context.Context, c access.Credentials, id string) (org.GeoAreaResult, error) {
	if !foundation.ValidID(id) {
		return org.GeoAreaResult{}, fault("M02_INVALID_INPUT", "", "提交标识无效")
	}
	reply, e := submission.Run(ctx, func(ctx context.Context, fn func(Unit) error) error { return s.Store.WithinGeoAreaWrite(ctx, c, fn) }, func(u Unit, reply *submission.Reply[org.GeoAreaResult]) error {
		var e error
		*reply, e = submission.Resolve[org.GeoAreaResult, Terminal](ctx, u, id, submission.ResolvePolicy[org.GeoAreaResult, Terminal]{PrepareRead: func(context.Context) error { return nil }, Read: func(ctx context.Context, v *Saved) error { return readSaved(ctx, u, v) }, Close: func(ctx context.Context) (submission.Closure[org.GeoAreaResult, Terminal], error) {
			var closed submission.Closure[org.GeoAreaResult, Terminal]
			if _, e := require(ctx, u, "read", nil); e != nil {
				closed.Reply.Rejection = e
				return closed, nil
			}
			result := org.GeoAreaResult{SubmissionID: id, Outcome: "not_applied", ErrorCode: ptr("M02_REQUEST_CLOSED")}
			closed.Terminal = Terminal{ID: id, Outcome: "not_applied", Result: result}
			closed.Reply.Result = result
			return closed, nil
		}})
		return e
	})
	if e != nil {
		return org.GeoAreaResult{}, e
	}
	return reply.Result, reply.Rejection
}
