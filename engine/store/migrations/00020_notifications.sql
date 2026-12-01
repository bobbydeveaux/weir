-- +goose Up
-- A connection can be a Slack workspace, which Weir posts messages to with a
-- bot token. The token is never here: secret_ref names it, as for every kind.
ALTER TABLE connections DROP CONSTRAINT connections_kind_check;
ALTER TABLE connections ADD CONSTRAINT connections_kind_check CHECK (kind IN ('http', 'mcp', 'slack'));

-- A notification waits in the outbox until it is posted, as a hook does, and
-- is retried in the same way. Its payload names the connection and channel,
-- never the token.
ALTER TABLE outbox DROP CONSTRAINT outbox_kind_check;
ALTER TABLE outbox ADD CONSTRAINT outbox_kind_check CHECK (kind IN ('wake', 'hook', 'notify'));
CREATE INDEX outbox_notify_due ON outbox (next_at) WHERE kind = 'notify' AND delivered_at IS NULL AND failed_at IS NULL;

-- +goose Down
DROP INDEX outbox_notify_due;
DELETE FROM outbox WHERE kind = 'notify';
ALTER TABLE outbox DROP CONSTRAINT outbox_kind_check;
ALTER TABLE outbox ADD CONSTRAINT outbox_kind_check CHECK (kind IN ('wake', 'hook'));
UPDATE connections SET kind = 'http' WHERE kind = 'slack';
ALTER TABLE connections DROP CONSTRAINT connections_kind_check;
ALTER TABLE connections ADD CONSTRAINT connections_kind_check CHECK (kind IN ('http', 'mcp'));
