-- +goose Up
-- Keep original source, receipt and event identities locked through comparison and retirement.
LOCK TABLE staffing.quota, staffing.quota_source, staffing.quota_terminal, staffing.quota_outbox IN ACCESS EXCLUSIVE MODE;

ALTER TABLE staffing.quota_source
 ADD COLUMN null_records boolean NOT NULL DEFAULT false,
 ADD COLUMN position_source uuid,
 ADD COLUMN operator_subject uuid,
 ADD COLUMN operator_name text,
 ADD COLUMN operator_login text,
 ADD COLUMN operator_kind text,
 ADD COLUMN operator_evidence text,
 ADD COLUMN has_operator_name boolean NOT NULL DEFAULT true,
 ADD COLUMN has_operator_login boolean NOT NULL DEFAULT true;

CREATE TABLE staffing.quota_source_record (
 instance_id uuid NOT NULL, object_id uuid NOT NULL, source_id uuid NOT NULL,
 ordinal integer NOT NULL CHECK (ordinal>0), record_id uuid NOT NULL, revision uuid NOT NULL,
 effective_date date NOT NULL, amount bigint CHECK(amount>=0), reason text NOT NULL,
 audit_source uuid NOT NULL, audit_action text NOT NULL, audit_subject uuid NOT NULL,
 -- Go emits RFC3339Nano. Preserve the original offset and sub-microsecond digits.
 audit_time_original text NOT NULL, audit_name text NOT NULL, audit_login text, audit_kind text,
 PRIMARY KEY(instance_id,object_id,source_id,record_id),
 UNIQUE(instance_id,object_id,source_id,ordinal),
 FOREIGN KEY(instance_id,object_id,source_id) REFERENCES staffing.quota_source
);
CREATE TABLE staffing.quota_original_source (
 instance_id uuid NOT NULL, position_id uuid NOT NULL, source_id uuid NOT NULL, source_no bigint NOT NULL,
 previous_source uuid, submission_id uuid NOT NULL, subject_id uuid NOT NULL, position_source uuid NOT NULL,
 action text NOT NULL, reason text NOT NULL, operator_name text NOT NULL, recorded_at timestamptz NOT NULL,
 target_record uuid NOT NULL, previous_date date NOT NULL, effective_date date NOT NULL,
 previous_quantity integer, new_quantity integer, recorded_at_original text NOT NULL,
 PRIMARY KEY(instance_id,position_id,source_id),
 FOREIGN KEY(instance_id,position_id,source_id) REFERENCES staffing.quota_source
);
CREATE TABLE staffing.quota_original_record (
 instance_id uuid NOT NULL, position_id uuid NOT NULL, source_id uuid NOT NULL, ordinal integer NOT NULL CHECK(ordinal>0),
 record_id uuid NOT NULL, revision uuid NOT NULL, period daterange NOT NULL, quantity integer,
 reason text NOT NULL, operator_name text NOT NULL, recorded_at timestamptz NOT NULL, recorded_at_original text NOT NULL,
 PRIMARY KEY(instance_id,position_id,source_id,record_id), UNIQUE(instance_id,position_id,source_id,ordinal),
 FOREIGN KEY(instance_id,position_id,source_id) REFERENCES staffing.quota_original_source
);

ALTER TABLE staffing.quota_outbox
 ADD COLUMN event_type text, ADD COLUMN submission_id uuid, ADD COLUMN target_kind text,
 ADD COLUMN target_id uuid, ADD COLUMN quota_id uuid, ADD COLUMN action text;
ALTER TABLE staffing.quota_terminal
 ADD COLUMN has_changes boolean NOT NULL DEFAULT false,
 ADD COLUMN result_kind text, ADD COLUMN outcome text, ADD COLUMN result_action text,
 ADD COLUMN object_id uuid, ADD COLUMN source_version uuid, ADD COLUMN selected_record uuid,
 ADD COLUMN selected_revision uuid, ADD COLUMN deleted_record uuid, ADD COLUMN deleted_revision uuid,
 ADD COLUMN original_source uuid, ADD COLUMN position_id uuid, ADD COLUMN department_id uuid,
 ADD COLUMN replayed boolean, ADD COLUMN failure_status integer, ADD COLUMN failure_code text,
 ADD COLUMN failure_field text, ADD COLUMN failure_message text;
CREATE TABLE staffing.quota_terminal_change (
 instance_id uuid NOT NULL, subject_id uuid NOT NULL, submission_id uuid NOT NULL, ordinal integer NOT NULL CHECK(ordinal>0),
 target_kind text NOT NULL, target_id uuid NOT NULL, quota_id uuid, source_version uuid, record_id uuid,
 PRIMARY KEY(instance_id,subject_id,submission_id,ordinal),
 FOREIGN KEY(instance_id,subject_id,submission_id) REFERENCES staffing.quota_terminal DEFERRABLE INITIALLY DEFERRED
);

-- Validate before casting. Report field names and affected parent rows without including business values.
-- ! requires a key, ? permits an explicit null. A required nullable key has both.
-- +goose StatementBegin
CREATE FUNCTION pg_temp.quota_invalid(doc jsonb, fields jsonb) RETURNS SETOF text LANGUAGE plpgsql AS $$
DECLARE k text; v jsonb; typ text; raw text; valid boolean;
BEGIN
 IF jsonb_typeof(doc) IS DISTINCT FROM 'object' THEN RETURN NEXT '(object)'; RETURN; END IF;
 FOR k IN SELECT jsonb_object_keys(doc) EXCEPT SELECT jsonb_object_keys(fields) LOOP RETURN NEXT k; END LOOP;
 FOR k,typ IN SELECT * FROM jsonb_each_text(fields) LOOP
  v := doc->k; raw := doc->>k;
  IF v IS NULL THEN valid := strpos(typ,'!')=0;
  ELSIF v='null'::jsonb THEN valid := strpos(typ,'?')>0;
  ELSE
   typ:=rtrim(typ,'?!');
   valid := CASE typ WHEN 'object' THEN jsonb_typeof(v)='object' WHEN 'array' THEN jsonb_typeof(v)='array'
    WHEN 'text' THEN jsonb_typeof(v)='string' WHEN 'boolean' THEN jsonb_typeof(v)='boolean'
    WHEN 'bigint' THEN jsonb_typeof(v)='number' AND pg_input_is_valid(raw,'bigint')
    WHEN 'integer' THEN jsonb_typeof(v)='number' AND pg_input_is_valid(raw,'integer')
    WHEN 'uuid' THEN jsonb_typeof(v)='string' AND pg_input_is_valid(raw,'uuid')
    WHEN 'date' THEN jsonb_typeof(v)='string' AND pg_input_is_valid(raw,'date')
    WHEN 'timestamptz' THEN jsonb_typeof(v)='string' AND pg_input_is_valid(raw,'timestamptz')
    WHEN 'daterange' THEN jsonb_typeof(v)='string' AND pg_input_is_valid(raw,'daterange')
    ELSE false END;
  END IF;
  IF NOT valid THEN RETURN NEXT k; END IF;
 END LOOP;
END $$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$
DECLARE problems text;
BEGIN
 WITH documents AS (
  SELECT instance_id,object_id,source_id,'quota_source.snapshot' AS field,snapshot AS doc,
    '{"quotaId":"uuid!","positionId":"uuid","departmentId":"uuid","positionSource":"uuid","sourceVersion":"uuid!","sourceNumber":"bigint!","records":"array?!","originalSource":"object","originalRecords":"array"}'::jsonb AS fields FROM staffing.quota_source
  UNION ALL SELECT instance_id,object_id,source_id,'quota_source.operator',operator,
    '{"subjectId":"uuid","displayName":"text?","login":"text?","kind":"text","identityEvidence":"text"}' FROM staffing.quota_source
  UNION ALL SELECT instance_id,object_id,source_id,'quota_source.snapshot.records',r,
    '{"recordId":"uuid!","revision":"uuid!","effectiveDate":"date!","quota":"bigint?!","reason":"text!","audit":"object!"}'
    FROM staffing.quota_source CROSS JOIN LATERAL jsonb_array_elements(CASE jsonb_typeof(snapshot->'records') WHEN 'array' THEN snapshot->'records' END) r
  UNION ALL SELECT instance_id,object_id,source_id,'quota_source.snapshot.records.audit',r->'audit',
    '{"sourceVersion":"uuid!","action":"text!","subjectId":"uuid!","recordedAt":"timestamptz!","displayName":"text!","login":"text","identityKind":"text"}'
    FROM staffing.quota_source CROSS JOIN LATERAL jsonb_array_elements(CASE jsonb_typeof(snapshot->'records') WHEN 'array' THEN snapshot->'records' END) r
  UNION ALL SELECT instance_id,object_id,source_id,'quota_source.snapshot.originalSource',snapshot->'originalSource',
    '{"instance_id":"uuid!","position_id":"uuid!","source_id":"uuid!","source_no":"bigint!","previous_source":"uuid?!","submission_id":"uuid!","subject_id":"uuid!","position_source":"uuid!","action":"text!","reason":"text!","operator_name":"text!","recorded_at":"timestamptz!","target_record":"uuid!","previous_date":"date!","effective_date":"date!","previous_quantity":"integer?!","new_quantity":"integer?!"}'
    FROM staffing.quota_source WHERE snapshot ? 'originalSource'
  UNION ALL SELECT instance_id,object_id,source_id,'quota_source.snapshot.originalRecords',r,
    '{"instance_id":"uuid!","position_id":"uuid!","source_id":"uuid!","record_id":"uuid!","revision":"uuid!","period":"daterange!","quantity":"integer?!","reason":"text!","operator_name":"text!","recorded_at":"timestamptz!"}'
    FROM staffing.quota_source CROSS JOIN LATERAL jsonb_array_elements(CASE jsonb_typeof(snapshot->'originalRecords') WHEN 'array' THEN snapshot->'originalRecords' END) r
  UNION ALL SELECT instance_id,object_id,source_id,'quota_outbox.event',event,
    '{"type":"text!","sourceVersion":"uuid!","positionId":"uuid","departmentId":"uuid","submissionId":"uuid!","quotaId":"uuid","action":"text"}' FROM staffing.quota_outbox
  UNION ALL SELECT instance_id,subject_id,submission_id,'quota_terminal.result',result,
    '{"kind":"text!","outcome":"text!","submissionId":"uuid!","action":"text","objectId":"uuid","sourceVersion":"uuid","selectedRecordId":"uuid","selectedRecordRevision":"uuid","deletedRecordId":"uuid","deletedRecordRevision":"uuid","originalSourceVersion":"uuid","positionId":"uuid","departmentId":"uuid","replayed":"boolean","failureStatus":"integer","failure":"object","quotaChanges":"array"}' FROM staffing.quota_terminal
  UNION ALL SELECT instance_id,subject_id,submission_id,'quota_terminal.result.failure',result->'failure',
    '{"code":"text!","message":"text!","field":"text"}' FROM staffing.quota_terminal WHERE result ? 'failure'
  UNION ALL SELECT instance_id,subject_id,submission_id,'quota_terminal.result.quotaChanges',r,
    '{"targetKind":"text!","targetId":"uuid!","quotaId":"uuid","sourceVersion":"uuid","recordId":"uuid"}'
    FROM staffing.quota_terminal CROSS JOIN LATERAL jsonb_array_elements(CASE jsonb_typeof(result->'quotaChanges') WHEN 'array' THEN result->'quotaChanges' END) r
 ), invalid AS (
  SELECT DISTINCT instance_id,object_id,source_id,field||'.'||k AS field FROM documents CROSS JOIN LATERAL pg_temp.quota_invalid(doc,fields) k
 ) SELECT string_agg(format('%s=%s',field,n),', ' ORDER BY field) INTO problems FROM (SELECT field,count(*) n FROM invalid GROUP BY field) counts;
 IF problems IS NOT NULL THEN RAISE EXCEPTION 'staffing unmapped fields (rows): %',problems; END IF;
END $$;
-- +goose StatementEnd

DROP FUNCTION pg_temp.quota_invalid(jsonb,jsonb);

-- Check identities and natural uniqueness before child inserts can encounter a constraint error.
-- +goose StatementBegin
DO $$
DECLARE problems text;
BEGIN
 WITH sources AS (
  SELECT s.*,q.target_kind,q.target_id FROM staffing.quota_source s JOIN staffing.quota q ON (q.instance_id,q.id)=(s.instance_id,s.object_id)
 ), invalid(field) AS (
  SELECT 'quota_source.snapshot.identity' FROM sources WHERE (snapshot->>'quotaId',snapshot->>'sourceVersion',(snapshot->>'sourceNumber')::bigint,
    snapshot->>(target_kind||'Id')) IS DISTINCT FROM (object_id::text,source_id::text,source_no,target_id::text)
  UNION ALL SELECT 'quota_source.snapshot.records' FROM sources WHERE EXISTS(
    SELECT FROM jsonb_array_elements(nullif(snapshot->'records','null'::jsonb)) r GROUP BY (r->>'recordId')::uuid
    HAVING count(*)>1 OR min((r->>'quota')::bigint)<0)
  UNION ALL SELECT 'quota_source.snapshot.originalSource' FROM sources WHERE snapshot ? 'originalSource' AND (
    (snapshot#>>'{originalSource,instance_id}',snapshot#>>'{originalSource,position_id}',snapshot#>>'{originalSource,source_id}')
    IS DISTINCT FROM (instance_id::text,object_id::text,source_id::text) OR NOT snapshot ? 'originalRecords')
  UNION ALL SELECT 'quota_source.snapshot.originalRecords' FROM sources WHERE snapshot ? 'originalRecords' AND (
    NOT snapshot ? 'originalSource' OR EXISTS(SELECT FROM jsonb_array_elements(snapshot->'originalRecords') r
      WHERE (r->>'instance_id',r->>'position_id',r->>'source_id') IS DISTINCT FROM (instance_id::text,object_id::text,source_id::text))
    OR EXISTS(SELECT FROM jsonb_array_elements(snapshot->'originalRecords') r GROUP BY (r->>'record_id')::uuid HAVING count(*)>1))
  UNION ALL SELECT 'quota_outbox.event.target' FROM staffing.quota_outbox WHERE (event ? 'positionId')=(event ? 'departmentId')
 ) SELECT string_agg(format('%s=%s',field,n),', ' ORDER BY field) INTO problems FROM (SELECT field,count(*) n FROM invalid GROUP BY field) counts;
 IF problems IS NOT NULL THEN RAISE EXCEPTION 'staffing unmapped identities (rows): %',problems; END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE staffing.quota_source DISABLE TRIGGER immutable_source;
ALTER TABLE staffing.quota_terminal DISABLE TRIGGER immutable_terminal;
ALTER TABLE staffing.quota_outbox DISABLE TRIGGER immutable_event;
UPDATE staffing.quota_source SET null_records=(snapshot->'records')='null'::jsonb, position_source=(snapshot->>'positionSource')::uuid,
 operator_subject=(operator->>'subjectId')::uuid, operator_name=operator->>'displayName', operator_login=operator->>'login',
 operator_kind=operator->>'kind', operator_evidence=operator->>'identityEvidence',
 has_operator_name=operator ? 'displayName', has_operator_login=operator ? 'login';
INSERT INTO staffing.quota_source_record
 SELECT instance_id,object_id,source_id,i,(r->>'recordId')::uuid,(r->>'revision')::uuid,(r->>'effectiveDate')::date,
 (r->>'quota')::bigint,r->>'reason',(r#>>'{audit,sourceVersion}')::uuid,r#>>'{audit,action}',(r#>>'{audit,subjectId}')::uuid,
 r#>>'{audit,recordedAt}',r#>>'{audit,displayName}',r#>>'{audit,login}',r#>>'{audit,identityKind}'
 FROM staffing.quota_source CROSS JOIN LATERAL jsonb_array_elements(nullif(snapshot->'records','null'::jsonb)) WITH ORDINALITY a(r,i);
INSERT INTO staffing.quota_original_source
 SELECT orig.* FROM staffing.quota_source s CROSS JOIN LATERAL
 jsonb_populate_record(NULL::staffing.quota_original_source,(s.snapshot->'originalSource') || jsonb_build_object('recorded_at_original',s.snapshot#>>'{originalSource,recorded_at}')) orig WHERE s.snapshot ? 'originalSource';
INSERT INTO staffing.quota_original_record
 SELECT orig.* FROM staffing.quota_source s CROSS JOIN LATERAL jsonb_array_elements(snapshot->'originalRecords') WITH ORDINALITY a(r,i)
 CROSS JOIN LATERAL jsonb_populate_record(NULL::staffing.quota_original_record,r||jsonb_build_object('ordinal',i,'recorded_at_original',r->>'recorded_at')) orig;
UPDATE staffing.quota_outbox SET event_type=event->>'type',submission_id=(event->>'submissionId')::uuid,
 target_kind=CASE WHEN event ? 'positionId' THEN 'position' WHEN event ? 'departmentId' THEN 'department' END,
 target_id=coalesce(event->>'positionId',event->>'departmentId')::uuid,quota_id=(event->>'quotaId')::uuid,action=event->>'action';
UPDATE staffing.quota_terminal SET has_changes=result ? 'quotaChanges',result_kind=result->>'kind',outcome=result->>'outcome',result_action=result->>'action',
 object_id=(result->>'objectId')::uuid,source_version=(result->>'sourceVersion')::uuid,selected_record=(result->>'selectedRecordId')::uuid,
 selected_revision=(result->>'selectedRecordRevision')::uuid,deleted_record=(result->>'deletedRecordId')::uuid,
 deleted_revision=(result->>'deletedRecordRevision')::uuid,original_source=(result->>'originalSourceVersion')::uuid,
 position_id=(result->>'positionId')::uuid,department_id=(result->>'departmentId')::uuid,replayed=(result->>'replayed')::boolean,
 failure_status=(result->>'failureStatus')::integer,failure_code=result#>>'{failure,code}',failure_message=result#>>'{failure,message}',failure_field=result#>>'{failure,field}';
INSERT INTO staffing.quota_terminal_change
 SELECT instance_id,subject_id,submission_id,i,r->>'targetKind',(r->>'targetId')::uuid,(r->>'quotaId')::uuid,
 (r->>'sourceVersion')::uuid,(r->>'recordId')::uuid FROM staffing.quota_terminal
 CROSS JOIN LATERAL jsonb_array_elements(result->'quotaChanges') WITH ORDINALITY a(r,i);

-- Wire projections use only named facts. Original 00027 rows are independently addressable.
CREATE VIEW staffing.quota_source_history AS
 SELECT s.instance_id,s.object_id,s.source_id,s.source_no,s.action,s.record_id,s.recorded_at,
 jsonb_strip_nulls(jsonb_build_object('subjectId',s.operator_subject,'kind',s.operator_kind,'identityEvidence',s.operator_evidence))
 || CASE WHEN s.has_operator_name THEN jsonb_build_object('displayName',s.operator_name) ELSE '{}'::jsonb END
 || CASE WHEN s.has_operator_login THEN jsonb_build_object('login',s.operator_login) ELSE '{}'::jsonb END AS operator,
 jsonb_strip_nulls(jsonb_build_object('quotaId',s.object_id,'positionSource',s.position_source,'sourceVersion',s.source_id,
 'sourceNumber',s.source_no,q.target_kind||'Id',q.target_id))
 || jsonb_build_object('records',CASE WHEN s.null_records THEN NULL ELSE coalesce((SELECT jsonb_agg(jsonb_build_object('recordId',r.record_id,'revision',r.revision,
 'effectiveDate',r.effective_date,'quota',r.amount,'reason',r.reason,'audit',jsonb_strip_nulls(jsonb_build_object(
 'sourceVersion',r.audit_source,'action',r.audit_action,'recordedAt',r.audit_time_original,'subjectId',r.audit_subject,
 'displayName',r.audit_name,'login',r.audit_login,'identityKind',r.audit_kind))) ORDER BY r.ordinal)
 FROM staffing.quota_source_record r WHERE (r.instance_id,r.object_id,r.source_id)=(s.instance_id,s.object_id,s.source_id)),'[]'::jsonb) END) AS snapshot
 FROM staffing.quota_source s JOIN staffing.quota q ON (q.instance_id,q.id)=(s.instance_id,s.object_id);
CREATE VIEW staffing.quota_receipt AS
 SELECT t.instance_id,t.subject_id,t.submission_id,t.digest,t.closed_at,
 jsonb_strip_nulls(jsonb_build_object('kind',result_kind,'outcome',outcome,'submissionId',submission_id,'action',result_action,
 'objectId',object_id,'sourceVersion',source_version,'selectedRecordId',selected_record,'selectedRecordRevision',selected_revision,
 'deletedRecordId',deleted_record,'deletedRecordRevision',deleted_revision,'originalSourceVersion',original_source,
 'positionId',position_id,'departmentId',department_id,'replayed',replayed,'failureStatus',failure_status,
 'failure',CASE WHEN failure_code IS NOT NULL THEN jsonb_build_object('code',failure_code,'field',failure_field,'message',failure_message) END,
 'quotaChanges',CASE WHEN has_changes THEN coalesce((SELECT jsonb_agg(jsonb_build_object('targetKind',target_kind,'targetId',target_id,'quotaId',quota_id,'sourceVersion',source_version,
 'recordId',record_id) ORDER BY ordinal) FROM staffing.quota_terminal_change c
 WHERE (c.instance_id,c.subject_id,c.submission_id)=(t.instance_id,t.subject_id,t.submission_id)),'[]'::jsonb) END)) AS result
 FROM staffing.quota_terminal t;

-- Compare each source and receipt on its complete key, including each original row and its position.
-- +goose StatementBegin
DO $$
DECLARE problems text;
BEGIN
 WITH invalid(field) AS (
  SELECT 'quota_source.snapshot' FROM staffing.quota_source s LEFT JOIN staffing.quota_source_history h USING(instance_id,object_id,source_id)
  LEFT JOIN staffing.quota_original_source o ON (o.instance_id,o.position_id,o.source_id)=(s.instance_id,s.object_id,s.source_id)
  WHERE s.snapshot IS DISTINCT FROM h.snapshot || CASE WHEN o.source_id IS NULL THEN '{}'::jsonb ELSE
    jsonb_build_object('originalSource',(to_jsonb(o)-'recorded_at_original')||jsonb_build_object('recorded_at',o.recorded_at_original),'originalRecords',coalesce((SELECT jsonb_agg((to_jsonb(r)-ARRAY['ordinal','recorded_at_original'])||jsonb_build_object('recorded_at',r.recorded_at_original) ORDER BY ordinal)
    FROM staffing.quota_original_record r WHERE (r.instance_id,r.position_id,r.source_id)=(o.instance_id,o.position_id,o.source_id)),'[]'::jsonb)) END
  UNION ALL SELECT 'quota_source.operator' FROM staffing.quota_source s LEFT JOIN staffing.quota_source_history h USING(instance_id,object_id,source_id)
  WHERE s.operator IS DISTINCT FROM h.operator
  UNION ALL SELECT 'quota_terminal.result' FROM staffing.quota_terminal t LEFT JOIN staffing.quota_receipt r USING(instance_id,subject_id,submission_id)
  WHERE t.result IS DISTINCT FROM r.result
  UNION ALL SELECT 'quota_outbox.event' FROM staffing.quota_outbox e WHERE target_kind IS NULL OR event IS DISTINCT FROM
    jsonb_strip_nulls(jsonb_build_object('type',event_type,'submissionId',submission_id,'sourceVersion',source_id,
    target_kind||'Id',target_id,'action',action,'quotaId',quota_id))
 ) SELECT string_agg(format('%s=%s',field,n),', ' ORDER BY field) INTO problems FROM (SELECT field,count(*) n FROM invalid GROUP BY field) counts;
 IF problems IS NOT NULL THEN RAISE EXCEPTION 'staffing reconciliation (rows): %',problems; END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE staffing.quota_source DROP COLUMN snapshot, DROP COLUMN operator;
ALTER TABLE staffing.quota_outbox DROP COLUMN event, ALTER COLUMN event_type SET NOT NULL, ALTER COLUMN submission_id SET NOT NULL,
 ALTER COLUMN target_kind SET NOT NULL, ALTER COLUMN target_id SET NOT NULL, ADD CHECK(target_kind IN ('position','department'));
ALTER TABLE staffing.quota_terminal DROP COLUMN result, ALTER COLUMN result_kind SET NOT NULL, ALTER COLUMN outcome SET NOT NULL;
ALTER TABLE staffing.quota_source ENABLE TRIGGER immutable_source;
ALTER TABLE staffing.quota_terminal ENABLE TRIGGER immutable_terminal;
ALTER TABLE staffing.quota_outbox ENABLE TRIGGER immutable_event;
CREATE TRIGGER immutable_record BEFORE UPDATE OR DELETE ON staffing.quota_source_record FOR EACH ROW EXECUTE FUNCTION staffing.immutable_fact();
CREATE TRIGGER immutable_change BEFORE UPDATE OR DELETE ON staffing.quota_terminal_change FOR EACH ROW EXECUTE FUNCTION staffing.immutable_fact();
CREATE TRIGGER immutable_original BEFORE UPDATE OR DELETE ON staffing.quota_original_source FOR EACH ROW EXECUTE FUNCTION staffing.immutable_fact();
CREATE TRIGGER immutable_original BEFORE UPDATE OR DELETE ON staffing.quota_original_record FOR EACH ROW EXECUTE FUNCTION staffing.immutable_fact();
-- The event seals all members of a source. The terminal seals the ordered allocation receipt.
-- +goose StatementBegin
CREATE FUNCTION staffing.seal_quota_detail() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_TABLE_NAME='quota_source_record' THEN
  IF EXISTS(SELECT FROM staffing.quota_outbox WHERE (instance_id,object_id,source_id)=(NEW.instance_id,NEW.object_id,NEW.source_id)) THEN
   RAISE EXCEPTION 'quota source already sealed';
  END IF;
 ELSIF EXISTS(SELECT FROM staffing.quota_terminal WHERE (instance_id,subject_id,submission_id)=(NEW.instance_id,NEW.subject_id,NEW.submission_id)) THEN
  RAISE EXCEPTION 'quota receipt already sealed';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER sealed_source_record BEFORE INSERT ON staffing.quota_source_record FOR EACH ROW EXECUTE FUNCTION staffing.seal_quota_detail();
CREATE TRIGGER sealed_receipt_change BEFORE INSERT ON staffing.quota_terminal_change FOR EACH ROW EXECUTE FUNCTION staffing.seal_quota_detail();
GRANT SELECT,INSERT ON staffing.quota_source_record,staffing.quota_terminal_change TO chnhcm_app;
GRANT SELECT ON staffing.quota_receipt,staffing.quota_source_history,staffing.quota_original_source,staffing.quota_original_record TO chnhcm_app;

-- +goose Down
SELECT 1/0;
