SELECT o.id, o.attempts, r.workspace_id::text, o.payload::text
FROM outbox o JOIN runs r ON r.id = o.run_id
WHERE o.kind = 'hook' AND o.delivered_at IS NULL AND o.failed_at IS NULL AND o.next_at <= now()
ORDER BY o.id FOR UPDATE OF o SKIP LOCKED LIMIT 1
