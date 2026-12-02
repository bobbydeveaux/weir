UPDATE api_keys k SET last_used_at = now()
FROM workspaces w
WHERE w.id = k.workspace_id AND k.key_hash = $1 AND k.revoked_at IS NULL
RETURNING k.id::text, k.name, w.slug, k.role, k.act_as, k.created_by, k.created_at
