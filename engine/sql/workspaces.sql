SELECT w.slug, w.name, w.created_at,
	(SELECT count(*) FROM definitions d WHERE d.workspace_id = w.id),
	(SELECT count(*) FROM runs r WHERE r.workspace_id = w.id)
FROM workspaces w ORDER BY w.slug
