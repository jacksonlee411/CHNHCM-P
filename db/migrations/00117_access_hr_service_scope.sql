-- +goose Up
ALTER TABLE access.policy_version DROP CONSTRAINT policy_version_scope_kind_check,
 ADD CONSTRAINT policy_version_scope_kind_check CHECK(scope_kind IN
 ('instance','enterprise','bu','department','position','defined_position','position_catalog','person','employer',
  'payroll_member','payroll_group','payroll_attribution','assignment_population','hr_service'));

ALTER FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]) RENAME TO valid_pre_hr_service_permission;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION access.valid_permission(instance_id uuid,scope_kind text,scope_id uuid,action text,read_fields text[],write_fields text[])
RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
 SELECT CASE
 WHEN action IN ('hrserviceobject.register','hrserviceobject.transfer','hrserviceobject.correct') THEN
    scope_kind IN ('enterprise','person','employer') AND read_fields=ARRAY['serviceAssignment'] AND write_fields=read_fields
 WHEN action IN ('hrservicecatalog.read','hrservicecatalog.maintain') THEN
    scope_kind='enterprise' AND read_fields=ARRAY['serviceCatalog']
    AND (write_fields=ARRAY['serviceCatalog'] OR (action='hrservicecatalog.read' AND cardinality(write_fields)=0))
 WHEN scope_kind='hr_service' OR action LIKE 'hrservice.%' THEN
    (scope_kind='hr_service' AND scope_id=instance_id OR scope_kind IN ('enterprise','person','employer') AND
      action IN ('hrservice.report.summary','hrservice.report.detail','hrservice.report.original','hrservice.report.publish','hrservice.report.export','hrservice.report.download')) AND
    read_fields <@ ARRAY['serviceAssignment','serviceRelationship','serviceResponsibility','serviceContract','arrangement','amount',
                         'serviceCount','serviceDetail','serviceOriginal','servicePublication','serviceExport','serviceDownload']
    AND write_fields <@ ARRAY['serviceAssignment','serviceContract','arrangement','amount','servicePublication']
    AND EXISTS (SELECT FROM (VALUES
      ('hrservice.assign','serviceAssignment',true),('hrservice.transfer.out','serviceAssignment',true),
      ('hrservice.transfer.in','serviceAssignment',true),('hrservice.relationship.read','serviceRelationship',false),
      ('hrservice.relationship.service.read','serviceResponsibility',false),('hrservice.relationship.service.history','serviceResponsibility',false),
      ('hrservice.assignment.service.read','serviceResponsibility',false),('hrservice.assignment.service.history','serviceResponsibility',false),
      ('hrservice.contract.read','serviceContract',false),('hrservice.contract.history','serviceContract',false),
      ('hrservice.contract.maintain','serviceContract',true),('hrservice.assignment.read','arrangement',false),
      ('hrservice.assignment.maintain','arrangement',true),('hrservice.pay.read','amount',false),
      ('hrservice.pay.maintain','amount',true),('hrservice.report.bydate','serviceCount',false),
      ('hrservice.report.summary','serviceCount',false),('hrservice.report.detail','serviceDetail',false),
      ('hrservice.report.original','serviceOriginal',false),('hrservice.report.export','serviceExport',false),
      ('hrservice.report.download','serviceDownload',false),('hrservice.report.publish','servicePublication',true)
    ) AS duty(key,field,writable)
    WHERE duty.key=action AND duty.field=ANY(read_fields) AND (NOT duty.writable OR duty.field=ANY(write_fields)))
 ELSE access.valid_pre_hr_service_permission(instance_id,scope_kind,scope_id,action,read_fields,write_fields) END
$$;
-- +goose StatementEnd

CREATE TABLE access.hr_service_selection (
    instance_id uuid NOT NULL,
    selection_id uuid NOT NULL,
    grant_id uuid,
    mandate_id uuid,
    area_id uuid NOT NULL,
    area_source_version uuid NOT NULL,
    area_record_id uuid NOT NULL,
    area_revision uuid NOT NULL,
    area_code text NOT NULL CHECK (btrim(area_code) <> ''),
    area_name text NOT NULL CHECK (btrim(area_name) <> ''),
    include_subareas boolean NOT NULL,
    subarea_id uuid,
    subarea_source_version uuid,
    subarea_record_id uuid,
    subarea_revision uuid,
    subarea_code text,
    subarea_name text,
    PRIMARY KEY(instance_id,selection_id),
    CHECK(num_nonnulls(grant_id,mandate_id)=1 AND coalesce(grant_id,mandate_id)=selection_id),
    CHECK(num_nonnulls(subarea_id,subarea_source_version,subarea_record_id,subarea_revision,subarea_code,subarea_name) IN (0,6)),
    CHECK(subarea_id IS NULL OR (NOT include_subareas AND subarea_id<>area_id AND btrim(subarea_code)<>'' AND btrim(subarea_name)<>'')),
    FOREIGN KEY(instance_id,grant_id) REFERENCES access.grant_assignment(instance_id,grant_id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY(instance_id,mandate_id) REFERENCES access.management_mandate(instance_id,id) DEFERRABLE INITIALLY DEFERRED
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON access.hr_service_selection
 FOR EACH ROW EXECUTE FUNCTION access.freeze_scope_original();
GRANT SELECT,INSERT ON access.hr_service_selection TO chnhcm_app;

-- +goose StatementBegin
CREATE FUNCTION access.hr_service_selection_value(inst uuid,owner uuid,for_grant boolean) RETURNS jsonb
LANGUAGE sql STABLE STRICT AS $$
SELECT jsonb_build_object('area',jsonb_build_object('id',area_id,'sourceVersion',area_source_version,'recordId',area_record_id,'revision',area_revision,'code',area_code,'name',area_name))
    || CASE WHEN include_subareas THEN jsonb_build_object('includeSubareas',true) ELSE '{}'::jsonb END
    || CASE WHEN subarea_id IS NOT NULL THEN jsonb_build_object('subarea',jsonb_build_object(
          'id',subarea_id,'sourceVersion',subarea_source_version,'recordId',subarea_record_id,'revision',subarea_revision,'code',subarea_code,'name',subarea_name)) ELSE '{}'::jsonb END
FROM access.hr_service_selection
WHERE (instance_id,selection_id)=(inst,owner) AND (grant_id IS NOT NULL)=for_grant
$$;
-- +goose StatementEnd

-- Both the original binding and the issuing selection must exist together at commit.
-- +goose StatementBegin
CREATE FUNCTION access.check_hr_service_selection() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    grant_owner uuid;
    mandate_owner uuid;
    scope_version uuid;
    scoped boolean;
    selected boolean;
BEGIN
    IF TG_TABLE_NAME='grant_revision' THEN
        grant_owner:=NEW.grant_id;
        scope_version:=NEW.scope_id;
    ELSIF TG_TABLE_NAME='management_mandate' THEN
        mandate_owner:=NEW.id;
        scope_version:=NEW.scope_id;
    ELSE
        grant_owner:=NEW.grant_id;
        mandate_owner:=NEW.mandate_id;
        IF grant_owner IS NOT NULL THEN
            SELECT scope_id INTO STRICT scope_version FROM access.grant_revision
            WHERE (instance_id,grant_id,revision)=(NEW.instance_id,grant_owner,1);
        ELSE
            SELECT scope_id INTO STRICT scope_version FROM access.management_mandate
            WHERE (instance_id,id)=(NEW.instance_id,mandate_owner);
        END IF;
    END IF;
    SELECT scope_kind='hr_service' INTO STRICT scoped FROM access.policy_version
    WHERE (instance_id,kind,version_id)=(NEW.instance_id,'scope',scope_version);
    SELECT EXISTS(SELECT FROM access.hr_service_selection s
      WHERE (s.instance_id,s.selection_id)=(NEW.instance_id,coalesce(grant_owner,mandate_owner))
      AND (s.grant_id IS NOT NULL)=(grant_owner IS NOT NULL)) INTO selected;
    IF scoped<>selected THEN
        RAISE EXCEPTION 'HR service selection must match its original scope' USING ERRCODE='23514';
    END IF;
    RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER hr_service_binding AFTER INSERT ON access.grant_revision DEFERRABLE INITIALLY DEFERRED
 FOR EACH ROW EXECUTE FUNCTION access.check_hr_service_selection();
CREATE CONSTRAINT TRIGGER hr_service_binding AFTER INSERT ON access.management_mandate DEFERRABLE INITIALLY DEFERRED
 FOR EACH ROW EXECUTE FUNCTION access.check_hr_service_selection();
CREATE CONSTRAINT TRIGGER hr_service_binding AFTER INSERT ON access.hr_service_selection DEFERRABLE INITIALLY DEFERRED
 FOR EACH ROW EXECUTE FUNCTION access.check_hr_service_selection();

ALTER FUNCTION access.original_command(uuid,uuid) RENAME TO original_pre_hr_service_command;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION access.original_command(inst uuid,request uuid) RETURNS jsonb LANGUAGE sql STABLE STRICT AS $$
SELECT access.original_pre_hr_service_command(inst,request)
    || CASE WHEN selected IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('HRService',selected) END
FROM access.grant_revision r
CROSS JOIN LATERAL (SELECT CASE WHEN r.operation='issue' THEN access.hr_service_selection_value(inst,r.grant_id,true) END) v(selected)
WHERE (r.instance_id,r.request_id)=(inst,request)
$$;
-- +goose StatementEnd
-- +goose Down
SELECT 1/0;
