package postgres

const insertTrial = `WITH head AS (
    INSERT INTO payroll.trial(instance_id,id,subject_id,request_id,assignment_id,period_id,status)
    VALUES($1,$2,$3,$4,$5,$6,'READY') RETURNING instance_id,id
) SELECT payroll.trial_original_store(instance_id,id,payroll.trial_allowance_inputs($7::jsonb)) FROM head`

const insertCandidate = `WITH head AS (
    INSERT INTO payroll.settlement_candidate(instance_id,id,period_id,person_id) VALUES($1,$2,$3,$4) RETURNING instance_id,id
) SELECT payroll.candidate_original_store(instance_id,id,payroll.candidate_members($5::jsonb)) FROM head`

const insertSeal = `WITH head AS (
    INSERT INTO payroll.sealed_result(instance_id,id,period_id,person_id,candidate_id,previous_result)
    VALUES($1,$2,$3,$4,$5,nullif($6,'')::uuid) RETURNING instance_id,id
) SELECT payroll.seal_original_store(instance_id,id,$7::jsonb) FROM head`

const insertSlip = `WITH head AS (
    INSERT INTO payroll.payslip(instance_id,id,result_id,previous_slip) VALUES($1,$2,$3,nullif($4,'')::uuid) RETURNING instance_id,id
) SELECT payroll.slip_original_store(instance_id,id,$5::jsonb) FROM head`

const readSettlementReceipt = `SELECT digest,payroll.settlement_response(instance_id,subject_id,request_id)
    FROM payroll.settlement_receipt WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3`

const saveSettlementReceipt = `INSERT INTO payroll.settlement_receipt(instance_id,subject_id,request_id,digest,candidate_response,sealed_response,slip_response,response_state,bonus_scope_size)
    SELECT $1,$2,$3,$4,CASE WHEN v->>'state' IN ('PENDING','CANCELLED') THEN (v->>'id')::uuid END,
        CASE WHEN v->>'state'='SEALED' THEN (v->>'id')::uuid END,
        CASE WHEN v ? 'resultId' THEN (v->>'id')::uuid END,v->>'state',
        CASE WHEN v->>'bonusOnly'='true' AND v->>'state' IN ('PENDING','SEALED') THEN
          (SELECT count(*)::integer FROM payroll.bonus_review_scope WHERE instance_id=$1
           AND source_kind=CASE v->>'state' WHEN 'PENDING' THEN 'prepare' ELSE 'confirm' END AND source_id=(v->>'id')::uuid)
        END
    FROM (VALUES($5::jsonb)) content(v)`
