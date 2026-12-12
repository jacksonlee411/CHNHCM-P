package postgres

import (
	"context"
	"errors"
	"time"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	"github.com/jackc/pgx/v5"
)

func (s *Store) filterRulePredecessor(ctx context.Context, u *unit, program *p.CalculationProgram) error {
	if program.Predecessor == "" {
		return nil
	}
	_, err := s.readRuleOriginal(ctx, u, program.ID, program.Predecessor)
	if hidden(err) {
		program.Predecessor = ""
		return nil
	}
	return err
}

func (s *Store) readRuleOriginal(ctx context.Context, u *unit, id, revision string) (p.CalculationProgram, error) {
	program, err := s.calculationProgramOriginal(ctx, u, id, revision)
	if err != nil {
		return program, err
	}
	err = u.tx.QueryRow(ctx, `SELECT coalesce(upper(period)::text,'') FROM payroll.calculation_program_period
WHERE instance_id=$1 AND program_id=$2 AND revision=$3`, s.Instance, id, revision).Scan(&program.Until)
	if err == nil {
		return program, s.allowCalculationProgram(ctx, u, "read", program, nil, nil)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return program, err
	}
	scopes, err := s.historicalRuleScopes(ctx, u, &program)
	if err != nil {
		return program, err
	}
	fact := CalculationPolicyFact{Program: program, Scope: scopes}
	return program, s.requireCalculationPolicy(ctx, u, "read", fact, nil, nil)
}

// Reconstruct the effective timeline just before the first same-start
// supersession. A tombstone uses its own registration as the boundary and
// the covered row at that start, never the last registered predecessor.
func (s *Store) historicalRuleScopes(ctx context.Context, u *unit, program *p.CalculationProgram) ([]InputPolicyScope, error) {
	var at time.Time
	var from, until string
	err := u.tx.QueryRow(ctx, `WITH revisions AS (
 SELECT revision,ordinal,recorded_at,operator_id,lower(effective) AS start_day,deleted
 FROM payroll.calculation_program_revision WHERE instance_id=$1 AND program_id=$2
), boundary AS (
 SELECT b.ordinal,b.recorded_at,b.operator_id FROM revisions a JOIN revisions b ON b.start_day=a.start_day
 WHERE a.revision=$3 AND (a.deleted AND b.ordinal=a.ordinal OR NOT a.deleted AND b.ordinal>a.ordinal)
 ORDER BY b.ordinal LIMIT 1
), latest AS (
 SELECT DISTINCT ON (r.start_day) r.* FROM revisions r,boundary b
 WHERE r.ordinal<b.ordinal ORDER BY r.start_day,r.ordinal DESC
), actual AS (
 SELECT revision,start_day,lag(start_day) OVER dates AS previous_day,lead(start_day) OVER dates AS next_day
 FROM latest WHERE NOT deleted WINDOW dates AS (ORDER BY start_day)
)
SELECT b.recorded_at, CASE WHEN $5 THEN a.revision::text ELSE '' END,
 CASE WHEN $5 THEN b.operator_id::text ELSE '' END,
 (CASE WHEN $5 THEN coalesce(a.previous_day,a.start_day) ELSE a.start_day END)::text,
 coalesce(a.next_day::text,'')
FROM boundary b,actual a WHERE a.start_day=$4::date AND ($5 OR a.revision=$3)`,
		s.Instance, program.ID, program.Revision, program.From, program.Deleted).Scan(&at, &program.SourceRevision, &program.Operator, &from, &until)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, missing()
	}
	if err != nil {
		return nil, err
	}

	// A deletion may restore an earlier row. That wider permission check
	// must not change the start of the deleted row shown to the reader.
	program.Until = until
	return s.historicalGroupScopes(ctx, u, program.Definition, "", from, until, at)
}

// Exactly one selector is supplied. Rebuild every date of the selected
// groups, including later changes of payer or definition before the cut.
func (s *Store) historicalGroupScopes(ctx context.Context, u *unit, definition, payer, from, until string, at time.Time) ([]InputPolicyScope, error) {

	// Group ordinals are independent of program ordinals. Only immutable
	// group receipts can place those revisions relative to the boundary.
	rows, err := u.tx.Query(ctx, `WITH versions AS (
 SELECT r.group_id,r.effective_date,r.ordinal,r.employer_id,r.deleted,g.definition_id,
        count(s.recorded_at) AS receipts,min(s.recorded_at) AS registered
 FROM payroll.group_revision r JOIN payroll.group_original g USING(instance_id,revision)
 LEFT JOIN payroll.setup_receipt s ON s.instance_id=r.instance_id AND s.operation='group' AND s.group_result=r.revision
 WHERE r.instance_id=$1 AND r.group_id IN (
   SELECT gr.group_id FROM payroll.group_revision gr JOIN payroll.group_original go USING(instance_id,revision)
   WHERE gr.instance_id=$1 AND (go.definition_id=nullif($2,'')::uuid OR gr.employer_id=nullif($6,'')::uuid))
 GROUP BY r.group_id,r.effective_date,r.ordinal,r.employer_id,r.deleted,g.definition_id
), latest AS (
 SELECT DISTINCT ON (group_id,effective_date) * FROM versions WHERE registered<$5
 ORDER BY group_id,effective_date,ordinal DESC
), periods AS (
 SELECT employer_id,definition_id,group_id,
 daterange(effective_date,lead(effective_date) OVER (PARTITION BY group_id ORDER BY effective_date),'[)') AS period
 FROM latest WHERE NOT deleted
), covered AS (
 SELECT *,period * daterange($3::date,nullif($4,'')::date,'[)') AS span FROM periods
 WHERE definition_id=nullif($2,'')::uuid OR employer_id=nullif($6,'')::uuid
), scopes AS (
SELECT employer_id::text,definition_id::text,group_id::text,lower(span)::text,coalesce(upper(span)::text,'')
FROM covered WHERE NOT isempty(span)
UNION ALL
SELECT $6::text,'','',$3::date::text,$4::text
WHERE $6<>'' AND NOT EXISTS (SELECT FROM covered WHERE NOT isempty(span))
)
SELECT * FROM scopes WHERE NOT EXISTS (SELECT FROM versions WHERE receipts<>1 OR registered=$5)
ORDER BY 3,4`, s.Instance, definition, from, until, at, payer)
	if err != nil {
		return nil, err
	}
	scopes, err := pgx.CollectRows(rows, scanCalculationScope)
	if err == nil && len(scopes) == 0 {
		return nil, missing()
	}
	return scopes, err
}
