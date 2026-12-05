-- +goose Up
LOCK TABLE personnel.identity_payload, personnel.profile_item_payload, personnel.source,
    personnel.terminal, personnel.history_query IN ACCESS EXCLUSIVE MODE;

-- Validate object members before any typed conversion. Report field and affected rows only.
-- +goose StatementBegin
CREATE FUNCTION pg_temp.profile_invalid(doc jsonb, allowed text[], required_keys text[]) RETURNS SETOF text
LANGUAGE sql IMMUTABLE AS $$
    SELECT '<object>' WHERE jsonb_typeof(doc) IS DISTINCT FROM 'object'
    UNION
    SELECT key FROM (
        SELECT jsonb_object_keys(CASE WHEN jsonb_typeof(doc)='object' THEN doc END) AS key
        UNION SELECT unnest(required_keys)
    ) members
    WHERE NOT key=ANY(allowed) OR CASE
        WHEN key IN ('parents','sources') THEN jsonb_typeof(doc->key) IS DISTINCT FROM 'array'
        WHEN key='versions' THEN jsonb_typeof(doc->key) IS DISTINCT FROM 'object'
        WHEN key='confirmed' THEN jsonb_typeof(doc->key) IS DISTINCT FROM 'boolean'
        WHEN key IN ('candidateDigest','materialDigest') THEN jsonb_typeof(doc->key) IS DISTINCT FROM 'string'
            OR ((doc->>key) !~ '^[0-9a-f]{64}$' AND NOT (key='candidateDigest' AND doc->>key=''))
        WHEN key='status' THEN jsonb_typeof(doc->key) IS DISTINCT FROM 'number' OR NOT pg_input_is_valid(doc->>key,'integer')
        ELSE jsonb_typeof(doc->key) IS DISTINCT FROM 'string' OR CASE
            WHEN key=ANY(ARRAY['awardDate','birthDate','date','familyBirthDate','issuedOn','validFrom','validUntil']::text[]) THEN
                doc->>key !~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}$' OR NOT pg_input_is_valid(doc->>key,'date')
            WHEN key IN ('startMonth','endMonth') THEN
                doc->>key !~ '^[0-9]{4}-[0-9]{2}$' OR NOT pg_input_is_valid((doc->>key)||'-01','date')
            WHEN key IN ('id','revision','sourceVersion','recordId','through') THEN doc->>key !~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
            WHEN key=ANY(ARRAY['addressPrimary','bankPrimary','emergency','highestDegree','highestEducation','indefinite']::text[]) THEN doc->>key NOT IN ('yes','no')
            ELSE false END
        END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$
DECLARE problems text;
BEGIN
    WITH invalid(identity,field) AS (
        SELECT p.ctid,'identity_payload.basic.'||bad FROM personnel.identity_payload p
        CROSS JOIN LATERAL pg_temp.profile_invalid(basic,ARRAY['formerName','birthDate','gender','maritalStatus','nationality','ethnicity','nativePlace','birthPlace','householdCategory','householdNature','politicalStatus']::text[],ARRAY[]::text[]) bad
        UNION ALL
        SELECT p.ctid,'identity_payload.nationality_adoption.'||bad FROM personnel.identity_payload p
        CROSS JOIN LATERAL pg_temp.profile_invalid(nationality_adoption,ARRAY['id','sourceVersion','recordId','revision','date']::text[],ARRAY['id','sourceVersion','recordId','revision','date']::text[]) bad WHERE nationality_adoption IS NOT NULL
        UNION ALL
        SELECT p.ctid,'source.decision.'||bad FROM personnel.source p
        CROSS JOIN LATERAL pg_temp.profile_invalid(decision,ARRAY['oldNumber','newNumber','reason','decisionRef','validUntil']::text[],ARRAY['oldNumber','newNumber','reason','decisionRef']::text[]) bad WHERE decision IS NOT NULL
        UNION ALL
        SELECT p.ctid,'terminal.fault.'||bad FROM personnel.terminal p
        CROSS JOIN LATERAL pg_temp.profile_invalid(fault,ARRAY['status','code','field','message']::text[],ARRAY['status','code','field','message']::text[]) bad WHERE fault IS NOT NULL
        UNION ALL
        SELECT p.ctid,'source.verification.'||bad FROM personnel.source p
        CROSS JOIN LATERAL pg_temp.profile_invalid(verification,ARRAY['confirmed','candidateDigest','materialDigest'],
            ARRAY['confirmed','candidateDigest','materialDigest']) bad WHERE verification IS NOT NULL
        UNION ALL
        SELECT p.ctid,'profile_item_payload.fields.'||bad FROM personnel.profile_item_payload p
        CROSS JOIN LATERAL pg_temp.profile_invalid(fields,CASE section
            WHEN 'addresses' THEN ARRAY['addressType','addressCountry','province','area','street','postalCode','addressPrimary']::text[]
            WHEN 'family' THEN ARRAY['familyName','relationship','familyBirthDate','employer','familyJob','familyPhone','familyEmail','emergency']::text[]
            WHEN 'education' THEN ARRAY['educationType','school','major','educationLevel','degree','studyMode','educationPath','startMonth','endMonth','completion','awardDate','highestEducation','highestDegree']::text[]
            WHEN 'credentials' THEN ARRAY['credentialKind','credentialName','credentialLevel','specialty','certificateNumber','awardingBody','issuedOn','validFrom','validUntil','indefinite']::text[]
            WHEN 'bankAccounts' THEN ARRAY['bankName','branchName','accountHolder','accountNumber','currency','bankPrimary']::text[]
            WHEN 'health' THEN ARRAY['healthSummary']::text[] END,ARRAY[]::text[]) bad
        UNION ALL
        SELECT ctid,'profile_item_payload.adoptions' FROM personnel.profile_item_payload
        WHERE jsonb_typeof(adoptions) IS DISTINCT FROM 'object' OR
            (section<>'addresses' AND adoptions<>'{}') OR
            CASE WHEN jsonb_typeof(adoptions)='object' THEN adoptions-ARRAY['addressCountry','province','area']<>'{}' END
        UNION ALL
        SELECT p.ctid,'profile_item_payload.adoptions.'||position||'.'||bad FROM personnel.profile_item_payload p
        CROSS JOIN LATERAL jsonb_each(CASE WHEN jsonb_typeof(adoptions)='object' THEN adoptions END) a(position,place)
        CROSS JOIN LATERAL pg_temp.profile_invalid(place,ARRAY['id','sourceVersion','recordId','revision','date','parents'],
            ARRAY['id','sourceVersion','recordId','revision','date']) bad
        UNION ALL
        SELECT p.ctid,'profile_item_payload.adoptions.'||position||'.parents.'||bad FROM personnel.profile_item_payload p
        CROSS JOIN LATERAL jsonb_each(CASE WHEN jsonb_typeof(adoptions)='object' THEN adoptions END) a(position,place)
        CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(place->'parents')='array' THEN place->'parents' END) parent
        CROSS JOIN LATERAL pg_temp.profile_invalid(parent,ARRAY['id','sourceVersion'],ARRAY['id','sourceVersion']) bad
        UNION ALL
        SELECT p.ctid,'history_query.scope.'||bad FROM personnel.history_query p
        CROSS JOIN LATERAL pg_temp.profile_invalid(scope,ARRAY['sources','versions','through']::text[],ARRAY['sources','versions']::text[]) bad
        UNION ALL
        SELECT p.ctid,'history_query.scope.sources' FROM personnel.history_query p
        CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(scope->'sources')='array' THEN scope->'sources' END) v
        WHERE jsonb_typeof(v)<>'string'
        UNION ALL
        SELECT p.ctid,'history_query.scope.versions' FROM personnel.history_query p
        CROSS JOIN LATERAL jsonb_each(CASE WHEN jsonb_typeof(scope->'versions')='object' THEN scope->'versions' END) grp
        WHERE jsonb_typeof(grp.value)<>'object' OR EXISTS (SELECT FROM jsonb_each(
            CASE WHEN jsonb_typeof(grp.value)='object' THEN grp.value END) v WHERE jsonb_typeof(v.value)<>'boolean')
    )
    SELECT string_agg(format('%s=%s',field,n),', ' ORDER BY field) INTO problems
    FROM (SELECT field,count(DISTINCT identity) n FROM invalid GROUP BY field) counts;
    IF problems IS NOT NULL THEN RAISE EXCEPTION 'personnel unmapped fields (rows): %',problems; END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE personnel.identity_payload
    ADD COLUMN former_name text,
    ADD COLUMN birth_date date,
    ADD COLUMN gender text,
    ADD COLUMN marital_status text,
    ADD COLUMN nationality text,
    ADD COLUMN ethnicity text,
    ADD COLUMN native_place text,
    ADD COLUMN birth_place text,
    ADD COLUMN household_category text,
    ADD COLUMN household_nature text,
    ADD COLUMN political_status text,
    ADD COLUMN nationality_id uuid,
    ADD COLUMN nationality_source_version uuid,
    ADD COLUMN nationality_record_id uuid,
    ADD COLUMN nationality_revision uuid,
    ADD COLUMN nationality_adoption_date date;

ALTER TABLE personnel.source
    ADD COLUMN previous_number text,
    ADD COLUMN assigned_number text,
    ADD COLUMN number_change_reason text,
    ADD COLUMN number_decision_ref text,
    ADD COLUMN number_valid_until date,
    ADD COLUMN verification_confirmed boolean,
    ADD COLUMN verification_candidate_digest bytea,
    ADD COLUMN verification_material_digest bytea;

ALTER TABLE personnel.terminal
    ADD COLUMN fault_status integer,
    ADD COLUMN fault_code text,
    ADD COLUMN fault_field text,
    ADD COLUMN fault_message text;

ALTER TABLE personnel.profile_item_payload
    ADD COLUMN address_type text,
    ADD COLUMN address_country text,
    ADD COLUMN province text,
    ADD COLUMN area text,
    ADD COLUMN street text,
    ADD COLUMN postal_code text,
    ADD COLUMN address_primary boolean,
    ADD COLUMN family_name text,
    ADD COLUMN relationship text,
    ADD COLUMN family_birth_date date,
    ADD COLUMN employer text,
    ADD COLUMN family_job text,
    ADD COLUMN family_phone text,
    ADD COLUMN family_email text,
    ADD COLUMN emergency boolean,
    ADD COLUMN education_type text,
    ADD COLUMN school text,
    ADD COLUMN major text,
    ADD COLUMN education_level text,
    ADD COLUMN degree text,
    ADD COLUMN study_mode text,
    ADD COLUMN education_path text,
    ADD COLUMN start_month date,
    ADD COLUMN end_month date,
    ADD COLUMN completion text,
    ADD COLUMN award_date date,
    ADD COLUMN highest_education boolean,
    ADD COLUMN highest_degree boolean,
    ADD COLUMN credential_kind text,
    ADD COLUMN credential_name text,
    ADD COLUMN credential_level text,
    ADD COLUMN specialty text,
    ADD COLUMN certificate_number text,
    ADD COLUMN awarding_body text,
    ADD COLUMN issued_on date,
    ADD COLUMN valid_from date,
    ADD COLUMN valid_until date,
    ADD COLUMN indefinite boolean,
    ADD COLUMN bank_name text,
    ADD COLUMN branch_name text,
    ADD COLUMN account_holder text,
    ADD COLUMN account_number text,
    ADD COLUMN currency text,
    ADD COLUMN bank_primary boolean,
    ADD COLUMN health_summary text;
ALTER TABLE personnel.history_query
    ADD COLUMN through_version uuid;

-- +goose StatementBegin
CREATE FUNCTION personnel.basic_fields(p personnel.identity_payload) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
    SELECT jsonb_strip_nulls(jsonb_build_object(
        'formerName',p.former_name, 'birthDate',p.birth_date, 'gender',p.gender,
        'maritalStatus',p.marital_status, 'nationality',p.nationality, 'ethnicity',p.ethnicity,
        'nativePlace',p.native_place, 'birthPlace',p.birth_place, 'householdCategory',p.household_category,
        'householdNature',p.household_nature, 'politicalStatus',p.political_status))
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION personnel.nationality_reference(p personnel.identity_payload) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE WHEN p.nationality_id IS NOT NULL THEN jsonb_strip_nulls(jsonb_build_object(
        'id',p.nationality_id, 'sourceVersion',p.nationality_source_version,
        'recordId',p.nationality_record_id, 'revision',p.nationality_revision,
        'date',p.nationality_adoption_date)) END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION personnel.renumber_decision(p personnel.source) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE WHEN p.previous_number IS NOT NULL THEN jsonb_strip_nulls(jsonb_build_object(
        'oldNumber',p.previous_number, 'newNumber',p.assigned_number, 'reason',p.number_change_reason,
        'decisionRef',p.number_decision_ref, 'validUntil',p.number_valid_until)) END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION personnel.source_verification(p personnel.source) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE WHEN p.verification_confirmed IS NOT NULL THEN jsonb_build_object(
        'confirmed',p.verification_confirmed,'candidateDigest',encode(p.verification_candidate_digest,'hex'),
        'materialDigest',encode(p.verification_material_digest,'hex')) END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION personnel.rejection_fields(p personnel.terminal) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE WHEN p.fault_status IS NOT NULL THEN jsonb_strip_nulls(jsonb_build_object(
        'status',p.fault_status, 'code',p.fault_code, 'field',p.fault_field, 'message',p.fault_message)) END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION personnel.item_fields(p personnel.profile_item_payload) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE p.section
    WHEN 'addresses' THEN jsonb_strip_nulls(jsonb_build_object(
        'addressType',p.address_type, 'addressCountry',p.address_country, 'province',p.province,
        'area',p.area, 'street',p.street, 'postalCode',p.postal_code, 'addressPrimary',CASE p.address_primary
        WHEN true THEN 'yes' WHEN false THEN 'no' END))
    WHEN 'family' THEN jsonb_strip_nulls(jsonb_build_object(
        'familyName',p.family_name, 'relationship',p.relationship, 'familyBirthDate',p.family_birth_date,
        'employer',p.employer, 'familyJob',p.family_job, 'familyPhone',p.family_phone,
        'familyEmail',p.family_email, 'emergency',CASE p.emergency WHEN true THEN 'yes' WHEN false THEN 'no'
        END))
    WHEN 'education' THEN jsonb_strip_nulls(jsonb_build_object(
        'educationType',p.education_type, 'school',p.school, 'major',p.major,
        'educationLevel',p.education_level, 'degree',p.degree, 'studyMode',p.study_mode,
        'educationPath',p.education_path, 'startMonth',to_char(p.start_month,'YYYY-MM'),
        'endMonth',to_char(p.end_month,'YYYY-MM'), 'completion',p.completion, 'awardDate',p.award_date,
        'highestEducation',CASE p.highest_education WHEN true THEN 'yes' WHEN false THEN 'no' END,
        'highestDegree',CASE p.highest_degree WHEN true THEN 'yes' WHEN false THEN 'no' END))
    WHEN 'credentials' THEN jsonb_strip_nulls(jsonb_build_object(
        'credentialKind',p.credential_kind, 'credentialName',p.credential_name,
        'credentialLevel',p.credential_level, 'specialty',p.specialty,
        'certificateNumber',p.certificate_number, 'awardingBody',p.awarding_body, 'issuedOn',p.issued_on,
        'validFrom',p.valid_from, 'validUntil',p.valid_until, 'indefinite',CASE p.indefinite WHEN true THEN
        'yes' WHEN false THEN 'no' END))
    WHEN 'bankAccounts' THEN jsonb_strip_nulls(jsonb_build_object(
        'bankName',p.bank_name, 'branchName',p.branch_name, 'accountHolder',p.account_holder,
        'accountNumber',p.account_number, 'currency',p.currency, 'bankPrimary',CASE p.bank_primary WHEN true
        THEN 'yes' WHEN false THEN 'no' END))
    WHEN 'health' THEN jsonb_strip_nulls(jsonb_build_object(
        'healthSummary',p.health_summary))
    END
$$;
-- +goose StatementEnd

CREATE TABLE personnel.address_place_adoption (
    instance_id uuid NOT NULL, person_id uuid NOT NULL, version uuid NOT NULL, item_id uuid NOT NULL,
    position text NOT NULL CHECK (position IN ('addressCountry','province','area')),
    place_id uuid NOT NULL, place_source_version uuid NOT NULL, place_record_id uuid NOT NULL,
    place_revision uuid NOT NULL, adoption_date date NOT NULL, has_parent_list boolean NOT NULL,
    PRIMARY KEY(instance_id,person_id,version,item_id,position),
    FOREIGN KEY(instance_id,person_id,version,item_id) REFERENCES personnel.profile_item_payload ON DELETE CASCADE
);
CREATE TABLE personnel.address_place_parent (
    instance_id uuid NOT NULL, person_id uuid NOT NULL, version uuid NOT NULL, item_id uuid NOT NULL,
    position text NOT NULL, ordinal integer NOT NULL CHECK (ordinal>0), parent_id uuid NOT NULL, parent_source uuid NOT NULL,
    PRIMARY KEY(instance_id,person_id,version,item_id,position,ordinal),
    FOREIGN KEY(instance_id,person_id,version,item_id,position) REFERENCES personnel.address_place_adoption ON DELETE CASCADE
);
CREATE TABLE personnel.history_query_source (
    ref uuid NOT NULL REFERENCES personnel.history_query ON DELETE CASCADE, ordinal integer NOT NULL CHECK(ordinal>0),
    source_name text NOT NULL, PRIMARY KEY(ref,ordinal)
);
CREATE TABLE personnel.history_query_version_set (
    ref uuid NOT NULL REFERENCES personnel.history_query ON DELETE CASCADE, source_name text NOT NULL,
    PRIMARY KEY(ref,source_name)
);
CREATE TABLE personnel.history_query_version (
    ref uuid NOT NULL, source_name text NOT NULL, version_ref text NOT NULL, included boolean NOT NULL,
    PRIMARY KEY(ref,source_name,version_ref),
    FOREIGN KEY(ref,source_name) REFERENCES personnel.history_query_version_set ON DELETE CASCADE
);
GRANT SELECT,INSERT ON personnel.address_place_adoption,personnel.address_place_parent,
    personnel.history_query_source,personnel.history_query_version_set,personnel.history_query_version TO chnhcm_app;
-- +goose StatementBegin
CREATE FUNCTION personnel.item_place_references(p personnel.profile_item_payload) RETURNS jsonb
LANGUAGE sql STABLE AS $$
    SELECT coalesce(jsonb_object_agg(a.position, jsonb_strip_nulls(jsonb_build_object(
        'id',a.place_id,'sourceVersion',a.place_source_version,'recordId',a.place_record_id,'revision',a.place_revision,
        'date',a.adoption_date,'parents',CASE WHEN a.has_parent_list THEN coalesce((
            SELECT jsonb_agg(jsonb_build_object('id',b.parent_id,'sourceVersion',b.parent_source) ORDER BY b.ordinal)
            FROM personnel.address_place_parent b WHERE (b.instance_id,b.person_id,b.version,b.item_id,b.position)=
                (a.instance_id,a.person_id,a.version,a.item_id,a.position)),'[]') END))), '{}')
    FROM personnel.address_place_adoption a WHERE (a.instance_id,a.person_id,a.version,a.item_id)=
        (p.instance_id,p.person_id,p.version,p.item_id)
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION personnel.history_selection(p personnel.history_query) RETURNS jsonb
LANGUAGE sql STABLE AS $$
    SELECT jsonb_strip_nulls(jsonb_build_object('through',p.through_version,
        'sources',coalesce((SELECT jsonb_agg(s.source_name ORDER BY s.ordinal) FROM personnel.history_query_source s WHERE s.ref=p.ref),'[]'),
        'versions',coalesce((SELECT jsonb_object_agg(s.source_name,coalesce((
            SELECT jsonb_object_agg(v.version_ref,v.included) FROM personnel.history_query_version v
            WHERE (v.ref,v.source_name)=(s.ref,s.source_name)),'{}'))
            FROM personnel.history_query_version_set s WHERE s.ref=p.ref),'{}')))
$$;
-- +goose StatementEnd

UPDATE personnel.identity_payload SET
    former_name=(basic->>'formerName'), birth_date=(basic->>'birthDate')::date, gender=(basic->>'gender'),
    marital_status=(basic->>'maritalStatus'), nationality=(basic->>'nationality'),
    ethnicity=(basic->>'ethnicity'), native_place=(basic->>'nativePlace'),
    birth_place=(basic->>'birthPlace'), household_category=(basic->>'householdCategory'),
    household_nature=(basic->>'householdNature'), political_status=(basic->>'politicalStatus'),
    nationality_id=(nationality_adoption->>'id')::uuid,
    nationality_source_version=(nationality_adoption->>'sourceVersion')::uuid,
    nationality_record_id=(nationality_adoption->>'recordId')::uuid,
    nationality_revision=(nationality_adoption->>'revision')::uuid,
    nationality_adoption_date=(nationality_adoption->>'date')::date;
UPDATE personnel.source SET
    previous_number=(decision->>'oldNumber'), assigned_number=(decision->>'newNumber'),
    number_change_reason=(decision->>'reason'), number_decision_ref=(decision->>'decisionRef'),
    number_valid_until=(decision->>'validUntil')::date WHERE decision IS NOT NULL;
UPDATE personnel.source SET verification_confirmed=(verification->>'confirmed')::boolean,
    verification_candidate_digest=decode(verification->>'candidateDigest','hex'),
    verification_material_digest=decode(verification->>'materialDigest','hex') WHERE verification IS NOT NULL;
UPDATE personnel.terminal SET
    fault_status=(fault->>'status')::integer, fault_code=(fault->>'code'), fault_field=(fault->>'field'),
    fault_message=(fault->>'message') WHERE fault IS NOT NULL;
UPDATE personnel.profile_item_payload SET
    address_type=(fields->>'addressType'), address_country=(fields->>'addressCountry'),
    province=(fields->>'province'), area=(fields->>'area'), street=(fields->>'street'),
    postal_code=(fields->>'postalCode'), address_primary=((fields->>'addressPrimary')='yes') WHERE section='addresses';
UPDATE personnel.profile_item_payload SET
    family_name=(fields->>'familyName'), relationship=(fields->>'relationship'),
    family_birth_date=(fields->>'familyBirthDate')::date, employer=(fields->>'employer'),
    family_job=(fields->>'familyJob'), family_phone=(fields->>'familyPhone'),
    family_email=(fields->>'familyEmail'), emergency=((fields->>'emergency')='yes') WHERE section='family';
UPDATE personnel.profile_item_payload SET
    education_type=(fields->>'educationType'), school=(fields->>'school'), major=(fields->>'major'),
    education_level=(fields->>'educationLevel'), degree=(fields->>'degree'),
    study_mode=(fields->>'studyMode'), education_path=(fields->>'educationPath'),
    start_month=((fields->>'startMonth')||'-01')::date, end_month=((fields->>'endMonth')||'-01')::date,
    completion=(fields->>'completion'), award_date=(fields->>'awardDate')::date,
    highest_education=((fields->>'highestEducation')='yes'),
    highest_degree=((fields->>'highestDegree')='yes') WHERE section='education';
UPDATE personnel.profile_item_payload SET
    credential_kind=(fields->>'credentialKind'), credential_name=(fields->>'credentialName'),
    credential_level=(fields->>'credentialLevel'), specialty=(fields->>'specialty'),
    certificate_number=(fields->>'certificateNumber'), awarding_body=(fields->>'awardingBody'),
    issued_on=(fields->>'issuedOn')::date, valid_from=(fields->>'validFrom')::date,
    valid_until=(fields->>'validUntil')::date, indefinite=((fields->>'indefinite')='yes') WHERE section='credentials';
UPDATE personnel.profile_item_payload SET
    bank_name=(fields->>'bankName'), branch_name=(fields->>'branchName'),
    account_holder=(fields->>'accountHolder'), account_number=(fields->>'accountNumber'),
    currency=(fields->>'currency'), bank_primary=((fields->>'bankPrimary')='yes') WHERE section='bankAccounts';
UPDATE personnel.profile_item_payload SET
    health_summary=(fields->>'healthSummary') WHERE section='health';

INSERT INTO personnel.address_place_adoption
SELECT instance_id,person_id,version,item_id,position,(place->>'id')::uuid,(place->>'sourceVersion')::uuid,
    (place->>'recordId')::uuid,(place->>'revision')::uuid,(place->>'date')::date,place ? 'parents'
FROM personnel.profile_item_payload p CROSS JOIN jsonb_each(p.adoptions) a(position,place);
INSERT INTO personnel.address_place_parent
SELECT instance_id,person_id,version,item_id,position,b.ordinal,(parent->>'id')::uuid,(parent->>'sourceVersion')::uuid
FROM personnel.profile_item_payload p CROSS JOIN jsonb_each(p.adoptions) a(position,place)
CROSS JOIN jsonb_array_elements(place->'parents') WITH ORDINALITY b(parent,ordinal);
UPDATE personnel.history_query SET through_version=(scope->>'through')::uuid;
INSERT INTO personnel.history_query_source SELECT ref,ordinal,source_name FROM personnel.history_query
CROSS JOIN jsonb_array_elements_text(scope->'sources') WITH ORDINALITY s(source_name,ordinal);
INSERT INTO personnel.history_query_version_set SELECT ref,source_name FROM personnel.history_query
CROSS JOIN jsonb_object_keys(scope->'versions') s(source_name);
INSERT INTO personnel.history_query_version SELECT ref,source_name,version_ref,included::boolean FROM personnel.history_query
CROSS JOIN jsonb_each(scope->'versions') s(source_name,versions) CROSS JOIN jsonb_each_text(versions) v(version_ref,included);
-- +goose StatementBegin
DO $$
DECLARE problems text;
BEGIN
    WITH invalid(identity,field) AS (
        SELECT p.ctid,'identity_payload.basic reconciliation' FROM personnel.identity_payload p
        WHERE p.basic IS DISTINCT FROM personnel.basic_fields(p)
        UNION ALL
        SELECT p.ctid,'identity_payload.nationality_adoption reconciliation' FROM personnel.identity_payload p
        WHERE p.nationality_adoption IS DISTINCT FROM personnel.nationality_reference(p)
        UNION ALL
        SELECT p.ctid,'source.verification reconciliation' FROM personnel.source p
        WHERE personnel.source_verification(p) IS DISTINCT FROM p.verification
        UNION ALL
        SELECT p.ctid,'source.decision reconciliation' FROM personnel.source p
        WHERE p.decision IS DISTINCT FROM personnel.renumber_decision(p)
        UNION ALL
        SELECT p.ctid,'terminal.fault reconciliation' FROM personnel.terminal p
        WHERE p.fault IS DISTINCT FROM personnel.rejection_fields(p)
        UNION ALL
        SELECT p.ctid,'profile_item_payload.fields reconciliation' FROM personnel.profile_item_payload p
        WHERE p.fields IS DISTINCT FROM personnel.item_fields(p)
        UNION ALL
        SELECT p.ctid,'profile_item_payload.adoptions reconciliation' FROM personnel.profile_item_payload p
        WHERE p.adoptions IS DISTINCT FROM personnel.item_place_references(p)
        UNION ALL
        SELECT p.ctid,'history_query.scope reconciliation' FROM personnel.history_query p
        WHERE p.scope IS DISTINCT FROM personnel.history_selection(p)
    )
    SELECT string_agg(format('%s=%s',field,n),', ' ORDER BY field) INTO problems
    FROM (SELECT field,count(DISTINCT identity) n FROM invalid GROUP BY field) counts;
    IF problems IS NOT NULL THEN RAISE EXCEPTION 'personnel unmapped fields (rows): %',problems; END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE personnel.identity_payload
    ADD CHECK (num_nonnulls(nationality_id,nationality_source_version,nationality_record_id,nationality_revision,nationality_adoption_date) IN (0,5));
ALTER TABLE personnel.source
    ADD CHECK (num_nonnulls(verification_confirmed,verification_candidate_digest,verification_material_digest) IN (0,3)
        AND length(verification_candidate_digest) IN (0,32) AND length(verification_material_digest)=32),
    ADD CHECK (num_nonnulls(previous_number,assigned_number,number_change_reason,number_decision_ref) IN (0,4) AND (number_valid_until IS NULL OR previous_number IS NOT NULL));
ALTER TABLE personnel.terminal
    ADD CHECK (num_nonnulls(fault_status,fault_code,fault_field,fault_message) IN (0,4));
ALTER TABLE personnel.profile_item_payload
    ADD CHECK (section='addresses' OR num_nonnulls(address_type,address_country,province,area,street,postal_code,address_primary)=0),
    ADD CHECK (section='family' OR num_nonnulls(family_name,relationship,family_birth_date,employer,family_job,family_phone,family_email,emergency)=0),
    ADD CHECK (section='education' OR num_nonnulls(education_type,school,major,education_level,degree,study_mode,education_path,start_month,end_month,completion,award_date,highest_education,highest_degree)=0),
    ADD CHECK (section='credentials' OR num_nonnulls(credential_kind,credential_name,credential_level,specialty,certificate_number,awarding_body,issued_on,valid_from,valid_until,indefinite)=0),
    ADD CHECK (section='bankAccounts' OR num_nonnulls(bank_name,branch_name,account_holder,account_number,currency,bank_primary)=0),
    ADD CHECK (section='health' OR num_nonnulls(health_summary)=0);
ALTER TABLE personnel.profile_item_payload ADD COLUMN issued_in xid8 NOT NULL DEFAULT pg_current_xact_id();
ALTER TABLE personnel.history_query ADD COLUMN issued_in xid8 NOT NULL DEFAULT pg_current_xact_id();
-- +goose StatementBegin
CREATE FUNCTION personnel.seal_profile_child() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_TABLE_NAME IN ('address_place_adoption','address_place_parent') THEN
        IF EXISTS(SELECT FROM personnel.profile_item_payload p
            WHERE (p.instance_id,p.person_id,p.version,p.item_id)=(NEW.instance_id,NEW.person_id,NEW.version,NEW.item_id)
            AND p.issued_in=pg_current_xact_id()) THEN RETURN NEW; END IF;
    ELSE
        IF EXISTS(SELECT FROM personnel.history_query q WHERE q.ref=NEW.ref AND q.issued_in=pg_current_xact_id()) THEN RETURN NEW; END IF;
    END IF;
    RAISE EXCEPTION 'personnel original already sealed';
END $$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$ DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['address_place_adoption','address_place_parent','history_query_source',
        'history_query_version_set','history_query_version'] LOOP
        EXECUTE format('CREATE TRIGGER seal_original BEFORE INSERT ON personnel.%I FOR EACH ROW EXECUTE FUNCTION personnel.seal_profile_child()',t);
    END LOOP;
END $$;
-- +goose StatementEnd
ALTER TABLE personnel.identity_payload
    DROP COLUMN basic,
    DROP COLUMN nationality_adoption;
ALTER TABLE personnel.source
    DROP COLUMN decision,
    DROP COLUMN verification;
ALTER TABLE personnel.terminal
    DROP COLUMN fault;
ALTER TABLE personnel.profile_item_payload
    DROP COLUMN fields,
    DROP COLUMN adoptions;
ALTER TABLE personnel.history_query
    DROP COLUMN scope;

CREATE UNIQUE INDEX person_address_primary ON personnel.profile_item_payload(instance_id,person_id,version) WHERE section='addresses' AND address_primary;
CREATE UNIQUE INDEX person_highest_education ON personnel.profile_item_payload(instance_id,person_id,version) WHERE section='education' AND highest_education;
CREATE UNIQUE INDEX person_highest_degree ON personnel.profile_item_payload(instance_id,person_id,version) WHERE section='education' AND highest_degree;
CREATE UNIQUE INDEX person_bank_number ON personnel.profile_item_payload(instance_id,person_id,version,bank_name,
    (translate(account_number,'abcdefghijklmnopqrstuvwxyz ','ABCDEFGHIJKLMNOPQRSTUVWXYZ'))) WHERE section='bankAccounts';
CREATE UNIQUE INDEX person_bank_primary ON personnel.profile_item_payload(instance_id,person_id,version) WHERE section='bankAccounts' AND bank_primary;

DROP FUNCTION pg_temp.profile_invalid(jsonb,text[],text[]);

-- +goose Down
SELECT 1/0;
