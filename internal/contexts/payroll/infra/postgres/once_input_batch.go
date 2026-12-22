package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"slices"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

const onceInputBatchResults = `FROM payroll.once_input_batch_item i
LEFT JOIN payroll.once_input_batch_outcome o USING (instance_id,subject_id,batch_id,request_id)
LEFT JOIN payroll.once_input_receipt r ON o.request_id IS NULL AND r.instance_id=i.instance_id AND r.subject_id=i.subject_id
    AND r.operation='submit' AND r.request_id=i.request_id AND r.digest=i.digest
WHERE i.instance_id=$1 AND i.subject_id=$2 AND i.batch_id=$3`

func (s *Store) SubmitOnceInputBatch(ctx context.Context, cred f.Credentials, key string, in p.OnceInputBatch) (p.OnceInputBatchReceipt, error) {
	if !f.ValidID(key) || len(in.Entries) == 0 {
		return p.OnceInputBatchReceipt{}, invalid("请选择待录入原单并提供有效申请号")
	}
	entries := slices.Clone(in.Entries)
	seen := make(map[string]bool, len(entries))
	for i, entry := range entries {
		if !f.ValidID(entry.RequestID) || seen[entry.RequestID] {
			return p.OnceInputBatchReceipt{}, invalid("批录的每个条目须有独立有效的申请号")
		}
		seen[entry.RequestID] = true
		entries[i].OnceInputData = canonicalOnceInput(entry.OnceInputData)
	}
	encoded, err := json.Marshal(entries)
	if err != nil {
		return p.OnceInputBatchReceipt{}, err
	}
	digest := sha256.Sum256(encoded)
	err = s.within(ctx, cred, "once-input", func(ctx context.Context, u *unit) error {
		allowed, err := s.inputEntry(ctx, u, "submit")
		if err != nil {
			return err
		}
		if !allowed {
			return forbidden()
		}
		return s.storeOnceInputBatch(ctx, u, key, digest[:], entries)
	})
	if err != nil {
		return p.OnceInputBatchReceipt{}, err
	}
	for _, entry := range entries {
		if err = s.processOnceBatchItem(ctx, cred, key, entry); err != nil {
			return p.OnceInputBatchReceipt{}, err
		}
	}
	return s.OnceInputBatchReceipt(ctx, cred, key)
}

func (s *Store) storeOnceInputBatch(ctx context.Context, u *unit, key string, digest []byte, entries []p.OnceInputBatchEntry) error {
	if err := dbtx.Lock(ctx, "payroll/once-batch/"+s.Instance+"/"+u.subject+"/"+key); err != nil {
		return err
	}
	var previous []byte
	err := u.tx.QueryRow(ctx, `SELECT digest FROM payroll.once_input_batch WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3`, s.Instance, u.subject, key).Scan(&previous)
	if err == nil {
		if !bytes.Equal(previous, digest) {
			return conflict("同一批录申请号的清单已变化")
		}
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if _, err = u.tx.Exec(ctx, `INSERT INTO payroll.once_input_batch (instance_id,subject_id,request_id,digest) VALUES ($1,$2,$3,$4)`, s.Instance, u.subject, key, digest); err != nil {
		return err
	}
	var batch pgx.Batch
	for i, entry := range entries {
		itemDigest, err := submitOnceInputCommand(entry.OnceInputSubmission).digest()
		if err != nil {
			return err
		}
		batch.Queue(`INSERT INTO payroll.once_input_batch_item (instance_id,subject_id,batch_id,position,request_id,digest) VALUES ($1,$2,$3,$4,$5,$6)`,
			s.Instance, u.subject, key, i+1, entry.RequestID, itemDigest[:])
	}
	if err := u.tx.SendBatch(ctx, &batch).Close(); err != nil {
		return err
	}
	return s.checkPriorBatchSubmissions(ctx, u, key)
}

func (s *Store) batchInputAuthorization(u *unit) onceInputAuthorization {
	return func(ctx context.Context, operation string, old *onceInputRecord, record onceInputRecord, fields []string) (p.OnceInput, error) {
		return s.authorizeInput(ctx, u, operation, old, record, fields)
	}
}

// Only a new manifest submits previously completed requests again. Decide all
// such rows before publishing the manifest, even if dispatch stops at row one.
// Requests still pending at this snapshot can complete separately during recovery.
func (s *Store) checkPriorBatchSubmissions(ctx context.Context, u *unit, key string) error {
	rows, err := u.tx.Query(ctx, `SELECT i.request_id::text,r.input_id::text,r.revision::text `+onceInputBatchResults+` AND r.request_id IS NOT NULL ORDER BY i.position`, s.Instance, u.subject, key)
	if err != nil {
		return err
	}
	type prior struct{ request, id, revision string }
	matches, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (v prior, err error) {
		err = row.Scan(&v.request, &v.id, &v.revision)
		return
	})
	if err != nil {
		return err
	}
	for _, m := range matches {
		original, err := s.onceInputRecord(ctx, u, m.id, m.revision)
		if err != nil {
			return err
		}
		if _, err = s.authorizeOnceInputOriginal(ctx, u, "submit", original, s.batchInputAuthorization(u)); err != nil {
			if err := s.recordBatchOutcome(ctx, u, key, m.request, p.OnceInput{}, err); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Store) processOnceBatchItem(ctx context.Context, cred f.Credentials, batch string, entry p.OnceInputBatchEntry) error {
	return s.within(ctx, cred, "once-input", func(ctx context.Context, u *unit) error {
		allowed, err := s.inputEntry(ctx, u, "submit")
		if err != nil {
			return err
		}
		if !allowed {
			return forbidden()
		}
		if err = dbtx.Lock(ctx, "payroll/once-batch-item/"+s.Instance+"/"+u.subject+"/"+batch+"/"+entry.RequestID); err != nil {
			return err
		}
		if err = s.lockOnceInputReceipt(ctx, u, "submit", entry.RequestID); err != nil {
			return err
		}
		var finished bool
		err = u.tx.QueryRow(ctx, `SELECT o.request_id IS NOT NULL OR r.request_id IS NOT NULL `+onceInputBatchResults+` AND i.request_id=$4`,
			s.Instance, u.subject, batch, entry.RequestID).Scan(&finished)
		if err != nil || finished {
			return err
		}
		var result p.OnceInput
		err = pgx.BeginFunc(ctx, u.tx, func(tx pgx.Tx) error {
			rowUnit := *u
			rowUnit.tx = tx
			ctx := dbtx.With(ctx, tx)
			var err error
			result, err = s.saveOnceInputCommand(ctx, &rowUnit, entry.RequestID, submitOnceInputCommand(entry.OnceInputSubmission), s.batchInputAuthorization(&rowUnit))
			return err
		})
		return s.recordBatchOutcome(ctx, u, batch, entry.RequestID, result, err)
	})
}

func (s *Store) recordBatchOutcome(ctx context.Context, u *unit, batch, request string, result p.OnceInput, err error) error {
	code := ""
	if err != nil {
		var fault *f.Fault
		if !errors.As(err, &fault) || fault.Status < 400 || fault.Status >= 500 {
			return err
		}
		code = fault.Code
		result = p.OnceInput{}
	}
	_, err = u.tx.Exec(ctx, `INSERT INTO payroll.once_input_batch_outcome
(instance_id,subject_id,batch_id,request_id,fault_code,input_id,revision)
VALUES ($1,$2,$3,$4,nullif($5,''),nullif($6,'')::uuid,nullif($7,'')::uuid)`,
		s.Instance, u.subject, batch, request, code, result.ID, result.Revision)
	return err
}

func (s *Store) OnceInputBatchReceipt(ctx context.Context, cred f.Credentials, key string) (out p.OnceInputBatchReceipt, err error) {
	if !f.ValidID(key) {
		return out, missing()
	}
	err = s.withinReceipt(ctx, cred, "once-input", func(ctx context.Context, u *unit) error {
		allowed, err := s.inputEntry(ctx, u, "read")
		if err != nil {
			return err
		}
		if !allowed {
			return forbidden()
		}
		rows, err := u.tx.Query(ctx, `SELECT i.request_id::text,coalesce(o.fault_code,''),
coalesce(o.input_id::text,r.input_id::text,''),coalesce(o.revision::text,r.revision::text,'') `+onceInputBatchResults+` ORDER BY i.position`, s.Instance, u.subject, key)
		if err != nil {
			return err
		}
		type result struct{ request, code, id, revision string }
		items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (r result, err error) {
			err = row.Scan(&r.request, &r.code, &r.id, &r.revision)
			return
		})
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return missing()
		}
		out.RequestID = key
		out.Items = make([]p.OnceInputBatchItem, 0, len(items))
		for _, item := range items {
			answer := p.OnceInputBatchItem{RequestID: item.request, State: "UNKNOWN"}
			if item.code != "" {
				answer.State, answer.Code = "FAILED", item.code
			}
			if item.id != "" {
				record, err := s.onceInputRecord(ctx, u, item.id, item.revision)
				if err != nil {
					return err
				}
				value, err := s.authorizeInput(ctx, u, "read", nil, record, nil)
				if hidden(err) {
					continue
				}
				if err != nil {
					return err
				}
				answer.State, answer.Input = "ACCEPTED", &value
			}
			out.Items = append(out.Items, answer)
		}
		return nil
	})
	return committedResult(out, err)
}
