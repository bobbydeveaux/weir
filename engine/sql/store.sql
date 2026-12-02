INSERT INTO definition_versions (definition_id, version, source, spec, spec_hash, contract_version, published_by, draft_id, published_via)
SELECT $1::uuid, COALESCE(MAX(version), 0) + 1, $2, $3::jsonb, $4, $5, $6, NULLIF($7, '')::uuid, NULLIF($8, '')
FROM definition_versions WHERE definition_id = $1::uuid
RETURNING id::text, version
