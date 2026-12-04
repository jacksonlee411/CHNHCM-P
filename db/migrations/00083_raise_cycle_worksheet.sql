-- +goose Up
CREATE TABLE compensation.raise_cycle (
 instance_id uuid NOT NULL, id uuid NOT NULL, enterprise_id uuid NOT NULL, policy jsonb NOT NULL,
 PRIMARY KEY(instance_id,id)
);
CREATE TABLE compensation.raise_pool (
 instance_id uuid NOT NULL, cycle_id uuid NOT NULL, reference text NOT NULL,
 measure text NOT NULL CHECK(measure IN ('FISCAL','ANNUAL')), funded bigint NOT NULL CHECK(funded>0),
 PRIMARY KEY(instance_id,reference), FOREIGN KEY(instance_id,cycle_id) REFERENCES compensation.raise_cycle
);
CREATE INDEX raise_pool_by_cycle ON compensation.raise_pool(instance_id,cycle_id);
CREATE TABLE compensation.raise_line (
 instance_id uuid NOT NULL, id uuid NOT NULL, cycle_id uuid NOT NULL, assignment_id uuid NOT NULL,
 person_id uuid NOT NULL, record_number integer NOT NULL, basis jsonb NOT NULL,
 PRIMARY KEY(instance_id,id), UNIQUE(instance_id,cycle_id,assignment_id),
 FOREIGN KEY(instance_id,cycle_id) REFERENCES compensation.raise_cycle
);
CREATE TABLE compensation.raise_receipt (
 instance_id uuid NOT NULL, subject_id uuid NOT NULL, request_id uuid NOT NULL, digest bytea NOT NULL,
 fact jsonb NOT NULL, PRIMARY KEY(instance_id,subject_id,request_id)
);
-- +goose StatementBegin
DO $$
DECLARE rel regclass;
BEGIN
 FOREACH rel IN ARRAY ARRAY['compensation.raise_cycle'::regclass,'compensation.raise_pool','compensation.raise_line','compensation.raise_receipt']
 LOOP
  EXECUTE format('CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON %s FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact()',rel);
  EXECUTE format('GRANT SELECT,INSERT ON %s TO chnhcm_app',rel);
 END LOOP;
END $$;
-- +goose StatementEnd
ALTER FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]) RENAME TO valid_pre_raise_permission;
CREATE OR REPLACE FUNCTION access.valid_permission(instance_id uuid,scope_kind text,scope_id uuid,action text,read_fields text[],write_fields text[])
 RETURNS boolean LANGUAGE sql IMMUTABLE AS
 'SELECT access.valid_pre_raise_permission(instance_id,scope_kind,scope_id,action,read_fields,write_fields)
 OR (scope_kind=''enterprise'' AND action IN (''raise.read'',''raise.manage'',''raise.budget'',''raise.allocate'',''raise.confirm'')
 AND read_fields=ARRAY[''amount''] AND cardinality(write_fields)=0)';
-- +goose Down
SELECT 1/0;
