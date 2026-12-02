SELECT name, kind, base_url, read_only, allow_merge, tools, synced_at, secret_ref IS NOT NULL AS has_secret, created_at,
	jsonb_strip_nulls(jsonb_build_object('kind', auth_kind, 'secret', secret_ref, 'header', auth_header,
		'username', auth_username, 'app', auth_app)) AS auth, webhook
FROM connections WHERE workspace_id = $1::uuid ORDER BY name
