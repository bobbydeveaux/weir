-- +goose Up
-- A draft is a workflow saved for a person to review: the YAML, the prompts
-- it adds, and what was asked for in plain words. It is never run. Publishing
-- one makes ordinary versions, which record the draft they came from.
CREATE TABLE drafts (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id      uuid NOT NULL REFERENCES workspaces (id),
    namespace         text NOT NULL,
    name              text NOT NULL,
    source            text NOT NULL,                 -- the YAML exactly as saved
    prompts           jsonb NOT NULL DEFAULT '[]',   -- the prompts it adds, each with the version it will get
    description       text NOT NULL,                 -- what was asked for, in plain words
    state             text NOT NULL DEFAULT 'open' CHECK (state IN ('open', 'published', 'discarded', 'superseded')),
    based_on_version  int,                           -- the live version when it was saved; null when there was none
    replaces          uuid REFERENCES drafts (id),
    saved_by          text NOT NULL,
    saved_at          timestamptz NOT NULL DEFAULT now(),
    closed_by         text,
    closed_at         timestamptz,
    published_version int
);
CREATE INDEX drafts_workspace ON drafts (workspace_id, saved_at DESC);

-- What was saved is what a reviewer read. Only a draft's state may move, and
-- only once: away from open.
-- +goose StatementBegin
CREATE FUNCTION drafts_keep_what_was_saved() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'a draft cannot be deleted';
    END IF;
    IF NEW.source IS DISTINCT FROM OLD.source OR NEW.prompts IS DISTINCT FROM OLD.prompts
        OR NEW.description IS DISTINCT FROM OLD.description OR NEW.namespace IS DISTINCT FROM OLD.namespace
        OR NEW.name IS DISTINCT FROM OLD.name OR NEW.workspace_id IS DISTINCT FROM OLD.workspace_id
        OR NEW.saved_by IS DISTINCT FROM OLD.saved_by OR NEW.saved_at IS DISTINCT FROM OLD.saved_at
        OR NEW.based_on_version IS DISTINCT FROM OLD.based_on_version OR NEW.replaces IS DISTINCT FROM OLD.replaces THEN
        RAISE EXCEPTION 'a saved draft cannot be changed';
    END IF;
    IF OLD.state <> 'open' THEN
        RAISE EXCEPTION 'a draft that is % cannot be changed', OLD.state;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER drafts_keep_what_was_saved BEFORE UPDATE OR DELETE ON drafts
    FOR EACH ROW EXECUTE FUNCTION drafts_keep_what_was_saved();

-- A version says which draft it came from, and how it was published: over
-- the API or the console ("api"), or from a chat assistant ("mcp").
ALTER TABLE definition_versions ADD COLUMN draft_id uuid REFERENCES drafts (id);
ALTER TABLE definition_versions ADD COLUMN published_via text;

-- A proposer may save drafts and publish nothing.
ALTER TABLE api_keys DROP CONSTRAINT api_keys_role_check;
ALTER TABLE api_keys ADD CONSTRAINT api_keys_role_check CHECK (role IN ('reader', 'proposer', 'writer', 'admin'));

-- +goose Down
UPDATE api_keys SET role = 'reader' WHERE role = 'proposer';
ALTER TABLE api_keys DROP CONSTRAINT api_keys_role_check;
ALTER TABLE api_keys ADD CONSTRAINT api_keys_role_check CHECK (role IN ('reader', 'writer', 'admin'));
ALTER TABLE definition_versions DROP COLUMN published_via;
ALTER TABLE definition_versions DROP COLUMN draft_id;
DROP TABLE drafts;
DROP FUNCTION drafts_keep_what_was_saved();
