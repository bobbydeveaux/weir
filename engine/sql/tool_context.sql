SELECT a.id::text, r.id::text, s.step_key, v.spec::text
FROM attempts a
JOIN steps s ON s.id = a.step_id
JOIN runs r ON r.id = s.run_id
JOIN definition_versions v ON v.id = r.definition_version_id
WHERE a.token_hash = $1 AND a.status = 'running' AND s.kind = 'ai' AND s.compensates IS NULL
