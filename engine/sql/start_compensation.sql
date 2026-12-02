INSERT INTO steps (run_id, step_key, visit, kind, status, compensates, input)
SELECT $1::uuid, $2, COUNT(*) + 1, 'deterministic', 'runnable', $3::uuid, $4::jsonb
FROM steps WHERE run_id = $1::uuid AND step_key = $2
RETURNING id::text
