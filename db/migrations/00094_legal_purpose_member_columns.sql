-- +goose Up
-- One member belongs to one source, even when another source uses its revision.
ALTER TABLE organization.legal_purpose_member
    ADD COLUMN purpose_role text,
    ADD COLUMN member_kind text,
    ADD COLUMN basis text,
    ADD COLUMN target_id uuid,
    ADD COLUMN require_bu boolean,
    ADD COLUMN require_location boolean;

-- +goose StatementBegin
DO $$
DECLARE
    problems text;
    mismatches bigint;
BEGIN
    WITH invalid(field) AS (
        SELECT 'fact' FROM organization.legal_purpose_member WHERE jsonb_typeof(fact) <> 'object'
        UNION ALL
        SELECT 'fact.' || key FROM organization.legal_purpose_member
        CROSS JOIN LATERAL jsonb_object_keys(CASE WHEN jsonb_typeof(fact)='object' THEN fact END) key
        WHERE key <> ALL (ARRAY['id','revision','from','until','kind','role','basis','target','requireBU','requireLocation'])
        UNION ALL
        SELECT 'fact.' || field FROM organization.legal_purpose_member m
        CROSS JOIN LATERAL (VALUES
            ('id', m.fact->'id' IS DISTINCT FROM to_jsonb(m.record_id)),
            ('revision', m.fact->'revision' IS DISTINCT FROM to_jsonb(m.revision)),
            ('from', m.fact->'from' IS DISTINCT FROM to_jsonb(lower(m.period))),
            ('until', m.fact->'until' IS DISTINCT FROM to_jsonb(upper(m.period))),
            ('role', jsonb_typeof(m.fact->'role') IS DISTINCT FROM 'string' OR m.fact->>'role' NOT IN
                ('employer','receiver','signatory','payroll','withholding','contribution','payment','cost')),
            ('kind', jsonb_typeof(m.fact->'kind') IS DISTINCT FROM 'string' OR m.fact->>'kind' NOT IN ('declaration','bu','location')),
            ('basis', jsonb_typeof(m.fact->'basis') IS DISTINCT FROM 'string' OR m.fact->>'basis'=''),
            ('target', CASE WHEN m.fact->>'kind' IN ('bu','location') THEN
                 jsonb_typeof(m.fact->'target') IS DISTINCT FROM 'string' OR m.fact->>'target' !~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
                 ELSE m.fact ? 'target' END),
            ('requireBU', m.fact ? 'requireBU' AND (jsonb_typeof(m.fact->'requireBU') <> 'boolean'
                 OR (m.fact->>'kind'<>'declaration' AND m.fact->'requireBU'='true'::jsonb))),
            ('requireLocation', m.fact ? 'requireLocation' AND (jsonb_typeof(m.fact->'requireLocation') <> 'boolean'
                 OR (m.fact->>'kind'<>'declaration' AND m.fact->'requireLocation'='true'::jsonb)))
        ) checks(field, bad)
        WHERE jsonb_typeof(m.fact)='object' AND bad
    )
    SELECT string_agg(format('%s=%s', field, n), ', ' ORDER BY field) INTO problems
    FROM (SELECT field, count(*) n FROM invalid GROUP BY field) counts;
    IF problems IS NOT NULL THEN
        RAISE EXCEPTION 'organization.legal_purpose_member: %', problems;
    END IF;

    ALTER TABLE organization.legal_purpose_member DISABLE TRIGGER immutable_member;
    WITH written AS (
        UPDATE organization.legal_purpose_member SET
            purpose_role=fact->>'role', member_kind=fact->>'kind', basis=fact->>'basis',
            target_id=(fact->>'target')::uuid, require_bu=(fact->>'requireBU')::boolean,
            require_location=(fact->>'requireLocation')::boolean
        RETURNING instance_id, owner_id, version, record_id, revision, period, purpose_role,
                  member_kind, basis, target_id, require_bu, require_location
    )
    SELECT count(*) INTO mismatches
    FROM organization.legal_purpose_member old FULL JOIN written w USING(instance_id,owner_id,version,record_id)
    WHERE old.record_id IS NULL OR w.record_id IS NULL OR old.fact IS DISTINCT FROM
        jsonb_strip_nulls(jsonb_build_object('id',w.record_id,'revision',w.revision,
            'from',lower(w.period),'until',upper(w.period),'role',w.purpose_role,'kind',w.member_kind,
            'basis',w.basis,'target',w.target_id,'requireBU',w.require_bu,'requireLocation',w.require_location));
    IF mismatches <> 0 THEN
        RAISE EXCEPTION 'organization.legal_purpose_member.fact: reconciliation mismatches=%', mismatches;
    END IF;
    ALTER TABLE organization.legal_purpose_member ENABLE TRIGGER immutable_member;
END $$;
-- +goose StatementEnd

ALTER TABLE organization.legal_purpose_member
    ALTER COLUMN purpose_role SET NOT NULL, ALTER COLUMN member_kind SET NOT NULL, ALTER COLUMN basis SET NOT NULL,
    ADD CONSTRAINT legal_purpose_member_target CHECK (
        (member_kind='declaration' AND target_id IS NULL) OR
        (member_kind IN ('bu','location') AND target_id IS NOT NULL AND NOT coalesce(require_bu,false) AND NOT coalesce(require_location,false))),
    DROP COLUMN fact;

-- +goose Down
-- Published members are immutable. Restore from a pre-upgrade backup.
SELECT 1/0;
