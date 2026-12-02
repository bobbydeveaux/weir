SELECT
	(SELECT COALESCE(jsonb_agg(jsonb_build_object('name', c.name, 'kind', c.kind, 'address', c.base_url) ORDER BY c.name), '[]'::jsonb)
		FROM connections c WHERE c.workspace_id = $1::uuid) AS connections,
	(SELECT COALESCE(jsonb_agg(jsonb_build_object('key', t.key, 'version',
			(SELECT max(v.version) FROM template_versions v WHERE v.template_id = t.id)) ORDER BY t.key), '[]'::jsonb)
		FROM templates t WHERE t.workspace_id = $1::uuid) AS templates,
	(SELECT COALESCE(jsonb_agg(jsonb_build_object('namespace', d.namespace, 'name', d.name, 'live_version', v.version)
			ORDER BY d.namespace, d.name), '[]'::jsonb)
		FROM definitions d
		JOIN aliases a ON a.definition_id = d.id AND a.name = 'live'
		JOIN definition_versions v ON v.id = a.version_id
		WHERE d.workspace_id = $1::uuid) AS workflows
