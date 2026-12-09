-- +goose Up
CREATE TABLE organization.department_management_cutover (
    instance_id uuid PRIMARY KEY, enterprise_id uuid NOT NULL, business_date date NOT NULL,
    FOREIGN KEY(instance_id,enterprise_id) REFERENCES organization.enterprise
);
CREATE TABLE organization.department_management_policy (
    instance_id uuid NOT NULL, department_id uuid NOT NULL, revision_id uuid NOT NULL,
    record_id uuid NOT NULL, source_version uuid NOT NULL, effective_from date NOT NULL,
    management_mode text NOT NULL CHECK (management_mode IN ('designated','inherit')),
    designated_bu uuid,
    legacy_bu uuid, legacy_parent uuid, legacy_end date, legacy_relation_source uuid, legacy_relation_member uuid,
    CHECK ((management_mode='designated')=(designated_bu IS NOT NULL)),
    CHECK (legacy_end IS NULL OR legacy_end>effective_from),
    CHECK ((legacy_bu IS NULL AND legacy_end IS NULL AND legacy_parent IS NULL AND legacy_relation_source IS NULL AND legacy_relation_member IS NULL)
       OR (legacy_bu IS NOT NULL AND legacy_relation_source IS NOT NULL AND legacy_relation_member IS NOT NULL)),
    PRIMARY KEY(instance_id,department_id,revision_id),
    FOREIGN KEY(instance_id,department_id) REFERENCES organization.department(instance_id,department_id),
    FOREIGN KEY(instance_id,designated_bu) REFERENCES organization.business_unit(instance_id,bu_id)
);
-- Only the Go date kernel produces this replaceable projection of the current heads.
CREATE TABLE organization.department_management_period (
    instance_id uuid NOT NULL, department_id uuid NOT NULL, start_on date NOT NULL, end_before date,
    actual_bu uuid NOT NULL, specifying_department uuid NOT NULL, specifying_record uuid NOT NULL, specifying_revision uuid NOT NULL,
    PRIMARY KEY(instance_id,department_id,start_on), CHECK (end_before IS NULL OR start_on<end_before),
    FOREIGN KEY(instance_id,department_id) REFERENCES organization.department(instance_id,department_id),
    FOREIGN KEY(instance_id,actual_bu) REFERENCES organization.business_unit(instance_id,bu_id)
);
CREATE INDEX department_management_actual_bu ON organization.department_management_period(instance_id,actual_bu,department_id,start_on);
GRANT SELECT, INSERT, DELETE ON organization.department_management_period TO chnhcm_app;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION organization.department_management_bu_at(
    tenant uuid, department uuid, business_day date, recorded_bu uuid
) RETURNS uuid LANGUAGE sql STABLE AS $$
    SELECT coalesce((
        SELECT p.actual_bu
        FROM organization.department_management_period p
        WHERE p.instance_id=tenant AND p.department_id=department
          AND p.start_on<=business_day AND (p.end_before IS NULL OR business_day<p.end_before)
        ORDER BY p.start_on DESC LIMIT 1
    ), recorded_bu)
$$;
-- +goose StatementEnd
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON organization.department_management_cutover
FOR EACH ROW EXECUTE FUNCTION organization.immutable_history();
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON organization.department_management_policy
FOR EACH ROW EXECUTE FUNCTION organization.immutable_history();
GRANT SELECT ON organization.department_management_cutover TO chnhcm_app;
GRANT SELECT, INSERT ON organization.department_management_policy TO chnhcm_app;

-- +goose Down
SELECT 1/0;
