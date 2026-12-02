INSERT INTO connections (workspace_id, name, base_url, auth_kind, secret_ref, auth_header, auth_username, auth_app)
VALUES ($1::uuid, $2, $3, $4, NULLIF($5, ''), NULLIF($6, ''), NULLIF($7, ''), NULLIF($8, ''))
ON CONFLICT (workspace_id, name) DO UPDATE
SET base_url = EXCLUDED.base_url, kind = 'http', tools = '[]'::jsonb, auth_kind = EXCLUDED.auth_kind,
	secret_ref = EXCLUDED.secret_ref, auth_header = EXCLUDED.auth_header, auth_username = EXCLUDED.auth_username,
	auth_app = EXCLUDED.auth_app
