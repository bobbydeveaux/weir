SELECT t.value->>'event' AS event, t.value->>'schedule' AS schedule, d.namespace, d.name, v.version, t.value->>'when' AS "when",
	s.next_at, s.last_at, s.last_error
FROM definitions d
JOIN aliases a ON a.definition_id = d.id AND a.name = 'live'
JOIN definition_versions v ON v.id = a.version_id
CROSS JOIN LATERAL jsonb_array_elements(COALESCE(v.spec->'triggers', '[]'::jsonb)) WITH ORDINALITY AS t(value, n)
LEFT JOIN schedules s ON s.definition_id = d.id AND s.trigger_index = t.n - 1
WHERE d.workspace_id = $1::uuid ORDER BY 1 NULLS LAST, 2, 3, 4
