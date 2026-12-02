SELECT s.definition_id::text, s.trigger_index, s.cron, s.next_at, d.workspace_id::text, w.slug, d.namespace, d.name,
	COALESCE(v.spec->'triggers', '[]'::jsonb)::text
FROM schedules s
JOIN definitions d ON d.id = s.definition_id
JOIN workspaces w ON w.id = d.workspace_id
JOIN aliases a ON a.definition_id = d.id AND a.name = 'live'
JOIN definition_versions v ON v.id = a.version_id
WHERE s.next_at <= now()
ORDER BY s.next_at FOR UPDATE OF s SKIP LOCKED LIMIT 1
