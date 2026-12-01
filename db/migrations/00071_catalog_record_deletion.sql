-- +goose Up
CREATE TABLE personnel.address_type_stop_deletion (
 instance_id uuid NOT NULL, item_id uuid NOT NULL, revision uuid NOT NULL, stop_revision uuid NOT NULL,
 operator_name text NOT NULL,
 PRIMARY KEY(instance_id,item_id,revision),
 FOREIGN KEY(instance_id,item_id,revision) REFERENCES personnel.address_type_revision,
 FOREIGN KEY(instance_id,item_id,stop_revision) REFERENCES personnel.address_type_revision,
 CHECK(revision<>stop_revision)
);
CREATE TRIGGER immutable_deletion BEFORE UPDATE OR DELETE ON personnel.address_type_stop_deletion
 FOR EACH ROW EXECUTE FUNCTION personnel.reject_address_type_revision_change();
GRANT SELECT,INSERT ON personnel.address_type_stop_deletion TO chnhcm_app;

ALTER FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]) RENAME TO valid_pre_catalog_deletion_permission;
CREATE FUNCTION access.valid_permission(instance_id uuid,scope_kind text,scope_id uuid,action text,read_fields text[],write_fields text[])
 RETURNS boolean LANGUAGE sql IMMUTABLE AS
 'SELECT CASE WHEN action IN (''country.record.delete'',''geoarea.record.delete'') THEN
    scope_kind=''instance'' AND scope_id=instance_id AND cardinality(write_fields)=0 AND read_fields <@
    CASE WHEN action=''country.record.delete'' THEN ARRAY[''code'',''name'',''nameEn'',''phoneCode'',''state'',''effectiveDate'',''operationType'',''operationReason'']
    ELSE ARRAY[''code'',''name'',''scheme'',''nature'',''level'',''countryRegionId'',''parentAreaId'',''geoAreaPath'',''state'',''effectiveDate'',''operationType'',''operationReason''] END
    ELSE access.valid_pre_catalog_deletion_permission(instance_id,scope_kind,scope_id,action,read_fields,write_fields) END';

-- +goose Down
-- Deletion originals and intervening historical versions are durable.
SELECT 1/0;
