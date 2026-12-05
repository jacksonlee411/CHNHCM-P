-- +goose Up
LOCK TABLE payment.attempt, payment.settlement_inbox, payment.command_receipt,
           cost.journal, cost.settlement_inbox, cost.command_receipt IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pg_temp.invalid_fulfillment_fields(v jsonb, shape jsonb, path text)
RETURNS SETOF text LANGUAGE plpgsql AS $$
DECLARE
    k text;
    spec jsonb;
    member jsonb;
    label text;
    raw text := v #>> '{}';
    valid boolean;
BEGIN
    CASE jsonb_typeof(shape)
    WHEN 'object' THEN
        IF jsonb_typeof(v) IS DISTINCT FROM 'object' THEN RETURN NEXT path; RETURN; END IF;
        FOR k IN SELECT jsonb_object_keys(v) LOOP
            IF NOT (shape ? k OR shape ? ('?'||k)) THEN RETURN NEXT path||'.'||k; END IF;
        END LOOP;
        FOR k,spec IN SELECT * FROM jsonb_each(shape) LOOP
            IF left(k,1)='?' THEN
                k:=substr(k,2);
                IF NOT v ? k THEN CONTINUE; END IF;
            END IF;
            RETURN QUERY SELECT * FROM pg_temp.invalid_fulfillment_fields(v->k,spec,path||'.'||k);
        END LOOP;
    WHEN 'array' THEN
        IF jsonb_typeof(v) IS DISTINCT FROM 'array' THEN RETURN NEXT path; RETURN; END IF;
        FOR member IN SELECT value FROM jsonb_array_elements(v) LOOP
            RETURN QUERY SELECT * FROM pg_temp.invalid_fulfillment_fields(member,shape->0,path||'[]');
        END LOOP;
    ELSE
        label:=shape#>>'{}';
        valid:=CASE label
            WHEN 'text' THEN jsonb_typeof(v)='string'
            WHEN 'uuid' THEN jsonb_typeof(v)='string' AND raw ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
            WHEN 'month' THEN jsonb_typeof(v)='string' AND raw ~ '^[0-9]{4}-[0-9]{2}$' AND pg_input_is_valid(raw||'-01','date')
            WHEN 'cents' THEN jsonb_typeof(v)='number' AND raw ~ '^-?[0-9]+$' AND pg_input_is_valid(raw,'bigint')
            WHEN 'timestamp' THEN jsonb_typeof(v)='string' AND pg_input_is_valid(raw,'timestamptz')
            ELSE false END;
        IF valid IS NOT TRUE THEN RETURN NEXT path; END IF;
    END CASE;
END $$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$
DECLARE problems text;
BEGIN
    WITH invalid AS (
        SELECT ROW(b.instance_id,b.id)::text AS identity, problem
        FROM payment.attempt b CROSS JOIN LATERAL pg_temp.invalid_fulfillment_fields(lines,'[{"id":"uuid","assignmentId":"uuid","payerId":"uuid","?payerName":"text","cents":"cents","creditedCents":"cents","?returnedCents":"cents"}]'::jsonb,'payment.attempt.lines') problem
        UNION ALL
        SELECT ROW(b.instance_id,b.event_id)::text AS identity, problem
        FROM payment.settlement_inbox b CROSS JOIN LATERAL pg_temp.invalid_fulfillment_fields(CASE WHEN payees='null' THEN '[]'::jsonb ELSE payees END,'[{"assignmentId":"uuid","payerId":"uuid","?payerName":"text","cents":"cents"}]'::jsonb,'payment.settlement_inbox.payees') problem
        UNION ALL
        SELECT ROW(b.instance_id,b.subject_id,b.request_id)::text AS identity, problem
        FROM payment.command_receipt b CROSS JOIN LATERAL pg_temp.invalid_fulfillment_fields(fact,'{"id":"uuid","resultId":"uuid","channel":"text","status":"text","lines":[{"id":"uuid","assignmentId":"uuid","payerId":"uuid","?payerName":"text","cents":"cents","creditedCents":"cents","?returnedCents":"cents"}],"history":[{"id":"uuid","kind":"text","?reference":"text","?lineId":"uuid","cents":"cents","recordedAt":"timestamp","?resultId":"uuid"}]}'::jsonb,'payment.command_receipt.fact') problem
        UNION ALL
        SELECT ROW(b.instance_id,b.id)::text AS identity, problem
        FROM cost.journal b CROSS JOIN LATERAL pg_temp.invalid_fulfillment_fields(fact,'{"id":"uuid","resultId":"uuid","postingMonth":"month","businessMonth":"month","channel":"text","entries":[{"id":"uuid","assignmentId":"uuid","payerId":"uuid","item":"text","cents":"cents","deltaCents":"cents","?previousLine":"uuid","?previousJournal":"uuid"}]}'::jsonb,'cost.journal.fact') problem
        UNION ALL
        SELECT ROW(b.instance_id,b.source,b.event_id)::text AS identity, problem
        FROM cost.settlement_inbox b CROSS JOIN LATERAL pg_temp.invalid_fulfillment_fields(CASE WHEN amounts='null' THEN '[]'::jsonb ELSE amounts END,'[{"assignmentId":"uuid","payerId":"uuid","item":"text","cents":"cents"}]'::jsonb,'cost.settlement_inbox.amounts') problem
        UNION ALL
        SELECT ROW(b.instance_id,b.subject_id,b.request_id)::text AS identity, problem
        FROM cost.command_receipt b CROSS JOIN LATERAL pg_temp.invalid_fulfillment_fields(CASE WHEN fact->>'id'='' AND fact->'entries'='null' THEN fact-'entries' ELSE fact END,CASE WHEN fact->>'id'='' THEN '{"id":"text","resultId":"text","postingMonth":"month","businessMonth":"text","channel":"text"}'::jsonb ELSE '{"id":"uuid","resultId":"uuid","postingMonth":"month","businessMonth":"month","channel":"text","entries":[{"id":"uuid","assignmentId":"uuid","payerId":"uuid","item":"text","cents":"cents","deltaCents":"cents","?previousLine":"uuid","?previousJournal":"uuid"}],"?receipt":"text","?postedAt":"timestamp"}'::jsonb END,'cost.command_receipt.fact') problem
    ) SELECT string_agg(problem||'='||n,', ' ORDER BY problem) INTO problems
      FROM (SELECT problem,count(DISTINCT identity) n FROM invalid GROUP BY problem) summary;
    IF problems IS NOT NULL THEN RAISE EXCEPTION 'unmapped fulfillment fields (rows): %', problems; END IF;
END $$;
-- +goose StatementEnd

-- Confirm relational references by the instance and the original owning request.
-- Do this before applying constraints so the upgrade reports field counts without values.
-- +goose StatementBegin
DO $$
DECLARE issues text;
BEGIN
    WITH invalid(field,n) AS (
        SELECT 'payment.attempt.lines',count(*) FROM payment.attempt WHERE jsonb_array_length(lines)=0
        UNION ALL SELECT 'cost.journal.fact.entries',count(*) FROM cost.journal WHERE jsonb_array_length(fact->'entries')=0
        UNION ALL SELECT 'payment.command_receipt.fact.lines',count(*) FROM payment.command_receipt c
            WHERE jsonb_array_length(fact->'lines')=0 OR EXISTS (SELECT FROM jsonb_array_elements(fact->'lines') li WHERE NOT EXISTS (
                SELECT FROM payment.attempt a CROSS JOIN LATERAL jsonb_array_elements(a.lines) l
                WHERE a.instance_id=c.instance_id AND a.id=(c.fact->>'id')::uuid AND l->>'id'=li->>'id'))
        UNION ALL SELECT 'payment.attempt.lines.id',count(*) FROM payment.attempt a WHERE EXISTS (
                SELECT FROM jsonb_array_elements(a.lines) l GROUP BY l->>'id' HAVING count(*)>1)
        UNION ALL SELECT 'cost.journal.fact.entries.id',count(*) FROM cost.journal j WHERE EXISTS (
                SELECT FROM jsonb_array_elements(j.fact->'entries') l GROUP BY l->>'id' HAVING count(*)>1)
        UNION ALL SELECT 'cost.journal.fact.entries.previousLine',count(*) FROM cost.journal j WHERE EXISTS (
                SELECT FROM jsonb_array_elements(j.fact->'entries') l WHERE l ? 'previousLine' AND NOT EXISTS (
                    SELECT FROM cost.journal prior CROSS JOIN LATERAL jsonb_array_elements(prior.fact->'entries') pl
                    WHERE (prior.instance_id,prior.person_id,prior.period_id)=(j.instance_id,j.person_id,j.period_id)
                        AND (NOT l ? 'previousJournal' OR l->>'previousJournal'=prior.id::text)
                        AND pl->>'id'=l->>'previousLine' AND prior.ordinal<j.ordinal))
        UNION ALL SELECT 'payment.command_receipt.fact.history',count(*) FROM payment.command_receipt c WHERE EXISTS (
                SELECT FROM jsonb_array_elements(fact->'history') v WHERE CASE WHEN v->>'kind'='return' THEN NOT EXISTS (
                    SELECT FROM payment.payroll_recovery r WHERE r.instance_id=c.instance_id AND r.id=(v->>'id')::uuid AND r.attempt_id=(c.fact->>'id')::uuid)
                ELSE NOT EXISTS (SELECT FROM payment.observation o WHERE o.instance_id=c.instance_id AND o.id=(v->>'id')::uuid AND o.attempt_id=(c.fact->>'id')::uuid) END)
    ) SELECT string_agg(field||'='||n,', ' ORDER BY field) INTO issues FROM invalid WHERE n>0;
    IF issues IS NOT NULL THEN RAISE EXCEPTION 'unmapped fulfillment references (rows): %',issues; END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE payment.settlement_inbox ADD payee_count integer CHECK(payee_count>=0);
ALTER TABLE cost.settlement_inbox ADD amount_count integer CHECK(amount_count>=0);
ALTER TABLE payment.attempt ADD line_count integer CHECK(line_count>0);
ALTER TABLE cost.journal ADD entry_count integer CHECK(entry_count>0), ADD business_month date, ADD channel text;
ALTER TABLE payment.command_receipt ADD attempt_id uuid, ADD channel text, ADD status text,
    ADD line_count integer CHECK(line_count>0), ADD history_count integer CHECK(history_count>=0);
ALTER TABLE cost.command_receipt ADD journal_id uuid, ADD period_month date, ADD posting_journal_id uuid;
ALTER TABLE payment.settlement_inbox DISABLE TRIGGER immutable_fact;
UPDATE payment.settlement_inbox SET payee_count=CASE WHEN jsonb_typeof(payees)='array' THEN jsonb_array_length(payees) END;
ALTER TABLE payment.settlement_inbox ENABLE TRIGGER immutable_fact;
ALTER TABLE cost.settlement_inbox DISABLE TRIGGER immutable_fact;
UPDATE cost.settlement_inbox SET amount_count=CASE WHEN jsonb_typeof(amounts)='array' THEN jsonb_array_length(amounts) END;
ALTER TABLE cost.settlement_inbox ENABLE TRIGGER immutable_fact;
ALTER TABLE payment.attempt DISABLE TRIGGER immutable_fact;
UPDATE payment.attempt SET line_count=jsonb_array_length(lines);
ALTER TABLE payment.attempt ENABLE TRIGGER immutable_fact;
ALTER TABLE cost.journal DISABLE TRIGGER immutable_fact;
UPDATE cost.journal SET entry_count=jsonb_array_length(fact->'entries'), business_month=(fact->>'businessMonth'||'-01')::date,
    channel=fact->>'channel';
ALTER TABLE cost.journal ENABLE TRIGGER immutable_fact;
ALTER TABLE payment.command_receipt DISABLE TRIGGER immutable_fact;
UPDATE payment.command_receipt SET attempt_id=(fact->>'id')::uuid, channel=fact->>'channel', status=fact->>'status',
    line_count=jsonb_array_length(fact->'lines'), history_count=jsonb_array_length(fact->'history');
ALTER TABLE payment.command_receipt ENABLE TRIGGER immutable_fact;
ALTER TABLE cost.command_receipt DISABLE TRIGGER immutable_fact;
UPDATE cost.command_receipt SET journal_id=nullif(fact->>'id','')::uuid,
    period_month=CASE WHEN fact->>'id'='' THEN (fact->>'postingMonth'||'-01')::date END,
    posting_journal_id=CASE WHEN fact ? 'receipt' THEN (fact->>'id')::uuid END;
ALTER TABLE cost.command_receipt ENABLE TRIGGER immutable_fact;

ALTER TABLE payment.settlement_inbox ADD UNIQUE (instance_id, event_id,payee_count);
CREATE TABLE payment.settlement_payee (
    instance_id uuid NOT NULL,
    event_id uuid NOT NULL,
    position integer NOT NULL,
    member_count integer NOT NULL CHECK(position BETWEEN 1 AND member_count),
    assignment_id uuid NOT NULL, payer_id uuid NOT NULL, payer_name text, cents bigint NOT NULL,
    PRIMARY KEY (instance_id, event_id,position),
    FOREIGN KEY (instance_id, event_id,member_count) REFERENCES payment.settlement_inbox(instance_id, event_id,payee_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payment.settlement_payee
    FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payment.settlement_payee TO chnhcm_app;

ALTER TABLE cost.settlement_inbox ADD UNIQUE (instance_id, source, event_id,amount_count);
CREATE TABLE cost.settlement_amount (
    instance_id uuid NOT NULL,
    source text NOT NULL,
    event_id uuid NOT NULL,
    position integer NOT NULL,
    member_count integer NOT NULL CHECK(position BETWEEN 1 AND member_count),
    assignment_id uuid NOT NULL, payer_id uuid NOT NULL, item text NOT NULL, cents bigint NOT NULL,
    PRIMARY KEY (instance_id, source, event_id,position),
    FOREIGN KEY (instance_id, source, event_id,member_count) REFERENCES cost.settlement_inbox(instance_id, source, event_id,amount_count)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON cost.settlement_amount
    FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON cost.settlement_amount TO chnhcm_app;

ALTER TABLE payment.attempt ADD UNIQUE (instance_id, id,line_count);
CREATE TABLE payment.attempt_line (
    instance_id uuid NOT NULL,
    id uuid NOT NULL,
    position integer NOT NULL,
    member_count integer NOT NULL CHECK(position BETWEEN 1 AND member_count),
    line_id uuid NOT NULL, assignment_id uuid NOT NULL, payer_id uuid NOT NULL, payer_name text, cents bigint NOT NULL, credited_cents bigint NOT NULL, returned_cents bigint,
    PRIMARY KEY (instance_id, id,position),
    FOREIGN KEY (instance_id, id,member_count) REFERENCES payment.attempt(instance_id, id,line_count),
    UNIQUE(instance_id,id,line_id)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payment.attempt_line
    FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payment.attempt_line TO chnhcm_app;

ALTER TABLE cost.journal ADD UNIQUE (instance_id, id,entry_count);
CREATE TABLE cost.journal_entry (
    instance_id uuid NOT NULL,
    id uuid NOT NULL,
    position integer NOT NULL,
    member_count integer NOT NULL CHECK(position BETWEEN 1 AND member_count),
    line_id uuid NOT NULL, assignment_id uuid NOT NULL, payer_id uuid NOT NULL, item text NOT NULL, cents bigint NOT NULL, delta_cents bigint NOT NULL, previous_line uuid, previous_journal uuid,
    PRIMARY KEY (instance_id, id,position),
    FOREIGN KEY (instance_id, id,member_count) REFERENCES cost.journal(instance_id, id,entry_count),
    UNIQUE(instance_id,id,line_id),
    FOREIGN KEY(instance_id,previous_journal,previous_line) REFERENCES cost.journal_entry(instance_id,id,line_id) DEFERRABLE INITIALLY DEFERRED
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON cost.journal_entry
    FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON cost.journal_entry TO chnhcm_app;

ALTER TABLE payment.command_receipt ADD UNIQUE (instance_id, subject_id, request_id,line_count);
CREATE TABLE payment.receipt_line (
    instance_id uuid NOT NULL,
    subject_id uuid NOT NULL,
    request_id uuid NOT NULL,
    position integer NOT NULL,
    member_count integer NOT NULL CHECK(position BETWEEN 1 AND member_count),
    attempt_id uuid NOT NULL, line_id uuid NOT NULL, credited_cents bigint NOT NULL, returned_cents bigint,
    PRIMARY KEY (instance_id, subject_id, request_id,position),
    FOREIGN KEY (instance_id, subject_id, request_id,member_count) REFERENCES payment.command_receipt(instance_id, subject_id, request_id,line_count),
    FOREIGN KEY(instance_id,attempt_id,line_id) REFERENCES payment.attempt_line(instance_id,id,line_id)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payment.receipt_line
    FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payment.receipt_line TO chnhcm_app;

ALTER TABLE payment.command_receipt ADD UNIQUE (instance_id, subject_id, request_id,history_count);
ALTER TABLE payment.observation ADD UNIQUE(instance_id,attempt_id,id);
ALTER TABLE payment.payroll_recovery ADD UNIQUE(instance_id,attempt_id,id);
CREATE TABLE payment.receipt_observation (
    instance_id uuid NOT NULL,
    subject_id uuid NOT NULL,
    request_id uuid NOT NULL,
    position integer NOT NULL,
    member_count integer NOT NULL CHECK(position BETWEEN 1 AND member_count),
    attempt_id uuid NOT NULL, observation_id uuid, recovery_id uuid, CHECK(num_nonnulls(observation_id,recovery_id)=1),
    PRIMARY KEY (instance_id, subject_id, request_id,position),
    FOREIGN KEY (instance_id, subject_id, request_id,member_count) REFERENCES payment.command_receipt(instance_id, subject_id, request_id,history_count),
    FOREIGN KEY(instance_id,attempt_id,observation_id) REFERENCES payment.observation(instance_id,attempt_id,id),
    FOREIGN KEY(instance_id,attempt_id,recovery_id) REFERENCES payment.payroll_recovery(instance_id,attempt_id,id)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payment.receipt_observation
    FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payment.receipt_observation TO chnhcm_app;
-- +goose StatementBegin
CREATE FUNCTION payment.received_payees(inst uuid,event uuid) RETURNS jsonb LANGUAGE sql STABLE AS $$
SELECT CASE WHEN b.payee_count IS NULL THEN 'null'::jsonb ELSE coalesce((
    SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object('assignmentId',c.assignment_id, 'payerId',c.payer_id, 'payerName',c.payer_name, 'cents',c.cents)) ORDER BY c.position)
    FROM payment.settlement_payee c WHERE c.instance_id=b.instance_id AND c.event_id=b.event_id),'[]'::jsonb) END
FROM payment.settlement_inbox b WHERE b.instance_id=inst AND b.event_id=event
$$;
-- +goose StatementEnd
INSERT INTO payment.settlement_payee (instance_id,event_id,position,member_count,assignment_id,payer_id,payer_name,cents)
SELECT instance_id,event_id,n,b.payee_count,(v->>'assignmentId')::uuid,(v->>'payerId')::uuid,(v->>'payerName'),(v->>'cents')::bigint
FROM payment.settlement_inbox b CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN b.payee_count>0 THEN b.payees END)
    WITH ORDINALITY lines(v,n);
-- +goose StatementBegin
CREATE FUNCTION cost.received_amounts(inst uuid,sender text,event uuid) RETURNS jsonb LANGUAGE sql STABLE AS $$
SELECT CASE WHEN b.amount_count IS NULL THEN 'null'::jsonb ELSE coalesce((
    SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object('assignmentId',c.assignment_id, 'payerId',c.payer_id, 'item',c.item, 'cents',c.cents)) ORDER BY c.position)
    FROM cost.settlement_amount c WHERE c.instance_id=b.instance_id AND c.source=b.source AND c.event_id=b.event_id),'[]'::jsonb) END
FROM cost.settlement_inbox b WHERE b.instance_id=inst AND b.source=sender AND b.event_id=event
$$;
-- +goose StatementEnd
INSERT INTO cost.settlement_amount (instance_id,source,event_id,position,member_count,assignment_id,payer_id,item,cents)
SELECT instance_id,source,event_id,n,b.amount_count,(v->>'assignmentId')::uuid,(v->>'payerId')::uuid,(v->>'item'),(v->>'cents')::bigint
FROM cost.settlement_inbox b CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN b.amount_count>0 THEN b.amounts END)
    WITH ORDINALITY lines(v,n);
-- +goose StatementBegin
CREATE FUNCTION payment.original_lines(inst uuid,attempt uuid) RETURNS jsonb LANGUAGE sql STABLE AS $$
SELECT CASE WHEN b.line_count IS NULL THEN 'null'::jsonb ELSE coalesce((
    SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object('id',c.line_id, 'assignmentId',c.assignment_id, 'payerId',c.payer_id, 'payerName',c.payer_name, 'cents',c.cents, 'creditedCents',c.credited_cents, 'returnedCents',c.returned_cents)) ORDER BY c.position)
    FROM payment.attempt_line c WHERE c.instance_id=b.instance_id AND c.id=b.id),'[]'::jsonb) END
FROM payment.attempt b WHERE b.instance_id=inst AND b.id=attempt
$$;
-- +goose StatementEnd
INSERT INTO payment.attempt_line (instance_id,id,position,member_count,line_id,assignment_id,payer_id,payer_name,cents,credited_cents,returned_cents)
SELECT instance_id,id,n,b.line_count,(v->>'id')::uuid,(v->>'assignmentId')::uuid,(v->>'payerId')::uuid,(v->>'payerName'),(v->>'cents')::bigint,(v->>'creditedCents')::bigint,(v->>'returnedCents')::bigint
FROM payment.attempt b CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN b.line_count>0 THEN b.lines END)
    WITH ORDINALITY lines(v,n);
-- +goose StatementBegin
CREATE FUNCTION cost.original_entries(inst uuid,journal uuid) RETURNS jsonb LANGUAGE sql STABLE AS $$
SELECT CASE WHEN b.entry_count IS NULL THEN 'null'::jsonb ELSE coalesce((
    SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object('id',c.line_id, 'assignmentId',c.assignment_id, 'payerId',c.payer_id, 'item',c.item, 'cents',c.cents, 'deltaCents',c.delta_cents, 'previousLine',c.previous_line, 'previousJournal',c.previous_journal)) ORDER BY c.position)
    FROM cost.journal_entry c WHERE c.instance_id=b.instance_id AND c.id=b.id),'[]'::jsonb) END
FROM cost.journal b WHERE b.instance_id=inst AND b.id=journal
$$;
-- +goose StatementEnd
INSERT INTO cost.journal_entry (instance_id,id,position,member_count,line_id,assignment_id,payer_id,item,cents,delta_cents,previous_line,previous_journal)
SELECT instance_id,id,n,b.entry_count,(v->>'id')::uuid,(v->>'assignmentId')::uuid,(v->>'payerId')::uuid,(v->>'item'),(v->>'cents')::bigint,(v->>'deltaCents')::bigint,(v->>'previousLine')::uuid,(v->>'previousJournal')::uuid
FROM cost.journal b CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN b.entry_count>0 THEN b.fact->'entries' END)
    WITH ORDINALITY lines(v,n);
-- +goose StatementBegin
CREATE FUNCTION cost.original_journal(inst uuid,journal uuid) RETURNS jsonb LANGUAGE sql STABLE AS $$
SELECT jsonb_build_object('id',j.id,'resultId',j.result_id,'postingMonth',to_char(j.posting_month,'YYYY-MM'),
    'businessMonth',to_char(j.business_month,'YYYY-MM'),'channel',j.channel,'entries',cost.original_entries(inst,journal))
FROM cost.journal j WHERE j.instance_id=inst AND j.id=journal
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION cost.command_result(inst uuid,subject uuid,request uuid) RETURNS jsonb LANGUAGE sql STABLE AS $$
SELECT CASE WHEN c.journal_id IS NULL THEN
    jsonb_build_object('id','','resultId','','postingMonth',to_char(c.period_month,'YYYY-MM'),'businessMonth','','channel','INTERNAL','entries',NULL)
    ELSE cost.original_journal(inst,c.journal_id) || CASE WHEN r.journal_id IS NULL THEN '{}'::jsonb
        ELSE jsonb_build_object('receipt',r.reference,'postedAt',to_char(r.recorded_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS') || rtrim(rtrim('.'||to_char(r.recorded_at AT TIME ZONE 'UTC','US'),'0'),'.') || 'Z') END END
FROM cost.command_receipt c LEFT JOIN cost.posting_receipt r ON (r.instance_id,r.journal_id)=(c.instance_id,c.posting_journal_id)
WHERE (c.instance_id,c.subject_id,c.request_id)=(inst,subject,request)
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION payment.command_result(inst uuid,subject uuid,request uuid) RETURNS jsonb LANGUAGE sql STABLE AS $$
SELECT jsonb_build_object('id',a.id,'resultId',a.result_id,'channel',c.channel,'status',c.status,
 'lines',(SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object('id',l.line_id,'assignmentId',l.assignment_id,
    'payerId',l.payer_id,'payerName',l.payer_name,'cents',l.cents,'creditedCents',m.credited_cents,'returnedCents',m.returned_cents)) ORDER BY m.position)
    FROM payment.receipt_line m JOIN payment.attempt_line l ON (l.instance_id,l.id,l.line_id)=(m.instance_id,m.attempt_id,m.line_id)
    WHERE (m.instance_id,m.subject_id,m.request_id)=(inst,subject,request)),
 'history',coalesce((SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object('id',coalesce(o.id,r.id),
    'kind',CASE WHEN r.id IS NULL THEN o.kind ELSE 'return' END,'resultId',r.result_id,'reference',coalesce(b.reference,r.reference),
    'lineId',coalesce(o.line_id,r.line_id),'cents',coalesce(o.cents,r.cents),'recordedAt',to_char(coalesce(o.recorded_at,r.recorded_at) AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS') || rtrim(rtrim('.'||to_char(coalesce(o.recorded_at,r.recorded_at) AT TIME ZONE 'UTC','US'),'0'),'.') || 'Z')) ORDER BY m.position)
    FROM payment.receipt_observation m
    LEFT JOIN payment.observation o ON (o.instance_id,o.id)=(m.instance_id,m.observation_id)
    LEFT JOIN payment.channel_reply b ON (b.instance_id,b.id)=(o.instance_id,o.channel_reply)
    LEFT JOIN payment.payroll_recovery r ON (r.instance_id,r.id)=(m.instance_id,m.recovery_id)
    WHERE (m.instance_id,m.subject_id,m.request_id)=(inst,subject,request)),'[]'::jsonb))
FROM payment.command_receipt c JOIN payment.attempt a ON (a.instance_id,a.id)=(c.instance_id,c.attempt_id)
WHERE (c.instance_id,c.subject_id,c.request_id)=(inst,subject,request)
$$;
-- +goose StatementEnd
INSERT INTO payment.receipt_line(instance_id,subject_id,request_id,position,member_count,attempt_id,line_id,credited_cents,returned_cents)
SELECT instance_id,subject_id,request_id,n,line_count,attempt_id,(v->>'id')::uuid,(v->>'creditedCents')::bigint,(v->>'returnedCents')::bigint
FROM payment.command_receipt CROSS JOIN LATERAL jsonb_array_elements(fact->'lines') WITH ORDINALITY m(v,n);
INSERT INTO payment.receipt_observation(instance_id,subject_id,request_id,position,member_count,attempt_id,observation_id,recovery_id)
SELECT instance_id,subject_id,request_id,n,history_count,attempt_id,
    CASE WHEN v->>'kind'<>'return' THEN (v->>'id')::uuid END,CASE WHEN v->>'kind'='return' THEN (v->>'id')::uuid END
FROM payment.command_receipt CROSS JOIN LATERAL jsonb_array_elements(fact->'history') WITH ORDINALITY m(v,n);
-- +goose StatementBegin
DO $$
DECLARE mismatch text;
BEGIN
    SELECT string_agg(field||'='||n,', ' ORDER BY field) INTO mismatch FROM (
        SELECT 'payment.attempt.lines' AS field,count(*) AS n FROM payment.attempt WHERE lines IS DISTINCT FROM payment.original_lines(instance_id,id)
        UNION ALL
        SELECT 'cost.journal.fact' AS field,count(*) AS n FROM cost.journal WHERE fact IS DISTINCT FROM cost.original_journal(instance_id,id)
        UNION ALL
        SELECT 'payment.settlement_inbox.payees' AS field,count(*) AS n FROM payment.settlement_inbox WHERE payees IS DISTINCT FROM payment.received_payees(instance_id,event_id)
        UNION ALL
        SELECT 'cost.settlement_inbox.amounts' AS field,count(*) AS n FROM cost.settlement_inbox WHERE amounts IS DISTINCT FROM cost.received_amounts(instance_id,source,event_id)
        UNION ALL
        SELECT 'payment.command_receipt.fact' AS field,count(*) AS n FROM payment.command_receipt WHERE fact IS DISTINCT FROM payment.command_result(instance_id,subject_id,request_id)
        UNION ALL
        SELECT 'cost.command_receipt.fact' AS field,count(*) AS n FROM cost.command_receipt WHERE fact IS DISTINCT FROM cost.command_result(instance_id,subject_id,request_id)
    ) counts WHERE n>0;
    IF mismatch IS NOT NULL THEN RAISE EXCEPTION 'fulfillment reconciliation (rows): %',mismatch; END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE payment.attempt ALTER line_count SET NOT NULL, DROP COLUMN lines;
ALTER TABLE payment.settlement_inbox DROP COLUMN payees;
ALTER TABLE cost.settlement_inbox DROP COLUMN amounts;
ALTER TABLE cost.journal ALTER entry_count SET NOT NULL, ALTER channel SET NOT NULL, ALTER business_month SET NOT NULL, DROP COLUMN fact;
ALTER TABLE payment.command_receipt ALTER attempt_id SET NOT NULL, ALTER channel SET NOT NULL, ALTER status SET NOT NULL,
    ALTER line_count SET NOT NULL, ALTER history_count SET NOT NULL, DROP COLUMN fact,
    ADD FOREIGN KEY(instance_id,attempt_id) REFERENCES payment.attempt(instance_id,id),
    ADD UNIQUE(instance_id,subject_id,request_id,attempt_id);
ALTER TABLE payment.receipt_line ADD FOREIGN KEY(instance_id,subject_id,request_id,attempt_id)
    REFERENCES payment.command_receipt(instance_id,subject_id,request_id,attempt_id);
ALTER TABLE payment.receipt_observation ADD FOREIGN KEY(instance_id,subject_id,request_id,attempt_id)
    REFERENCES payment.command_receipt(instance_id,subject_id,request_id,attempt_id);
ALTER TABLE cost.command_receipt DROP COLUMN fact,
    ADD CHECK (num_nonnulls(journal_id,period_month)=1 AND (posting_journal_id IS NULL OR journal_id IS NOT NULL AND posting_journal_id=journal_id)),
    ADD FOREIGN KEY(instance_id,journal_id) REFERENCES cost.journal(instance_id,id),
    ADD FOREIGN KEY(instance_id,posting_journal_id) REFERENCES cost.posting_receipt(instance_id,journal_id);
-- +goose StatementBegin
CREATE FUNCTION payment.check_attempt_members() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF coalesce(NEW.line_count,0)<>(SELECT count(*) FROM payment.attempt_line c WHERE c.instance_id=NEW.instance_id AND c.id=NEW.id) THEN
        RAISE EXCEPTION 'incomplete payment.attempt members' USING ERRCODE='23514';
    END IF;
    RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER complete_members AFTER INSERT ON payment.attempt DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION payment.check_attempt_members();
-- +goose StatementBegin
CREATE FUNCTION cost.check_journal_members() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF coalesce(NEW.entry_count,0)<>(SELECT count(*) FROM cost.journal_entry c WHERE c.instance_id=NEW.instance_id AND c.id=NEW.id) THEN
        RAISE EXCEPTION 'incomplete cost.journal members' USING ERRCODE='23514';
    END IF;
    RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER complete_members AFTER INSERT ON cost.journal DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION cost.check_journal_members();
-- +goose StatementBegin
CREATE FUNCTION payment.check_settlement_inbox_members() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF coalesce(NEW.payee_count,0)<>(SELECT count(*) FROM payment.settlement_payee c WHERE c.instance_id=NEW.instance_id AND c.event_id=NEW.event_id) THEN
        RAISE EXCEPTION 'incomplete payment.settlement_inbox members' USING ERRCODE='23514';
    END IF;
    RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER complete_members AFTER INSERT ON payment.settlement_inbox DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION payment.check_settlement_inbox_members();
-- +goose StatementBegin
CREATE FUNCTION cost.check_settlement_inbox_members() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF coalesce(NEW.amount_count,0)<>(SELECT count(*) FROM cost.settlement_amount c WHERE c.instance_id=NEW.instance_id AND c.source=NEW.source AND c.event_id=NEW.event_id) THEN
        RAISE EXCEPTION 'incomplete cost.settlement_inbox members' USING ERRCODE='23514';
    END IF;
    RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER complete_members AFTER INSERT ON cost.settlement_inbox DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION cost.check_settlement_inbox_members();
-- +goose StatementBegin
CREATE FUNCTION payment.check_command_receipt_members() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF coalesce(NEW.line_count,0)<>(SELECT count(*) FROM payment.receipt_line c WHERE c.instance_id=NEW.instance_id AND c.subject_id=NEW.subject_id AND c.request_id=NEW.request_id) OR
       coalesce(NEW.history_count,0)<>(SELECT count(*) FROM payment.receipt_observation c WHERE c.instance_id=NEW.instance_id AND c.subject_id=NEW.subject_id AND c.request_id=NEW.request_id) THEN
        RAISE EXCEPTION 'incomplete payment.command_receipt members' USING ERRCODE='23514';
    END IF;
    RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER complete_members AFTER INSERT ON payment.command_receipt DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION payment.check_command_receipt_members();

DROP FUNCTION pg_temp.invalid_fulfillment_fields(jsonb,jsonb,text);

-- +goose Down
SELECT 1/0;
