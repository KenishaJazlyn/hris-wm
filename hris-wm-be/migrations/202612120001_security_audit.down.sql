DELETE FROM audit_events WHERE actor_id IS NULL;
ALTER TABLE audit_events ALTER COLUMN actor_id SET NOT NULL;
