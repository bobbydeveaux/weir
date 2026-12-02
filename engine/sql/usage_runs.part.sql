runs r JOIN definitions d ON d.id = r.definition_id
WHERE r.workspace_id = $1::uuid AND ($2 = '' OR d.namespace = $2) AND r.created_at >= now() - make_interval(days => $3::int)
