-- +goose Up
LOCK TABLE worktime.publication IN ACCESS EXCLUSIVE MODE;

-- Count affected publications, including those with several invalid detail rows.
-- +goose StatementBegin
DO $$
DECLARE problems text;
BEGIN
    WITH invalid AS (
        SELECT instance_id, revision, bad.field
        FROM worktime.publication p
        CROSS JOIN LATERAL (
            SELECT 'fact' AS field WHERE jsonb_typeof(fact) <> 'object'
            UNION ALL SELECT 'fact.keys' WHERE (CASE WHEN jsonb_typeof(fact)='object' THEN fact ELSE '{}' END - ARRAY['revision','previous','version','kind','month',
                'assignmentId','assignmentSource','personId','unit','days','dates','absenceCoverage','operator','recordedAt']) <> '{}'
            UNION ALL SELECT 'fact.' || k FROM unnest(ARRAY['revision','version','kind','month','assignmentId']) k
                WHERE fact->k IS DISTINCT FROM (jsonb_build_object('revision',revision,'version',version,'kind',kind,
                    'month',to_char(month,'YYYY-MM'),'assignmentId',assignment_id))->k
            UNION ALL SELECT 'fact.' || k FROM unnest(ARRAY['assignmentSource','personId','previous','absenceCoverage']) k
                WHERE (k IN ('assignmentSource','personId') OR fact ? k)
                  AND (jsonb_typeof(fact->k) IS DISTINCT FROM 'string' OR
                       fact->>k !~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$')
            UNION ALL SELECT 'fact.unit' WHERE fact->'unit' IS DISTINCT FROM '"DAY"'
            UNION ALL SELECT 'fact.days' WHERE jsonb_typeof(fact->'days') IS DISTINCT FROM 'number'
                OR fact->>'days' !~ '^(0|[1-9][0-9]?)$' OR NOT pg_input_is_valid(fact->>'days','integer')
            UNION ALL SELECT 'fact.operator' WHERE jsonb_typeof(fact->'operator') IS DISTINCT FROM 'string'
            UNION ALL SELECT 'fact.recordedAt' WHERE jsonb_typeof(fact->'recordedAt') IS DISTINCT FROM 'string'
                OR fact->>'recordedAt' !~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T([01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9]([.][0-9]{0,8}[1-9])?Z$'
                OR NOT pg_input_is_valid(left(fact->>'recordedAt',19)||'Z','timestamptz')
            UNION ALL SELECT 'fact.dates' WHERE fact ? 'dates' AND jsonb_typeof(fact->'dates') <> 'array'
            UNION ALL SELECT 'fact.dates' FROM (
                SELECT count(*) AS n, count(DISTINCT day) AS distinct_n, bool_or(
                    jsonb_typeof(day) <> 'string' OR day #>> '{}' !~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}$'
                    OR NOT pg_input_is_valid(day #>> '{}','date') OR left(day #>> '{}',7) <> to_char(month,'YYYY-MM')
                ) AS invalid_date
                FROM jsonb_array_elements(CASE WHEN jsonb_typeof(fact->'dates')='array' THEN fact->'dates' END) day
            ) dates WHERE invalid_date OR n <> distinct_n OR ((n>0 OR kind='absence') AND n::text IS DISTINCT FROM fact->>'days')
            UNION ALL SELECT 'fact.previous' WHERE (version=1 AND fact ? 'previous') OR
                (version>1 AND NOT EXISTS (SELECT FROM worktime.publication old
                    WHERE (old.instance_id,old.assignment_id,old.month,old.kind,old.version) =
                          (p.instance_id,p.assignment_id,p.month,p.kind,p.version-1) AND old.revision::text=(p.fact->>'previous')))
            UNION ALL SELECT 'fact.absenceCoverage' WHERE fact ? 'absenceCoverage' AND
                (kind<>'attendance' OR NOT EXISTS (SELECT FROM worktime.publication a
                    WHERE (a.instance_id,a.assignment_id,a.month)=(p.instance_id,p.assignment_id,p.month)
                      AND a.kind='absence' AND a.revision::text=p.fact->>'absenceCoverage'))
        ) bad(field)
    )
    SELECT string_agg(format('%s=%s',field,n),', ' ORDER BY field) INTO problems
    FROM (SELECT field,count(DISTINCT (instance_id,revision)) n FROM invalid GROUP BY field) counts;
    IF problems IS NOT NULL THEN
        RAISE EXCEPTION 'worktime.publication unmapped fields (rows): %', problems;
    END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE worktime.publication
    ADD COLUMN previous_revision uuid,
    ADD COLUMN assignment_source uuid,
    ADD COLUMN person_id uuid,
    ADD COLUMN unit text,
    ADD COLUMN days integer,
    ADD COLUMN absence_revision uuid,
    ADD COLUMN operator_name text,
    ADD COLUMN published_second timestamptz(0),
    ADD COLUMN published_nanosecond integer,
    ADD COLUMN date_count integer,
    ADD UNIQUE(instance_id,revision,date_count);
CREATE TABLE worktime.publication_date (
    instance_id uuid NOT NULL, revision uuid NOT NULL, date_count integer NOT NULL,
    ordinal integer NOT NULL CHECK (ordinal BETWEEN 1 AND date_count), actual_date date NOT NULL,
    PRIMARY KEY(instance_id,revision,ordinal), UNIQUE(instance_id,revision,actual_date),
    FOREIGN KEY(instance_id,revision,date_count) REFERENCES worktime.publication(instance_id,revision,date_count)
);

ALTER TABLE worktime.publication DISABLE TRIGGER immutable_publication;
UPDATE worktime.publication SET
    previous_revision=(fact->>'previous')::uuid, assignment_source=(fact->>'assignmentSource')::uuid,
    person_id=(fact->>'personId')::uuid, unit=fact->>'unit', days=(fact->>'days')::integer,
    absence_revision=(fact->>'absenceCoverage')::uuid, operator_name=fact->>'operator',
    published_second=(left(fact->>'recordedAt',19)||'Z')::timestamptz,
    published_nanosecond=rpad(coalesce(substring(fact->>'recordedAt' FROM '[.]([0-9]+)Z$'),''),9,'0')::integer,
    date_count=jsonb_array_length(fact->'dates');
ALTER TABLE worktime.publication ENABLE TRIGGER immutable_publication;
INSERT INTO worktime.publication_date(instance_id,revision,date_count,ordinal,actual_date)
SELECT instance_id,revision,date_count,ordinal,day::date FROM worktime.publication p
CROSS JOIN LATERAL jsonb_array_elements_text(p.fact->'dates') WITH ORDINALITY d(day,ordinal);

-- Reconstruct from the written parent and its own ordered children before retiring the original.
-- +goose StatementBegin
DO $$
DECLARE mismatches bigint;
BEGIN
    SELECT count(*) INTO mismatches FROM worktime.publication p WHERE fact IS DISTINCT FROM
        jsonb_strip_nulls(jsonb_build_object(
            'revision',revision,'previous',previous_revision,'version',version,'kind',kind,
            'month',to_char(month,'YYYY-MM'),'assignmentId',assignment_id,'assignmentSource',assignment_source,
            'personId',person_id,'unit',unit,'days',days,'absenceCoverage',absence_revision,'operator',operator_name,
            'recordedAt',to_char(published_second AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS') ||
                CASE WHEN published_nanosecond=0 THEN '' ELSE '.'||rtrim(lpad(published_nanosecond::text,9,'0'),'0') END || 'Z',
            'dates',CASE WHEN date_count IS NOT NULL THEN coalesce((SELECT jsonb_agg(d.actual_date ORDER BY d.ordinal)
                FROM worktime.publication_date d WHERE (d.instance_id,d.revision)=(p.instance_id,p.revision)),'[]') END));
    IF mismatches>0 THEN RAISE EXCEPTION 'worktime.publication.fact reconciliation (rows): %',mismatches; END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE worktime.publication
    ALTER COLUMN assignment_source SET NOT NULL, ALTER COLUMN person_id SET NOT NULL, ALTER COLUMN unit SET NOT NULL,
    ALTER COLUMN days SET NOT NULL, ALTER COLUMN operator_name SET NOT NULL,
    ALTER COLUMN published_second SET NOT NULL, ALTER COLUMN published_nanosecond SET NOT NULL,
    ADD CHECK (unit='DAY' AND days>=0 AND published_nanosecond BETWEEN 0 AND 999999999),
    ADD CHECK (date_count IS NULL OR date_count=0 OR date_count=days),
    ADD CHECK ((version=1)=(previous_revision IS NULL)),
    ADD FOREIGN KEY(instance_id,previous_revision) REFERENCES worktime.publication(instance_id,revision),
    ADD FOREIGN KEY(instance_id,absence_revision) REFERENCES worktime.publication(instance_id,revision),
    DROP COLUMN fact;
CREATE TRIGGER immutable_publication_date BEFORE UPDATE OR DELETE ON worktime.publication_date
    FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON worktime.publication_date TO chnhcm_app;

-- +goose Down
SELECT 1/0;
