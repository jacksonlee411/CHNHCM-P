package postgres

const insertDelivery = `WITH head AS (
    INSERT INTO payroll.inbox(instance_id,source_id,version,delivery_id) VALUES($1,$2,$3,$4) RETURNING instance_id,delivery_id
) SELECT payroll.received_delivery_store(instance_id,delivery_id,$5::jsonb) FROM head`

const insertAdoption = `WITH head AS (
    INSERT INTO payroll.adoption(instance_id,source_id,version,id) VALUES($1,$2,$3,$4) RETURNING instance_id,id
) SELECT payroll.adoption_basis_store(instance_id,id,$5::jsonb) FROM head`

const insertBonus = `WITH head AS (
    INSERT INTO payroll.bonus_adoption(instance_id,grant_id,id,source_revision)
    VALUES($1,$2,$3,coalesce(($4::jsonb->>'revisionId')::uuid,$2))
    ON CONFLICT(instance_id,grant_id,source_revision) DO NOTHING RETURNING instance_id,id
) SELECT payroll.adopted_bonus_store(instance_id,id,$4::jsonb) FROM head`
