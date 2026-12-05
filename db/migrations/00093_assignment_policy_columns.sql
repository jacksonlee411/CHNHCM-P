-- +goose Up
ALTER TABLE staffing.assignment_policy_member
    ADD COLUMN person_category text,
    ADD COLUMN assignment_purpose text,
    ADD COLUMN assignment_mode text;

-- Compare the original publication's envelope with its own member, including
-- the open upper bound. Never infer an old member from the current rules.
-- +goose StatementBegin
DO $$
DECLARE problems text;
BEGIN
    WITH bad_fields(field) AS (
        SELECT 'fact' FROM staffing.assignment_policy_member
        WHERE jsonb_typeof(fact) IS DISTINCT FROM 'object'
        UNION ALL
        SELECT k FROM staffing.assignment_policy_member m
        CROSS JOIN LATERAL jsonb_object_keys(CASE WHEN jsonb_typeof(fact)='object' THEN fact END) k
        WHERE k NOT IN ('id','revision','from','until','category','purpose','mode')
        UNION ALL
        SELECT k FROM staffing.assignment_policy_member m
        CROSS JOIN LATERAL (VALUES
            ('id', to_jsonb(record_id)),
            ('revision', to_jsonb(revision)),
            ('from', to_jsonb(to_char(lower(period),'YYYY-MM-DD'))),
            ('until', to_jsonb(to_char(upper(period),'YYYY-MM-DD')))
        ) identity(k, v)
        WHERE fact->k IS DISTINCT FROM v
        UNION ALL
        SELECT k FROM staffing.assignment_policy_member m
        CROSS JOIN (VALUES ('category'), ('purpose'), ('mode')) attributes(k)
        WHERE jsonb_typeof(fact->k) IS DISTINCT FROM 'string'
           OR (k IN ('category','purpose') AND char_length(fact->>k) NOT BETWEEN 1 AND 60)
           OR (k='mode' AND fact->>k NOT IN ('JobOnly','PositionExempt','PositionCounted'))
    )
    SELECT string_agg(format('%s=%s',field,n), ', ' ORDER BY field) INTO problems
    FROM (SELECT field, count(*) AS n FROM bad_fields GROUP BY field) counts;
    IF problems IS NOT NULL THEN
        RAISE EXCEPTION 'staffing.assignment_policy_member.fact unmapped fields (rows): %', problems;
    END IF;
END $$;
-- +goose StatementEnd

-- The exclusive table lock acquired by ALTER remains held until commit.
ALTER TABLE staffing.assignment_policy_member DISABLE TRIGGER immutable_member;
UPDATE staffing.assignment_policy_member
SET person_category=fact->>'category', assignment_purpose=fact->>'purpose', assignment_mode=fact->>'mode';
ALTER TABLE staffing.assignment_policy_member ENABLE TRIGGER immutable_member;

-- +goose StatementBegin
DO $$
DECLARE mismatches bigint;
BEGIN
    SELECT count(*) INTO mismatches FROM staffing.assignment_policy_member
    WHERE fact IS DISTINCT FROM jsonb_strip_nulls(jsonb_build_object(
        'id',record_id,'revision',revision,'from',to_char(lower(period),'YYYY-MM-DD'),
        'until',to_char(upper(period),'YYYY-MM-DD'),'category',person_category,
        'purpose',assignment_purpose,'mode',assignment_mode));
    IF mismatches <> 0 THEN
        RAISE EXCEPTION 'staffing.assignment_policy_member.fact reconciliation failed (rows): %', mismatches;
    END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE staffing.assignment_policy_member
    ALTER COLUMN person_category SET NOT NULL,
    ALTER COLUMN assignment_purpose SET NOT NULL,
    ALTER COLUMN assignment_mode SET NOT NULL,
    ADD CONSTRAINT assignment_policy_values CHECK (
        char_length(person_category) BETWEEN 1 AND 60 AND char_length(assignment_purpose) BETWEEN 1 AND 60
        AND assignment_mode IN ('JobOnly','PositionExempt','PositionCounted')),
    DROP COLUMN fact;

-- +goose Down
-- Published assignment rules and their revisions are permanent.
SELECT 1/0;
