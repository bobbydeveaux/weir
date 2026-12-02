INSERT INTO connections (workspace_id, name, base_url, kind, read_only, tools, synced_at,
	auth_kind, secret_ref, auth_header, auth_username)
VALUES ($1::uuid, $2, $3, 'mcp', $4, $5::jsonb, now(), $6, NULLIF($7, ''), NULLIF($8, ''), NULLIF($9, ''))
ON CONFLICT (workspace_id, name) DO UPDATE
SET base_url = EXCLUDED.base_url, kind = 'mcp', read_only = EXCLUDED.read_only, tools = EXCLUDED.tools, synced_at = now(),
	auth_kind = EXCLUDED.auth_kind, secret_ref = EXCLUDED.secret_ref, auth_header = EXCLUDED.auth_header,
	auth_username = EXCLUDED.auth_username, auth_app = NULL
