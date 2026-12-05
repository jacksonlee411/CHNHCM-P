-- +goose Up
-- Acquire all writer locks before inventorying any of the five original columns.
LOCK TABLE compensation.raise_cycle, compensation.raise_line, compensation.raise_receipt,
           compensation.raise_allocation IN ACCESS EXCLUSIVE MODE;

-- +goose StatementBegin
CREATE FUNCTION pg_temp.raise_shape(doc jsonb, fields text[], types text[], required text[])
RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT CASE WHEN jsonb_typeof(doc) <> 'object' THEN false ELSE
     doc ?& required AND doc - fields = '{}'::jsonb AND NOT EXISTS (
       SELECT FROM unnest(fields,types) AS f(key,kind) WHERE doc ? key AND NOT
       CASE kind
         WHEN 'text' THEN jsonb_typeof(doc->key)='string'
         WHEN 'uuid' THEN jsonb_typeof(doc->key)='string' AND pg_input_is_valid(doc->>key,'uuid')
         WHEN 'date' THEN jsonb_typeof(doc->key)='string' AND doc->>key ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}$'
                          AND pg_input_is_valid(doc->>key,'date')
         ELSE jsonb_typeof(doc->key)='number' AND pg_input_is_valid(doc->>key,kind)
       END) END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
DECLARE defects text;
BEGIN
 WITH invalid(field) AS (
     SELECT 'compensation.raise_cycle.policy' FROM compensation.raise_cycle
     WHERE NOT pg_temp.raise_shape(policy,ARRAY['name','fiscalFrom','fiscalThrough','effectiveDate','openDate','closeDate'],
       ARRAY['text','date','date','date','date','date'],ARRAY['name','fiscalFrom','fiscalThrough','effectiveDate','openDate','closeDate'])
     UNION ALL SELECT 'compensation.raise_line.basis' FROM compensation.raise_line
     WHERE NOT pg_temp.raise_shape(basis,ARRAY['assignmentSource','baseAwardId','baseRevision','monthlyCents','planId','issue'],
       ARRAY['uuid','uuid','uuid','bigint','uuid','text'],ARRAY['assignmentSource','monthlyCents'])
     UNION ALL SELECT 'compensation.raise_receipt.fact' FROM compensation.raise_receipt
     WHERE NOT pg_temp.raise_shape(fact,ARRAY['cycleId','lineId','version','awardId','revision'],
       ARRAY['uuid','uuid','integer','uuid','uuid'],ARRAY['cycleId'])
     UNION ALL SELECT 'compensation.raise_allocation.parts' FROM compensation.raise_allocation a
     WHERE CASE WHEN jsonb_typeof(parts) <> 'array' THEN true ELSE EXISTS (
       SELECT FROM jsonb_array_elements(parts) part WHERE NOT pg_temp.raise_shape(part,
         ARRAY['reason','reference','monthlyCents'],ARRAY['text','text','bigint'],ARRAY['reason','reference','monthlyCents'])
       OR NOT EXISTS (SELECT FROM compensation.raise_line l JOIN compensation.raise_pool p USING(instance_id,cycle_id)
         WHERE (l.instance_id,l.id)=(a.instance_id,a.line_id) AND p.reference=part->>'reference')) END
     UNION ALL SELECT 'compensation.raise_allocation.costs' FROM compensation.raise_allocation a
     WHERE CASE WHEN jsonb_typeof(costs) <> 'object' THEN true ELSE EXISTS (
       SELECT FROM jsonb_each(costs) f WHERE jsonb_typeof(value)<>'number' OR NOT pg_input_is_valid(value::text,'bigint')
       OR NOT EXISTS (SELECT FROM compensation.raise_line l JOIN compensation.raise_pool p USING(instance_id,cycle_id)
         WHERE (l.instance_id,l.id)=(a.instance_id,a.line_id) AND p.reference=f.key)) END
 )
 SELECT string_agg(format('%s=%s',field,n),', ' ORDER BY field) INTO defects
 FROM (SELECT field,count(*) n FROM invalid GROUP BY field) counts;
 IF defects IS NOT NULL THEN RAISE EXCEPTION 'unmapped raise fields (rows): %',defects; END IF;
END $$;
-- +goose StatementEnd

DROP FUNCTION pg_temp.raise_shape(jsonb,text[],text[],text[]);

ALTER TABLE compensation.raise_cycle ADD COLUMN name text, ADD COLUMN fiscal_from date,
    ADD COLUMN fiscal_through date, ADD COLUMN effective_date date, ADD COLUMN open_date date, ADD COLUMN close_date date;
ALTER TABLE compensation.raise_line ADD COLUMN assignment_source uuid, ADD COLUMN base_award_id uuid,
    ADD COLUMN base_revision uuid, ADD COLUMN monthly_cents bigint, ADD COLUMN plan_id uuid, ADD COLUMN issue text;
ALTER TABLE compensation.raise_receipt ADD COLUMN cycle_id uuid, ADD COLUMN line_id uuid,
    ADD COLUMN allocation_version integer, ADD COLUMN award_id uuid, ADD COLUMN revision uuid;
ALTER TABLE compensation.raise_allocation ADD COLUMN increment_count integer, ADD COLUMN pool_count integer;
ALTER TABLE compensation.raise_allocation DISABLE TRIGGER immutable_fact;
UPDATE compensation.raise_allocation SET increment_count=jsonb_array_length(parts),
    pool_count=(SELECT count(*) FROM jsonb_object_keys(costs));
ALTER TABLE compensation.raise_allocation ENABLE TRIGGER immutable_fact;

ALTER TABLE compensation.raise_cycle DISABLE TRIGGER immutable_fact;
UPDATE compensation.raise_cycle SET name=policy->>'name', fiscal_from=(policy->>'fiscalFrom')::date,
 fiscal_through=(policy->>'fiscalThrough')::date, effective_date=(policy->>'effectiveDate')::date,
 open_date=(policy->>'openDate')::date, close_date=(policy->>'closeDate')::date;
ALTER TABLE compensation.raise_cycle ENABLE TRIGGER immutable_fact;
ALTER TABLE compensation.raise_line DISABLE TRIGGER immutable_fact;
UPDATE compensation.raise_line SET assignment_source=(basis->>'assignmentSource')::uuid, base_award_id=(basis->>'baseAwardId')::uuid,
 base_revision=(basis->>'baseRevision')::uuid, monthly_cents=(basis->>'monthlyCents')::bigint, plan_id=(basis->>'planId')::uuid, issue=basis->>'issue';
ALTER TABLE compensation.raise_line ENABLE TRIGGER immutable_fact;
ALTER TABLE compensation.raise_receipt DISABLE TRIGGER immutable_fact;
UPDATE compensation.raise_receipt SET cycle_id=(fact->>'cycleId')::uuid, line_id=(fact->>'lineId')::uuid,
 allocation_version=(fact->>'version')::integer, award_id=(fact->>'awardId')::uuid, revision=(fact->>'revision')::uuid;
ALTER TABLE compensation.raise_receipt ENABLE TRIGGER immutable_fact;

CREATE TABLE compensation.raise_increment (
 instance_id uuid NOT NULL, line_id uuid NOT NULL, version integer NOT NULL, ordinal bigint NOT NULL CHECK(ordinal>0),
 reason text NOT NULL, reference text NOT NULL, monthly_cents bigint NOT NULL,
 PRIMARY KEY(instance_id,line_id,version,ordinal),
 FOREIGN KEY(instance_id,line_id,version) REFERENCES compensation.raise_allocation,
 FOREIGN KEY(instance_id,reference) REFERENCES compensation.raise_pool
);
CREATE TABLE compensation.raise_pool_charge (
 instance_id uuid NOT NULL, line_id uuid NOT NULL, version integer NOT NULL, reference text NOT NULL, cents bigint NOT NULL,
 PRIMARY KEY(instance_id,line_id,version,reference),
 FOREIGN KEY(instance_id,line_id,version) REFERENCES compensation.raise_allocation,
 FOREIGN KEY(instance_id,reference) REFERENCES compensation.raise_pool
);
INSERT INTO compensation.raise_increment(instance_id,line_id,version,ordinal,reason,reference,monthly_cents)
 SELECT instance_id,line_id,version,n,part->>'reason',part->>'reference',(part->>'monthlyCents')::bigint
 FROM compensation.raise_allocation CROSS JOIN LATERAL jsonb_array_elements(parts) WITH ORDINALITY AS member(part,n);
INSERT INTO compensation.raise_pool_charge(instance_id,line_id,version,reference,cents)
 SELECT instance_id,line_id,version,key,value::bigint FROM compensation.raise_allocation CROSS JOIN LATERAL jsonb_each_text(costs);

-- +goose StatementBegin
DO $$
DECLARE defects text;
BEGIN
 WITH mismatches(field) AS (
     SELECT 'compensation.raise_cycle.policy' FROM compensation.raise_cycle WHERE policy IS DISTINCT FROM jsonb_build_object(
       'name',name,'fiscalFrom',fiscal_from,'fiscalThrough',fiscal_through,'effectiveDate',effective_date,'openDate',open_date,'closeDate',close_date)
     UNION ALL SELECT 'compensation.raise_line.basis' FROM compensation.raise_line WHERE basis IS DISTINCT FROM jsonb_strip_nulls(jsonb_build_object(
       'assignmentSource',assignment_source,'baseAwardId',base_award_id,'baseRevision',base_revision,'monthlyCents',monthly_cents,'planId',plan_id,'issue',issue))
     UNION ALL SELECT 'compensation.raise_receipt.fact' FROM compensation.raise_receipt WHERE fact IS DISTINCT FROM jsonb_strip_nulls(jsonb_build_object(
       'cycleId',cycle_id,'lineId',line_id,'version',allocation_version,'awardId',award_id,'revision',revision))
     UNION ALL SELECT 'compensation.raise_allocation.parts' FROM compensation.raise_allocation a
     WHERE parts IS DISTINCT FROM coalesce((SELECT jsonb_agg(jsonb_build_object('reason',reason,'reference',reference,'monthlyCents',monthly_cents) ORDER BY ordinal)
       FROM compensation.raise_increment p WHERE (p.instance_id,p.line_id,p.version)=(a.instance_id,a.line_id,a.version)),'[]'::jsonb)
     UNION ALL SELECT 'compensation.raise_allocation.costs' FROM compensation.raise_allocation a
     WHERE costs IS DISTINCT FROM coalesce((SELECT jsonb_object_agg(reference,cents) FROM compensation.raise_pool_charge c
       WHERE (c.instance_id,c.line_id,c.version)=(a.instance_id,a.line_id,a.version)),'{}'::jsonb)
 )
 SELECT string_agg(format('%s=%s',field,n),', ' ORDER BY field) INTO defects
 FROM (SELECT field,count(*) n FROM mismatches GROUP BY field) counts;
 IF defects IS NOT NULL THEN RAISE EXCEPTION 'raise reconciliation (rows): %',defects; END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE compensation.raise_cycle ALTER name SET NOT NULL, ALTER fiscal_from SET NOT NULL, ALTER fiscal_through SET NOT NULL,
 ALTER effective_date SET NOT NULL, ALTER open_date SET NOT NULL, ALTER close_date SET NOT NULL, DROP COLUMN policy;
ALTER TABLE compensation.raise_line ALTER assignment_source SET NOT NULL, ALTER monthly_cents SET NOT NULL, DROP COLUMN basis,
 ADD FOREIGN KEY(instance_id,assignment_id,base_award_id,base_revision) REFERENCES compensation.award_revision(instance_id,assignment_id,award_id,revision);
ALTER TABLE compensation.raise_receipt ALTER cycle_id SET NOT NULL, DROP COLUMN fact,
 ADD FOREIGN KEY(instance_id,cycle_id) REFERENCES compensation.raise_cycle,
 ADD FOREIGN KEY(instance_id,line_id,allocation_version) REFERENCES compensation.raise_allocation,
 ADD FOREIGN KEY(instance_id,award_id,revision) REFERENCES compensation.award_revision;
ALTER TABLE compensation.raise_allocation DROP COLUMN parts, DROP COLUMN costs,
 ALTER increment_count SET NOT NULL, ALTER pool_count SET NOT NULL, ADD CHECK(increment_count>=0 AND pool_count>=0);

-- The two counts commit with the allocation. Immutability, unique positions
-- and the deferred check also reject a later insert into a historical version.
-- +goose StatementBegin
CREATE FUNCTION compensation.check_raise_members() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE expected_parts integer; expected_pools integer;
BEGIN
 SELECT increment_count,pool_count INTO STRICT expected_parts,expected_pools FROM compensation.raise_allocation
 WHERE (instance_id,line_id,version)=(NEW.instance_id,NEW.line_id,NEW.version);
 IF NOT (SELECT count(*)=expected_parts AND coalesce(max(ordinal),0)=expected_parts FROM compensation.raise_increment
         WHERE (instance_id,line_id,version)=(NEW.instance_id,NEW.line_id,NEW.version))
    OR NOT (SELECT count(*)=expected_pools FROM compensation.raise_pool_charge
         WHERE (instance_id,line_id,version)=(NEW.instance_id,NEW.line_id,NEW.version)) THEN
   RAISE EXCEPTION 'incomplete or sealed raise allocation';
 END IF;
 IF EXISTS (SELECT FROM (
     SELECT reference FROM compensation.raise_increment WHERE (instance_id,line_id,version)=(NEW.instance_id,NEW.line_id,NEW.version)
     UNION SELECT reference FROM compensation.raise_pool_charge WHERE (instance_id,line_id,version)=(NEW.instance_id,NEW.line_id,NEW.version)
   ) member JOIN compensation.raise_pool p ON (p.instance_id,p.reference)=(NEW.instance_id,member.reference)
     JOIN compensation.raise_line l ON (l.instance_id,l.id)=(NEW.instance_id,NEW.line_id) WHERE p.cycle_id<>l.cycle_id) THEN
   RAISE EXCEPTION 'raise allocation requires funding from its own cycle';
 END IF;
 RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER complete_members AFTER INSERT ON compensation.raise_allocation DEFERRABLE INITIALLY DEFERRED
 FOR EACH ROW EXECUTE FUNCTION compensation.check_raise_members();
CREATE CONSTRAINT TRIGGER complete_members AFTER INSERT ON compensation.raise_increment DEFERRABLE INITIALLY DEFERRED
 FOR EACH ROW EXECUTE FUNCTION compensation.check_raise_members();
CREATE CONSTRAINT TRIGGER complete_members AFTER INSERT ON compensation.raise_pool_charge DEFERRABLE INITIALLY DEFERRED
 FOR EACH ROW EXECUTE FUNCTION compensation.check_raise_members();
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON compensation.raise_increment FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON compensation.raise_pool_charge FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
GRANT SELECT,INSERT ON compensation.raise_increment,compensation.raise_pool_charge TO chnhcm_app;

-- +goose Down
SELECT 1/0;
