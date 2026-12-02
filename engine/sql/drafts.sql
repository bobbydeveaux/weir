SELECT id, namespace, name, description, state, based_on_version, replaces, saved_by, saved_at,
	closed_by, closed_at, published_version, jsonb_array_length(prompts) AS prompts
FROM drafts WHERE workspace_id = $1::uuid AND ($2 = '' OR state = $2)
ORDER BY saved_at DESC, id
