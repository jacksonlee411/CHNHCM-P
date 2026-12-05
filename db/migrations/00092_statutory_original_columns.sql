-- +goose Up
-- Both domains use the same published sequence of (purpose version, declaration revision).
-- Lock the old originals before inspecting values and keep the locks through the cutover.
LOCK TABLE tax.assessment, contribution.obligation IN ACCESS EXCLUSIVE MODE;

CREATE TEMP VIEW statutory_legacy AS
SELECT 'tax.assessment.fact'::text AS field, 'grossCents'::text AS other_amount,
       instance_id, revision, person_id, month, fact FROM tax.assessment
UNION ALL
SELECT 'contribution.obligation.fact', 'employerCents',
       instance_id, revision, person_id, month, fact FROM contribution.obligation;

-- +goose StatementBegin
DO $$
DECLARE
    problems text;
    uuid_pattern constant text := '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$';
BEGIN
    WITH invalid AS (
        SELECT field, instance_id, revision, '$' AS key FROM statutory_legacy
        WHERE jsonb_typeof(fact) IS DISTINCT FROM 'object'
        UNION ALL
        SELECT field, instance_id, revision, key FROM statutory_legacy
        CROSS JOIN LATERAL jsonb_object_keys(CASE WHEN jsonb_typeof(fact)='object' THEN fact END) key
        WHERE key <> ALL(ARRAY['revision','previous','personId','assignmentId','month','authorityId',
            'authorityRevisions','region','evidence','basisKind','operator','amountCents',other_amount])
        UNION ALL
        SELECT field, instance_id, revision, key FROM statutory_legacy
        CROSS JOIN LATERAL unnest(ARRAY['revision','personId','assignmentId','authorityId','previous']) key
        WHERE (key <> 'previous' OR fact ? key) AND (jsonb_typeof(fact->key) IS DISTINCT FROM 'string'
            OR fact->>key !~ uuid_pattern OR (key='revision' AND fact->>key <> revision::text)
            OR (key='personId' AND fact->>key <> person_id::text))
        UNION ALL
        SELECT field, instance_id, revision, key FROM statutory_legacy
        CROSS JOIN LATERAL unnest(ARRAY['month','region','evidence','basisKind','operator']) key
        WHERE jsonb_typeof(fact->key) IS DISTINCT FROM 'string'
            OR (key='month' AND (fact->>key <> to_char(month,'YYYY-MM') OR extract(day FROM month) <> 1))
            OR (key='basisKind' AND fact->>key NOT IN ('SYNTHETIC','APPROVED'))
        UNION ALL
        SELECT field, instance_id, revision, key FROM statutory_legacy
        CROSS JOIN LATERAL unnest(ARRAY['amountCents',other_amount]) key
        WHERE jsonb_typeof(fact->key) IS DISTINCT FROM 'number'
            OR fact->>key !~ '^[0-9]+$' OR NOT pg_input_is_valid(fact->>key,'bigint')
        UNION ALL
        SELECT field, instance_id, revision, 'authorityRevisions' FROM statutory_legacy
        WHERE CASE WHEN jsonb_typeof(fact->'authorityRevisions')='array' THEN
            jsonb_array_length(fact->'authorityRevisions')=0 OR jsonb_array_length(fact->'authorityRevisions') % 2 <> 0
            OR EXISTS(SELECT FROM jsonb_array_elements(fact->'authorityRevisions') ref
                      WHERE jsonb_typeof(ref)<>'string' OR ref#>>'{}' !~ uuid_pattern)
            ELSE true END
        UNION ALL
        SELECT o.field, o.instance_id, o.revision, 'previous' FROM statutory_legacy o
        WHERE o.fact ? 'previous' AND NOT EXISTS (
            SELECT FROM statutory_legacy p WHERE (p.field,p.instance_id,p.person_id,p.month)=(o.field,o.instance_id,o.person_id,o.month)
            AND p.revision::text=o.fact->>'previous' AND p.revision<>o.revision)
    ), counts AS (
        SELECT field, key, count(DISTINCT (instance_id,revision)) AS n FROM invalid GROUP BY field,key
    )
    SELECT string_agg(format('%s.%s=%s',field,key,n), ', ' ORDER BY field,key) INTO problems FROM counts;
    IF problems IS NOT NULL THEN
        RAISE EXCEPTION 'unmapped statutory originals (rows): %', problems;
    END IF;
END $$;
-- +goose StatementEnd
DROP VIEW statutory_legacy;

ALTER TABLE tax.assessment
    ADD previous_revision uuid,
    ADD assignment_id uuid,
    ADD authority_id uuid,
    ADD region text,
    ADD evidence text,
    ADD basis_kind text,
    ADD operator_name text,
    ADD amount_cents bigint,
    ADD gross_cents bigint,
    ADD authority_use_count integer;

ALTER TABLE tax.assessment DISABLE TRIGGER immutable_assessment;
UPDATE tax.assessment SET previous_revision=(fact->>'previous')::uuid, assignment_id=(fact->>'assignmentId')::uuid,
    authority_id=(fact->>'authorityId')::uuid, region=fact->>'region', evidence=fact->>'evidence',
    basis_kind=fact->>'basisKind', operator_name=fact->>'operator', amount_cents=(fact->>'amountCents')::bigint,
    gross_cents=(fact->>'grossCents')::bigint, authority_use_count=jsonb_array_length(fact->'authorityRevisions')/2;
ALTER TABLE tax.assessment ENABLE TRIGGER immutable_assessment;

-- Capture the original member sequence, including repetitions shared by different revisions.
CREATE TABLE tax.assessment_authority_use (
    instance_id uuid NOT NULL,
    revision uuid NOT NULL,
    position integer NOT NULL,
    use_count integer NOT NULL CHECK (position BETWEEN 1 AND use_count),
    purpose_version uuid NOT NULL,
    declaration_revision uuid NOT NULL,
    PRIMARY KEY(instance_id,revision,position)
);
INSERT INTO tax.assessment_authority_use (instance_id,revision,position,use_count,purpose_version,declaration_revision)
SELECT instance_id,revision,i+1,authority_use_count,(fact->'authorityRevisions'->>(2*i))::uuid,
       (fact->'authorityRevisions'->>(2*i+1))::uuid
FROM tax.assessment CROSS JOIN LATERAL generate_series(0,authority_use_count-1) i;

-- +goose StatementBegin
DO $$
DECLARE
    mismatches bigint;
BEGIN
    SELECT count(*) INTO mismatches FROM tax.assessment p
    WHERE p.fact IS DISTINCT FROM jsonb_strip_nulls(jsonb_build_object(
        'revision',p.revision, 'previous',p.previous_revision, 'personId',p.person_id, 'assignmentId',p.assignment_id,
        'month',to_char(p.month,'YYYY-MM'), 'authorityId',p.authority_id, 'region',p.region,
        'evidence',p.evidence, 'basisKind',p.basis_kind, 'operator',p.operator_name,
        'amountCents',p.amount_cents, 'grossCents',p.gross_cents,
        'authorityRevisions',(SELECT jsonb_agg(ref ORDER BY u.position, n)
            FROM tax.assessment_authority_use u CROSS JOIN LATERAL
            unnest(ARRAY[u.purpose_version,u.declaration_revision]) WITH ORDINALITY AS refs(ref,n)
            WHERE (u.instance_id,u.revision)=(p.instance_id,p.revision))));
    IF mismatches <> 0 THEN
        RAISE EXCEPTION 'tax.assessment.fact reconciliation (rows): %', mismatches;
    END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE tax.assessment
    ALTER assignment_id SET NOT NULL, ALTER authority_id SET NOT NULL, ALTER region SET NOT NULL,
    ALTER evidence SET NOT NULL, ALTER basis_kind SET NOT NULL, ALTER operator_name SET NOT NULL,
    ALTER amount_cents SET NOT NULL, ALTER gross_cents SET NOT NULL, ALTER authority_use_count SET NOT NULL,
    ADD CHECK (basis_kind IN ('SYNTHETIC','APPROVED') AND amount_cents>=0 AND gross_cents>=0 AND authority_use_count>0),
    ADD FOREIGN KEY (instance_id,previous_revision) REFERENCES tax.assessment(instance_id,revision),
    ADD UNIQUE (instance_id,revision,authority_use_count),
    DROP COLUMN fact;

ALTER TABLE tax.assessment_authority_use ADD FOREIGN KEY (instance_id,revision,use_count)
    REFERENCES tax.assessment(instance_id,revision,authority_use_count);
CREATE TRIGGER immutable_authority_use BEFORE UPDATE OR DELETE ON tax.assessment_authority_use
    FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON tax.assessment_authority_use TO chnhcm_app;

-- The fixed number of slots and the deferred count seal the membership at commit.
-- +goose StatementBegin
CREATE FUNCTION tax.check_assessment_uses() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.authority_use_count <> (SELECT count(*) FROM tax.assessment_authority_use
        WHERE instance_id=NEW.instance_id AND revision=NEW.revision) THEN
        RAISE EXCEPTION 'incomplete tax.assessment authority uses' USING ERRCODE='23514';
    END IF;
    RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER complete_authority_uses AFTER INSERT ON tax.assessment DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION tax.check_assessment_uses();

ALTER TABLE contribution.obligation
    ADD previous_revision uuid,
    ADD assignment_id uuid,
    ADD authority_id uuid,
    ADD region text,
    ADD evidence text,
    ADD basis_kind text,
    ADD operator_name text,
    ADD amount_cents bigint,
    ADD employer_cents bigint,
    ADD authority_use_count integer;

ALTER TABLE contribution.obligation DISABLE TRIGGER immutable_obligation;
UPDATE contribution.obligation SET previous_revision=(fact->>'previous')::uuid, assignment_id=(fact->>'assignmentId')::uuid,
    authority_id=(fact->>'authorityId')::uuid, region=fact->>'region', evidence=fact->>'evidence',
    basis_kind=fact->>'basisKind', operator_name=fact->>'operator', amount_cents=(fact->>'amountCents')::bigint,
    employer_cents=(fact->>'employerCents')::bigint, authority_use_count=jsonb_array_length(fact->'authorityRevisions')/2;
ALTER TABLE contribution.obligation ENABLE TRIGGER immutable_obligation;

-- Capture the original member sequence, including repetitions shared by different revisions.
CREATE TABLE contribution.obligation_authority_use (
    instance_id uuid NOT NULL,
    revision uuid NOT NULL,
    position integer NOT NULL,
    use_count integer NOT NULL CHECK (position BETWEEN 1 AND use_count),
    purpose_version uuid NOT NULL,
    declaration_revision uuid NOT NULL,
    PRIMARY KEY(instance_id,revision,position)
);
INSERT INTO contribution.obligation_authority_use (instance_id,revision,position,use_count,purpose_version,declaration_revision)
SELECT instance_id,revision,i+1,authority_use_count,(fact->'authorityRevisions'->>(2*i))::uuid,
       (fact->'authorityRevisions'->>(2*i+1))::uuid
FROM contribution.obligation CROSS JOIN LATERAL generate_series(0,authority_use_count-1) i;

-- +goose StatementBegin
DO $$
DECLARE
    mismatches bigint;
BEGIN
    SELECT count(*) INTO mismatches FROM contribution.obligation p
    WHERE p.fact IS DISTINCT FROM jsonb_strip_nulls(jsonb_build_object(
        'revision',p.revision, 'previous',p.previous_revision, 'personId',p.person_id, 'assignmentId',p.assignment_id,
        'month',to_char(p.month,'YYYY-MM'), 'authorityId',p.authority_id, 'region',p.region,
        'evidence',p.evidence, 'basisKind',p.basis_kind, 'operator',p.operator_name,
        'amountCents',p.amount_cents, 'employerCents',p.employer_cents,
        'authorityRevisions',(SELECT jsonb_agg(ref ORDER BY u.position, n)
            FROM contribution.obligation_authority_use u CROSS JOIN LATERAL
            unnest(ARRAY[u.purpose_version,u.declaration_revision]) WITH ORDINALITY AS refs(ref,n)
            WHERE (u.instance_id,u.revision)=(p.instance_id,p.revision))));
    IF mismatches <> 0 THEN
        RAISE EXCEPTION 'contribution.obligation.fact reconciliation (rows): %', mismatches;
    END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE contribution.obligation
    ALTER assignment_id SET NOT NULL, ALTER authority_id SET NOT NULL, ALTER region SET NOT NULL,
    ALTER evidence SET NOT NULL, ALTER basis_kind SET NOT NULL, ALTER operator_name SET NOT NULL,
    ALTER amount_cents SET NOT NULL, ALTER employer_cents SET NOT NULL, ALTER authority_use_count SET NOT NULL,
    ADD CHECK (basis_kind IN ('SYNTHETIC','APPROVED') AND amount_cents>=0 AND employer_cents>=0 AND authority_use_count>0),
    ADD FOREIGN KEY (instance_id,previous_revision) REFERENCES contribution.obligation(instance_id,revision),
    ADD UNIQUE (instance_id,revision,authority_use_count),
    DROP COLUMN fact;

ALTER TABLE contribution.obligation_authority_use ADD FOREIGN KEY (instance_id,revision,use_count)
    REFERENCES contribution.obligation(instance_id,revision,authority_use_count);
CREATE TRIGGER immutable_authority_use BEFORE UPDATE OR DELETE ON contribution.obligation_authority_use
    FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON contribution.obligation_authority_use TO chnhcm_app;

-- The fixed number of slots and the deferred count seal the membership at commit.
-- +goose StatementBegin
CREATE FUNCTION contribution.check_obligation_uses() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.authority_use_count <> (SELECT count(*) FROM contribution.obligation_authority_use
        WHERE instance_id=NEW.instance_id AND revision=NEW.revision) THEN
        RAISE EXCEPTION 'incomplete contribution.obligation authority uses' USING ERRCODE='23514';
    END IF;
    RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER complete_authority_uses AFTER INSERT ON contribution.obligation DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION contribution.check_obligation_uses();

-- +goose Down
SELECT 1/0;
