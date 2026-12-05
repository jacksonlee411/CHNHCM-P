package postgres

const insertJournal = `WITH original AS (
	INSERT INTO cost.journal(instance_id,id,result_id,person_id,period_id,posting_month,business_month,channel,entry_count)
	SELECT $1,$2,$3,$4,$5,$6,(v->>'businessMonth'||'-01')::date,v->>'channel',jsonb_array_length(v->'entries')
	FROM (VALUES($7::jsonb)) input(v) RETURNING instance_id,id,entry_count
) INSERT INTO cost.journal_entry(instance_id,id,position,member_count,line_id,assignment_id,payer_id,item,cents,delta_cents,previous_line,previous_journal)
SELECT instance_id,id,n,entry_count,(v->>'id')::uuid,(v->>'assignmentId')::uuid,(v->>'payerId')::uuid,v->>'item',
	(v->>'cents')::bigint,(v->>'deltaCents')::bigint,(v->>'previousLine')::uuid,(v->>'previousJournal')::uuid
FROM original CROSS JOIN LATERAL jsonb_array_elements($7::jsonb->'entries') WITH ORDINALITY m(v,n)`

const insertSettlementAmounts = `WITH original AS (
	INSERT INTO cost.settlement_inbox(instance_id,source,event_id,result_id,source_revision,amount_count)
	VALUES($1,$2,$3,$4,$5,CASE WHEN jsonb_typeof($6::jsonb)='null' THEN NULL ELSE jsonb_array_length(coalesce($6::jsonb,'[]')) END) ON CONFLICT(instance_id,source,event_id) DO NOTHING
	RETURNING instance_id,source,event_id,amount_count
) INSERT INTO cost.settlement_amount(instance_id,source,event_id,position,member_count,assignment_id,payer_id,item,cents)
SELECT instance_id,source,event_id,n,amount_count,(v->>'assignmentId')::uuid,(v->>'payerId')::uuid,v->>'item',(v->>'cents')::bigint
FROM original CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN amount_count>0 THEN $6::jsonb END) WITH ORDINALITY m(v,n)`

const readCommand = `SELECT digest,cost.command_result(instance_id,subject_id,request_id)
	FROM cost.command_receipt WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3`

const saveCommand = `INSERT INTO cost.command_receipt(instance_id,subject_id,request_id,digest,journal_id,period_month,posting_journal_id)
SELECT $1,$2,$3,$4,nullif(v->>'id','')::uuid,
	CASE WHEN v->>'id'='' THEN (v->>'postingMonth'||'-01')::date END,CASE WHEN v ? 'receipt' THEN (v->>'id')::uuid END
FROM (VALUES($5::jsonb)) input(v)`
