SELECT ev.id::text, ev.type, ev.source, COALESCE(ev.key, ''), ev.sent_by, ev.data::text
FROM inbound_events ev
WHERE ev.workspace_id = $1::uuid AND ev.type = $2
	AND ev.received_at >= (SELECT created_at FROM runs WHERE id = $3::uuid)
	AND NOT EXISTS (SELECT 1 FROM event_waits w WHERE w.run_id = $3::uuid AND w.event_id = ev.id)
ORDER BY ev.received_at DESC LIMIT $4
