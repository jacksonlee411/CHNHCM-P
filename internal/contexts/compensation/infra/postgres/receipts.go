package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/compensation/domain"
	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type commandOwner struct{ table, project, insert, prefix, permission string }

var rateCommands = commandOwner{"compensation.grade_rate_receipt", "compensation.grade_rate_result", "compensation.insert_grade_rate_result", "compensation.receipt/", "graderate"}
var planCommands = commandOwner{"compensation.plan_receipt", "compensation.plan_result", "compensation.insert_plan_result", "compensation.plan.receipt/", "compplan"}

type storedReceipt struct {
	c.Receipt
	Failure *foundation.Fault `json:"failure,omitempty"`
	Status  int               `json:"httpStatus,omitempty"`
	Action  string            `json:"action"`
	Fields  []string          `json:"fields,omitempty"`
}

func (s *Store) receipt(ctx context.Context, u *unit, entity commandOwner, id string) (r storedReceipt, digest []byte, err error) {
	var raw []byte
	err = u.tx.QueryRow(ctx, "SELECT digest,"+entity.project+"(r) FROM "+entity.table+" r WHERE instance_id=$1 AND subject_id=$2 AND submission_id=$3", s.Instance, u.guard.Principal().ID, id).Scan(&digest, &raw)
	if err != nil {
		return
	}
	err = json.Unmarshal(raw, &r)
	if r.Failure != nil {
		r.Failure.Status = r.Status
	}
	return
}

// Complete the receipt before committing the change. Later edits must not
// substitute a different record or revision at the original business date.
func finishReceipt[T any](ctx context.Context, u *unit, instance string, owner commandOwner, action string, r *c.Receipt, target d.Record[T], records d.Timeline[T]) error {
	r.BusinessAt = target.Start
	r.OriginalSource = r.Version
	if action != "DELETE" && r.Outcome != "no_change" {
		return nil
	}
	var record, revision string
	if action == "DELETE" {
		r.Deleted = true
		i := records.At(target.Start)
		if i < 0 || !records[i].Active {
			return nil
		}
		record, revision = records[i].ID, records[i].Revision
	} else {
		record, revision = target.ID, target.Revision
	}
	query := "SELECT id::text FROM compensation.grade_rate_version WHERE instance_id=$1 AND rate_id=$2 AND record_id=$3 AND revision=$4 AND action<>'DELETE'"
	if owner == planCommands {
		query = "SELECT id::text FROM compensation.plan_version WHERE instance_id=$1 AND plan_id=$2 AND record_id=$3 AND revision=$4 AND action<>'DELETE'"
	}
	var source string
	if err := u.tx.QueryRow(ctx, query, instance, r.ObjectID, record, revision).Scan(&source); err != nil {
		// An inactive legacy boundary can carry a snapshot propagated from its
		// predecessor without a matching independently submitted change.
		if errors.Is(err, pgx.ErrNoRows) && !target.Active && r.Outcome == "no_change" {
			r.OriginalSource = ""
			return nil
		}
		return err
	}
	if r.Deleted {
		r.Applicable = &c.Reference{BusinessAt: target.Start, RecordID: record, Revision: revision, SourceVersion: source}
	} else {
		r.OriginalSource = source
	}
	return nil
}

func receiptResult(ctx context.Context, u *unit, entity commandOwner, r storedReceipt) (c.Receipt, error) {
	var grant access.Decision
	var err error
	if r.ObjectID == "" || r.Failure != nil {
		grant, err = u.requireObjectRead(ctx, entity)
	} else {
		fact := u.sourceFact(entity.permission, r.ObjectID, r.BusinessAt, r.Version, r.RecordID, r.Revision)
		if r.OriginalSource != "" {
			fact.SourceVersion = r.OriginalSource
		}
		if !fact.Valid(u.guard.Principal().InstanceID) {
			// Older receipts can omit the business date. Recover it from their own revision.
			table, owner := "plan", "plan_id"
			if entity == rateCommands {
				table, owner = "grade_rate", "rate_id"
			}
			err = u.tx.QueryRow(ctx, "SELECT start_date::text FROM compensation."+table+"_revision WHERE instance_id=$1 AND "+owner+"=$2 AND record_id=$3 AND revision=$4", u.guard.Principal().InstanceID, r.ObjectID, r.RecordID, r.Revision).Scan(&fact.BusinessAt)
			if err != nil {
				return c.Receipt{}, err
			}
		}
		grant, err = u.sourceRead(ctx, fact, false)
		if err == nil && !grant.Allowed {
			err = unavailable()
		}
		if err == nil && r.OriginalSource != "" {
			h, e := u.sourceRead(ctx, fact, true)
			if e != nil {
				return c.Receipt{}, e
			}
			r.OpenOriginal = h.Allowed
			if !h.Allowed {
				r.OriginalSource = ""
			}
			if r.Applicable != nil {
				a := r.Applicable
				h, e = u.sourceRead(ctx, u.sourceFact(entity.permission, r.ObjectID, a.BusinessAt, a.SourceVersion, a.RecordID, a.Revision), true)
				if e != nil {
					return c.Receipt{}, e
				}
				a.Open = h.Allowed
				if !a.Open {
					r.Applicable = nil
				} else if !has(h.ReadFields, "effectiveDate") {
					a.BusinessAt = ""
				}
			}
		}
	}
	if err != nil {
		return c.Receipt{}, err
	}
	if !has(grant.ReadFields, "effectiveDate") {
		r.BusinessAt, r.Applicable = "", nil
	}
	if r.Failure != nil {
		if _, err := u.objectWriteGrant(ctx, entity, r.Action, r.Fields); err != nil {
			return c.Receipt{}, err
		}
		return c.Receipt{}, r.Failure
	}
	return r.Receipt, nil
}
func (s *Store) lookupReceipt(ctx context.Context, cred foundation.Credentials, entity commandOwner, id string, resolve bool) (out c.Receipt, err error) {
	if !foundation.ValidID(id) {
		return out, unavailable()
	}
	err = s.within(ctx, cred, resolve, func(ctx context.Context, u *unit) error {
		if e := u.sourceEntry(ctx, entity.permission); e != nil {
			return e
		}
		if resolve {
			if e := u.lock(ctx, entity.prefix+s.Instance+"/"+u.guard.Principal().ID+"/"+id); e != nil {
				return e
			}
		}
		r, _, e := s.receipt(ctx, u, entity, id)
		if errors.Is(e, pgx.ErrNoRows) {
			if !resolve {
				return unavailable()
			}
			if _, e := u.requireObjectRead(ctx, entity); e != nil {
				return e
			}
			out = c.Receipt{SubmissionID: id, Outcome: "not_applied"}
			raw, e := json.Marshal(storedReceipt{Receipt: out})
			if e != nil {
				return e
			}
			_, e = u.tx.Exec(ctx, "SELECT "+entity.insert+"($1,$2,$3,NULL,$4)", s.Instance, u.guard.Principal().ID, id, raw)
			return e
		}
		if e != nil {
			return e
		}
		if resolve && r.Failure != nil {
			if _, e := u.objectWriteGrant(ctx, entity, r.Action, r.Fields); e != nil {
				return e
			}
			out = r.Receipt
			out.Message = r.Failure.Message
			return nil
		}
		out, e = receiptResult(ctx, u, entity, r)
		return e
	})
	return
}

func (s *Store) RateReceipt(ctx context.Context, cred foundation.Credentials, id string) (c.Receipt, error) {
	return s.lookupReceipt(ctx, cred, rateCommands, id, false)
}
func (s *Store) ResolveRate(ctx context.Context, cred foundation.Credentials, id string) (c.Receipt, error) {
	return s.lookupReceipt(ctx, cred, rateCommands, id, true)
}
func (s *Store) PlanReceipt(ctx context.Context, cred foundation.Credentials, id string) (c.Receipt, error) {
	return s.lookupReceipt(ctx, cred, planCommands, id, false)
}
func (s *Store) ResolvePlan(ctx context.Context, cred foundation.Credentials, id string) (c.Receipt, error) {
	return s.lookupReceipt(ctx, cred, planCommands, id, true)
}

func saveCommand[T any](ctx context.Context, s *Store, cred foundation.Credentials, entity commandOwner, id, submission, action string, input T, validate func(T) ([]string, error), apply func(context.Context, *unit, string, T, []string) (c.Receipt, error)) (out c.Receipt, err error) {
	if !foundation.ValidID(submission) || id != "" && !foundation.ValidID(id) || (id == "") != (action == "CREATE") {
		return out, d.Invalid("submissionId", "提交或目标身份无效")
	}
	payload, err := json.Marshal(struct {
		ID    string
		Input T
	}{id, input})
	if err != nil {
		return out, err
	}
	digest := sha256.Sum256(payload)
	var outcomeErr error
	err = s.within(ctx, cred, true, func(ctx context.Context, u *unit) error {
		if e := u.lock(ctx, entity.prefix+s.Instance+"/"+u.guard.Principal().ID+"/"+submission); e != nil {
			return e
		}
		saved, previous, e := s.receipt(ctx, u, entity, submission)
		if e == nil {
			if saved.Failure != nil {
				if _, e := u.objectWriteGrant(ctx, entity, saved.Action, saved.Fields); e != nil {
					return e
				}
				outcomeErr = saved.Failure
			} else {
				out, e = receiptResult(ctx, u, entity, saved)
				if e != nil {
					return e
				}
			}
			if saved.Outcome == "not_applied" {
				return foundation.Fail(409, "M09_SUBMISSION_CLOSED", "本次提交已确认未执行，请重新办理")
			}
			if !bytes.Equal(previous, digest[:]) {
				return foundation.Fail(409, "M09_SUBMISSION_CONFLICT", "此提交号已用于其他内容")
			}
			return nil
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		if _, e = u.requireObjectRead(ctx, entity); e != nil {
			return e
		}
		fields, e := validate(input)
		if e != nil {
			return e
		}
		if _, e = u.objectWriteGrant(ctx, entity, action, fields); e != nil {
			return e
		}
		child, e := u.tx.Begin(ctx)
		if e != nil {
			return e
		}
		work := *u
		work.tx = child
		out, e = apply(dbtx.With(ctx, child), &work, id, input, fields)
		out.SubmissionID = submission
		r := storedReceipt{Receipt: out, Action: action, Fields: fields}
		if e != nil {
			if rollbackErr := child.Rollback(ctx); rollbackErr != nil {
				return rollbackErr
			}
			f, ok := fault(e)
			if !ok || f.Status >= 500 || f.Status == 403 || f.Status == 404 {
				return e
			}
			r.Failure, r.Status, r.Outcome = f, f.Status, "rejected"
			outcomeErr = e
		} else if e = child.Commit(ctx); e != nil {
			return e
		}
		raw, e := json.Marshal(r)
		if e != nil {
			return e
		}
		_, e = u.tx.Exec(ctx, "SELECT "+entity.insert+"($1,$2,$3,$4,$5)", s.Instance, u.guard.Principal().ID, submission, digest[:], raw)
		if e == nil && outcomeErr == nil {
			out, e = receiptResult(ctx, u, entity, r)
		}
		return e
	})
	if err == nil {
		err = outcomeErr
	}
	return
}
