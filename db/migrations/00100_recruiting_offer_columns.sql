-- +goose Up
LOCK TABLE recruiting.offer, recruiting.offer_revised_terms, recruiting.offer_segment IN ACCESS EXCLUSIVE MODE;

-- The issued header can survive with only a sparse published form in older ledgers.
-- A revision without its own published terms reads exactly the issued form.
-- +goose StatementBegin
CREATE FUNCTION pg_temp.offer_term_errors(doc jsonb) RETURNS SETOF text
LANGUAGE sql IMMUTABLE AS $$
SELECT '<object>' WHERE jsonb_typeof(doc) IS DISTINCT FROM 'object'
    UNION ALL
    SELECT j.key FROM jsonb_each(CASE WHEN jsonb_typeof(doc)='object' THEN doc END) j
    WHERE j.key<>ALL(ARRAY['number','person','employer','department','job','position','arrival','reserveFrom','lastDay','reservationRequired','personName','employerName','employerAdoption']::text[]) OR CASE
        WHEN j.key=ANY(ARRAY['person','employer','department','job','position']::text[]) THEN jsonb_typeof(j.value) IS DISTINCT FROM 'string' OR j.value#>>'{}' !~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
        WHEN j.key=ANY(ARRAY['arrival','reserveFrom','lastDay']::text[]) THEN jsonb_typeof(j.value) IS DISTINCT FROM 'string' OR j.value#>>'{}' !~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}$' OR NOT pg_input_is_valid(j.value#>>'{}','date')
        WHEN j.key=ANY(ARRAY['reservationRequired']::text[]) THEN jsonb_typeof(j.value) IS DISTINCT FROM 'boolean'
        WHEN j.key='employerAdoption' THEN jsonb_typeof(j.value) NOT IN ('array','null')
        ELSE jsonb_typeof(j.value) IS DISTINCT FROM 'string' END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION pg_temp.offer_legal_errors(doc jsonb) RETURNS SETOF text
LANGUAGE sql IMMUTABLE AS $$
SELECT '<object>' WHERE jsonb_typeof(doc) IS DISTINCT FROM 'object'
    UNION ALL
    SELECT j.key FROM jsonb_each(CASE WHEN jsonb_typeof(doc)='object' THEN doc END) j
    WHERE j.key<>ALL(ARRAY['from','until','entityName','entityVersion','entityRevision','purposeVersion','declaration','bindings']::text[]) OR CASE
        WHEN j.key=ANY(ARRAY['entityVersion','entityRevision','purposeVersion','declaration']::text[]) THEN jsonb_typeof(j.value) IS DISTINCT FROM 'string' OR j.value#>>'{}' !~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
        WHEN j.key=ANY(ARRAY['from','until']::text[]) THEN jsonb_typeof(j.value) IS DISTINCT FROM 'string' OR j.value#>>'{}' !~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}$' OR NOT pg_input_is_valid(j.value#>>'{}','date')
        WHEN j.key='bindings' THEN jsonb_typeof(j.value) NOT IN ('array','null')
        ELSE jsonb_typeof(j.value) IS DISTINCT FROM 'string' END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION pg_temp.offer_segment_errors(doc jsonb) RETURNS SETOF text
LANGUAGE sql IMMUTABLE AS $$
SELECT '<object>' WHERE jsonb_typeof(doc) IS DISTINCT FROM 'object'
    UNION ALL
    SELECT j.key FROM jsonb_each(CASE WHEN jsonb_typeof(doc)='object' THEN doc END) j
    WHERE j.key<>ALL(ARRAY['from','until','successionSource','handoverSource','quotaSource','quotaRevision','recruitingCoverage','departmentId','jobId','positionName','positionSource','positionRevision','replenishmentSource','coverageSource','departmentName','jobName','policyVersion','policy','departmentSource','departmentRevision','jobSource','jobRevision','position','seats']::text[]) OR CASE
        WHEN j.key=ANY(ARRAY['successionSource','handoverSource','quotaSource','quotaRevision','recruitingCoverage','departmentId','jobId','positionSource','positionRevision','replenishmentSource','coverageSource']::text[]) THEN jsonb_typeof(j.value) IS DISTINCT FROM 'string' OR j.value#>>'{}' !~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
        WHEN j.key=ANY(ARRAY['from','until']::text[]) THEN jsonb_typeof(j.value) IS DISTINCT FROM 'string' OR j.value#>>'{}' !~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}$' OR NOT pg_input_is_valid(j.value#>>'{}','date')
        WHEN j.key=ANY(ARRAY['seats']::text[]) THEN jsonb_typeof(j.value) IS DISTINCT FROM 'number' OR NOT pg_input_is_valid(j.value#>>'{}','integer')
        ELSE jsonb_typeof(j.value) IS DISTINCT FROM 'string' END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$ DECLARE problems text;
BEGIN
    WITH forms(origin,row_id,doc) AS (
        SELECT 'offer.terms',ctid,terms FROM recruiting.offer UNION ALL
        SELECT 'offer_revised_terms.terms',ctid,terms FROM recruiting.offer_revised_terms
    ), periods AS (
        SELECT f.*,p.value AS period FROM forms f CROSS JOIN LATERAL
        jsonb_array_elements(CASE WHEN jsonb_typeof(doc->'employerAdoption')='array' THEN doc->'employerAdoption' END) p
    ), invalid(field,row_id) AS (
        SELECT origin||'.'||bad,row_id FROM forms CROSS JOIN LATERAL pg_temp.offer_term_errors(doc) bad
        UNION ALL SELECT origin||'.employerAdoption.'||bad,row_id FROM periods CROSS JOIN LATERAL pg_temp.offer_legal_errors(period) bad
        UNION ALL SELECT origin||'.employerAdoption.bindings',row_id FROM periods CROSS JOIN LATERAL
            jsonb_array_elements(CASE WHEN jsonb_typeof(period->'bindings')='array' THEN period->'bindings' END) b
            WHERE jsonb_typeof(b.value)<>'string' OR b.value#>>'{}' !~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
        UNION ALL SELECT 'offer_segment.adoption.'||bad,s.ctid FROM recruiting.offer_segment s
            CROSS JOIN LATERAL pg_temp.offer_segment_errors(adoption) bad
        UNION ALL SELECT 'offer_segment.adoption.from',ctid FROM recruiting.offer_segment
            WHERE adoption ? 'from' AND lower(period)::text IS DISTINCT FROM adoption->>'from'
        UNION ALL SELECT 'offer_segment.adoption.until',ctid FROM recruiting.offer_segment
            WHERE adoption ? 'until' AND upper(period)::text IS DISTINCT FROM adoption->>'until'
    ) SELECT string_agg(field||'='||cnt,', ' ORDER BY field) INTO problems FROM
        (SELECT field,count(DISTINCT row_id) cnt FROM invalid GROUP BY field) counts;
    IF problems IS NOT NULL THEN RAISE EXCEPTION 'recruiting unmapped fields (rows): %',problems; END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE recruiting.offer ADD COLUMN issued_in xid8 NOT NULL DEFAULT pg_current_xact_id();
ALTER TABLE recruiting.offer_revision ADD COLUMN issued_in xid8 NOT NULL DEFAULT pg_current_xact_id();
CREATE TABLE recruiting.published_terms (
    issued_in xid8 NOT NULL DEFAULT pg_current_xact_id(),
    instance_id uuid NOT NULL, offer_id uuid NOT NULL, terms_id uuid NOT NULL DEFAULT gen_random_uuid(),
    revision uuid, employer_adoption_is_list boolean,
    offer_number text,
    person_ref uuid,
    employer_ref uuid,
    department_ref uuid,
    job_ref uuid,
    position_ref uuid,
    arrival_day date,
    reserve_from date,
    last_day date,
    reservation_required boolean,
    person_name text,
    employer_name text,
    PRIMARY KEY (instance_id,offer_id,terms_id),
    UNIQUE NULLS NOT DISTINCT (instance_id,offer_id,revision),
    FOREIGN KEY (instance_id,offer_id) REFERENCES recruiting.offer,
    FOREIGN KEY (instance_id,offer_id,revision) REFERENCES recruiting.offer_revision(instance_id,offer_id,version)
);
CREATE TABLE recruiting.offer_legal_period (
    instance_id uuid NOT NULL, offer_id uuid NOT NULL, terms_id uuid NOT NULL, ordinal integer NOT NULL CHECK(ordinal>0),
    bindings_is_list boolean,
    valid_from date,
    valid_until date,
    entity_name text,
    entity_version uuid,
    entity_revision uuid,
    purpose_version uuid,
    declaration_ref uuid,
    PRIMARY KEY (instance_id,offer_id,terms_id,ordinal),
    FOREIGN KEY (instance_id,offer_id,terms_id) REFERENCES recruiting.published_terms
);
CREATE TABLE recruiting.offer_legal_binding (
    instance_id uuid NOT NULL, offer_id uuid NOT NULL, terms_id uuid NOT NULL, period_ordinal integer NOT NULL,
    ordinal integer NOT NULL CHECK(ordinal>0), binding_id uuid NOT NULL,
    PRIMARY KEY (instance_id,offer_id,terms_id,period_ordinal,ordinal),
    FOREIGN KEY (instance_id,offer_id,terms_id,period_ordinal) REFERENCES recruiting.offer_legal_period
);
ALTER TABLE recruiting.offer_segment
    ADD COLUMN has_from boolean NOT NULL DEFAULT false,
    ADD COLUMN has_until boolean NOT NULL DEFAULT false,
    ADD COLUMN succession_source uuid,
    ADD COLUMN handover_source uuid,
    ADD COLUMN quota_source uuid,
    ADD COLUMN quota_revision uuid,
    ADD COLUMN recruiting_coverage uuid,
    ADD COLUMN department_id uuid,
    ADD COLUMN job_id uuid,
    ADD COLUMN position_name text,
    ADD COLUMN position_source uuid,
    ADD COLUMN position_revision uuid,
    ADD COLUMN replenishment_source uuid,
    ADD COLUMN coverage_source uuid,
    ADD COLUMN department_name text,
    ADD COLUMN job_name text,
    ADD COLUMN policy_version text,
    ADD COLUMN policy_revision text,
    ADD COLUMN department_source text,
    ADD COLUMN department_revision text,
    ADD COLUMN job_source text,
    ADD COLUMN job_revision text,
    ADD COLUMN position_ref text,
    ADD COLUMN seats integer;

-- +goose StatementBegin
CREATE FUNCTION recruiting.published_value(t recruiting.published_terms) RETURNS jsonb
LANGUAGE sql STABLE AS $$
    SELECT jsonb_strip_nulls(jsonb_build_object(
        'number',t.offer_number, 'person',t.person_ref, 'employer',t.employer_ref, 'department',t.department_ref,
        'job',t.job_ref, 'position',t.position_ref, 'arrival',t.arrival_day, 'reserveFrom',t.reserve_from,
        'lastDay',t.last_day, 'reservationRequired',t.reservation_required, 'personName',t.person_name,
        'employerName',t.employer_name))
        || CASE WHEN t.employer_adoption_is_list IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('employerAdoption',
            CASE WHEN t.employer_adoption_is_list THEN coalesce((SELECT jsonb_agg(
                jsonb_strip_nulls(jsonb_build_object(
                    'from',p.valid_from, 'until',p.valid_until, 'entityName',p.entity_name, 'entityVersion',p.entity_version,
        'entityRevision',p.entity_revision, 'purposeVersion',p.purpose_version, 'declaration',p.declaration_ref))
                || CASE WHEN p.bindings_is_list IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('bindings',
                    CASE WHEN p.bindings_is_list THEN coalesce((SELECT jsonb_agg(b.binding_id ORDER BY b.ordinal)
                        FROM recruiting.offer_legal_binding b WHERE (b.instance_id,b.offer_id,b.terms_id,b.period_ordinal)
                        =(p.instance_id,p.offer_id,p.terms_id,p.ordinal)),'[]') END) END ORDER BY p.ordinal)
                FROM recruiting.offer_legal_period p WHERE (p.instance_id,p.offer_id,p.terms_id)
                =(t.instance_id,t.offer_id,t.terms_id)),'[]') END) END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION recruiting.reservation_value(s recruiting.offer_segment) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
    SELECT jsonb_strip_nulls(jsonb_build_object(
        'from',CASE WHEN s.has_from THEN lower(s.period) END,'until',CASE WHEN s.has_until THEN upper(s.period) END,
        'successionSource',s.succession_source, 'handoverSource',s.handover_source, 'quotaSource',s.quota_source,
        'quotaRevision',s.quota_revision, 'recruitingCoverage',s.recruiting_coverage,
        'departmentId',s.department_id, 'jobId',s.job_id, 'positionName',s.position_name,
        'positionSource',s.position_source, 'positionRevision',s.position_revision,
        'replenishmentSource',s.replenishment_source, 'coverageSource',s.coverage_source,
        'departmentName',s.department_name, 'jobName',s.job_name, 'policyVersion',s.policy_version,
        'policy',s.policy_revision, 'departmentSource',s.department_source,
        'departmentRevision',s.department_revision, 'jobSource',s.job_source, 'jobRevision',s.job_revision,
        'position',s.position_ref, 'seats',s.seats))
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION recruiting.record_terms(i uuid, offer_key uuid, rev uuid, form jsonb) RETURNS void
LANGUAGE sql VOLATILE AS $$
    WITH saved AS (
        INSERT INTO recruiting.published_terms(instance_id,offer_id,revision,employer_adoption_is_list,
            offer_number, person_ref, employer_ref, department_ref, job_ref, position_ref, arrival_day, reserve_from,
        last_day, reservation_required, person_name, employer_name)
        SELECT i,offer_key,rev,jsonb_typeof(form->'employerAdoption')='array',
            (form->>'number'), (form->>'person')::uuid, (form->>'employer')::uuid, (form->>'department')::uuid,
        (form->>'job')::uuid, (form->>'position')::uuid, (form->>'arrival')::date, (form->>'reserveFrom')::date,
        (form->>'lastDay')::date, (form->>'reservationRequired')::boolean, (form->>'personName'),
        (form->>'employerName')
        RETURNING terms_id
    ), members AS (
        SELECT saved.terms_id,a.doc,a.ordinal::integer FROM saved CROSS JOIN LATERAL
            jsonb_array_elements(CASE WHEN jsonb_typeof(form->'employerAdoption')='array' THEN form->'employerAdoption' END)
            WITH ORDINALITY a(doc,ordinal)
    ), saved_periods AS (
        INSERT INTO recruiting.offer_legal_period(instance_id,offer_id,terms_id,ordinal,bindings_is_list,
            valid_from, valid_until, entity_name, entity_version, entity_revision, purpose_version, declaration_ref)
        SELECT i,offer_key,terms_id,ordinal,jsonb_typeof(doc->'bindings')='array',
            (doc->>'from')::date, (doc->>'until')::date, (doc->>'entityName'), (doc->>'entityVersion')::uuid,
        (doc->>'entityRevision')::uuid, (doc->>'purposeVersion')::uuid, (doc->>'declaration')::uuid FROM members
        RETURNING terms_id,ordinal
    )
    INSERT INTO recruiting.offer_legal_binding(instance_id,offer_id,terms_id,period_ordinal,ordinal,binding_id)
        SELECT i,offer_key,p.terms_id,p.ordinal,b.ordinal::integer,b.id::uuid FROM saved_periods p
        JOIN members m USING(terms_id,ordinal) CROSS JOIN LATERAL
            jsonb_array_elements_text(CASE WHEN jsonb_typeof(m.doc->'bindings')='array' THEN m.doc->'bindings' END)
            WITH ORDINALITY b(id,ordinal)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$ BEGIN
    PERFORM recruiting.record_terms(instance_id,id,NULL,terms) FROM recruiting.offer;
    PERFORM recruiting.record_terms(instance_id,offer_id,version,terms) FROM recruiting.offer_revised_terms;
END $$;
-- +goose StatementEnd
ALTER TABLE recruiting.offer_segment DISABLE TRIGGER immutable_fact;
UPDATE recruiting.offer_segment SET
    (has_from,has_until,succession_source, handover_source, quota_source, quota_revision, recruiting_coverage, department_id,
        job_id, position_name, position_source, position_revision, replenishment_source, coverage_source,
        department_name, job_name, policy_version, policy_revision, department_source, department_revision,
        job_source, job_revision, position_ref, seats) =
    (adoption ? 'from',adoption ? 'until',(adoption->>'successionSource')::uuid, (adoption->>'handoverSource')::uuid,
        (adoption->>'quotaSource')::uuid, (adoption->>'quotaRevision')::uuid,
        (adoption->>'recruitingCoverage')::uuid, (adoption->>'departmentId')::uuid, (adoption->>'jobId')::uuid,
        (adoption->>'positionName'), (adoption->>'positionSource')::uuid, (adoption->>'positionRevision')::uuid,
        (adoption->>'replenishmentSource')::uuid, (adoption->>'coverageSource')::uuid,
        (adoption->>'departmentName'), (adoption->>'jobName'), (adoption->>'policyVersion'), (adoption->>'policy'),
        (adoption->>'departmentSource'), (adoption->>'departmentRevision'), (adoption->>'jobSource'),
        (adoption->>'jobRevision'), (adoption->>'position'), (adoption->>'seats')::integer);
ALTER TABLE recruiting.offer_segment ENABLE TRIGGER immutable_fact;

-- +goose StatementBegin
DO $$ DECLARE problems text;
BEGIN
    WITH invalid(field) AS (
        SELECT 'offer.terms' FROM recruiting.offer o LEFT JOIN recruiting.published_terms t
          ON (t.instance_id,t.offer_id)=(o.instance_id,o.id) AND t.revision IS NULL
          WHERE t.terms_id IS NULL OR recruiting.published_value(t) IS DISTINCT FROM o.terms
        UNION ALL SELECT 'offer_revised_terms.terms' FROM recruiting.offer_revised_terms o LEFT JOIN recruiting.published_terms t
          ON (t.instance_id,t.offer_id,t.revision)=(o.instance_id,o.offer_id,o.version)
          WHERE t.terms_id IS NULL OR recruiting.published_value(t) IS DISTINCT FROM o.terms
        UNION ALL SELECT 'offer_segment.adoption' FROM recruiting.offer_segment s
          WHERE recruiting.reservation_value(s) IS DISTINCT FROM s.adoption
    ) SELECT string_agg(field||'='||cnt,', ' ORDER BY field) INTO problems FROM
        (SELECT field,count(*) cnt FROM invalid GROUP BY field) counts;
    IF problems IS NOT NULL THEN RAISE EXCEPTION 'recruiting reconciliation (rows): %',problems; END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE recruiting.offer DROP COLUMN terms;
DROP TABLE recruiting.offer_revised_terms;
ALTER TABLE recruiting.offer_segment DROP COLUMN adoption;

-- +goose StatementBegin
CREATE FUNCTION recruiting.seal_term_evidence() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_TABLE_NAME='published_terms' THEN
        IF NEW.revision IS NULL THEN
            IF EXISTS(SELECT FROM recruiting.offer o WHERE (o.instance_id,o.id)=(NEW.instance_id,NEW.offer_id)
                AND o.issued_in=pg_current_xact_id()) THEN RETURN NEW; END IF;
        ELSIF EXISTS(SELECT FROM recruiting.offer_revision r WHERE (r.instance_id,r.offer_id,r.version)=(NEW.instance_id,NEW.offer_id,NEW.revision)
                AND r.issued_in=pg_current_xact_id()) THEN RETURN NEW;
        END IF;
    ELSIF TG_TABLE_NAME='offer_segment' THEN
        IF EXISTS(SELECT FROM recruiting.offer_revision r WHERE (r.instance_id,r.offer_id,r.version)=(NEW.instance_id,NEW.offer_id,NEW.version)
                AND r.issued_in=pg_current_xact_id()) THEN RETURN NEW; END IF;
    ELSIF EXISTS(SELECT FROM recruiting.published_terms t WHERE (t.instance_id,t.offer_id,t.terms_id)=(NEW.instance_id,NEW.offer_id,NEW.terms_id)
                AND t.issued_in=pg_current_xact_id()) THEN RETURN NEW;
    END IF;
    RAISE EXCEPTION 'published offer terms already sealed';
END $$;
-- +goose StatementEnd
CREATE TRIGGER seal_original BEFORE INSERT ON recruiting.offer_segment FOR EACH ROW EXECUTE FUNCTION recruiting.seal_term_evidence();
CREATE TRIGGER seal_original BEFORE INSERT ON recruiting.published_terms FOR EACH ROW EXECUTE FUNCTION recruiting.seal_term_evidence();
CREATE TRIGGER seal_original BEFORE INSERT ON recruiting.offer_legal_period FOR EACH ROW EXECUTE FUNCTION recruiting.seal_term_evidence();
CREATE TRIGGER seal_original BEFORE INSERT ON recruiting.offer_legal_binding FOR EACH ROW EXECUTE FUNCTION recruiting.seal_term_evidence();
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON recruiting.published_terms FOR EACH ROW EXECUTE FUNCTION recruiting.immutable_fact();
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON recruiting.offer_legal_period FOR EACH ROW EXECUTE FUNCTION recruiting.immutable_fact();
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON recruiting.offer_legal_binding FOR EACH ROW EXECUTE FUNCTION recruiting.immutable_fact();
GRANT SELECT,INSERT ON recruiting.published_terms,recruiting.offer_legal_period,recruiting.offer_legal_binding TO chnhcm_app;

DROP FUNCTION pg_temp.offer_term_errors(jsonb), pg_temp.offer_legal_errors(jsonb), pg_temp.offer_segment_errors(jsonb);

-- +goose Down
SELECT 1/0;
