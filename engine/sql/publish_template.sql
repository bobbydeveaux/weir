INSERT INTO template_versions (template_id, version, body, body_hash, published_by)
SELECT $1::uuid, COALESCE(MAX(version), 0) + 1, $2::jsonb, $3, $4
FROM template_versions WHERE template_id = $1::uuid
RETURNING version
