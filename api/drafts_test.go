package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bobbydeveaux/weir/api"
	"github.com/bobbydeveaux/weir/engine"
	"github.com/bobbydeveaux/weir/internal/testdb"
	"github.com/bobbydeveaux/weir/worker"
)

// draftBed is a server with two workspaces, and in the first a key of each role.
type draftBed struct {
	url, admin                          string
	reader, proposer, proposer2, writer string
	rival                               string
	pool                                *pgxpool.Pool
	// known is the set of handlers that are registered. A test takes one
	// away to make a publish fail.
	known map[string]bool
}

func newDraftBed(t *testing.T) *draftBed {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	pool := testdb.New(ctx, t)
	eng, err := engine.New(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	b := &draftBed{admin: "the-admin-key", pool: pool, known: map[string]bool{"demo.send": true, "demo.file": true}}
	eng.HandlerExists = func(name string) bool { return b.known[name] }
	srv := httptest.NewServer(api.New(eng, worker.NewRegistry(), api.WithAdminKey(b.admin), api.WithConsoleURL("https://weir.example.com/")))
	t.Cleanup(srv.Close)
	b.url = srv.URL
	for _, ws := range []string{"acme", "rival"} {
		if code, _ := b.call(t, b.admin, "POST", "/v1/workspaces", "", `{"slug": "`+ws+`"}`); code != http.StatusCreated {
			t.Fatalf("create %s = %d", ws, code)
		}
	}
	key := func(workspace, name, role string) string {
		code, made := b.call(t, b.admin, "POST", "/v1/keys", workspace, fmt.Sprintf(`{"name": %q, "role": %q}`, name, role))
		if code != http.StatusCreated {
			t.Fatalf("create the key %s with the role %s = %d: %v", name, role, code, made)
		}
		return made["secret"].(string)
	}
	b.reader, b.proposer, b.proposer2 = key("acme", "dashboard", "reader"), key("acme", "sam", "proposer"), key("acme", "pat", "proposer")
	b.writer, b.rival = key("acme", "lead", "writer"), key("rival", "rival-app", "admin")
	return b
}

// call makes a request and returns the status and the reply, whatever the status.
func (b *draftBed) call(t *testing.T, key, method, path, workspace, body string) (int, map[string]any) {
	t.Helper()
	code, raw := b.raw(t, key, method, path, workspace, body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return code, out
}

// list makes a request whose reply is a list.
func (b *draftBed) list(t *testing.T, key, path string) []map[string]any {
	t.Helper()
	code, raw := b.raw(t, key, "GET", path, "", "")
	var out []map[string]any
	if err := json.Unmarshal(raw, &out); err != nil || code != http.StatusOK {
		t.Fatalf("GET %s = %d %s", path, code, raw)
	}
	return out
}

func (b *draftBed) raw(t *testing.T, key, method, path, workspace, body string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, b.url+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	if workspace != "" {
		req.Header.Set(api.WorkspaceHeader, workspace)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, raw
}

// draft is the body of a request to save a draft.
func draft(definition, description string, more map[string]any) string {
	body := map[string]any{"definition": definition, "description": description}
	for k, v := range more {
		body[k] = v
	}
	raw, _ := json.Marshal(body)
	return string(raw)
}

// save saves a draft and returns its id.
func (b *draftBed) save(t *testing.T, key, body string) string {
	t.Helper()
	code, out := b.call(t, key, "POST", "/v1/drafts", "", body)
	if code != http.StatusCreated {
		t.Fatalf("save a draft = %d: %v", code, out)
	}
	return out["id"].(string)
}

func problems(reply map[string]any) string {
	return fmt.Sprint(reply["problems"])
}

const filing = `
weir: "0.1"
namespace: support
name: filing
steps:
  - id: file
    kind: deterministic
    handler: demo.file
`

// answering is a workflow whose agent needs the prompt named in %s.
const answering = `
weir: "0.1"
namespace: support
name: triage
budget: { usd: 1.00 }
steps:
  - id: reply
    kind: ai
    prompt: %s
    output:
      schema: { type: object }
    budget: { usd: 0.50 }
  - id: send
    kind: deterministic
    handler: demo.send
`

var replyPrompt = map[string]any{"prompts": []map[string]any{{"key": "reply", "user": "Answer {{input.message}}"}}}

func TestADefinitionIsCheckedWithoutBeingPublished(t *testing.T) {
	b := newDraftBed(t)

	code, out := b.call(t, b.writer, "POST", "/v1/definitions/check", "", filing)
	if code != http.StatusOK || out["ok"] != true || len(out["problems"].([]any)) != 0 {
		t.Fatalf("checking a valid definition = %d %v", code, out)
	}
	if defs := b.list(t, b.writer, "/v1/definitions"); len(defs) != 0 {
		t.Errorf("a check stored %v", defs)
	}

	// Every fault is reported, and a faulty definition is still answered 200.
	faulty := strings.Replace(fmt.Sprintf(answering, "reply@1"), "    output:\n      schema: { type: object }\n    budget: { usd: 0.50 }\n", "", 1)
	code, out = b.call(t, b.writer, "POST", "/v1/definitions/check", "", faulty)
	if code != http.StatusOK || out["ok"] != false {
		t.Fatalf("checking a faulty definition = %d %v", code, out)
	}
	if found := problems(out); !strings.Contains(found, "step reply") || !strings.Contains(found, "output schema") || !strings.Contains(found, "budget") {
		t.Errorf("problems = %v, want the missing schema and the missing budget, each naming the step", found)
	}

	// Anyone who may read may check.
	if code, _ := b.call(t, b.reader, "POST", "/v1/definitions/check", "", filing); code != http.StatusOK {
		t.Errorf("a reader checking = %d, want 200", code)
	}

	// A connection another workspace has does not exist here.
	if code, out := b.call(t, b.rival, "PUT", "/v1/connections/tracker", "", `{"base_url": "https://tracker.example.com"}`); code >= 300 {
		t.Fatalf("make the rival's connection = %d %v", code, out)
	}
	hooked := filing + "hooks:\n  - connection: tracker\n    path: /done\n    on: [run.succeeded]\n"
	if _, out := b.call(t, b.rival, "POST", "/v1/definitions/check", "", hooked); out["ok"] != true {
		t.Fatalf("the workspace that has the connection was told %v", out)
	}
	if _, out := b.call(t, b.writer, "POST", "/v1/definitions/check", "", hooked); out["ok"] != false || !strings.Contains(problems(out), "tracker") {
		t.Errorf("a definition naming another workspace's connection was told %v", out)
	}

	// A misspelt key is a problem. Something that is not YAML at all is a bad request.
	if code, out := b.call(t, b.writer, "POST", "/v1/definitions/check", "", strings.Replace(filing, "handler:", "handlr:", 1)); code != http.StatusOK || out["ok"] != false {
		t.Errorf("a misspelt key = %d %v, want 200 and a problem", code, out)
	}
	if code, _ := b.call(t, b.writer, "POST", "/v1/definitions/check", "", "steps: [unclosed"); code != http.StatusBadRequest {
		t.Errorf("something that is not YAML = %d, want 400", code)
	}
}

func TestADraftIsSavedForAPersonToReview(t *testing.T) {
	b := newDraftBed(t)

	code, out := b.call(t, b.proposer, "POST", "/v1/drafts", "", draft(filing, "label each message and file the spam", nil))
	if code != http.StatusCreated || out["state"] != "open" || out["may_publish"] != false {
		t.Fatalf("a proposer saving a draft = %d %v", code, out)
	}
	id := out["id"].(string)
	if out["review_url"] != "https://weir.example.com/drafts/"+id+"?workspace=acme" {
		t.Errorf("review_url = %v", out["review_url"])
	}
	_, read := b.call(t, b.reader, "GET", "/v1/drafts/"+id, "", "")
	if read["saved_by"] != "sam" || read["description"] != "label each message and file the spam" || read["definition"] != filing {
		t.Errorf("the draft reads back as %v", read)
	}

	// A draft is not a workflow: it is not listed as one, and no run starts on it.
	if defs := b.list(t, b.writer, "/v1/definitions"); len(defs) != 0 {
		t.Errorf("a draft is listed as a workflow: %v", defs)
	}
	if code, _ := b.call(t, b.writer, "POST", "/v1/runs", "", `{"namespace": "support", "name": "filing"}`); code != http.StatusNotFound {
		t.Errorf("starting a run of a draft = %d, want 404", code)
	}

	// A writer is told it may publish. A reader may not save.
	if _, out := b.call(t, b.writer, "POST", "/v1/drafts", "", draft(filing, "the same, from a writer", nil)); out["may_publish"] != true {
		t.Errorf("a writer saving a draft was told %v", out)
	}
	if code, _ := b.call(t, b.reader, "POST", "/v1/drafts", "", draft(filing, "from a reader", nil)); code != http.StatusForbidden {
		t.Errorf("a reader saving a draft = %d, want 403", code)
	}

	// Another workspace sees none of it, and can do nothing to it.
	if drafts := b.list(t, b.rival, "/v1/drafts"); len(drafts) != 0 {
		t.Errorf("the other workspace lists %v", drafts)
	}
	for _, try := range [][2]string{{"GET", ""}, {"POST", "/publish"}, {"POST", "/discard"}} {
		if code, _ := b.call(t, b.rival, try[0], "/v1/drafts/"+id+try[1], "", ""); code != http.StatusNotFound {
			t.Errorf("the other workspace: %s /v1/drafts/{id}%s = %d, want 404", try[0], try[1], code)
		}
	}
	if _, still := b.call(t, b.reader, "GET", "/v1/drafts/"+id, "", ""); still["state"] != "open" {
		t.Errorf("after the other workspace tried, the draft is %v", still["state"])
	}
}

func TestADraftThatWouldNotPublishIsNotSaved(t *testing.T) {
	b := newDraftBed(t)

	nobody := strings.Replace(filing, "demo.file", "nobody.home", 1)
	code, out := b.call(t, b.proposer, "POST", "/v1/drafts", "", draft(nobody, "file things", nil))
	if code != http.StatusBadRequest || !strings.Contains(problems(out), "file") || !strings.Contains(problems(out), "nobody.home") {
		t.Errorf("a draft naming an unregistered handler = %d %v", code, out)
	}
	code, out = b.call(t, b.proposer, "POST", "/v1/drafts", "", draft(filing, "  ", nil))
	if code != http.StatusBadRequest || !strings.Contains(problems(out), "description") {
		t.Errorf("a draft with no description = %d %v", code, out)
	}
	code, out = b.call(t, b.proposer, "POST", "/v1/drafts", "", draft(filing, strings.Repeat("x", 2001), nil))
	if code != http.StatusBadRequest || !strings.Contains(problems(out), "2000") {
		t.Errorf("a draft with a description of 2001 characters = %d %v", code, out)
	}
	if drafts := b.list(t, b.proposer, "/v1/drafts"); len(drafts) != 0 {
		t.Errorf("refused drafts were stored: %v", drafts)
	}
}

func TestADraftNamesItsNewPromptsAtTheVersionsTheyWillGet(t *testing.T) {
	b := newDraftBed(t)

	// A prompt that was never published will be version 1.
	id := b.save(t, b.proposer, draft(fmt.Sprintf(answering, "reply@1"), "answer each message", replyPrompt))
	if templates := b.list(t, b.reader, "/v1/templates"); len(templates) != 0 {
		t.Errorf("saving a draft published %v", templates)
	}
	_, read := b.call(t, b.reader, "GET", "/v1/drafts/"+id, "", "")
	if got := fmt.Sprint(read["prompts"]); !strings.Contains(got, "key:reply") || !strings.Contains(got, "version:1") {
		t.Errorf("the draft's prompts = %v", got)
	}

	// Without the prompt, the same workflow names something that does not exist.
	if code, out := b.call(t, b.proposer, "POST", "/v1/drafts", "", draft(fmt.Sprintf(answering, "reply@1"), "answer each message", nil)); code != http.StatusBadRequest {
		t.Errorf("a draft naming an unpublished prompt it does not hold = %d %v", code, out)
	}

	// With reply at version 3, a draft's own reply must be named as version 4.
	for range 3 {
		if code, out := b.call(t, b.writer, "POST", "/v1/templates/reply", "", `{"user": "Answer."}`); code != http.StatusCreated {
			t.Fatalf("publish the template = %d %v", code, out)
		}
	}
	code, out := b.call(t, b.proposer, "POST", "/v1/drafts", "", draft(fmt.Sprintf(answering, "reply@7"), "answer each message", replyPrompt))
	if code != http.StatusBadRequest || !strings.Contains(problems(out), "next version is 4") {
		t.Errorf("a draft naming its own prompt at the wrong version = %d %v", code, out)
	}
	b.save(t, b.proposer, draft(fmt.Sprintf(answering, "reply@4"), "answer each message", replyPrompt))

	// A prompt no step names is refused.
	code, out = b.call(t, b.proposer, "POST", "/v1/drafts", "", draft(filing, "file things", replyPrompt))
	if code != http.StatusBadRequest || !strings.Contains(problems(out), "no step names it") {
		t.Errorf("a draft holding a prompt nothing uses = %d %v", code, out)
	}
}

func TestASavedDraftNeverChanges(t *testing.T) {
	b := newDraftBed(t)
	ctx := context.Background()

	first := b.save(t, b.proposer, draft(filing, "file things", nil))
	second := b.save(t, b.proposer, draft(filing+"# with a note\n", "file things, with a note", map[string]any{"replaces": first}))
	_, was := b.call(t, b.reader, "GET", "/v1/drafts/"+first, "", "")
	_, now := b.call(t, b.reader, "GET", "/v1/drafts/"+second, "", "")
	if was["state"] != "superseded" || was["definition"] != filing || now["state"] != "open" || now["replaces"] != first {
		t.Errorf("after a second attempt the first is %v with %q, and the second is %v replacing %v",
			was["state"], was["definition"], now["state"], now["replaces"])
	}

	// A draft takes the place of a draft of the same workflow, and of an open one.
	other := b.save(t, b.proposer, draft(strings.Replace(filing, "name: filing", "name: archive", 1), "archive things", nil))
	code, out := b.call(t, b.proposer, "POST", "/v1/drafts", "", draft(filing, "file things", map[string]any{"replaces": other}))
	if code != http.StatusBadRequest || !strings.Contains(problems(out), "support/archive") {
		t.Errorf("replacing a draft of another workflow = %d %v", code, out)
	}
	code, out = b.call(t, b.proposer, "POST", "/v1/drafts", "", draft(filing, "file things", map[string]any{"replaces": first}))
	if code != http.StatusBadRequest || !strings.Contains(problems(out), "superseded") {
		t.Errorf("replacing a draft that was already replaced = %d %v", code, out)
	}
	if _, still := b.call(t, b.reader, "GET", "/v1/drafts/"+other, "", ""); still["state"] != "open" {
		t.Errorf("the other workflow's draft is now %v", still["state"])
	}

	// Replacing a draft closes it, so a proposer replaces its own and nobody
	// else's. A writer may replace anyone's.
	code, out = b.call(t, b.proposer2, "POST", "/v1/drafts", "", draft(filing, "file things my way", map[string]any{"replaces": second}))
	if code != http.StatusForbidden || !strings.Contains(fmt.Sprint(out["error"]), "sam") {
		t.Errorf("a proposer replacing another's draft = %d %v, want 403", code, out)
	}
	if _, still := b.call(t, b.reader, "GET", "/v1/drafts/"+second, "", ""); still["state"] != "open" {
		t.Errorf("after another proposer tried to replace it, the draft is %v", still["state"])
	}
	third := b.save(t, b.writer, draft(filing, "file things, as the lead wants", map[string]any{"replaces": second}))
	if _, was := b.call(t, b.reader, "GET", "/v1/drafts/"+second, "", ""); was["state"] != "superseded" || was["closed_by"] != "lead" {
		t.Errorf("after a writer replaced it, the draft is %v, closed by %v", was["state"], was["closed_by"])
	}
	second = third

	// The database refuses to change what was saved, or to delete it.
	if _, err := b.pool.Exec(ctx, `UPDATE drafts SET source = 'changed' WHERE id = $1::uuid`, second); err == nil {
		t.Error("a draft's YAML was changed with SQL")
	}
	if _, err := b.pool.Exec(ctx, `UPDATE drafts SET description = 'changed' WHERE id = $1::uuid`, second); err == nil {
		t.Error("a draft's description was changed with SQL")
	}
	if _, err := b.pool.Exec(ctx, `UPDATE drafts SET state = 'open' WHERE id = $1::uuid`, first); err == nil {
		t.Error("a superseded draft was reopened with SQL")
	}
	if _, err := b.pool.Exec(ctx, `DELETE FROM drafts WHERE id = $1::uuid`, second); err == nil {
		t.Error("a draft was deleted with SQL")
	}
}

func TestAPersonPublishesADraft(t *testing.T) {
	b := newDraftBed(t)

	// A proposer suggests, with a new prompt. It may not publish, by any route.
	id := b.save(t, b.proposer, draft(fmt.Sprintf(answering, "reply@1"), "answer each message", replyPrompt))
	if code, _ := b.call(t, b.proposer, "POST", "/v1/drafts/"+id+"/publish", "", ""); code != http.StatusForbidden {
		t.Errorf("a proposer publishing its own draft = %d, want 403", code)
	}
	if code, _ := b.call(t, b.proposer, "POST", "/v1/definitions", "", filing); code != http.StatusForbidden {
		t.Errorf("a proposer publishing a definition = %d, want 403", code)
	}
	if code, _ := b.call(t, b.proposer, "POST", "/v1/templates/reply", "", `{"user": "x"}`); code != http.StatusForbidden {
		t.Errorf("a proposer publishing a template = %d, want 403", code)
	}
	if code, _ := b.call(t, b.proposer, "POST", "/v1/runs", "", `{"namespace": "support", "name": "triage"}`); code != http.StatusForbidden {
		t.Errorf("a proposer starting a run = %d, want 403", code)
	}

	// A publish that fails publishes nothing: not the workflow, and not the prompt.
	b.known["demo.send"] = false
	if code, out := b.call(t, b.writer, "POST", "/v1/drafts/"+id+"/publish", "", ""); code != http.StatusBadRequest {
		t.Fatalf("publishing a draft whose handler has gone = %d %v, want 400", code, out)
	}
	if templates := b.list(t, b.reader, "/v1/templates"); len(templates) != 0 {
		t.Errorf("a failed publish left the prompt published: %v", templates)
	}
	if _, still := b.call(t, b.reader, "GET", "/v1/drafts/"+id, "", ""); still["state"] != "open" {
		t.Errorf("after a failed publish the draft is %v", still["state"])
	}
	b.known["demo.send"] = true

	// A writer publishes it: the prompt and the workflow together.
	code, out := b.call(t, b.writer, "POST", "/v1/drafts/"+id+"/publish", "", "")
	if code != http.StatusCreated || out["version"] != float64(1) || out["name"] != "triage" {
		t.Fatalf("a writer publishing the draft = %d %v", code, out)
	}
	templates := b.list(t, b.reader, "/v1/templates")
	if len(templates) != 1 || templates[0]["key"] != "reply" || templates[0]["version"] != float64(1) {
		t.Errorf("templates after the publish = %v", templates)
	}
	_, version := b.call(t, b.reader, "GET", "/v1/definitions/support/triage", "", "")
	if version["draft_id"] != id || version["published_via"] != "api" || version["published_by"] != "lead" {
		t.Errorf("the version records draft %v, via %v, by %v", version["draft_id"], version["published_via"], version["published_by"])
	}
	_, done := b.call(t, b.reader, "GET", "/v1/drafts/"+id, "", "")
	if done["state"] != "published" || done["published_version"] != float64(1) || done["closed_by"] != "lead" {
		t.Errorf("the published draft reads %v", done)
	}
	if code, out := b.call(t, b.writer, "POST", "/v1/runs", "", `{"namespace": "support", "name": "triage"}`); code >= 300 {
		t.Errorf("starting a run of the published workflow = %d %v", code, out)
	}

	// Publishing it again makes nothing.
	if code, _ := b.call(t, b.writer, "POST", "/v1/drafts/"+id+"/publish", "", ""); code != http.StatusConflict {
		t.Errorf("publishing a published draft = %d, want 409", code)
	}
	if _, again := b.call(t, b.reader, "GET", "/v1/definitions/support/triage", "", ""); again["version"] != float64(1) {
		t.Errorf("after publishing twice the live version is %v", again["version"])
	}

	// The person who drafted may be the person who publishes.
	own := b.save(t, b.writer, draft(filing, "file things", nil))
	if code, _ := b.call(t, b.writer, "POST", "/v1/drafts/"+own+"/publish", "", ""); code != http.StatusCreated {
		t.Errorf("a writer publishing its own draft = %d", code)
	}
	_, mine := b.call(t, b.reader, "GET", "/v1/drafts/"+own, "", "")
	if mine["saved_by"] != "lead" || mine["closed_by"] != "lead" {
		t.Errorf("drafted by %v and published by %v", mine["saved_by"], mine["closed_by"])
	}
}

func TestAStaleDraftIsNotPublished(t *testing.T) {
	b := newDraftBed(t)

	// Written against no version, and someone publishes the workflow first.
	fresh := b.save(t, b.proposer, draft(filing, "file things", nil))
	if code, _ := b.call(t, b.writer, "POST", "/v1/definitions", "", filing); code != http.StatusCreated {
		t.Fatal("publish by hand")
	}
	if code, out := b.call(t, b.writer, "POST", "/v1/drafts/"+fresh+"/publish", "", ""); code != http.StatusConflict || !strings.Contains(fmt.Sprint(out["error"]), "now 1") {
		t.Errorf("publishing a draft of a workflow published since = %d %v", code, out)
	}

	// Written against version 1, and version 2 is published by hand.
	later := b.save(t, b.proposer, draft(filing+"# changed\n", "file things differently", nil))
	if _, read := b.call(t, b.reader, "GET", "/v1/drafts/"+later, "", ""); read["based_on_version"] != float64(1) {
		t.Fatalf("the draft was written against %v, want 1", read["based_on_version"])
	}
	b.call(t, b.writer, "POST", "/v1/definitions", "", filing)
	code, out := b.call(t, b.writer, "POST", "/v1/drafts/"+later+"/publish", "", "")
	if code != http.StatusConflict || !strings.Contains(fmt.Sprint(out["error"]), "now 2") {
		t.Errorf("publishing a draft written against an earlier version = %d %v", code, out)
	}
	if _, still := b.call(t, b.reader, "GET", "/v1/drafts/"+later, "", ""); still["state"] != "open" || still["live_version"] != float64(2) {
		t.Errorf("the stale draft is %v, with the live version shown as %v", still["state"], still["live_version"])
	}

	// A prompt the draft adds is published by someone else under the same version.
	prompted := b.save(t, b.proposer, draft(fmt.Sprintf(answering, "reply@1"), "answer each message", replyPrompt))
	b.call(t, b.writer, "POST", "/v1/templates/reply", "", `{"user": "Someone else's."}`)
	code, out = b.call(t, b.writer, "POST", "/v1/drafts/"+prompted+"/publish", "", "")
	if code != http.StatusConflict || !strings.Contains(fmt.Sprint(out["error"]), "reply@1") {
		t.Errorf("publishing a draft whose prompt's version was taken = %d %v", code, out)
	}
	if defs := b.list(t, b.reader, "/v1/definitions"); len(defs) != 1 {
		t.Errorf("a stale draft published a workflow: %v", defs)
	}
}

func TestDraftsAreListedReadAndDiscarded(t *testing.T) {
	b := newDraftBed(t)

	kept := b.save(t, b.proposer, draft(filing, "file things", nil))
	dropped := b.save(t, b.proposer, draft(strings.Replace(filing, "name: filing", "name: archive", 1), "archive things", nil))

	// A proposer discards its own draft, and nobody else's.
	if code, _ := b.call(t, b.proposer2, "POST", "/v1/drafts/"+dropped+"/discard", "", ""); code != http.StatusForbidden {
		t.Errorf("a proposer discarding another's draft = %d, want 403", code)
	}
	if code, out := b.call(t, b.proposer, "POST", "/v1/drafts/"+dropped+"/discard", "", ""); code != http.StatusOK || out["state"] != "discarded" {
		t.Errorf("a proposer discarding its own draft = %d %v", code, out)
	}
	_, gone := b.call(t, b.reader, "GET", "/v1/drafts/"+dropped, "", "")
	if gone["state"] != "discarded" || gone["closed_by"] != "sam" {
		t.Errorf("the discarded draft reads %v", gone)
	}

	// A discarded draft is closed: it is not published, and not discarded twice.
	for _, action := range []string{"/publish", "/discard"} {
		if code, _ := b.call(t, b.writer, "POST", "/v1/drafts/"+dropped+action, "", ""); code != http.StatusConflict {
			t.Errorf("%s on a discarded draft = %d, want 409", action, code)
		}
	}

	// The list is newest first, and can be narrowed to one state.
	all := b.list(t, b.reader, "/v1/drafts")
	if len(all) != 2 || all[0]["id"] != dropped || all[1]["id"] != kept {
		t.Errorf("drafts = %v, want the two, newest first", all)
	}
	if code, out := b.call(t, b.reader, "GET", "/v1/drafts?state=opne", "", ""); code != http.StatusBadRequest || !strings.Contains(fmt.Sprint(out["error"]), "superseded") {
		t.Errorf("listing drafts in a state that does not exist = %d %v, want 400 naming the states", code, out)
	}
	open := b.list(t, b.reader, "/v1/drafts?state=open")
	if len(open) != 1 || open[0]["id"] != kept || open[0]["description"] != "file things" {
		t.Errorf("open drafts = %v", open)
	}

	// A writer discards anyone's. A draft that does not exist is not found.
	if code, _ := b.call(t, b.writer, "POST", "/v1/drafts/"+kept+"/discard", "", ""); code != http.StatusOK {
		t.Errorf("a writer discarding a proposer's draft = %d", code)
	}
	for _, id := range []string{"not-an-id", "00000000-0000-0000-0000-000000000000"} {
		if code, _ := b.call(t, b.writer, "GET", "/v1/drafts/"+id, "", ""); code != http.StatusNotFound {
			t.Errorf("GET /v1/drafts/%s = %d, want 404", id, code)
		}
	}
}

// waiting blocks until n sessions are waiting for a lock another holds.
func (b *draftBed) waiting(t *testing.T, n int) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		var found int
		err := b.pool.QueryRow(context.Background(),
			`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&found)
		if err != nil {
			t.Fatal(err)
		}
		if found >= n {
			return
		}
	}
	t.Fatalf("%d publishes never came to wait for the one in progress", n)
}

// A draft's checks and its publish are one step: nobody else's publish of the
// same workflow, or of a prompt it adds, comes between them.
func TestADraftPublishedAtTheSameMomentAsSomethingElseIsStale(t *testing.T) {
	b := newDraftBed(t)
	ctx := context.Background()
	var acme string
	if err := b.pool.QueryRow(ctx, `SELECT id::text FROM workspaces WHERE slug = 'acme'`).Scan(&acme); err != nil {
		t.Fatal(err)
	}

	// Someone is part-way through publishing reply@1 when the draft, which
	// holds its own reply@1, is published.
	prompted := b.save(t, b.proposer, draft(fmt.Sprintf(answering, "reply@1"), "answer each message", replyPrompt))
	tx, err := b.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // does nothing once committed
	_, err = tx.Exec(ctx, `
		WITH t AS (INSERT INTO templates (workspace_id, key) VALUES ($1::uuid, 'reply') RETURNING id)
		INSERT INTO template_versions (template_id, version, body, body_hash, published_by)
		SELECT id, 1, '{"user": "Not the draft''s."}'::jsonb, 'someone-elses', 'lead' FROM t`, acme)
	if err != nil {
		t.Fatal(err)
	}
	type answer struct {
		code int
		out  map[string]any
	}
	answers := make(chan answer, 2)
	publish := func(id string) {
		code, out := b.call(t, b.writer, "POST", "/v1/drafts/"+id+"/publish", "", "")
		answers <- answer{code, out}
	}
	go publish(prompted)
	b.waiting(t, 1)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if got := <-answers; got.code != http.StatusConflict || !strings.Contains(fmt.Sprint(got.out["error"]), "reply@1") {
		t.Errorf("a draft published while its prompt's version was being taken = %d %v, want 409", got.code, got.out)
	}
	if defs := b.list(t, b.reader, "/v1/definitions"); len(defs) != 0 {
		t.Errorf("the workflow went live naming someone else's prompt: %v", defs)
	}
	if _, reply := b.call(t, b.reader, "GET", "/v1/templates/reply", "", ""); len(reply["versions"].([]any)) != 1 {
		t.Errorf("reply has the versions %v, want only the one that got there first", reply["versions"])
	}

	// Two drafts of one workflow, written against the same version, are
	// published together: one goes live, and the other is out of date.
	one := b.save(t, b.proposer, draft(filing, "file things", nil))
	two := b.save(t, b.proposer2, draft(filing+"# another way\n", "file things another way", nil))
	hold, err := b.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = hold.Rollback(ctx) }() // does nothing once committed
	if _, err := hold.Exec(ctx, `INSERT INTO definitions (workspace_id, namespace, name) VALUES ($1::uuid, 'support', 'filing')`, acme); err != nil {
		t.Fatal(err)
	}
	var both sync.WaitGroup
	for _, id := range []string{one, two} {
		both.Add(1)
		go func() { defer both.Done(); publish(id) }()
	}
	b.waiting(t, 2)
	if err := hold.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	both.Wait()
	first, second := <-answers, <-answers
	if first.code > second.code {
		first, second = second, first
	}
	if first.code != http.StatusCreated || second.code != http.StatusConflict {
		t.Errorf("two drafts published together = %d %v and %d %v, want one 201 and one 409", first.code, first.out, second.code, second.out)
	}
	if _, live := b.call(t, b.reader, "GET", "/v1/definitions/support/filing", "", ""); live["version"] != float64(1) {
		t.Errorf("the live version is %v, want 1: the second draft's reviewer never saw the first", live["version"])
	}
}

func TestADraftSaysWhatItsWorkflowNames(t *testing.T) {
	b := newDraftBed(t)
	if code, out := b.call(t, b.writer, "PUT", "/v1/connections/tracker", "", `{"base_url": "https://tracker.example.com"}`); code >= 300 {
		t.Fatalf("make the connection = %d %v", code, out)
	}
	// Written the way a reader's eye, or a pattern over the text, would miss.
	flow := `
weir: "0.1"
namespace: support
name: filing
steps:
  - { id: file, kind: deterministic, "handler": demo.file }
hooks:
  - { "connection": tracker, path: /done, on: [run.succeeded] }
`
	id := b.save(t, b.proposer, draft(flow, "file things and tell the tracker", nil))
	_, read := b.call(t, b.reader, "GET", "/v1/drafts/"+id, "", "")
	uses, _ := read["uses"].(map[string]any)
	if fmt.Sprint(uses["handlers"]) != "[demo.file]" || fmt.Sprint(uses["connections"]) != "[tracker]" || fmt.Sprint(uses["prompts"]) != "[]" ||
		fmt.Sprint(uses["tools"]) != "[]" || fmt.Sprint(uses["shell_hosts"]) != "[]" {
		t.Errorf("the draft says it uses %v", uses)
	}
}
