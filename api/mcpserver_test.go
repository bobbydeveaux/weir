package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bobbydeveaux/weir/api"
	"github.com/bobbydeveaux/weir/engine"
	"github.com/bobbydeveaux/weir/internal/testdb"
	"github.com/bobbydeveaux/weir/spec"
	"github.com/bobbydeveaux/weir/worker"
)

// rpc sends one JSON-RPC request to /mcp and returns the status, the result
// and the error.
func (b *draftBed) rpc(t *testing.T, key, method string, params any) (int, map[string]any, map[string]any) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	code, raw := b.raw(t, key, "POST", "/mcp", "", string(body))
	var out struct {
		Result map[string]any `json:"result"`
		Error  map[string]any `json:"error"`
	}
	_ = json.Unmarshal(raw, &out)
	return code, out.Result, out.Error
}

// tool calls one tool. It returns what the tool said, as text and as JSON when
// it is JSON, and whether the tool reported an error.
func (b *draftBed) tool(t *testing.T, key, name string, args map[string]any) (string, map[string]any, bool) {
	t.Helper()
	code, result, fault := b.rpc(t, key, "tools/call", map[string]any{"name": name, "arguments": args})
	if code != http.StatusOK || fault != nil {
		t.Fatalf("calling %s = %d, protocol error %v", name, code, fault)
	}
	content := result["content"].([]any)
	said := content[0].(map[string]any)["text"].(string)
	var out map[string]any
	_ = json.Unmarshal([]byte(said), &out)
	return said, out, result["isError"] == true
}

func toolNames(t *testing.T, result map[string]any) []string {
	t.Helper()
	var names []string
	for _, each := range result["tools"].([]any) {
		names = append(names, each.(map[string]any)["name"].(string))
	}
	return names
}

func TestWeirAnswersTheModelContextProtocol(t *testing.T) {
	b := newDraftBed(t)

	code, result, _ := b.rpc(t, b.reader, "initialize", map[string]any{
		"protocolVersion": "2025-06-18", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "a-test", "version": "1"},
	})
	info, _ := result["serverInfo"].(map[string]any)
	if code != http.StatusOK || result["protocolVersion"] != "2025-06-18" || info["name"] != "weir" || result["instructions"] == "" {
		t.Fatalf("initialize = %d %v", code, result)
	}
	// A version this server does not speak is answered with one it does.
	if _, result, _ := b.rpc(t, b.reader, "initialize", map[string]any{"protocolVersion": "1999-01-01"}); result["protocolVersion"] != "2025-06-18" {
		t.Errorf("an unknown protocol version was answered with %v", result["protocolVersion"])
	}
	// A notification wants no answer.
	if code, raw := b.raw(t, b.reader, "POST", "/mcp", "", `{"jsonrpc": "2.0", "method": "notifications/initialized"}`); code != http.StatusAccepted || len(raw) != 0 {
		t.Errorf("a notification = %d %q, want 202 and nothing", code, raw)
	}
	if _, result, fault := b.rpc(t, b.reader, "ping", nil); fault != nil || result == nil {
		t.Errorf("ping = %v %v", result, fault)
	}
	if _, _, fault := b.rpc(t, b.reader, "resources/list", nil); fault["code"] != float64(-32601) {
		t.Errorf("a method this server does not have = %v, want -32601", fault)
	}
	if code, _ := b.raw(t, b.reader, "GET", "/mcp", "", ""); code != http.StatusMethodNotAllowed {
		t.Errorf("GET /mcp = %d, want 405", code)
	}

	// Exactly these tools, and no way to start a run.
	_, result, _ = b.rpc(t, b.reader, "tools/list", nil)
	want := "weir_contract weir_catalogue weir_get_workflow weir_get_template weir_check_draft weir_save_draft weir_list_drafts weir_get_draft weir_publish_draft weir_discard_draft"
	if got := strings.Join(toolNames(t, result), " "); got != want {
		t.Errorf("tools = %s\nwant    %s", got, want)
	}
	if _, _, fault := b.rpc(t, b.writer, "tools/call", map[string]any{"name": "weir_start_run", "arguments": map[string]any{}}); fault == nil || !strings.Contains(fmt.Sprint(fault["message"]), "no tool named weir_start_run") {
		t.Errorf("calling a tool that does not exist = %v", fault)
	}
	if runs := b.list(t, b.reader, "/v1/runs"); len(runs) != 0 {
		t.Errorf("a run was started: %v", runs)
	}
}

func TestMCPTakesTheAPIsKeysAndStaysInTheKeysWorkspace(t *testing.T) {
	b := newDraftBed(t)

	if code, _ := b.raw(t, "", "POST", "/mcp", "", `{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}`); code != http.StatusUnauthorized {
		t.Errorf("tools/list with no key = %d, want 401", code)
	}
	if code, _ := b.raw(t, "weir_made_up", "POST", "/mcp", "", `{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}`); code != http.StatusUnauthorized {
		t.Errorf("tools/list with a key that does not exist = %d, want 401", code)
	}

	// What one workspace saves, another is not shown, and cannot read or publish.
	_, saved, failed := b.tool(t, b.proposer, "weir_save_draft", map[string]any{"definition": filing, "description": "file things"})
	if failed {
		t.Fatalf("save = %v", saved)
	}
	id := saved["id"].(string)
	if said, _, _ := b.tool(t, b.rival, "weir_list_drafts", nil); said != "[]" {
		t.Errorf("the other workspace is shown %s", said)
	}
	for _, name := range []string{"weir_get_draft", "weir_publish_draft", "weir_discard_draft"} {
		if said, _, failed := b.tool(t, b.rival, name, map[string]any{"id": id}); !failed || !strings.Contains(said, "not found") {
			t.Errorf("the other workspace calling %s = %q, want not found", name, said)
		}
	}
	// A tool call is recorded as the key that made it.
	if _, read := b.call(t, b.reader, "GET", "/v1/drafts/"+id, "", ""); read["saved_by"] != "sam" || read["state"] != "open" {
		t.Errorf("the draft was saved by %v and is %v", read["saved_by"], read["state"])
	}
}

func TestAToolDoesWhatTheCallersRoleAllowsOverTheAPI(t *testing.T) {
	b := newDraftBed(t)

	// A reader reads and checks, and may not save.
	for _, name := range []string{"weir_contract", "weir_catalogue", "weir_list_drafts"} {
		if said, _, failed := b.tool(t, b.reader, name, nil); failed {
			t.Errorf("a reader calling %s: %s", name, said)
		}
	}
	if _, out, failed := b.tool(t, b.reader, "weir_check_draft", map[string]any{"definition": filing}); failed || out["ok"] != true {
		t.Errorf("a reader checking a draft = %v", out)
	}
	said, _, failed := b.tool(t, b.reader, "weir_save_draft", map[string]any{"definition": filing, "description": "file things"})
	if !failed || !strings.Contains(said, "proposer") {
		t.Errorf("a reader saving a draft = %q, want an error that names the proposer role", said)
	}
	if drafts := b.list(t, b.reader, "/v1/drafts"); len(drafts) != 0 {
		t.Errorf("a reader's call stored %v", drafts)
	}

	// A proposer saves and is told a writer must publish. It may not publish, and discards only its own.
	_, saved, failed := b.tool(t, b.proposer, "weir_save_draft", map[string]any{"definition": filing, "description": "file things"})
	if failed || saved["may_publish"] != false || saved["review_url"] != "https://weir.example.com/drafts/"+saved["id"].(string)+"?workspace=acme" {
		t.Fatalf("a proposer saving a draft = %v", saved)
	}
	id := saved["id"].(string)
	said, _, failed = b.tool(t, b.proposer, "weir_publish_draft", map[string]any{"id": id})
	if !failed || !strings.Contains(said, "writer") {
		t.Errorf("a proposer publishing = %q, want an error that names the writer role", said)
	}
	if said, _, failed := b.tool(t, b.proposer2, "weir_discard_draft", map[string]any{"id": id}); !failed {
		t.Errorf("a proposer discarding another's draft = %q", said)
	}
	if _, read := b.call(t, b.reader, "GET", "/v1/drafts/"+id, "", ""); read["state"] != "open" {
		t.Errorf("after those refusals the draft is %v", read["state"])
	}
	if said, _, failed := b.tool(t, b.proposer, "weir_discard_draft", map[string]any{"id": id}); failed {
		t.Errorf("a proposer discarding its own draft: %s", said)
	}
}

func TestPublishingFromChatPublishesASavedDraftByItsID(t *testing.T) {
	b := newDraftBed(t)

	// The publish tool takes an id and nothing else.
	_, listed, _ := b.rpc(t, b.writer, "tools/list", nil)
	for _, each := range listed["tools"].([]any) {
		tool := each.(map[string]any)
		if tool["name"] != "weir_publish_draft" {
			continue
		}
		schema := tool["inputSchema"].(map[string]any)
		if props := schema["properties"].(map[string]any); len(props) != 1 || props["id"] == nil || schema["additionalProperties"] != false {
			t.Errorf("weir_publish_draft takes %v, want an id and nothing else", schema)
		}
	}

	_, saved, _ := b.tool(t, b.writer, "weir_save_draft", map[string]any{
		"definition": fmt.Sprintf(answering, "reply@1"), "description": "answer each message",
		"prompts": []map[string]any{{"key": "reply", "user": "Answer {{input.message}}"}},
	})
	if saved["may_publish"] != true {
		t.Fatalf("a writer saving a draft was told %v", saved)
	}
	id := saved["id"].(string)
	said, out, failed := b.tool(t, b.writer, "weir_publish_draft", map[string]any{"id": id})
	if failed || out["version"] != float64(1) {
		t.Fatalf("a writer publishing from chat = %s", said)
	}
	_, version := b.call(t, b.reader, "GET", "/v1/definitions/support/triage", "", "")
	if version["draft_id"] != id || version["published_via"] != "mcp" || version["published_by"] != "lead" {
		t.Errorf("the version records draft %v, via %v, by %v", version["draft_id"], version["published_via"], version["published_by"])
	}

	// A stale draft is refused here as over the API.
	stale := b.save(t, b.proposer, draft(fmt.Sprintf(answering, "reply@2"), "answer differently",
		map[string]any{"prompts": []map[string]any{{"key": "reply", "user": "Answer {{input.message}} briefly"}}}))
	b.call(t, b.writer, "POST", "/v1/definitions", "", fmt.Sprintf(answering, "reply@1"))
	if said, _, failed := b.tool(t, b.writer, "weir_publish_draft", map[string]any{"id": stale}); !failed || !strings.Contains(said, "now 2") {
		t.Errorf("publishing a stale draft from chat = %q", said)
	}
	if _, read := b.call(t, b.reader, "GET", "/v1/definitions/support/triage", "", ""); read["version"] != float64(2) {
		t.Errorf("the live version is %v, want 2", read["version"])
	}
}

func TestTheContractAndTheCatalogue(t *testing.T) {
	b := newDraftBed(t)

	said, _, _ := b.tool(t, b.reader, "weir_contract", nil)
	for _, kind := range []string{"decide", "ai", "deterministic", "human", "external"} {
		if !strings.Contains(said, "### `"+kind+"`") {
			t.Errorf("the contract does not describe %s", kind)
		}
	}
	// The example in the contract has no problems, with its prompts supplied
	// and its handlers registered.
	b.known["core.echo"], b.known["core.noop"] = true, true
	_, checked, _ := b.tool(t, b.reader, "weir_check_draft", map[string]any{"definition": spec.Example(), "prompts": []map[string]any{
		{"key": "inbox-classify", "user": "Label {{input.message}}"}, {"key": "inbox-reply", "user": "Answer {{input.message}}"},
	}})
	if checked["ok"] != true {
		t.Errorf("the contract's example has problems: %v", checked["problems"])
	}
	// A faulty draft is a result the assistant can read, not a protocol error.
	_, checked, failed := b.tool(t, b.reader, "weir_check_draft", map[string]any{"definition": filing + "    next:\n      - go: nowhere\n"})
	if failed || checked["ok"] != false || !strings.Contains(problems(checked), "nowhere") {
		t.Errorf("checking a draft whose next rule goes nowhere = %v", checked)
	}
	said, _, failed = b.tool(t, b.proposer, "weir_save_draft", map[string]any{"definition": filing + "    next:\n      - go: nowhere\n", "description": "file things"})
	if !failed || !strings.Contains(said, "nowhere") {
		t.Errorf("saving a faulty draft = %q", said)
	}
	if drafts := b.list(t, b.reader, "/v1/drafts"); len(drafts) != 0 {
		t.Errorf("a faulty draft was stored: %v", drafts)
	}

	// The catalogue names a connection and never its secret, and holds nothing of another workspace's.
	if code, out := b.call(t, b.writer, "PUT", "/v1/connections/tracker", "", `{"base_url": "https://tracker.example.com", "auth": {"kind": "bearer", "secret": "env:TRACKER_TOKEN"}}`); code >= 300 {
		t.Fatalf("make the connection = %d %v", code, out)
	}
	b.call(t, b.writer, "POST", "/v1/templates/reply", "", `{"user": "Answer."}`)
	b.call(t, b.writer, "POST", "/v1/definitions", "", filing)
	said, catalogue, _ := b.tool(t, b.reader, "weir_catalogue", nil)
	if strings.Contains(said, "TRACKER_TOKEN") || strings.Contains(said, "secret") {
		t.Errorf("the catalogue gives away how a connection signs in: %s", said)
	}
	for _, want := range []string{`"name":"tracker"`, `"address":"https://tracker.example.com"`, `"key":"reply"`, `"live_version":1`, `"decide_providers"`, `"handlers"`} {
		if !strings.Contains(said, want) {
			t.Errorf("the catalogue does not hold %s: %s", want, said)
		}
	}
	_, theirs, _ := b.tool(t, b.rival, "weir_catalogue", nil)
	if len(theirs["connections"].([]any)) != 0 || len(theirs["templates"].([]any)) != 0 || len(theirs["workflows"].([]any)) != 0 || len(catalogue["connections"].([]any)) != 1 {
		t.Errorf("the other workspace's catalogue = %v", theirs)
	}
	if _, got, failed := b.tool(t, b.reader, "weir_get_workflow", map[string]any{"namespace": "support", "name": "filing"}); failed || got["definition"] != filing {
		t.Errorf("weir_get_workflow = %v", got)
	}
	if said, _, failed := b.tool(t, b.rival, "weir_get_workflow", map[string]any{"namespace": "support", "name": "filing"}); !failed {
		t.Errorf("the other workspace read the workflow: %s", said)
	}
}

func TestAServerCanTakeDraftsOnlyOrSwitchMCPOff(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	eng, err := engine.New(ctx, testdb.New(ctx, t))
	if err != nil {
		t.Fatal(err)
	}
	eng.HandlerExists = func(string) bool { return true }
	serve := func(mode string) *draftBed {
		srv := httptest.NewServer(api.New(eng, worker.NewRegistry(), api.WithAdminKey("the-admin-key"), api.WithMCP(mode)))
		t.Cleanup(srv.Close)
		return &draftBed{url: srv.URL, admin: "the-admin-key"}
	}

	// Drafts only: the publish tool is not offered, and calling it publishes nothing.
	b := serve(api.MCPDrafts)
	_, listed, _ := b.rpc(t, b.admin, "tools/list", nil)
	if names := strings.Join(toolNames(t, listed), " "); strings.Contains(names, "weir_publish_draft") || !strings.Contains(names, "weir_save_draft") {
		t.Errorf("a drafts-only server offers %s", names)
	}
	_, saved, _ := b.tool(t, b.admin, "weir_save_draft", map[string]any{"definition": filing, "description": "file things"})
	if saved["may_publish"] != false {
		t.Errorf("a drafts-only server told a writer %v", saved)
	}
	// This server was not told where its console is, so it gives no address.
	if saved["review_url"] != "" {
		t.Errorf("a server that does not know its console's address gave %v", saved["review_url"])
	}
	id := saved["id"].(string)
	if said, _, failed := b.tool(t, b.admin, "weir_publish_draft", map[string]any{"id": id}); !failed || !strings.Contains(said, "drafts only") {
		t.Errorf("publishing on a drafts-only server = %q", said)
	}
	if _, read := b.call(t, b.admin, "GET", "/v1/drafts/"+id, "", ""); read["state"] != "open" {
		t.Errorf("the draft is %v", read["state"])
	}
	// A person still publishes it over the API.
	if code, _ := b.call(t, b.admin, "POST", "/v1/drafts/"+id+"/publish", "", ""); code != http.StatusCreated {
		t.Errorf("publishing over the API on a drafts-only server = %d", code)
	}

	// Off: /mcp does not answer.
	off := serve(api.MCPOff)
	if code, _, _ := off.rpc(t, off.admin, "initialize", map[string]any{}); code != http.StatusNotFound {
		t.Errorf("/mcp on a server with MCP off = %d, want 404", code)
	}
}

func TestWeirDoesNotAnswerAPageThatIsNotItsConsole(t *testing.T) {
	b := newDraftBed(t)
	ask := func(origin string) int {
		req, _ := http.NewRequest("POST", b.url+"/mcp", strings.NewReader(`{"jsonrpc": "2.0", "id": 1, "method": "ping"}`))
		req.Header.Set("Authorization", "Bearer "+b.reader)
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	// An assistant is not a page, and says no origin. The console is the one page allowed.
	for origin, want := range map[string]int{"": 200, "https://weir.example.com": 200, "https://elsewhere.example.com": 403, "http://weir.example.com": 403, "null": 403} {
		if got := ask(origin); got != want {
			t.Errorf("a request from the page %q = %d, want %d", origin, got, want)
		}
	}
}

func TestAToolSaysWhenItsArgumentsAreNotWhatItAsksFor(t *testing.T) {
	b := newDraftBed(t)
	for _, name := range []string{"weir_get_draft", "weir_publish_draft", "weir_discard_draft"} {
		said, _, failed := b.tool(t, b.writer, name, map[string]any{"id": 7})
		if !failed || !strings.Contains(said, "arguments could not be read") {
			t.Errorf("%s with a number for an id said %q", name, said)
		}
	}
	if said, _, failed := b.tool(t, b.writer, "weir_list_drafts", map[string]any{"state": []string{"open"}}); !failed || !strings.Contains(said, "arguments could not be read") {
		t.Errorf("weir_list_drafts with a list for a state said %q", said)
	}
	// A body that is JSON and names no method is not a request; one that is not JSON does not parse.
	_, raw := b.raw(t, b.reader, "POST", "/mcp", "", `{"jsonrpc": "2.0", "id": 1}`)
	if !strings.Contains(string(raw), "-32600") {
		t.Errorf("a request with no method was answered %s, want -32600", raw)
	}
	if _, raw := b.raw(t, b.reader, "POST", "/mcp", "", `{not json`); !strings.Contains(string(raw), "-32700") {
		t.Errorf("a body that is not JSON was answered %s, want -32700", raw)
	}

	// A proposer replaces only its own draft through chat, too.
	_, saved, _ := b.tool(t, b.proposer, "weir_save_draft", map[string]any{"definition": filing, "description": "file things"})
	said, _, failed := b.tool(t, b.proposer2, "weir_save_draft", map[string]any{"definition": filing, "description": "my way", "replaces": saved["id"]})
	if !failed || !strings.Contains(said, "only your own") {
		t.Errorf("a proposer replacing another's draft through chat said %q", said)
	}
}
