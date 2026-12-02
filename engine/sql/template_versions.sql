SELECT t.key, (SELECT jsonb_agg(jsonb_build_object('version', v.version, 'body', v.body, 'body_hash', v.body_hash,
		'published_by', v.published_by, 'published_at', v.published_at) ORDER BY v.version DESC)
	FROM template_versions v WHERE v.template_id = t.id) AS versions
FROM templates t WHERE t.workspace_id = $1::uuid AND t.key = $2
