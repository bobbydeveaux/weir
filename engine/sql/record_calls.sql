INSERT INTO ai_calls (attempt_id, runner, provider, model, template_key, template_version, prompt_hash,
	tokens_in, tokens_out, cost_usd, cost_estimated, duration_ms, error, prompt, response)
VALUES ($1::uuid, $2, $3, $4, NULLIF($5, ''), NULLIF($6, 0), NULLIF($7, ''), $8, $9, $10::numeric, $11, $12, NULLIF($13, ''),
	NULLIF($14, ''), NULLIF($15, ''))
