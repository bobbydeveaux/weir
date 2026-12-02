SELECT d.id::text, v.id::text, v.spec::text, v.version
FROM definitions d
JOIN aliases a ON a.definition_id = d.id AND a.name = $4
JOIN definition_versions v ON v.id = a.version_id
WHERE d.workspace_id = $1::uuid AND d.namespace = $2 AND d.name = $3
