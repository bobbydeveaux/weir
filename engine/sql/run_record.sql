SELECT d.namespace, d.name, v.version, r.requester, r.created_at, r.finished_at, r.budget_usd::float8 AS budget_usd,
	(SELECT COALESCE(jsonb_agg(jsonb_build_object('step', s.step_key, 'visit', s.visit, 'attempt', a.number,
			'runner', c.runner, 'provider', c.provider, 'model', c.model, 'template', c.template_key,
			'template_version', c.template_version, 'prompt_hash', c.prompt_hash, 'tokens_in', c.tokens_in,
			'tokens_out', c.tokens_out, 'cost_usd', c.cost_usd::float8, 'cost_estimated', c.cost_estimated,
			'duration_ms', c.duration_ms, 'error', c.error, 'prompt', c.prompt, 'response', c.response, 'at', c.created_at)
			ORDER BY c.created_at), '[]'::jsonb)
		FROM ai_calls c JOIN attempts a ON a.id = c.attempt_id JOIN steps s ON s.id = a.step_id WHERE s.run_id = r.id) AS ai_calls,
	(SELECT COALESCE(jsonb_agg(jsonb_build_object('step', s.step_key, 'visit', s.visit, 'tool', c.tool, 'class', c.class,
			'status', c.status, 'args', c.args, 'result', c.result, 'error', c.error, 'duration_ms', c.duration_ms,
			'at', c.created_at) ORDER BY c.created_at), '[]'::jsonb)
		FROM tool_calls c JOIN attempts a ON a.id = c.attempt_id JOIN steps s ON s.id = a.step_id WHERE s.run_id = r.id) AS tool_calls,
	(SELECT COALESCE(jsonb_agg(jsonb_build_object('step', s.step_key, 'visit', s.visit, 'input', s.input,
			'started_at', s.created_at, 'finished_at', s.finished_at, 'spent_usd', s.spent_usd::float8)
			ORDER BY s.created_at, s.visit), '[]'::jsonb)
		FROM steps s WHERE s.run_id = r.id) AS step_times,
	(SELECT COALESCE(jsonb_agg(jsonb_build_object('seq', ev.seq, 'at', ev.at) ORDER BY ev.seq), '[]'::jsonb)
		FROM events ev WHERE ev.run_id = r.id) AS event_times,
	(SELECT COALESCE(jsonb_agg(jsonb_build_object('type', o.payload->'body'->>'type', 'step', o.payload->'body'->>'step',
			'connection', o.payload->>'connection', 'path', o.payload->>'path', 'attempts', o.attempts,
			'queued_at', o.created_at, 'delivered_at', o.delivered_at, 'failed_at', o.failed_at, 'error', o.last_error)
			ORDER BY o.id), '[]'::jsonb)
		FROM outbox o WHERE o.run_id = r.id AND o.kind = 'hook') AS hooks
FROM runs r JOIN definitions d ON d.id = r.definition_id JOIN definition_versions v ON v.id = r.definition_version_id
WHERE r.id = $1::uuid AND r.workspace_id = $2::uuid
