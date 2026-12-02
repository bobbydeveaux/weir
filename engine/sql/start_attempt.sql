INSERT INTO attempts (step_id, number, status, token_hash, worker_id, lease_until)
SELECT $1::uuid, COALESCE(MAX(number), 0) + 1, 'running', $2, $3, now() + make_interval(secs => $4::float8)
FROM attempts WHERE step_id = $1::uuid
RETURNING id::text
