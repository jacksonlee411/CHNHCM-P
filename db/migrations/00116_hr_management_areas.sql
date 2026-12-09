-- +goose Up
CREATE TABLE organization.hr_management_item (
 instance_id uuid NOT NULL, id uuid NOT NULL, parent_id uuid, code text NOT NULL,
 PRIMARY KEY (instance_id,id),
 FOREIGN KEY (instance_id,parent_id) REFERENCES organization.hr_management_item(instance_id,id),
 CHECK (parent_id IS DISTINCT FROM id), CHECK (code <> '')
);
CREATE UNIQUE INDEX hr_management_area_code ON organization.hr_management_item(instance_id,lower(code)) WHERE parent_id IS NULL;
CREATE UNIQUE INDEX hr_management_subarea_code ON organization.hr_management_item(instance_id,parent_id,lower(code)) WHERE parent_id IS NOT NULL;

CREATE TABLE organization.hr_management_revision (
 instance_id uuid NOT NULL, item_id uuid NOT NULL, record_id uuid NOT NULL, revision uuid NOT NULL,
 effective_on date NOT NULL, name text NOT NULL CHECK (name <> ''), active boolean NOT NULL,
 PRIMARY KEY(instance_id,item_id,record_id,revision),
 FOREIGN KEY(instance_id,item_id) REFERENCES organization.hr_management_item
);
CREATE TABLE organization.hr_management_publication (
 instance_id uuid NOT NULL, item_id uuid NOT NULL, version uuid NOT NULL, previous_version uuid,
 action text NOT NULL CHECK (action IN ('create','add','correct','deactivate','reactivate','delete')),
 record_id uuid NOT NULL, revision uuid NOT NULL,
 subject_id uuid NOT NULL, request_id uuid NOT NULL, digest bytea NOT NULL CHECK (octet_length(digest)=32),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(), writer xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(instance_id,item_id,version), UNIQUE(instance_id,subject_id,request_id),
 FOREIGN KEY(instance_id,item_id,previous_version) REFERENCES organization.hr_management_publication,
 FOREIGN KEY(instance_id,item_id,record_id,revision) REFERENCES organization.hr_management_revision
);
CREATE TABLE organization.hr_management_head (
 instance_id uuid NOT NULL, item_id uuid NOT NULL, version uuid NOT NULL,
 PRIMARY KEY(instance_id,item_id), FOREIGN KEY(instance_id,item_id,version) REFERENCES organization.hr_management_publication
);
CREATE TABLE organization.hr_management_member (
 instance_id uuid NOT NULL, item_id uuid NOT NULL, version uuid NOT NULL, record_id uuid NOT NULL, revision uuid NOT NULL,
 period daterange NOT NULL CHECK (NOT isempty(period) AND lower_inc(period) AND NOT lower_inf(period) AND NOT upper_inc(period)),
 PRIMARY KEY(instance_id,item_id,version,record_id),
 FOREIGN KEY(instance_id,item_id,version) REFERENCES organization.hr_management_publication,
 FOREIGN KEY(instance_id,item_id,record_id,revision) REFERENCES organization.hr_management_revision
);
CREATE UNIQUE INDEX hr_management_member_day ON organization.hr_management_member(instance_id,item_id,version,lower(period));

CREATE TRIGGER immutable_hr_management_item BEFORE UPDATE OR DELETE ON organization.hr_management_item FOR EACH ROW EXECUTE FUNCTION organization.immutable_history();
CREATE TRIGGER immutable_hr_management_revision BEFORE UPDATE OR DELETE ON organization.hr_management_revision FOR EACH ROW EXECUTE FUNCTION organization.immutable_history();
CREATE TRIGGER immutable_hr_management_publication BEFORE UPDATE OR DELETE ON organization.hr_management_publication FOR EACH ROW EXECUTE FUNCTION organization.immutable_history();
CREATE TRIGGER immutable_hr_management_member BEFORE UPDATE OR DELETE ON organization.hr_management_member FOR EACH ROW EXECUTE FUNCTION organization.immutable_history();

-- +goose StatementBegin
CREATE FUNCTION organization.seal_hr_management_member() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS (SELECT FROM organization.hr_management_publication p
  WHERE (p.instance_id,p.item_id,p.version)=(NEW.instance_id,NEW.item_id,NEW.version) AND p.writer=pg_current_xact_id()) THEN
  RAISE EXCEPTION 'HR management publication is sealed' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER seal_hr_management_member BEFORE INSERT ON organization.hr_management_member FOR EACH ROW EXECUTE FUNCTION organization.seal_hr_management_member();

GRANT SELECT, INSERT ON organization.hr_management_item, organization.hr_management_revision,
 organization.hr_management_publication, organization.hr_management_member, organization.hr_management_head TO chnhcm_app;
GRANT UPDATE(version) ON organization.hr_management_head TO chnhcm_app;

-- +goose Down
SELECT 1/0;
