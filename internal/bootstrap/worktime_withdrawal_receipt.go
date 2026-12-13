package bootstrap

import (
	"context"
	"encoding/hex"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	work "chnhcm.local/chnhcm/internal/contexts/worktime/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

type withdrawalReceipt struct {
	SubmissionID  string `json:"submissionId"`
	Outcome       string `json:"outcome"`
	Revision      string `json:"revision,omitempty"`
	RetryRevision string `json:"retryRevision,omitempty"`
}

func (api *API) lookupWithdrawal(ctx context.Context, u assignmentSession, kind, key string, values []string) (withdrawalReceipt, error) {
	out := withdrawalReceipt{SubmissionID: key, Outcome: "pending"}
	var binding string
	if len(values) > 0 {
		binding = values[0]
		raw, err := hex.DecodeString(binding)
		if err != nil || len(values) != 1 || len(raw) != 32 || hex.EncodeToString(raw) != binding {
			return out, f.Fail(422, "TIME_INPUT", "请核对撤回目标")
		}
	}
	s := api.Runtime.settlement
	target := u.originTarget(api.Runtime.Instance, kind)
	entry, err := a.PayrollOriginEntry(ctx, u.guard, worktimeReadAction(kind), target)
	if err != nil {
		return out, err
	}
	denied := f.Fail(403, "TIME_ORIGINAL", "当前权限不能查看此项原件")
	if !entry.Allowed {
		return out, denied
	}
	// Resolve M04 before taking the worktime slot. Only a retry needs service.
	periods, err := s.activeAssignmentMonth(ctx, u)
	if err != nil {
		return out, err
	}
	result, err := s.times.LookupWithdrawal(ctx, u.assignment, u.month, kind, u.subject, key, binding)
	if err != nil || result.Record.Revision == "" {
		return out, err
	}
	record := result.Record
	read, err := worktimeOriginalDecision(ctx, u.guard, target, record)
	if err != nil {
		return out, err
	}
	if !read.Allowed {
		return out, denied
	}
	switch {
	case record.Status == work.SourceWithdrawn:
		out.Outcome, out.Revision = "accepted", record.Revision
	case result.Superseded:
		out.Outcome = "not_applied"
	case len(periods) > 0:
		act, err := worktimeRevisionDecision(ctx, u.guard, target, record, worktimeWithdrawalAction(kind))
		if err != nil {
			return out, err
		}
		if act.Allowed {
			out.RetryRevision = record.Revision
		}
	}
	return out, nil
}
