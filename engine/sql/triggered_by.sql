SELECT d.namespace, d.name, v.spec->'triggers'
FROM definitions d
JOIN aliases a ON a.definition_id = d.id AND a.name = 'live'
JOIN definition_versions v ON v.id = a.version_id
WHERE d.workspace_id = $1::uuid AND v.spec->'triggers' @> $2::jsonb
ORDER BY d.namespace, d.name
