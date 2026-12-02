SELECT s.step_key AS step, f.path, f.size, f.sha256, f.content_type, f.blob_key, f.created_at, f.deleted
FROM run_files f JOIN steps s ON s.id = f.step_id
WHERE f.run_id = $1::uuid AND s.compensates IS NULL
	AND s.visit = (SELECT max(x.visit) FROM steps x WHERE x.run_id = s.run_id AND x.step_key = s.step_key AND x.compensates IS NULL)
