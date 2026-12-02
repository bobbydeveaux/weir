SELECT d.namespace, d.name, d.created_at, shown.version, shown.source, shown.spec, shown.spec_hash,
	shown.contract_version, shown.published_by, shown.published_at, shown.draft_id, shown.published_via,
	(SELECT jsonb_agg(jsonb_build_object('version', v.version, 'published_by', v.published_by, 'published_at', v.published_at,
			'spec_hash', v.spec_hash, 'draft_id', v.draft_id, 'published_via', v.published_via, 'runs', (SELECT count(*) FROM runs r WHERE r.definition_version_id = v.id))
			ORDER BY v.version DESC)
		FROM definition_versions v WHERE v.definition_id = d.id) AS versions,
	(SELECT COALESCE(jsonb_agg(jsonb_build_object('name', a.name, 'version', v.version, 'updated_by', a.updated_by,
			'updated_at', a.updated_at) ORDER BY a.name), '[]'::jsonb)
		FROM aliases a JOIN definition_versions v ON v.id = a.version_id WHERE a.definition_id = d.id) AS aliases
FROM definitions d
JOIN LATERAL (
	SELECT v.* FROM definition_versions v WHERE v.definition_id = d.id AND (
		($4::int > 0 AND v.version = $4::int) OR
		($4::int = 0 AND v.id = (SELECT a.version_id FROM aliases a WHERE a.definition_id = d.id AND a.name = 'live')))
) shown ON true
WHERE d.workspace_id = $1::uuid AND d.namespace = $2 AND d.name = $3
