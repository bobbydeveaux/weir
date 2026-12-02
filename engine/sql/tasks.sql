SELECT t.id::text, t.run_id::text, s.step_key, COALESCE(t.assignee_role, ''), COALESCE(t.assignee_user, ''),
	t.outcomes, t.escalation_level, d.namespace, d.name, s.input::text, t.created_at
FROM human_tasks t JOIN steps s ON s.id = t.step_id JOIN runs r ON r.id = t.run_id
	JOIN definitions d ON d.id = r.definition_id
WHERE t.status = 'pending' AND r.workspace_id = $1::uuid ORDER BY t.created_at
