-- +goose Up
-- Hold the same table lock through inventory, per-source backfill and reconciliation.
ALTER TABLE personnel.document_payload
    ADD COLUMN document_name text,
    ADD COLUMN issuing_country text,
    ADD COLUMN issuer text,
    ADD COLUMN issue_date date,
    ADD COLUMN expiry_date date,
    ADD COLUMN issuing_country_id uuid,
    ADD COLUMN issuing_country_source_version uuid,
    ADD COLUMN issuing_country_record_id uuid,
    ADD COLUMN issuing_country_revision uuid,
    ADD COLUMN issuing_country_adoption_date date;

-- +goose StatementBegin
DO $$
DECLARE
    problems text;
BEGIN
    -- Optional attributes can be absent. A chosen country has five required
    -- members. Report only field names and row counts, never document values.
    WITH objects(field, doc, allowed, required) AS (
        SELECT 'attributes', attributes,
               ARRAY['documentName','issuingCountry','issuer','issueDate','expiryDate'], false
        FROM personnel.document_payload
        UNION ALL
        SELECT 'issuing_country_adoption', issuing_country_adoption,
               ARRAY['id','sourceVersion','recordId','revision','date'], true
        FROM personnel.document_payload WHERE issuing_country_adoption IS NOT NULL
    ), members AS (
        SELECT field, key, doc->key AS value, doc->>key AS raw, key = ANY(allowed) AS known
        FROM objects CROSS JOIN LATERAL (
            SELECT jsonb_object_keys(CASE WHEN jsonb_typeof(doc) = 'object' THEN doc END)
            UNION
            SELECT unnest(allowed) WHERE required AND jsonb_typeof(doc) = 'object'
        ) keys(key)
    ), invalid(field) AS (
        SELECT field FROM objects WHERE jsonb_typeof(doc) IS DISTINCT FROM 'object'
        UNION ALL
        SELECT field || '.' || key FROM members
        WHERE NOT known OR jsonb_typeof(value) IS DISTINCT FROM 'string'
           OR CASE
                WHEN key IN ('issueDate','expiryDate','date') THEN
                    raw !~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}$' OR NOT pg_input_is_valid(raw, 'date')
                WHEN field = 'issuing_country_adoption' THEN
                    raw !~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
                ELSE false
              END
        UNION ALL
        SELECT 'attributes.issuingCountry (adopted display)' FROM personnel.document_payload
        WHERE issuing_country_adoption IS NOT NULL AND nullif(attributes->>'issuingCountry','') IS NULL
        UNION ALL
        SELECT 'attributes.expiryDate (term)' FROM personnel.document_payload
        WHERE attributes ? 'expiryDate' AND (long_term OR attributes->>'expiryDate' < attributes->>'issueDate')
    )
    SELECT string_agg(format('%s=%s', field, n), ', ' ORDER BY field) INTO problems
    FROM (SELECT field, count(*) AS n FROM invalid GROUP BY field) counts;
    IF problems IS NOT NULL THEN
        RAISE EXCEPTION 'personnel.document_payload unmapped fields (rows): %', problems;
    END IF;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
DECLARE
    source_mismatches bigint;
    attribute_mismatches bigint;
    adoption_mismatches bigint;
BEGIN
    -- The base scan sees the pre-update snapshot. RETURNING supplies exactly
    -- the rows written by this statement, including their new typed values.
    WITH written AS (
        UPDATE personnel.document_payload SET
            document_name = attributes->>'documentName',
            issuing_country = attributes->>'issuingCountry',
            issuer = attributes->>'issuer',
            issue_date = (attributes->>'issueDate')::date,
            expiry_date = (attributes->>'expiryDate')::date,
            issuing_country_id = (issuing_country_adoption->>'id')::uuid,
            issuing_country_source_version = (issuing_country_adoption->>'sourceVersion')::uuid,
            issuing_country_record_id = (issuing_country_adoption->>'recordId')::uuid,
            issuing_country_revision = (issuing_country_adoption->>'revision')::uuid,
            issuing_country_adoption_date = (issuing_country_adoption->>'date')::date
        RETURNING instance_id, person_id, version, item_id, revision, ordinal, kind, number, long_term, is_primary, occupied,
                  document_name, issuing_country, issuer, issue_date, expiry_date, issuing_country_id,
                  issuing_country_source_version, issuing_country_record_id, issuing_country_revision, issuing_country_adoption_date
    )
    SELECT count(*) FILTER (WHERE o.item_id IS NULL OR w.item_id IS NULL OR
               (o.revision,o.ordinal,o.kind,o.number,o.long_term,o.is_primary,o.occupied) IS DISTINCT FROM
               (w.revision,w.ordinal,w.kind,w.number,w.long_term,w.is_primary,w.occupied)),
           count(*) FILTER (WHERE o.attributes IS DISTINCT FROM jsonb_strip_nulls(jsonb_build_object(
               'documentName',w.document_name, 'issuingCountry',w.issuing_country, 'issuer',w.issuer,
               'issueDate',w.issue_date, 'expiryDate',w.expiry_date))),
           count(*) FILTER (WHERE o.issuing_country_adoption IS DISTINCT FROM
               CASE WHEN w.issuing_country_id IS NOT NULL THEN jsonb_build_object(
                   'id',w.issuing_country_id, 'sourceVersion',w.issuing_country_source_version,
                   'recordId',w.issuing_country_record_id, 'revision',w.issuing_country_revision,
                   'date',w.issuing_country_adoption_date) END)
    INTO source_mismatches, attribute_mismatches, adoption_mismatches
    FROM personnel.document_payload o FULL JOIN written w USING (instance_id, person_id, version, item_id);
    IF source_mismatches <> 0 OR attribute_mismatches <> 0 OR adoption_mismatches <> 0 THEN
        RAISE EXCEPTION 'personnel.document_payload reconciliation (rows): source=%, attributes=%, issuing_country_adoption=%',
            source_mismatches, attribute_mismatches, adoption_mismatches;
    END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE personnel.document_payload
    ADD CONSTRAINT document_country_adoption_complete CHECK (
        num_nonnulls(issuing_country_id, issuing_country_source_version, issuing_country_record_id,
                     issuing_country_revision, issuing_country_adoption_date) IN (0,5)
        AND (issuing_country_id IS NULL OR nullif(issuing_country,'') IS NOT NULL)
    ),
    ADD CONSTRAINT document_dates CHECK (
        expiry_date IS NULL OR (NOT long_term AND (issue_date IS NULL OR expiry_date >= issue_date))
    ),
    DROP COLUMN attributes,
    DROP COLUMN issuing_country_adoption;

-- +goose Down
SELECT 1/0;
