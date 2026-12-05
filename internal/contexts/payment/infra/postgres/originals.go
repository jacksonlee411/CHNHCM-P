package postgres

// The pgx parameters and results follow the public Go contract. Only the named
// scalar columns, line references and ordered observation memberships persist.
const insertAttempt = `WITH original AS (
	INSERT INTO payment.attempt(instance_id,id,result_id,person_id,period_id,line_count)
	VALUES($1,$2,$3,$4,$5,jsonb_array_length($6::jsonb)) RETURNING instance_id,id,line_count
) INSERT INTO payment.attempt_line(instance_id,id,position,member_count,line_id,assignment_id,payer_id,payer_name,cents,credited_cents,returned_cents)
SELECT instance_id,id,n,line_count,(v->>'id')::uuid,(v->>'assignmentId')::uuid,(v->>'payerId')::uuid,v->>'payerName',
	(v->>'cents')::bigint,(v->>'creditedCents')::bigint,(v->>'returnedCents')::bigint
FROM original CROSS JOIN LATERAL jsonb_array_elements($6::jsonb) WITH ORDINALITY m(v,n)`

const insertSettlementPayees = `WITH original AS (
	INSERT INTO payment.settlement_inbox(instance_id,event_id,result_id,payee_count)
	VALUES($1,$2,$3,CASE WHEN jsonb_typeof($4::jsonb)='null' THEN NULL ELSE jsonb_array_length(coalesce($4::jsonb,'[]')) END) ON CONFLICT(instance_id,event_id) DO NOTHING
	RETURNING instance_id,event_id,payee_count
) INSERT INTO payment.settlement_payee(instance_id,event_id,position,member_count,assignment_id,payer_id,payer_name,cents)
SELECT instance_id,event_id,n,payee_count,(v->>'assignmentId')::uuid,(v->>'payerId')::uuid,v->>'payerName',(v->>'cents')::bigint
FROM original CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN payee_count>0 THEN $4::jsonb END) WITH ORDINALITY m(v,n)`

const readCommand = `SELECT digest,payment.command_result(instance_id,subject_id,request_id)
	FROM payment.command_receipt WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3`

const saveCommand = `WITH receipt AS (
	INSERT INTO payment.command_receipt(instance_id,subject_id,request_id,digest,attempt_id,channel,status,line_count,history_count)
	SELECT $1,$2,$3,$4,(v->>'id')::uuid,v->>'channel',v->>'status',jsonb_array_length(v->'lines'),jsonb_array_length(v->'history')
	FROM (VALUES($5::jsonb)) input(v)
	RETURNING instance_id,subject_id,request_id,attempt_id,line_count,history_count
), lines AS (
	INSERT INTO payment.receipt_line(instance_id,subject_id,request_id,position,member_count,attempt_id,line_id,credited_cents,returned_cents)
	SELECT instance_id,subject_id,request_id,n,line_count,attempt_id,(v->>'id')::uuid,(v->>'creditedCents')::bigint,(v->>'returnedCents')::bigint
	FROM receipt CROSS JOIN LATERAL jsonb_array_elements($5::jsonb->'lines') WITH ORDINALITY m(v,n)
) INSERT INTO payment.receipt_observation(instance_id,subject_id,request_id,position,member_count,attempt_id,observation_id,recovery_id)
SELECT instance_id,subject_id,request_id,n,history_count,attempt_id,
	CASE WHEN v->>'kind'<>'return' THEN (v->>'id')::uuid END,CASE WHEN v->>'kind'='return' THEN (v->>'id')::uuid END
FROM receipt CROSS JOIN LATERAL jsonb_array_elements($5::jsonb->'history') WITH ORDINALITY m(v,n)`
