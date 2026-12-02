package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/bobbydeveaux/weir/spec"
)

// Drafts.
//
// A draft is a workflow saved for a person to review before it is published:
// the YAML, the prompts it adds, and what was asked for in plain words. It is
// how a chat assistant, or a person without leave to publish, suggests a
// workflow. A draft is never run, and what was saved never changes.

var (
	// ErrNotYAML is returned when what was sent to be checked is not YAML at all.
	ErrNotYAML = errors.New("the definition is not YAML")
	// ErrDraftClosed is returned when a draft that is no longer open is
	// published or discarded.
	ErrDraftClosed = errors.New("the draft is no longer open")
	// ErrDraftStale is returned when what a draft was written against has
	// moved since it was saved.
	ErrDraftStale = errors.New("the draft is out of date")
)

// The states of a draft. Only an open draft can be published or discarded.
const (
	DraftOpen       = "open"
	DraftPublished  = "published"
	DraftDiscarded  = "discarded"
	DraftSuperseded = "superseded"
)

// DraftStates are the states a draft can be in.
var DraftStates = []string{DraftOpen, DraftPublished, DraftDiscarded, DraftSuperseded}

// How a version was published, when it came from a draft.
const (
	ViaAPI = "api" // over the API, which is what the console uses
	ViaMCP = "mcp" // by a chat assistant, through /mcp
)

// maxDescription is the most a draft's description may run to, in characters.
const maxDescription = 2000

var (
	promptKey = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	uuidText  = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// DraftPrompt is a prompt a draft adds. Version is the version it will be
// published as, which Weir works out: the key's next one when the draft is saved.
type DraftPrompt struct {
	Key     string `json:"key"`
	Version int    `json:"version,omitempty"`
	Template
}

// Checked is what checking a definition found. Nothing was stored.
type Checked struct {
	// OK is true when the definition would be published as it stands.
	OK        bool   `json:"ok"`
	Namespace string `json:"namespace,omitempty"`
	Name      string `json:"name,omitempty"`
	// Problems are what stops it being published, each naming the step and the field.
	Problems []string `json:"problems"`
	// Warnings are what the publisher should know and may accept.
	Warnings []string `json:"warnings"`
	// Unsupported lists the parts that are accepted and not acted on.
	Unsupported []string `json:"not_yet_enforced"`
}

// Check applies every rule of publishing to source and stores nothing.
// Prompts are the prompts a draft would add; a step may name one at the
// version it will get. It returns ErrNotYAML for something that is not YAML,
// and reports everything else as a problem.
func (e *Engine) Check(ctx context.Context, source []byte, prompts []DraftPrompt) (*Checked, error) {
	_, _, checked, err := e.check(ctx, e.pool, source, prompts)
	return checked, err
}

// check does the work of Check, and also returns the parsed definition and
// the draft's prompts with their versions filled in. Def is nil when the
// YAML could not be read as a definition.
func (e *Engine) check(ctx context.Context, q querier, source []byte, prompts []DraftPrompt) (*spec.Definition, []DraftPrompt, *Checked, error) {
	out := &Checked{Problems: []string{}, Warnings: []string{}, Unsupported: []string{}}
	if err := spec.WellFormed(source); err != nil {
		return nil, nil, nil, fmt.Errorf("%w: %w", ErrNotYAML, err)
	}
	def, err := spec.Parse(source)
	if err != nil {
		// An unknown key, or a value of the wrong shape.
		out.Problems = append(out.Problems, err.Error())
		return nil, nil, out, nil
	}
	out.Namespace, out.Name = def.Namespace, def.Name
	out.Problems = append(out.Problems, def.Problems(e.validateOptions())...)

	versioned, own, problems, err := e.draftPrompts(ctx, q, def, prompts)
	if err != nil {
		return nil, nil, nil, err
	}
	out.Problems = append(out.Problems, problems...)
	for _, err := range e.references(ctx, q, def, own) {
		out.Problems = append(out.Problems, err.Error())
	}
	if w := def.Warnings(); w != nil {
		out.Warnings = w
	}
	if u := def.Unsupported(); u != nil {
		out.Unsupported = u
	}
	out.OK = len(out.Problems) == 0
	return def, versioned, out, nil
}

// draftPrompts checks the prompts a draft adds against the steps that name
// them. It returns each prompt with the version it will get, and the set of
// references ("key@version") the draft supplies itself.
func (e *Engine) draftPrompts(ctx context.Context, q querier, def *spec.Definition, prompts []DraftPrompt) ([]DraftPrompt, map[string]bool, []string, error) {
	var problems []string
	own := map[string]bool{}
	seen := map[string]bool{}
	versioned := make([]DraftPrompt, 0, len(prompts))
	for _, p := range prompts {
		switch {
		case !promptKey.MatchString(p.Key):
			problems = append(problems, fmt.Sprintf("prompt %q: a key is lower-case letters, digits and hyphens, starting with a letter", p.Key))
			continue
		case seen[p.Key]:
			problems = append(problems, fmt.Sprintf("prompt %s: the draft holds it twice", p.Key))
			continue
		}
		seen[p.Key] = true
		if strings.TrimSpace(p.User) == "" {
			problems = append(problems, fmt.Sprintf("prompt %s: needs a user text", p.Key))
		}
		if p.Effort != "" && !slices.Contains(Efforts, p.Effort) {
			problems = append(problems, fmt.Sprintf("prompt %s: effort %q is not one of %s", p.Key, p.Effort, strings.Join(Efforts, ", ")))
		}
		next, err := nextTemplateVersion(ctx, q, e.workspace, p.Key)
		if err != nil {
			return nil, nil, nil, err
		}
		problems = append(problems, namingProblems(def, p.Key, next)...)
		p.Version = next
		own[fmt.Sprintf("%s@%d", p.Key, next)] = true
		versioned = append(versioned, p)
	}
	return versioned, own, problems, nil
}

// namingProblems says what is wrong with how a definition's steps name a
// prompt its draft adds: a step that names another version than the one the
// prompt will get, or no step naming it at all.
func namingProblems(def *spec.Definition, key string, next int) []string {
	var problems []string
	named := false
	for _, s := range def.Steps {
		ref := s.Prompt
		if s.Kind == spec.KindDecide {
			ref = s.Template
		}
		k, version, ok := spec.TemplateRef(ref)
		if !ok || k != key {
			continue
		}
		named = true
		if version != next {
			problems = append(problems, fmt.Sprintf("step %s: names %s, and this draft adds the prompt %s, whose next version is %d: write %s@%d",
				s.ID, ref, key, next, key, next))
		}
	}
	if !named {
		problems = append(problems, fmt.Sprintf("prompt %s: no step names it, and a draft holds only the prompts its steps use", key))
	}
	return problems
}

// nextTemplateVersion is the version the next publish of key would make.
func nextTemplateVersion(ctx context.Context, q querier, workspace, key string) (int, error) {
	var next int
	err := q.QueryRow(ctx, `
		SELECT COALESCE(MAX(v.version), 0) + 1 FROM templates t JOIN template_versions v ON v.template_id = t.id
		WHERE t.workspace_id = $1::uuid AND t.key = $2`, workspace, key).Scan(&next)
	return next, err
}

// liveVersion is the version "live" points at, or 0 when the workflow has
// never been published.
func liveVersion(ctx context.Context, q querier, workspace, namespace, name string) (int, error) {
	var version int
	err := q.QueryRow(ctx, `
		SELECT v.version FROM definitions d
		JOIN aliases a ON a.definition_id = d.id AND a.name = 'live'
		JOIN definition_versions v ON v.id = a.version_id
		WHERE d.workspace_id = $1::uuid AND d.namespace = $2 AND d.name = $3`, workspace, namespace, name).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return version, err
}

// DraftInput is a draft to save.
type DraftInput struct {
	// Definition is the workflow's YAML.
	Definition string `json:"definition"`
	// Prompts are the prompts the workflow needs that are not yet published.
	Prompts []DraftPrompt `json:"prompts"`
	// Description is what was asked for, in plain words.
	Description string `json:"description"`
	// Replaces is the id of an open draft of the same workflow that this one
	// takes the place of.
	Replaces string `json:"replaces"`
	// Own is set when whoever saves may close only the drafts they saved
	// themselves, so may replace no one else's.
	Own bool `json:"-"`
}

// SavedDraft describes a draft that has just been saved.
type SavedDraft struct {
	ID        string `json:"id"`
	State     string `json:"state"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	// BasedOn is the live version it was written against, or 0 for none.
	BasedOn int `json:"based_on_version"`
}

// SaveDraft checks a draft as publishing would, and stores it if nothing is
// wrong. When something is, it returns what was found and stores nothing: the
// draft is nil and the Checked says why.
func (e *Engine) SaveDraft(ctx context.Context, in DraftInput, by string) (*SavedDraft, *Checked, error) {
	if by == "" {
		return nil, nil, errors.New("a draft needs to know who saved it")
	}
	var saved *SavedDraft
	var checked *Checked
	err := e.inTx(ctx, func(tx pgx.Tx) error {
		def, prompts, found, err := e.check(ctx, tx, []byte(in.Definition), in.Prompts)
		if err != nil {
			return err
		}
		checked = found
		switch n := utf8.RuneCountInString(strings.TrimSpace(in.Description)); {
		case n == 0:
			checked.Problems = append(checked.Problems, "description: say what was asked for, in plain words")
		case n > maxDescription:
			checked.Problems = append(checked.Problems, fmt.Sprintf("description: at most %d characters, and this is %d", maxDescription, n))
		}
		if in.Replaces != "" && def != nil {
			problem, err := e.replacesProblem(ctx, tx, in, def, by)
			if err != nil {
				return err
			}
			if problem != "" {
				checked.Problems = append(checked.Problems, problem)
			}
		}
		checked.OK = len(checked.Problems) == 0
		if !checked.OK {
			return nil
		}
		saved, err = e.storeDraft(ctx, tx, in, def, prompts, by)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	return saved, checked, nil
}

// replacesProblem holds the draft that a new one says it replaces, and says
// what is wrong with replacing it, or "" when nothing is. It returns an error
// when whoever saves may not close that draft.
func (e *Engine) replacesProblem(ctx context.Context, tx pgx.Tx, in DraftInput, def *spec.Definition, by string) (string, error) {
	var namespace, name, state, savedBy string
	err := error(pgx.ErrNoRows)
	if uuidText.MatchString(in.Replaces) {
		err = tx.QueryRow(ctx, `SELECT namespace, name, state, saved_by FROM drafts WHERE id = $1::uuid AND workspace_id = $2::uuid FOR UPDATE`,
			in.Replaces, e.workspace).Scan(&namespace, &name, &state, &savedBy)
	}
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return fmt.Sprintf("replaces: there is no draft %s", in.Replaces), nil
	case err != nil:
		return "", err
	case in.Own && savedBy != by:
		// Replacing a draft closes it, as discarding it does.
		return "", fmt.Errorf("%w: draft %s was saved by %s, and your role lets you replace only your own", ErrNotAllowed, in.Replaces, savedBy)
	case namespace != def.Namespace || name != def.Name:
		return fmt.Sprintf("replaces: draft %s is of %s/%s, not %s/%s", in.Replaces, namespace, name, def.Namespace, def.Name), nil
	case state != DraftOpen:
		return fmt.Sprintf("replaces: draft %s is %s, and only an open draft can be replaced", in.Replaces, state), nil
	}
	return "", nil
}

// storeDraft writes a checked draft, and closes the draft it replaces.
func (e *Engine) storeDraft(ctx context.Context, tx pgx.Tx, in DraftInput, def *spec.Definition, prompts []DraftPrompt, by string) (*SavedDraft, error) {
	live, err := liveVersion(ctx, tx, e.workspace, def.Namespace, def.Name)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(prompts)
	if err != nil {
		return nil, err
	}
	saved := &SavedDraft{State: DraftOpen, Namespace: def.Namespace, Name: def.Name, BasedOn: live}
	err = tx.QueryRow(ctx, `
		INSERT INTO drafts (workspace_id, namespace, name, source, prompts, description, based_on_version, replaces, saved_by)
		VALUES ($1::uuid, $2, $3, $4, $5::jsonb, $6, NULLIF($7::int, 0), NULLIF($8, '')::uuid, $9)
		RETURNING id::text`,
		e.workspace, def.Namespace, def.Name, in.Definition, string(raw), strings.TrimSpace(in.Description), live, in.Replaces, by).Scan(&saved.ID)
	if err != nil {
		return nil, err
	}
	if in.Replaces != "" {
		if _, err := tx.Exec(ctx, `UPDATE drafts SET state = 'superseded', closed_by = $2, closed_at = now() WHERE id = $1::uuid`, in.Replaces, by); err != nil {
			return nil, err
		}
	}
	return saved, nil
}

// PublishDraft publishes an open draft: its prompts and then its workflow, in
// one transaction, so that either all of it is published or none. Via says
// how it was asked for. It refuses a draft that is no longer open, and one
// whose workflow or prompts have been published by someone else since it was
// saved, because the YAML a person reviewed would no longer mean what it said.
func (e *Engine) PublishDraft(ctx context.Context, id, by, via string) (*Published, error) {
	if !uuidText.MatchString(id) {
		return nil, fmt.Errorf("draft %s: %w", id, ErrNotFound)
	}
	var out *Published
	err := e.inTx(ctx, func(tx pgx.Tx) error {
		source, promptsJSON, err := e.lockFreshDraft(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := e.publishDraftPrompts(ctx, tx, promptsJSON, by); err != nil {
			return err
		}
		// Checked again, with the prompts now in place: a connection or a
		// handler may have gone since the draft was saved.
		def, specJSON, err := e.prepare(ctx, tx, []byte(source))
		if err != nil {
			return err
		}
		out = &Published{Namespace: def.Namespace, Name: def.Name, Unsupported: def.Unsupported(), Warnings: def.Warnings()}
		if out.Version, err = e.store(ctx, tx, def, []byte(source), specJSON, by, id, via); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE drafts SET state = 'published', closed_by = $2, closed_at = now(), published_version = $3 WHERE id = $1::uuid`,
			id, by, out.Version)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// lockFreshDraft holds an open draft and its workflow until the transaction
// ends, and returns the draft's YAML and its prompts as JSON. It refuses a
// draft that is closed, and one whose workflow has been published since the
// draft was saved.
func (e *Engine) lockFreshDraft(ctx context.Context, tx pgx.Tx, id string) (source, promptsJSON string, err error) {
	var namespace, name, state string
	var basedOn int
	err = tx.QueryRow(ctx, `
		SELECT namespace, name, source, prompts::text, state, COALESCE(based_on_version, 0)
		FROM drafts WHERE id = $1::uuid AND workspace_id = $2::uuid FOR UPDATE`, id, e.workspace).
		Scan(&namespace, &name, &source, &promptsJSON, &state, &basedOn)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", fmt.Errorf("draft %s: %w", id, ErrNotFound)
	}
	if err != nil {
		return "", "", err
	}
	if state != DraftOpen {
		return "", "", fmt.Errorf("%w: it is %s", ErrDraftClosed, state)
	}
	// The workflow's row is held from here to the end, and each prompt's
	// later, so that nobody else publishes either between the checks and
	// the publish. Someone who got there first has finished, and is seen.
	if _, err := lockDefinition(ctx, tx, e.workspace, namespace, name); err != nil {
		return "", "", err
	}
	live, err := liveVersion(ctx, tx, e.workspace, namespace, name)
	if err != nil {
		return "", "", err
	}
	if live != basedOn {
		if basedOn == 0 {
			return "", "", fmt.Errorf("%w: %s/%s had not been published when it was saved, and its live version is now %d", ErrDraftStale, namespace, name, live)
		}
		return "", "", fmt.Errorf("%w: it was written against version %d of %s/%s, and the live version is now %d", ErrDraftStale, basedOn, namespace, name, live)
	}
	return source, promptsJSON, nil
}

// publishDraftPrompts publishes a draft's prompts, each as the version the
// draft's workflow names. It refuses a prompt that someone else has published
// since the draft was saved.
func (e *Engine) publishDraftPrompts(ctx context.Context, tx pgx.Tx, promptsJSON, by string) error {
	var prompts []DraftPrompt
	if err := json.Unmarshal([]byte(promptsJSON), &prompts); err != nil {
		return fmt.Errorf("read the draft's prompts: %w", err)
	}
	// Always in the same order, so that two publishes cannot each hold a
	// prompt the other is waiting for.
	slices.SortFunc(prompts, func(a, b DraftPrompt) int { return strings.Compare(a.Key, b.Key) })
	for _, p := range prompts {
		if _, err := lockTemplate(ctx, tx, e.workspace, p.Key); err != nil {
			return err
		}
		next, err := nextTemplateVersion(ctx, tx, e.workspace, p.Key)
		if err != nil {
			return err
		}
		stale := func(next int) error {
			return fmt.Errorf("%w: its workflow names the prompt %s@%d, and %s has been published since, so the next version is now %d",
				ErrDraftStale, p.Key, p.Version, p.Key, next)
		}
		if next != p.Version {
			return stale(next)
		}
		// The version it was stored as is the one the workflow names, or
		// the workflow would run a prompt nobody reviewed with it.
		got, err := publishTemplate(ctx, tx, e.workspace, p.Key, p.Template, by)
		if err != nil {
			return err
		}
		if got != p.Version {
			return stale(got + 1)
		}
	}
	return nil
}

// DiscardDraft closes an open draft without publishing it. With own set, only
// the person who saved the draft may discard it.
func (e *Engine) DiscardDraft(ctx context.Context, id, by string, own bool) error {
	if !uuidText.MatchString(id) {
		return fmt.Errorf("draft %s: %w", id, ErrNotFound)
	}
	return e.inTx(ctx, func(tx pgx.Tx) error {
		var state, savedBy string
		err := tx.QueryRow(ctx, `SELECT state, saved_by FROM drafts WHERE id = $1::uuid AND workspace_id = $2::uuid FOR UPDATE`, id, e.workspace).
			Scan(&state, &savedBy)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("draft %s: %w", id, ErrNotFound)
		}
		if err != nil {
			return err
		}
		if own && savedBy != by {
			return fmt.Errorf("%w: this draft was saved by %s, and your role lets you discard only your own", ErrNotAllowed, savedBy)
		}
		if state != DraftOpen {
			return fmt.Errorf("%w: it is %s", ErrDraftClosed, state)
		}
		_, err = tx.Exec(ctx, `UPDATE drafts SET state = 'discarded', closed_by = $2, closed_at = now() WHERE id = $1::uuid`, id, by)
		return err
	})
}

// Drafts lists the workspace's drafts, newest first. State narrows the list
// to one state; empty means all.
func (e *Engine) Drafts(ctx context.Context, state string) (json.RawMessage, error) {
	if state != "" && !slices.Contains(DraftStates, state) {
		return nil, fmt.Errorf("a draft's state is one of %s, not %q", strings.Join(DraftStates, ", "), state)
	}
	return e.list(ctx, `
		SELECT id, namespace, name, description, state, based_on_version, replaces, saved_by, saved_at,
			closed_by, closed_at, published_version, jsonb_array_length(prompts) AS prompts
		FROM drafts WHERE workspace_id = $1::uuid AND ($2 = '' OR state = $2)
		ORDER BY saved_at DESC, id`, e.workspace, state)
}

// Draft returns one draft, with its YAML and its prompts, and the workflow's
// live version as it is now.
func (e *Engine) Draft(ctx context.Context, id string) (json.RawMessage, error) {
	if !uuidText.MatchString(id) {
		return nil, fmt.Errorf("draft %s: %w", id, ErrNotFound)
	}
	return e.one(ctx, "draft "+id, `
		SELECT f.id, f.namespace, f.name, f.source AS definition, f.prompts, f.description, f.state, f.based_on_version,
			f.replaces, f.saved_by, f.saved_at, f.closed_by, f.closed_at, f.published_version,
			(SELECT v.version FROM definitions d
				JOIN aliases a ON a.definition_id = d.id AND a.name = 'live'
				JOIN definition_versions v ON v.id = a.version_id
				WHERE d.workspace_id = f.workspace_id AND d.namespace = f.namespace AND d.name = f.name) AS live_version
		FROM drafts f WHERE f.id = $1::uuid AND f.workspace_id = $2::uuid`, id, e.workspace)
}

// Catalogue returns what the workspace has to build a workflow with: its
// connections, its templates at their newest version, and its workflows at
// their live version. Of a connection it gives the name, the kind and the
// address, and nothing about how Weir signs in to it.
func (e *Engine) Catalogue(ctx context.Context) (json.RawMessage, error) {
	return e.one(ctx, "catalogue", `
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
				WHERE d.workspace_id = $1::uuid) AS workflows`, e.workspace)
}
