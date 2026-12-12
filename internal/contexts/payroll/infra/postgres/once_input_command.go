package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

type onceInputCommand struct {
	Operation, ID, EntryKey, Expected string
	Data                              p.OnceInputData
}

func submitOnceInputCommand(in p.OnceInputSubmission) onceInputCommand {
	return onceInputCommand{Operation: "submit", EntryKey: in.EntryKey, Data: in.OnceInputData}
}

func (in onceInputCommand) digest() ([sha256.Size]byte, error) {
	encoded, err := json.Marshal(in)
	return sha256.Sum256(encoded), err
}

type onceInputAuthorization func(context.Context, string, *onceInputRecord, onceInputRecord, []string) (p.OnceInput, error)

func canonicalOnceInput(in p.OnceInputData) p.OnceInputData {
	if in.Value == nil {
		return in
	}
	value := *in.Value
	for _, part := range []*string{&value.Amount, &value.Rate, &value.Units} {
		if strings.Contains(*part, ".") {
			if _, err := d.ParseCalculationDecimal(*part); err == nil {
				*part = strings.TrimRight(strings.TrimRight(*part, "0"), ".")
			}
		}
	}
	if value == (p.OnceInputValue{}) {
		in.Value = nil
	} else {
		in.Value = &value
	}
	return in
}

func changedOnceInputFields(prior *onceInputRecord, value onceInputRecord) []string {
	previous := p.OnceInputData{}
	if prior != nil {
		previous = canonicalOnceInput(prior.OnceInputData)
	}
	current := canonicalOnceInput(value.OnceInputData)
	var changed []string
	// A specified exclusive end is part of the accepted target even
	// when clipping to the payroll period leaves the same effective span.
	if prior != nil && (previous.OverrideTarget != current.OverrideTarget || previous.StopUntil != current.StopUntil || !prior.sameLocation(value)) {
		changed = append(changed, "inputTarget")
	}
	if previous.Directive != current.Directive {
		changed = append(changed, "inputOperation")
	}
	var oldValue, newValue p.OnceInputValue
	if previous.Value != nil {
		oldValue = *previous.Value
	}
	if current.Value != nil {
		newValue = *current.Value
	}
	if oldValue.Amount != newValue.Amount {
		changed = append(changed, "inputAmount")
	}
	if oldValue.Rate != newValue.Rate {
		changed = append(changed, "inputRate")
	}
	if oldValue.Units != newValue.Units {
		changed = append(changed, "quantity")
	}
	if oldValue.Unit != newValue.Unit {
		changed = append(changed, "inputUnit")
	}
	return changed
}

func (s *Store) saveOnceInputCommand(ctx context.Context, u *unit, request string, in onceInputCommand, authorize onceInputAuthorization) (p.OnceInput, error) {
	var empty p.OnceInput
	if !f.ValidID(request) || in.Operation == "submit" && !f.ValidID(in.EntryKey) || in.Operation != "submit" && (!f.ValidID(in.ID) || !f.ValidID(in.Expected)) {
		return empty, invalid("请提供有效申请号、原单和前版")
	}
	switch in.Operation {
	case "submit", "correct", "withdraw":
	default:
		return empty, invalid("一次计薪输入的办理动作无效")
	}
	in.Data = canonicalOnceInput(in.Data)
	digest, err := in.digest()
	if err != nil {
		return empty, err
	}
	if err = s.lockOnceInputReceipt(ctx, u, in.Operation, request); err != nil {
		return empty, err
	}
	if found, saved, err := s.replayOnceInputCommand(ctx, u, request, in.Operation, digest[:], authorize); found || err != nil {
		return saved, err
	}
	if in.Operation == "submit" {
		return s.submitOnceInputRecord(ctx, u, request, in, digest[:], authorize)
	}
	return s.reviseOnceInputRecord(ctx, u, request, in, digest[:], authorize)
}

func (s *Store) lockOnceInputReceipt(ctx context.Context, u *unit, operation, request string) error {
	return dbtx.Lock(ctx, "payroll/once-receipt/"+s.Instance+"/"+u.subject+"/"+operation+"/"+request)
}

func (s *Store) replayOnceInputCommand(ctx context.Context, u *unit, request, operation string, digest []byte, authorize onceInputAuthorization) (bool, p.OnceInput, error) {
	var id, revision string
	var previous []byte
	err := u.tx.QueryRow(ctx, `SELECT input_id::text,revision::text,digest FROM payroll.once_input_receipt
WHERE instance_id=$1 AND subject_id=$2 AND operation=$3 AND request_id=$4`, s.Instance, u.subject, operation, request).Scan(&id, &revision, &previous)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, p.OnceInput{}, nil
	}
	if err != nil {
		return false, p.OnceInput{}, err
	}
	record, err := s.onceInputRecord(ctx, u, id, revision)
	if err != nil {
		return true, p.OnceInput{}, err
	}
	result, err := s.authorizeOnceInputOriginal(ctx, u, operation, record, authorize)
	if err != nil {
		return true, p.OnceInput{}, err
	}
	if !bytes.Equal(previous, digest) {
		return true, p.OnceInput{}, conflict("同一申请号已用于不同的计薪输入内容")
	}
	return true, result, nil
}

func (s *Store) authorizeOnceInputOriginal(ctx context.Context, u *unit, operation string, record onceInputRecord, authorize onceInputAuthorization) (p.OnceInput, error) {
	var prior *onceInputRecord
	if record.Predecessor != "" {
		original, err := s.onceInputRecord(ctx, u, record.ID, record.Predecessor)
		if err != nil {
			return p.OnceInput{}, err
		}
		prior = &original
		record.priorEffect, err = s.recordedInputEffect(ctx, u, original, record)
		if err != nil {
			return p.OnceInput{}, err
		}
	}
	if _, err := authorize(ctx, operation, prior, record, changedOnceInputFields(prior, record)); err != nil {
		return p.OnceInput{}, err
	}
	return authorize(ctx, "read", nil, record, nil)
}

func (s *Store) submitOnceInputRecord(ctx context.Context, u *unit, request string, in onceInputCommand, digest []byte, authorize onceInputAuthorization) (p.OnceInput, error) {
	var empty p.OnceInput
	if err := dbtx.Lock(ctx, "payroll/once-entry/"+s.Instance+"/"+in.EntryKey); err != nil {
		return empty, err
	}
	var id, revision string
	var submitted []byte
	err := u.tx.QueryRow(ctx, `SELECT h.id::text,r.revision::text,h.submitted_digest FROM payroll.once_input h
JOIN payroll.once_input_revision r ON (h.instance_id,h.id)=(r.instance_id,r.input_id) AND r.predecessor IS NULL
WHERE h.instance_id=$1 AND h.entry_key=$2`, s.Instance, in.EntryKey).Scan(&id, &revision, &submitted)
	if err == nil {
		original, err := s.onceInputRecord(ctx, u, id, revision)
		if err != nil {
			return empty, err
		}
		visible, err := s.authorizeOnceInputOriginal(ctx, u, "submit", original, authorize)
		if err != nil {
			return empty, err
		}
		if !bytes.Equal(submitted, digest) {
			return empty, conflict("此手工原单已提交，更正请从原版办理")
		}
		return visible, s.storeOnceInputReceipt(ctx, u, request, "submit", digest, original)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return empty, err
	}
	if err = s.lockPayAssignments(ctx, in.Data.Target.Assignment); err != nil {
		return empty, err
	}
	record, err := s.resolveOnceInput(ctx, u, in.Data, false, nil)
	if err != nil {
		return empty, err
	}
	// This point is shared by single and batch submissions, after recovery
	// of any accepted entry and before checking for conflicting overrides.
	if record.Directive == string(d.OverrideInput) {
		fields, err := s.inputTargetRead(ctx, u, record)
		if err != nil {
			return empty, err
		}
		if len(fields) == 0 {
			return empty, forbidden()
		}
	}
	record.ID, record.Revision = f.NewID(), f.NewID()
	if _, err = authorize(ctx, "submit", nil, record, changedOnceInputFields(nil, record)); err != nil {
		return empty, err
	}
	if err = s.onceInputOverrideConflict(ctx, u, record); err != nil {
		return empty, err
	}
	if _, err = u.tx.Exec(ctx, `INSERT INTO payroll.once_input (instance_id,id,entry_key,submitted_digest) VALUES ($1,$2,$3,$4)`,
		s.Instance, record.ID, in.EntryKey, digest); err != nil {
		return empty, err
	}
	return s.persistOnceInputCommand(ctx, u, request, "submit", digest, nil, record, authorize)
}

func (s *Store) reviseOnceInputRecord(ctx context.Context, u *unit, request string, in onceInputCommand, digest []byte, authorize onceInputAuthorization) (p.OnceInput, error) {
	var empty p.OnceInput
	if err := dbtx.Lock(ctx, "payroll/once-input/"+s.Instance+"/"+in.ID); err != nil {
		return empty, err
	}
	prior, err := s.onceInputRecord(ctx, u, in.ID, "")
	if err != nil {
		return empty, err
	}
	visible, err := authorize(ctx, "read", nil, prior, nil)
	if err != nil {
		if hidden(err) {
			err = forbidden()
		}
		return empty, err
	}
	if prior.Revision != in.Expected || prior.Withdrawn {
		return empty, conflict("一次计薪输入的当前版已变化，请重新读取")
	}
	if err = s.lockPayAssignments(ctx, prior.Target.Assignment, in.Data.Target.Assignment); err != nil {
		return empty, err
	}
	src := inputCorrectionSource{original: prior, visible: visible}
	var candidates []string
	if in.Operation == "correct" {
		candidates = []string{in.Data.Target.Assignment}
	}
	if err = s.prepareInputChange(ctx, u, &src, candidates); err != nil {
		if hidden(err) {
			return empty, forbidden()
		}
		return empty, err
	}
	record := prior
	if in.Operation == "withdraw" {
		record.Withdrawn = true
	} else {
		record, err = s.resolveOnceInput(ctx, u, in.Data, false, &src)
		if err != nil {
			return empty, err
		}
	}
	record.priorEffect = src.effect
	record.ID, record.Revision, record.Predecessor = in.ID, f.NewID(), prior.Revision
	changed := changedOnceInputFields(&prior, record)
	if in.Operation == "correct" && len(changed) == 0 {
		return empty, conflict("工资输入没有可更正的变化")
	}
	if _, err = authorize(ctx, in.Operation, &prior, record, changed); err != nil {
		return empty, err
	}
	if err = s.onceInputOverrideConflict(ctx, u, record); err != nil {
		return empty, err
	}
	return s.persistOnceInputCommand(ctx, u, request, in.Operation, digest, &prior, record, authorize)
}

func (s *Store) lockPayAssignments(ctx context.Context, assignments ...string) error {
	slices.Sort(assignments)
	for _, id := range slices.Compact(assignments) {
		if id != "" {
			if err := dbtx.Lock(ctx, "base-pay/term/"+s.Instance+"/"+id); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Store) persistOnceInputCommand(ctx context.Context, u *unit, request, operation string, digest []byte, prior *onceInputRecord, record onceInputRecord, authorize onceInputAuthorization) (p.OnceInput, error) {
	if err := s.appendOnceInput(ctx, u, &record); err != nil {
		return p.OnceInput{}, err
	}
	if err := s.storeOnceInputReceipt(ctx, u, request, operation, digest, record); err != nil {
		return p.OnceInput{}, err
	}
	return authorize(ctx, operation, prior, record, changedOnceInputFields(prior, record))
}

func (s *Store) storeOnceInputReceipt(ctx context.Context, u *unit, request, operation string, digest []byte, record onceInputRecord) error {
	_, err := u.tx.Exec(ctx, `INSERT INTO payroll.once_input_receipt (instance_id,subject_id,operation,request_id,digest,input_id,revision)
VALUES ($1,$2,$3,$4,$5,$6,$7)`, s.Instance, u.subject, operation, request, digest, record.ID, record.Revision)
	return err
}
