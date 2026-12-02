INSERT INTO inbound_events (workspace_id, type, source, key, data, sent_by)
VALUES ($1::uuid, $2, $3, NULLIF($4, ''), $5::jsonb, $6)
ON CONFLICT (workspace_id, type, key) WHERE key IS NOT NULL DO NOTHING
RETURNING id::text
