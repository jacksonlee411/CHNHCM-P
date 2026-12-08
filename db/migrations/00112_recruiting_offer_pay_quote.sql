-- +goose Up
ALTER TABLE recruiting.published_terms
    ADD COLUMN quote_amount text,
    ADD COLUMN quote_currency text,
    ADD COLUMN quote_frequency text,
    ADD CONSTRAINT complete_offer_quote CHECK (
        num_nonnulls(quote_amount,quote_currency,quote_frequency)=0 OR
        (num_nonnulls(quote_amount,quote_currency,quote_frequency)=3 AND
         quote_amount ~ '^(0|[1-9][0-9]*)(\.[0-9]+)?$' AND quote_currency ~ '^[A-Z]{3}$' AND
         quote_frequency IN ('MONTH','YEAR','DAY','HOUR','ONCE'))
    );

ALTER TABLE access.offer_grant DROP CONSTRAINT offer_grant_action_check,
    ADD CONSTRAINT offer_grant_scoped_action CHECK (action IN ('read','issue','accept','release','reserve','read_quote'));

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION recruiting.published_value(t recruiting.published_terms) RETURNS jsonb
LANGUAGE sql STABLE AS $$
    SELECT jsonb_strip_nulls(jsonb_build_object(
        'number',t.offer_number, 'person',t.person_ref, 'employer',t.employer_ref, 'department',t.department_ref,
        'job',t.job_ref, 'position',t.position_ref, 'arrival',t.arrival_day, 'reserveFrom',t.reserve_from,
        'lastDay',t.last_day, 'reservationRequired',t.reservation_required, 'personName',t.person_name,
        'employerName',t.employer_name))
        || CASE WHEN t.quote_amount IS NULL THEN '{}'::jsonb
                ELSE jsonb_build_object('quote', jsonb_build_object('amount',t.quote_amount,
                        'currency',t.quote_currency,'frequency',t.quote_frequency)) END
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
CREATE OR REPLACE FUNCTION recruiting.record_terms(i uuid, offer_key uuid, rev uuid, form jsonb) RETURNS void
LANGUAGE sql VOLATILE AS $$
    WITH saved AS (
        INSERT INTO recruiting.published_terms(instance_id,offer_id,revision,employer_adoption_is_list,
            offer_number, person_ref, employer_ref, department_ref, job_ref, position_ref, arrival_day, reserve_from,
        last_day, reservation_required, person_name, employer_name, quote_amount, quote_currency, quote_frequency)
        SELECT i,offer_key,rev,jsonb_typeof(form->'employerAdoption')='array',
            (form->>'number'), (form->>'person')::uuid, (form->>'employer')::uuid, (form->>'department')::uuid,
        (form->>'job')::uuid, (form->>'position')::uuid, (form->>'arrival')::date, (form->>'reserveFrom')::date,
        (form->>'lastDay')::date, (form->>'reservationRequired')::boolean, (form->>'personName'),
        (form->>'employerName'), form#>>'{quote,amount}', form#>>'{quote,currency}', form#>>'{quote,frequency}'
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

-- +goose Down
SELECT 1/0;
