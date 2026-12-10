-- +goose Up
-- An assignment FK also fixes its actual relationship across rehire.
ALTER TABLE staffing.assignment ADD UNIQUE (instance_id, employment_id, id);

CREATE TABLE staffing.hr_service_revision (
    instance_id uuid NOT NULL,
    employment_id uuid NOT NULL,
    assignment_id uuid,
    owner_id uuid GENERATED ALWAYS AS (coalesce(assignment_id, employment_id)) STORED,
    is_term boolean GENERATED ALWAYS AS (assignment_id IS NOT NULL) STORED,
    record_id uuid NOT NULL,
    revision uuid NOT NULL,
    previous_revision uuid,
    previous_version uuid,
    operation text NOT NULL CHECK (operation IN ('assign','transfer','correct','end','delete')),
    period daterange NOT NULL CHECK (NOT isempty(period) AND NOT lower_inf(period)),
    area_id uuid NOT NULL,
    area_revision uuid NOT NULL,
    subarea_id uuid,
    subarea_revision uuid,
    actor uuid NOT NULL,
    operator_name text NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    submission_id uuid NOT NULL,
    input_digest text NOT NULL,
    PRIMARY KEY (instance_id,revision),
    UNIQUE (instance_id,is_term,owner_id,revision),
    UNIQUE (instance_id,employment_id,is_term,owner_id,record_id,revision),
    UNIQUE (instance_id,actor,submission_id),
    CHECK ((assignment_id IS NULL) = upper_inf(period)),
    CHECK ((subarea_id IS NULL) = (subarea_revision IS NULL)),
    CHECK ((operation IN ('assign','transfer')) = (previous_revision IS NULL)),
    FOREIGN KEY (instance_id,employment_id) REFERENCES staffing.employment,
    FOREIGN KEY (instance_id,employment_id,assignment_id) REFERENCES staffing.assignment(instance_id,employment_id,id),
    FOREIGN KEY (instance_id,is_term,owner_id,previous_version)
        REFERENCES staffing.hr_service_revision(instance_id,is_term,owner_id,revision),
    FOREIGN KEY (instance_id,employment_id,is_term,owner_id,record_id,previous_revision)
        REFERENCES staffing.hr_service_revision(instance_id,employment_id,is_term,owner_id,record_id,revision)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON staffing.hr_service_revision
    FOR EACH ROW EXECUTE FUNCTION staffing.immutable_fact();

CREATE TABLE staffing.hr_service_not_applied (
    instance_id uuid NOT NULL, actor uuid NOT NULL, submission_id uuid NOT NULL,
    PRIMARY KEY (instance_id,actor,submission_id)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON staffing.hr_service_not_applied
    FOR EACH ROW EXECUTE FUNCTION staffing.immutable_fact();

-- A head with no version records no assignment. Locking that existing row
-- also protects the first assignment against a stale cooperating snapshot.
CREATE TABLE staffing.hr_service_head (
    instance_id uuid NOT NULL,
    employment_id uuid NOT NULL,
    assignment_id uuid,
    owner_id uuid GENERATED ALWAYS AS (coalesce(assignment_id, employment_id)) STORED,
    is_term boolean GENERATED ALWAYS AS (assignment_id IS NOT NULL) STORED,
    version uuid,
    PRIMARY KEY (instance_id,employment_id,is_term,owner_id),
    FOREIGN KEY (instance_id,employment_id) REFERENCES staffing.employment,
    FOREIGN KEY (instance_id,employment_id,assignment_id) REFERENCES staffing.assignment(instance_id,employment_id,id),
    FOREIGN KEY (instance_id,is_term,owner_id,version)
        REFERENCES staffing.hr_service_revision(instance_id,is_term,owner_id,revision)
);
INSERT INTO staffing.hr_service_head(instance_id,employment_id)
    SELECT instance_id,id FROM staffing.employment;
INSERT INTO staffing.hr_service_head(instance_id,employment_id,assignment_id)
    SELECT instance_id,employment_id,id FROM staffing.assignment;

-- +goose StatementBegin
CREATE FUNCTION staffing.initialize_hr_service_head() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_TABLE_NAME = 'employment' THEN
        INSERT INTO staffing.hr_service_head(instance_id,employment_id) VALUES (NEW.instance_id,NEW.id);
    ELSE
        INSERT INTO staffing.hr_service_head(instance_id,employment_id,assignment_id) VALUES (NEW.instance_id,NEW.employment_id,NEW.id);
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER initialize_hr_service_head AFTER INSERT ON staffing.employment
    FOR EACH ROW EXECUTE FUNCTION staffing.initialize_hr_service_head();
CREATE TRIGGER initialize_hr_service_head AFTER INSERT ON staffing.assignment
    FOR EACH ROW EXECUTE FUNCTION staffing.initialize_hr_service_head();

CREATE TABLE staffing.hr_service_member (
    instance_id uuid NOT NULL,
    employment_id uuid NOT NULL,
    assignment_id uuid,
    owner_id uuid GENERATED ALWAYS AS (coalesce(assignment_id, employment_id)) STORED,
    is_term boolean GENERATED ALWAYS AS (assignment_id IS NOT NULL) STORED,
    record_id uuid NOT NULL,
    revision uuid NOT NULL,
    PRIMARY KEY (instance_id,employment_id,is_term,owner_id,record_id),
    FOREIGN KEY (instance_id,employment_id,is_term,owner_id,record_id,revision)
        REFERENCES staffing.hr_service_revision(instance_id,employment_id,is_term,owner_id,record_id,revision)
);
CREATE INDEX hr_service_revision_catalog ON staffing.hr_service_revision (instance_id,area_id,subarea_id,revision);

-- Each publication preserves the catalog rows used across each effective
-- interval, including a future change of name in the same stable area.
CREATE TABLE staffing.hr_service_catalog_adoption (
    instance_id uuid NOT NULL,
    publication uuid NOT NULL,
    record_revision uuid NOT NULL,
    period daterange NOT NULL CHECK (NOT isempty(period) AND NOT lower_inf(period)),
    area_source uuid NOT NULL,
    area_record uuid NOT NULL,
    area_revision uuid NOT NULL,
    area_name text NOT NULL CHECK (area_name <> ''),
    subarea_source uuid,
    subarea_record uuid,
    subarea_revision uuid,
    subarea_name text,
    PRIMARY KEY (instance_id,publication,record_revision,period),
    EXCLUDE USING gist (instance_id WITH =,publication WITH =,record_revision WITH =,period WITH &&),
    CHECK ((subarea_source IS NULL)=(subarea_record IS NULL) AND (subarea_source IS NULL)=(subarea_revision IS NULL)
        AND (subarea_source IS NULL)=(subarea_name IS NULL) AND subarea_name <> ''),
    FOREIGN KEY (instance_id,publication) REFERENCES staffing.hr_service_revision,
    FOREIGN KEY (instance_id,record_revision) REFERENCES staffing.hr_service_revision
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON staffing.hr_service_catalog_adoption
    FOR EACH ROW EXECUTE FUNCTION staffing.immutable_fact();

-- Pin the actual M04 original used for a new contract process. Existing
-- processes without an adoption continue to refer to their own originals.
CREATE TABLE staffing.contract_hr_service (
    instance_id uuid NOT NULL,
    contract_id uuid NOT NULL,
    version uuid NOT NULL,
    employment_id uuid NOT NULL,
    service_revision uuid NOT NULL,
    service_publication uuid NOT NULL,
    is_term boolean NOT NULL DEFAULT false CHECK (NOT is_term),
    PRIMARY KEY (instance_id,contract_id,version),
    FOREIGN KEY (instance_id,contract_id,version) REFERENCES staffing.contract_process,
    FOREIGN KEY (instance_id,employment_id,contract_id) REFERENCES staffing.employment_contract(instance_id,employment_id,id),
    FOREIGN KEY (instance_id,is_term,employment_id,service_revision)
        REFERENCES staffing.hr_service_revision(instance_id,is_term,owner_id,revision),
    FOREIGN KEY (instance_id,is_term,employment_id,service_publication)
        REFERENCES staffing.hr_service_revision(instance_id,is_term,owner_id,revision)
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON staffing.contract_hr_service
    FOR EACH ROW EXECUTE FUNCTION staffing.immutable_fact();
GRANT SELECT,INSERT ON staffing.hr_service_revision,staffing.hr_service_not_applied,staffing.hr_service_head,staffing.hr_service_member,staffing.hr_service_catalog_adoption,staffing.contract_hr_service TO chnhcm_app;
GRANT UPDATE(version) ON staffing.hr_service_head TO chnhcm_app;
GRANT UPDATE(revision),DELETE ON staffing.hr_service_member TO chnhcm_app;

-- +goose Down
SELECT 1/0;
