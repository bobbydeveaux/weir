SELECT d.namespace, d.name, d.created_at,
	(SELECT max(v.version) FROM definition_versions v WHERE v.definition_id = d.id) AS latest_version,
	live.version AS live_version, live.published_at AS live_published_at, live.published_by AS live_published_by,
	(SELECT COALESCE(jsonb_agg(jsonb_build_object('id', s->>'id', 'kind', s->>'kind')), '[]'::jsonb)
		FROM jsonb_array_elements(live.spec->'steps') s) AS steps,
	COALESCE(u.runs, 0) AS runs, COALESCE(u.active, 0) AS active, COALESCE(u.blocked, 0) AS blocked,
	COALESCE(u.succeeded, 0) AS succeeded,
	COALESCE(u.failed, 0) AS failed, COALESCE(u.spent_usd, 0)::float8 AS spent_usd, u.last_run_at
FROM definitions d
LEFT JOIN LATERAL (
	SELECT v.version, v.spec, v.published_at, v.published_by FROM aliases a
	JOIN definition_versions v ON v.id = a.version_id WHERE a.definition_id = d.id AND a.name = 'live') live ON true
LEFT JOIN LATERAL (
	SELECT count(*) AS runs, count(*) FILTER (WHERE r.status IN ('running', 'waiting', 'compensating')) AS active,
		count(*) FILTER (WHERE r.status = 'blocked') AS blocked,
		count(*) FILTER (WHERE r.status = 'succeeded') AS succeeded,
		count(*) FILTER (WHERE r.status IN ('failed', 'cancelled')) AS failed,
		sum(r.spent_usd) AS spent_usd, max(r.created_at) AS last_run_at
	FROM runs r WHERE r.definition_id = d.id) u ON true
WHERE d.workspace_id = $1::uuid ORDER BY d.namespace, d.name
