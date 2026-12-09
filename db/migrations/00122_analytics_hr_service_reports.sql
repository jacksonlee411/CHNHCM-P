-- +goose Up
CREATE SCHEMA analytics;
CREATE TABLE analytics.hr_report (
    instance_id uuid NOT NULL, report_id uuid NOT NULL, publisher uuid NOT NULL,
    reported_on date NOT NULL, use_mode text NOT NULL CHECK (use_mode IN ('daily','bydate')),
    person_filter text NOT NULL, bu_filter text NOT NULL, area_filter text NOT NULL,
    subarea_filter text NOT NULL, scope_filter text NOT NULL CHECK (scope_filter IN ('all','direct','subtree','child','unregistered')),
    metric_version text NOT NULL, member_count integer NOT NULL CHECK (member_count >= 0),
    published_at timestamptz NOT NULL DEFAULT clock_timestamp(), scope_count integer NOT NULL CHECK (scope_count >= 0),
    CHECK ((member_count=0) = (scope_count>0)), UNIQUE(instance_id,report_id,scope_count),
    PRIMARY KEY (instance_id,report_id), UNIQUE (instance_id,report_id,member_count),
    UNIQUE (instance_id,report_id,publisher)
);
CREATE TABLE analytics.hr_report_member (
    instance_id uuid NOT NULL, report_id uuid NOT NULL, member_count integer NOT NULL,
    ordinal integer NOT NULL CHECK (ordinal BETWEEN 1 AND member_count),
    person_id uuid NOT NULL, person_name text NOT NULL, person_number text NOT NULL,
    employment_id uuid NOT NULL, assignment_id uuid NOT NULL, adopted_bu uuid, bu_code text NOT NULL,
    term_version uuid NOT NULL, founding_action uuid NOT NULL, founding_revision uuid NOT NULL,
    source_kind text NOT NULL CHECK (source_kind IN ('assignment','employment','unregistered')),
    service_record uuid, service_revision uuid, service_version uuid,
    area_id uuid, area_name text, area_version uuid, area_record uuid, area_revision uuid,
    subarea_id uuid, subarea_name text, child_version uuid, child_record uuid, child_revision uuid,
    PRIMARY KEY (instance_id,report_id,ordinal), UNIQUE (instance_id,report_id,assignment_id),
    FOREIGN KEY (instance_id,report_id,member_count) REFERENCES analytics.hr_report(instance_id,report_id,member_count),
    CHECK ((source_kind='unregistered') = (area_id IS NULL)),
    CHECK (num_nonnulls(service_record,service_revision,service_version,area_id,area_name,area_version,area_record,area_revision) IN (0,8)),
    CHECK (subarea_id IS NULL OR area_id IS NOT NULL),
    CHECK (num_nonnulls(subarea_id,subarea_name,child_version,child_record,child_revision) IN (0,5))
);
CREATE TABLE analytics.hr_report_scope (
    instance_id uuid NOT NULL, report_id uuid NOT NULL, scope_count integer NOT NULL,
    ordinal integer NOT NULL CHECK (ordinal BETWEEN 1 AND scope_count),
    enterprise_id uuid NOT NULL, scope_kind text NOT NULL CHECK (scope_kind IN ('hr_service','enterprise','person','employer','assignment')),
    scope_id uuid NOT NULL, subarea_id uuid, include_subareas boolean NOT NULL, person_id uuid, employer_id uuid,
    CHECK (subarea_id IS NULL OR (scope_kind='hr_service' AND NOT include_subareas AND subarea_id<>scope_id)),
    CHECK (NOT include_subareas OR scope_kind='hr_service'),
    CHECK ((scope_kind='assignment' AND person_id IS NOT NULL AND employer_id IS NOT NULL) OR
           (scope_kind<>'assignment' AND person_id IS NULL AND employer_id IS NULL)),
    CHECK (scope_kind<>'enterprise' OR scope_id=enterprise_id),
    PRIMARY KEY (instance_id,report_id,ordinal),
    FOREIGN KEY (instance_id,report_id,scope_count) REFERENCES analytics.hr_report(instance_id,report_id,scope_count)
);
CREATE TABLE analytics.hr_report_receipt (
    instance_id uuid NOT NULL, actor uuid NOT NULL, request_id uuid NOT NULL, report_id uuid NOT NULL,
    PRIMARY KEY (instance_id,actor,request_id), UNIQUE (instance_id,report_id),
    FOREIGN KEY (instance_id,report_id,actor) REFERENCES analytics.hr_report(instance_id,report_id,publisher)
);
CREATE TABLE analytics.hr_report_export (
    instance_id uuid NOT NULL, export_id uuid NOT NULL, actor uuid NOT NULL, request_id uuid NOT NULL,
    report_id uuid NOT NULL, purpose text NOT NULL CHECK (length(trim(purpose)) BETWEEN 1 AND 160),
    format_version text NOT NULL, content_digest bytea NOT NULL,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (instance_id,export_id), UNIQUE (instance_id,actor,request_id),
    FOREIGN KEY (instance_id,report_id) REFERENCES analytics.hr_report
);
-- +goose StatementBegin
CREATE FUNCTION analytics.protect_report_original() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'published report originals are immutable';
END $$;
-- +goose StatementEnd
CREATE TRIGGER immutable_original BEFORE UPDATE OR DELETE ON analytics.hr_report FOR EACH ROW EXECUTE FUNCTION analytics.protect_report_original();
CREATE TRIGGER immutable_original BEFORE UPDATE OR DELETE ON analytics.hr_report_member FOR EACH ROW EXECUTE FUNCTION analytics.protect_report_original();
CREATE TRIGGER immutable_original BEFORE UPDATE OR DELETE ON analytics.hr_report_scope FOR EACH ROW EXECUTE FUNCTION analytics.protect_report_original();
CREATE TRIGGER immutable_original BEFORE UPDATE OR DELETE ON analytics.hr_report_receipt FOR EACH ROW EXECUTE FUNCTION analytics.protect_report_original();
CREATE TRIGGER immutable_original BEFORE UPDATE OR DELETE ON analytics.hr_report_export FOR EACH ROW EXECUTE FUNCTION analytics.protect_report_original();
GRANT USAGE ON SCHEMA analytics TO chnhcm_app;
GRANT SELECT, INSERT ON ALL TABLES IN SCHEMA analytics TO chnhcm_app;

-- +goose Down
SELECT 1/0;
