-- +goose Up
-- Only the isolated LOCAL_TEST channel administrator supplies these originals.
-- Application users can observe them but cannot backfill a previous credit.
CREATE TABLE payment.local_credit (
    instance_id uuid NOT NULL, event_id text NOT NULL CHECK (btrim(event_id)<>''),
    revision text NOT NULL CHECK (btrim(revision)<>''), attempt_id uuid NOT NULL,
    person_id uuid NOT NULL, paid_on date NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (instance_id,event_id), UNIQUE (instance_id,attempt_id),
    UNIQUE (instance_id,event_id,attempt_id),
    FOREIGN KEY (instance_id,attempt_id) REFERENCES payment.attempt
);
CREATE TABLE payment.local_credit_line (
    instance_id uuid NOT NULL, event_id text NOT NULL, attempt_id uuid NOT NULL,
    line_id uuid NOT NULL, assignment_id uuid NOT NULL, payer_id uuid NOT NULL,
    cents bigint NOT NULL CHECK (cents>0), reference text NOT NULL CHECK (btrim(reference)<>''),
    PRIMARY KEY (instance_id,reference), UNIQUE (instance_id,line_id),
    UNIQUE (instance_id,event_id,attempt_id,line_id,reference),
    FOREIGN KEY (instance_id,event_id,attempt_id) REFERENCES payment.local_credit(instance_id,event_id,attempt_id),
    FOREIGN KEY (instance_id,attempt_id,line_id) REFERENCES payment.attempt_line(instance_id,id,line_id)
);
CREATE TABLE payment.local_reversal (
    instance_id uuid NOT NULL, reversal_id text NOT NULL CHECK (btrim(reversal_id)<>''),
    event_id text NOT NULL, attempt_id uuid NOT NULL, line_id uuid NOT NULL, reference text NOT NULL,
    reversed_on date NOT NULL, cents bigint NOT NULL CHECK (cents>0),
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (instance_id,reversal_id),
    FOREIGN KEY (instance_id,event_id,attempt_id,line_id,reference)
        REFERENCES payment.local_credit_line(instance_id,event_id,attempt_id,line_id,reference)
);
CREATE TABLE payment.reversal_observation (
    instance_id uuid NOT NULL, reversal_id text NOT NULL, observation_id uuid NOT NULL,
    PRIMARY KEY(instance_id,reversal_id), UNIQUE(instance_id,observation_id),
    FOREIGN KEY (instance_id,reversal_id) REFERENCES payment.local_reversal,
    FOREIGN KEY (instance_id,observation_id) REFERENCES payment.observation
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payment.local_credit FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payment.local_credit_line FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payment.local_reversal FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payment.reversal_observation FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT ON payment.local_credit,payment.local_credit_line,payment.local_reversal TO chnhcm_app;
GRANT SELECT,INSERT ON payment.reversal_observation TO chnhcm_app;

-- Preserve the exact history membership of each command, including query observations.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION payment.command_result(inst uuid,subject uuid,request uuid) RETURNS jsonb LANGUAGE sql STABLE AS $$
SELECT jsonb_build_object('id',a.id,'resultId',a.result_id,'channel',c.channel,'status',c.status,
 'lines',(SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object('id',l.line_id,'assignmentId',l.assignment_id,
    'payerId',l.payer_id,'payerName',l.payer_name,'cents',l.cents,'creditedCents',m.credited_cents,'returnedCents',m.returned_cents)) ORDER BY m.position)
    FROM payment.receipt_line m JOIN payment.attempt_line l ON (l.instance_id,l.id,l.line_id)=(m.instance_id,m.attempt_id,m.line_id)
    WHERE (m.instance_id,m.subject_id,m.request_id)=(inst,subject,request)),
 'history',coalesce((SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object('id',coalesce(o.id,r.id),
    'kind',CASE WHEN x.reversal_id IS NOT NULL THEN 'reversal' WHEN r.id IS NULL THEN o.kind ELSE 'return' END,'resultId',r.result_id,'reference',coalesce(b.reference,r.reference,x.reference),
    'paymentEventId',coalesce(ca.event_id,x.event_id),'paidOn',to_char(ca.paid_on,'YYYY-MM-DD'),
    'reversalEventId',x.reversal_id,'reversedOn',to_char(x.reversed_on,'YYYY-MM-DD'),
    'lineId',coalesce(o.line_id,r.line_id),'cents',coalesce(o.cents,r.cents),'recordedAt',to_char(coalesce(o.recorded_at,r.recorded_at) AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS') || rtrim(rtrim('.'||to_char(coalesce(o.recorded_at,r.recorded_at) AT TIME ZONE 'UTC','US'),'0'),'.') || 'Z')) ORDER BY m.position)
    FROM payment.receipt_observation m
    LEFT JOIN payment.observation o ON (o.instance_id,o.id)=(m.instance_id,m.observation_id)
    LEFT JOIN payment.channel_reply b ON (b.instance_id,b.id)=(o.instance_id,o.channel_reply)
    LEFT JOIN payment.local_credit_line cl ON (cl.instance_id,cl.attempt_id,cl.line_id,cl.reference,cl.cents)=(b.instance_id,b.attempt_id,b.line_id,b.reference,b.cents)
    LEFT JOIN payment.local_credit ca ON (ca.instance_id,ca.event_id)=(cl.instance_id,cl.event_id)
    LEFT JOIN payment.reversal_observation ro ON (ro.instance_id,ro.observation_id)=(o.instance_id,o.id)
    LEFT JOIN payment.local_reversal x ON (x.instance_id,x.reversal_id)=(ro.instance_id,ro.reversal_id)
    LEFT JOIN payment.payroll_recovery r ON (r.instance_id,r.id)=(m.instance_id,m.recovery_id)
    WHERE (m.instance_id,m.subject_id,m.request_id)=(inst,subject,request)),'[]'::jsonb))
FROM payment.command_receipt c JOIN payment.attempt a ON (a.instance_id,a.id)=(c.instance_id,c.attempt_id)
WHERE (c.instance_id,c.subject_id,c.request_id)=(inst,subject,request)
$$;
-- +goose StatementEnd

-- +goose Down
SELECT 1/0;
