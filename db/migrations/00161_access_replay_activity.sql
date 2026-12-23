-- +goose Up
-- A replay has no effect on the live session until its commit is witnessed.
ALTER TABLE access.session
    ADD COLUMN replay_activity uuid,
    ADD COLUMN replay_authenticated timestamptz(6),
    ADD COLUMN replay_observed timestamptz(6),
    ADD COLUMN replay_until timestamptz(6),
    ADD CONSTRAINT session_replay_window CHECK (
        num_nonnulls(replay_activity,replay_authenticated,replay_observed,replay_until)=0
        OR (num_nonnulls(replay_activity,replay_authenticated,replay_observed,replay_until)=4
        AND created_at<=replay_authenticated AND replay_authenticated<=replay_observed
        AND replay_observed<replay_until AND replay_until<=idle_expires_at));
GRANT UPDATE(replay_activity,replay_authenticated,replay_observed,replay_until) ON access.session TO chnhcm_app;

-- +goose Down
-- An unconfirmed activity is never a basis for extending an old session.
ALTER TABLE access.session DROP CONSTRAINT session_replay_window,
    DROP COLUMN replay_activity, DROP COLUMN replay_authenticated,
    DROP COLUMN replay_observed, DROP COLUMN replay_until;
