SELECT r.id, d.namespace, d.name, v.version, r.status, r.requester, r.spent_usd::float8 AS spent_usd,
	r.budget_usd::float8 AS budget_usd, r.created_at, r.finished_at,
	(SELECT s.step_key FROM steps s WHERE s.run_id = r.id ORDER BY s.created_at DESC, s.visit DESC LIMIT 1) AS current_step,
	(SELECT count(DISTINCT s.step_key) FROM steps s WHERE s.run_id = r.id AND s.status = 'succeeded') AS steps_done,
	-- A finished run is measured against the steps it visited: a branch it
	-- never took is not unfinished work. A run still going is measured
	-- against every step, since its path is not yet known.
	CASE WHEN r.finished_at IS NOT NULL
		THEN (SELECT count(DISTINCT s.step_key) FROM steps s WHERE s.run_id = r.id)
		ELSE jsonb_array_length(v.spec->'steps') END AS steps_total
FROM runs r JOIN definitions d ON d.id = r.definition_id JOIN definition_versions v ON v.id = r.definition_version_id
WHERE r.workspace_id = $1::uuid AND ($2 = '' OR d.namespace = $2) AND ($3 = '' OR d.name = $3)
	AND ($4 = '' OR r.status = $4) AND ($5 = '' OR r.requester = $5)
ORDER BY r.created_at DESC LIMIT $6
