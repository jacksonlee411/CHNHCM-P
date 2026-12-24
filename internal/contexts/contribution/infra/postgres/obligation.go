package postgres

import (
	"bytes"
	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"strings"
)

const originalColumns = `b.revision::text, coalesce(b.previous_revision::text,''), b.person_id::text, b.assignment_id::text,
    to_char(b.month,'YYYY-MM'), b.authority_id::text,
    ARRAY(SELECT ref::text FROM contribution.obligation_authority_use u CROSS JOIN LATERAL
        unnest(ARRAY[u.purpose_version,u.declaration_revision]) WITH ORDINALITY refs(ref,n)
        WHERE (u.instance_id,u.revision)=(b.instance_id,b.revision) ORDER BY u.position,n),
    b.region, b.evidence, b.basis_kind, b.amount_cents, b.employer_cents, b.operator_name, to_jsonb(b.recorded_at)#>>'{}'`

func scanOriginal(row pgx.Row, v *p.Obligation, extra ...any) error {
	fields := []any{&v.Revision, &v.Previous, &v.Person, &v.Assignment, &v.Month, &v.Authority, &v.AuthorityRevisions,
		&v.Region, &v.Evidence, &v.BasisKind, &v.AmountCents, &v.EmployerCents, &v.Operator, &v.RecordedAt}
	return row.Scan(append(fields, extra...)...)
}

func (s *Store) Current(ctx context.Context, person, month string) (*p.Obligation, error) {
	v, _, err := s.currentWithUses(ctx, person, month, nil)
	return v, err
}

func (s *Store) currentWithUses(ctx context.Context, person, month string, priorOK *bool) (*p.Obligation, int, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, 0, e
	}
	if e = dbtx.Lock(ctx, "contribution/"+s.Instance+"/"+person+"/"+month); e != nil {
		return nil, 0, e
	}
	var out p.Obligation
	var uses int
	fields := []any{&uses}
	columns := originalColumns + ", b.authority_use_count"
	// A legacy decision might have been cancelled without sealing wages.
	// Check the preceding month-local revision under the same lock.
	if priorOK != nil {
		columns += `, b.previous_revision IS NOT DISTINCT FROM
         (SELECT prev.revision FROM contribution.obligation prev
          WHERE prev.instance_id=$1 AND prev.person_id=$2 AND prev.month=$3
            AND prev.ordinal<b.ordinal ORDER BY prev.ordinal DESC LIMIT 1)`
		fields = append(fields, priorOK)
	}
	e = scanOriginal(tx.QueryRow(ctx, "SELECT "+columns+" FROM contribution.obligation b WHERE instance_id=$1 AND person_id=$2 AND month=$3 ORDER BY ordinal DESC LIMIT 1", s.Instance, person, month+"-01"), &out, fields...)
	if e == pgx.ErrNoRows {
		return nil, 0, nil
	}
	if e != nil {
		return nil, 0, dependencyFailure(e)
	}
	return &out, uses, nil
}
func (s *Store) Original(ctx context.Context, person, month, revision string) (*p.Obligation, error) {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return nil, e
	}
	if !f.ValidID(revision) {
		return nil, f.Fail(404, "STATUTORY_ORIGINAL", "所选税费原件不可用")
	}
	var v p.Obligation
	e = scanOriginal(tx.QueryRow(ctx, "SELECT "+originalColumns+" FROM contribution.obligation b WHERE instance_id=$1 AND person_id=$2 AND month=$3 AND revision=$4", s.Instance, person, month+"-01", revision), &v)
	if e == pgx.ErrNoRows {
		return nil, f.Fail(404, "STATUTORY_ORIGINAL", "所选税费原件不可用")
	}
	if e != nil {
		return nil, dependencyFailure(e)
	}
	return &v, nil
}
func (s *Store) Confirm(ctx context.Context, person, assignment, month, subject, operator, key string, refs []string, in p.Confirmation) (out p.Obligation, err error) {
	if !f.ValidID(key) || !f.ValidID(in.Authority) || len(refs) == 0 || len(refs)%2 != 0 || strings.TrimSpace(in.Region) == "" || strings.TrimSpace(in.Evidence) == "" || len(in.Evidence) > 500 || len(in.Region) > 100 || (in.BasisKind != "SYNTHETIC" && in.BasisKind != "APPROVED") {
		return out, f.Fail(422, "STATUTORY_BASIS", "请填写参缴义务的主体、地区、期间依据及其性质")
	}
	amount, e := f.CNYCents(in.Amount)
	if e != nil {
		return out, f.Fail(422, "STATUTORY_AMOUNT", e.Error())
	}
	other, e := f.CNYCents(in.EmployerAmount)
	if e != nil {
		return out, f.Fail(422, "STATUTORY_AMOUNT", e.Error())
	}
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return out, e
	}
	if e = dbtx.Lock(ctx, "contribution/request/"+s.Instance+"/"+subject+"/"+key); e != nil {
		return out, e
	}
	head, e := s.Current(ctx, person, month)
	if e != nil {
		return out, e
	}
	var used bool
	if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM contribution.command_receipt WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3)", s.Instance, subject, key).Scan(&used); e != nil {
		return out, e
	}
	if used {
		return out, conflict()
	}
	data, e := json.Marshal(in)
	if e != nil {
		return out, e
	}
	digest := sha256.Sum256(append([]byte(assignment+"/"+month+"/"), data...))
	var saved []byte
	e = scanOriginal(tx.QueryRow(ctx, "SELECT "+originalColumns+",b.digest FROM contribution.obligation b WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3", s.Instance, subject, key), &out, &saved)
	if e == nil {
		if !bytes.Equal(saved, digest[:]) {
			return p.Obligation{}, f.Fail(409, "STATUTORY_REQUEST", "原申请号已用于其他内容")
		}
		return out, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return p.Obligation{}, e
	}
	previous := ""
	if head != nil {
		previous = head.Revision
		if regular, err := s.IsRegular(ctx, person, month, previous); err != nil || regular {
			if err != nil {
				return out, err
			}
			return out, conflict()
		}
	}
	if in.Expected != previous {
		return out, f.Fail(409, "STATUTORY_VERSION", "参缴义务已变化，请重读原件")
	}
	out = p.Obligation{Revision: f.NewID(), Previous: previous, Person: person, Assignment: assignment, Month: month, Authority: in.Authority, AuthorityRevisions: refs, Region: in.Region, Evidence: in.Evidence, BasisKind: in.BasisKind, AmountCents: amount, EmployerCents: other, Operator: operator}
	if e = s.insertSummary(ctx, &out, subject, key, digest[:]); e != nil {
		return p.Obligation{}, e
	}
	return out, nil
}
func (s *Store) insertSummary(ctx context.Context, out *p.Obligation, subject, key string, digest []byte) error {
	tx, e := dbtx.Require(ctx)
	if e != nil {
		return e
	}
	e = tx.QueryRow(ctx, `WITH original AS (
        INSERT INTO contribution.obligation(instance_id,person_id,month,revision,subject_id,request_id,digest,previous_revision,
            assignment_id,authority_id,region,evidence,basis_kind,operator_name,amount_cents,employer_cents,authority_use_count)
        VALUES($1,$2,$3,$4,$5,$6,$7,nullif($8,'')::uuid,$9,$10,$11,$12,$13,$14,$15,$16,cardinality($17::uuid[])/2)
        RETURNING instance_id,revision,recorded_at,authority_use_count
    ), members AS (
        INSERT INTO contribution.obligation_authority_use(instance_id,revision,position,use_count,purpose_version,declaration_revision)
        SELECT instance_id,revision,i,authority_use_count,($17::uuid[])[2*i-1],($17::uuid[])[2*i]
        FROM original CROSS JOIN LATERAL generate_series(1,authority_use_count) i
    ) SELECT to_jsonb(recorded_at)#>>'{}' FROM original`,
		s.Instance, out.Person, out.Month+"-01", out.Revision, subject, key, digest, out.Previous, out.Assignment, out.Authority,
		out.Region, out.Evidence, out.BasisKind, out.Operator, out.AmountCents, out.EmployerCents, out.AuthorityRevisions).Scan(&out.RecordedAt)
	return e
}

// Adopt participates in the caller's payroll seal. Each successor carries only
// the difference from the effective commitment for this person and month.
func (s *Store) Adopt(ctx context.Context, person, month, expected, result, previous string, grossCents int64) error {
	original, e := s.Current(ctx, person, month)
	if e != nil {
		return e
	}
	if original == nil || original.Revision != expected {
		return f.Fail(409, "STATUTORY_VERSION", "请重新核对参缴义务")
	}

	tx, e := dbtx.Require(ctx)
	if e != nil {
		return e
	}
	regular, e := s.IsRegular(ctx, person, month, expected)
	if e != nil {
		return e
	}
	if regular {
		return conflict()
	}
	var prior int64
	if previous != "" {
		var authority, revision string
		e = tx.QueryRow(ctx, `SELECT authority_id::text,source_revision::text,amount_cents FROM contribution.deduction
			WHERE instance_id=$1 AND person_id=$2 AND month=$3 AND result_id=$4 AND entry_kind='adopted'`,
			s.Instance, person, month+"-01", previous).Scan(&authority, &revision, &prior)
		if e != nil {
			return e
		}
		if authority != original.Authority && prior != 0 {
			_, e = tx.Exec(ctx, `INSERT INTO contribution.deduction
				(instance_id,person_id,month,result_id,previous_result,authority_id,source_revision,amount_cents,delta_cents,entry_kind)
				VALUES($1,$2,$3,$4,$5,$6,$7,0,$8,'transfer')`, s.Instance, person, month+"-01", result, previous, authority, revision, -prior)
			if e != nil {
				return e
			}
			prior = 0
		}
	}
	_, e = tx.Exec(ctx, `INSERT INTO contribution.deduction
		(instance_id,person_id,month,result_id,previous_result,authority_id,source_revision,amount_cents,delta_cents)
		VALUES($1,$2,$3,$4,nullif($5,'')::uuid,$6,$7,$8,$9)`, s.Instance, person, month+"-01", result, previous, original.Authority, original.Revision, original.AmountCents, original.AmountCents-prior)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, "INSERT INTO contribution.settlement_outbox(instance_id,result_id,source_revision) VALUES($1,$2,$3)", s.Instance, result, original.Revision)
	return e
}

func (s *Store) SettlementEvent(ctx context.Context, result string) (id string, original p.Obligation, err error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return "", original, err
	}
	err = scanOriginal(tx.QueryRow(ctx, `SELECT `+originalColumns+`,e.event_id::text FROM contribution.settlement_outbox e
		JOIN contribution.obligation b ON (b.instance_id,b.revision)=(e.instance_id,e.source_revision)
		WHERE e.instance_id=$1 AND e.result_id=$2`, s.Instance, result), &original, &id)
	if err != nil {
		return "", p.Obligation{}, err
	}
	return id, original, nil
}
