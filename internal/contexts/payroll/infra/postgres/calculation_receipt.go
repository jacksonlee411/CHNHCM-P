package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// GET and POST use the same business key under the configuration lock.
// Only a committed success resolves the caller's pending request.
func (s *Store) ruleReceipt(ctx context.Context, u *unit, key string) (out p.CalculationProgram, digest []byte, err error) {
	if err = dbtx.Lock(ctx, "payroll/calculation-receipt/"+s.Instance+"/"+u.subject+"/"+key); err != nil {
		return
	}
	var id, revision string
	err = u.tx.QueryRow(ctx, `SELECT program_id::text,revision::text,digest FROM payroll.calculation_program_receipt
WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3`, s.Instance, u.subject, key).Scan(&id, &revision, &digest)
	if err != nil {
		return
	}
	out, err = s.readRuleOriginal(ctx, u, id, revision)
	if hidden(err) {
		err = missing()
	}
	return
}

func (s *Store) CalculationRuleReceipt(ctx context.Context, cred f.Credentials, key string) (out p.CalculationRuleReceipt, err error) {
	if !f.ValidID(key) {
		return out, missing()
	}
	err = s.within(ctx, cred, "calculation-rules", func(ctx context.Context, u *unit) error {
		value, _, err := s.ruleReceipt(ctx, u, key)
		if errors.Is(err, pgx.ErrNoRows) {
			return missing()
		}
		if err != nil {
			return err
		}
		if err = s.filterRulePredecessor(ctx, u, &value); err != nil {
			return err
		}
		out = p.CalculationRuleReceipt{Request: key, Result: value}
		return nil
	})
	return
}

func ruleDigest(in p.CalculationProgramCommand, original *p.CalculationProgram) ([]byte, error) {
	var value any = in
	if original != nil {
		if in.Action == "" && in.SourceRevision == "" {
			// Preserve the historical field order and the original normalization.
			if in.From == "" && in.ID == "" && original.Predecessor == "" && original.From == f.DefaultEffectiveDate && !original.Deleted {
				in.From = f.DefaultEffectiveDate
			}
			value = struct {
				ID                       string `json:"id,omitempty"`
				Expected                 string `json:"expectedRevision,omitempty"`
				Delete                   bool   `json:"delete,omitempty"`
				p.CalculationProgramData `json:",inline"`
			}{in.ID, in.Expected, in.LegacyDelete != nil && *in.LegacyDelete, in.CalculationProgramData}
		} else if in.LegacyDelete != nil {
			return nil, conflict("该规则申请号已用于其他办理")
		}
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	return sum[:], nil
}

func (s *Store) SaveCalculationProgram(ctx context.Context, cred f.Credentials, key string, in p.CalculationProgramCommand) (out p.CalculationProgram, err error) {
	if !f.ValidID(key) {
		return out, invalid("请使用有效的规则申请号")
	}
	err = s.within(ctx, cred, "calculation-rules-write", func(ctx context.Context, u *unit) error {
		original, previous, err := s.ruleReceipt(ctx, u, key)
		if err == nil {
			digest, err := ruleDigest(in, &original)
			if err != nil {
				return err
			}
			if !bytes.Equal(previous, digest) {
				return conflict("该规则申请号已用于其他办理")
			}
			out = original
			return s.filterRulePredecessor(ctx, u, &out)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		out, err = s.prepareCalculationProgram(ctx, u, in)
		if err != nil {
			return err
		}
		digest, err := ruleDigest(in, nil)
		if err != nil {
			return err
		}
		if err = s.storeCalculationProgram(ctx, u, &out); err != nil {
			return err
		}
		out.Until, err = s.calculationRuleEnd(ctx, u, out)
		if err != nil {
			return err
		}
		_, err = u.tx.Exec(ctx, `INSERT INTO payroll.calculation_program_receipt
(instance_id,subject_id,request_id,digest,program_id,revision) VALUES ($1,$2,$3,$4,$5,$6)`, s.Instance, u.subject, key, digest, out.ID, out.Revision)
		if err != nil {
			return err
		}
		return s.filterRulePredecessor(ctx, u, &out)
	})
	return
}
