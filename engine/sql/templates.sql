SELECT t.key, v.version, v.body, v.body_hash, v.published_by, v.published_at,
	(SELECT count(*) FROM template_versions x WHERE x.template_id = t.id) AS versions
FROM templates t JOIN LATERAL (
	SELECT * FROM template_versions v WHERE v.template_id = t.id ORDER BY v.version DESC LIMIT 1) v ON true
WHERE t.workspace_id = $1::uuid ORDER BY t.key
