-- +goose Up
ALTER TABLE access.security_event
 DROP CONSTRAINT security_event_event_kind_check,
 ADD COLUMN session_ref uuid,
 ADD COLUMN export_object_type text,
 ADD COLUMN export_fields text[],
 ADD COLUMN export_rows integer,
 ADD CONSTRAINT security_event_kind CHECK (event_kind IN ('authentication','security_change','export')),
 ADD CONSTRAINT security_event_operation_summary CHECK (
    (event_kind <> 'export' AND export_object_type IS NULL AND export_fields IS NULL AND export_rows IS NULL)
 OR (event_kind = 'export' AND actor_subject_id IS NOT NULL AND request_id IS NOT NULL
     AND export_object_type IS NOT NULL AND export_object_type <> '' AND export_fields IS NOT NULL
     AND cardinality(export_fields)>0 AND array_position(export_fields,NULL) IS NULL
     AND export_rows IS NOT NULL AND export_rows>=0)
 ),
 ADD CONSTRAINT security_event_session_ref CHECK (
   (session_ref IS NOT NULL) = (event_kind='authentication' AND action='session.logout')
 );

-- +goose Down
-- Published events and their investigation references are retained on forward upgrades.
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'operation audit history requires forward migration'; END $$;
-- +goose StatementEnd
