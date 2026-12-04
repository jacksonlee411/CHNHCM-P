-- +goose Up
-- The immutable terms include stored generated columns, whose new values are
-- available after the update. An exception still rolls back the entire command.
CREATE OR REPLACE TRIGGER immutable_management_mandate
 AFTER UPDATE OR DELETE ON access.management_mandate
 FOR EACH ROW EXECUTE FUNCTION access.protect_management_mandate();

-- +goose Down
SELECT 1/0;
