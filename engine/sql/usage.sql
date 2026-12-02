SELECT $3::int AS days, $2::text AS namespace,
	(SELECT jsonb_build_object('runs', count(*),
			'active', count(*) FILTER (WHERE r.status IN ('running', 'waiting', 'compensating')),
			'blocked', count(*) FILTER (WHERE r.status = 'blocked'),
			'succeeded', count(*) FILTER (WHERE r.status = 'succeeded'),
			'failed', count(*) FILTER (WHERE r.status IN ('failed', 'cancelled')),
			'spent_usd', COALESCE(sum(r.spent_usd), 0)::float8) FROM {{runs}}) AS totals,
	(SELECT jsonb_build_object('calls', count(*), 'tokens_in', COALESCE(sum(c.tokens_in), 0),
			'tokens_out', COALESCE(sum(c.tokens_out), 0), 'cost_usd', COALESCE(sum(c.cost_usd), 0)::float8) FROM {{calls}}) AS ai,
	(SELECT COALESCE(jsonb_agg(x ORDER BY x.spent_usd DESC, x.runs DESC), '[]'::jsonb) FROM (
		SELECT d.namespace, d.name, count(*) AS runs, count(*) FILTER (WHERE r.status = 'succeeded') AS succeeded,
			count(*) FILTER (WHERE r.status IN ('failed', 'cancelled')) AS failed,
			COALESCE(sum(r.spent_usd), 0)::float8 AS spent_usd FROM {{runs}} GROUP BY d.namespace, d.name) x) AS by_workflow,
	(SELECT COALESCE(jsonb_agg(x ORDER BY x.calls DESC), '[]'::jsonb) FROM (
		SELECT c.provider, c.model, count(*) AS calls, sum(c.tokens_in) AS tokens_in, sum(c.tokens_out) AS tokens_out,
			sum(c.cost_usd)::float8 AS cost_usd, bool_or(c.cost_estimated) AS cost_estimated,
			round(avg(c.duration_ms)) AS avg_ms, count(*) FILTER (WHERE c.error IS NOT NULL) AS errors
		FROM {{calls}} GROUP BY c.provider, c.model) x) AS by_model,
	(SELECT COALESCE(jsonb_agg(x ORDER BY x.day), '[]'::jsonb) FROM (
		SELECT to_char(date_trunc('day', r.created_at), 'YYYY-MM-DD') AS day, count(*) AS runs,
			COALESCE(sum(r.spent_usd), 0)::float8 AS spent_usd FROM {{runs}} GROUP BY 1) x) AS by_day
