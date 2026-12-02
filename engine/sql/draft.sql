SELECT f.id, f.namespace, f.name, f.source AS definition, f.prompts, f.description, f.state, f.based_on_version,
	f.replaces, f.saved_by, f.saved_at, f.closed_by, f.closed_at, f.published_version,
	(SELECT v.version FROM definitions d
		JOIN aliases a ON a.definition_id = d.id AND a.name = 'live'
		JOIN definition_versions v ON v.id = a.version_id
		WHERE d.workspace_id = f.workspace_id AND d.namespace = f.namespace AND d.name = f.name) AS live_version
FROM drafts f WHERE f.id = $1::uuid AND f.workspace_id = $2::uuid
