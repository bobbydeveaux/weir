SELECT s.id::text, s.step_key, s.input::text, s.output::text FROM steps s
WHERE s.run_id = $1::uuid AND s.status = 'succeeded' AND s.compensates IS NULL
  AND NOT EXISTS (SELECT 1 FROM steps c WHERE c.compensates = s.id)
ORDER BY s.finished_at DESC
