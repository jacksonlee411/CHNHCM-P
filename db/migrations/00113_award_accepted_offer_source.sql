-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (
        SELECT FROM (VALUES (102), (112)) required(version)
        WHERE (SELECT is_applied FROM public.goose_db_version
               WHERE version_id = required.version ORDER BY id DESC LIMIT 1) IS DISTINCT FROM true
    ) THEN
        RAISE EXCEPTION '00113 requires applied migrations 00102 and 00112';
    END IF;
END $$;
-- +goose StatementEnd

-- Pay confirms deviations from a recruiting offer. The offer itself stays in
-- recruiting. The existing comparison identifies the operator at confirmation.
CREATE TABLE compensation.award_offer_confirmation (
    instance_id uuid NOT NULL,
    assignment_id uuid NOT NULL,
    award_id uuid NOT NULL,
    revision uuid NOT NULL,
    difference text,
    reason text NOT NULL CHECK (btrim(reason) <> '' AND char_length(reason) <= 1000),
    PRIMARY KEY (instance_id, award_id, revision),
    FOREIGN KEY (instance_id, assignment_id, award_id, revision)
        REFERENCES compensation.award_comparison (instance_id, assignment_id, award_id, revision),
    CHECK (difference IS NULL OR (difference ~ '^-?(0|[1-9][0-9]*)[.][0-9]{2,}$' AND difference ~ '[1-9]'))
);

CREATE TABLE compensation.award_accepted_offer_source (
    instance_id uuid NOT NULL,
    assignment_id uuid NOT NULL,
    award_id uuid NOT NULL,
    revision uuid NOT NULL,
    offer_id uuid NOT NULL,
    handoff_version uuid NOT NULL,
    hire_action uuid NOT NULL,
    hire_revision uuid NOT NULL,
    accepted_revision uuid NOT NULL,
    confirmation_revision uuid,
    PRIMARY KEY (instance_id, award_id, revision),
    FOREIGN KEY (instance_id, assignment_id, award_id, revision)
        REFERENCES compensation.award_revision (instance_id, assignment_id, award_id, revision),
    FOREIGN KEY (instance_id, award_id, confirmation_revision)
        REFERENCES compensation.award_offer_confirmation (instance_id, award_id, revision)
);

CREATE TRIGGER immutable_offer_confirmation BEFORE UPDATE OR DELETE ON compensation.award_offer_confirmation
    FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
CREATE TRIGGER immutable_offer_source BEFORE UPDATE OR DELETE ON compensation.award_accepted_offer_source
    FOR EACH ROW EXECUTE FUNCTION compensation.immutable_fact();
GRANT SELECT, INSERT ON compensation.award_offer_confirmation, compensation.award_accepted_offer_source TO chnhcm_app;

-- +goose Down
SELECT 1/0;
