package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bobbydeveaux/weir/internal/testdb"
)

// ownDatabase returns the address of a database of the test's own.
func ownDatabase(ctx context.Context, t *testing.T) string {
	t.Helper()
	return testdb.New(ctx, t).Config().ConnString()
}

// with returns base and more as one set of settings.
func with(base, more map[string]string) map[string]string {
	out := map[string]string{}
	for _, env := range []map[string]string{base, more} {
		for k, v := range env {
			out[k] = v
		}
	}
	return out
}

// shared is a buffer that one goroutine may write while another reads.
type shared struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (s *shared) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

func (s *shared) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

// served runs `weir serve` with env until it has printed last, stops it, and
// returns everything it printed. While it is up, during is called.
func served(ctx context.Context, t *testing.T, env map[string]string, last string, during func()) string {
	t.Helper()
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var out, errOut shared
	code := make(chan int, 1)
	go func() { code <- run(ctx, []string{"serve"}, settings(env), &out, &errOut) }()
	deadline := time.After(30 * time.Second)
	for !strings.Contains(out.String(), last) {
		select {
		case got := <-code:
			t.Fatalf("serve stopped with exit code %d before it was up (stdout: %s, stderr: %s)", got, out.String(), errOut.String())
		case <-deadline:
			t.Fatalf("serve never printed %q (stdout: %s, stderr: %s)", last, out.String(), errOut.String())
		case <-time.After(10 * time.Millisecond):
		}
	}
	if during != nil {
		during()
	}
	stop()
	select {
	case got := <-code:
		if got != 0 {
			t.Errorf("exit code = %d, want 0 (stderr: %s)", got, errOut.String())
		}
	case <-time.After(30 * time.Second):
		t.Fatal("serve did not stop when it was told to")
	}
	return out.String()
}

// freeAddr returns an address on this machine that nothing is listening on.
func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// A setting serve cannot use stops it before it listens, and the error names
// the setting.
func TestServeRefusesSettingsItCannotUse(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	base := map[string]string{"WEIR_DATABASE_URL": ownDatabase(ctx, t), "WEIR_HTTP_ADDR": "127.0.0.1:0", "WEIR_WORKER": "off", "WEIR_RUNNER": "fake"}
	for name, tc := range map[string]struct {
		env  map[string]string
		want string
	}{
		"a runner that is not built":           {map[string]string{"WEIR_RUNNER": "api"}, "the api runner: this runner is not built yet"},
		"a decide provider nobody knows":       {map[string]string{"WEIR_RUNNER": "cli", "WEIR_DECIDE_PROVIDER": "nobody"}, `WEIR_DECIDE_PROVIDER is "nobody"; it must be one of `},
		"docker with no image":                 {map[string]string{"WEIR_AGENT_RUNNER": "docker"}, "WEIR_AGENT_RUNNER is docker, so WEIR_AGENT_IMAGE must name the image agents run in"},
		"kubernetes with no image":             {map[string]string{"WEIR_AGENT_RUNNER": "kubernetes", "WEIR_AGENT_URL": "http://weir"}, "WEIR_AGENT_RUNNER is kubernetes, so WEIR_AGENT_IMAGE"},
		"kubernetes with no address":           {map[string]string{"WEIR_AGENT_RUNNER": "kubernetes", "WEIR_AGENT_IMAGE": "img"}, "WEIR_AGENT_URL (Weir's address inside the cluster) are both needed"},
		"cloudrun with no job":                 {map[string]string{"WEIR_AGENT_RUNNER": "cloudrun", "WEIR_AGENT_URL": "http://weir"}, "WEIR_AGENT_RUNNER is cloudrun, so WEIR_AGENT_JOB"},
		"cloudrun with no address":             {map[string]string{"WEIR_AGENT_RUNNER": "cloudrun", "WEIR_AGENT_JOB": "agents"}, "WEIR_AGENT_URL (Weir's own address) are both needed"},
		"an agent runner nobody knows":         {map[string]string{"WEIR_AGENT_RUNNER": "vm"}, `WEIR_AGENT_RUNNER is "vm"; it must be inline, docker, kubernetes or cloudrun`},
		"a bucket that cannot be opened":       {map[string]string{"WEIR_BLOB_URL": "nowhere://bucket"}, "WEIR_BLOB_URL: "},
		"an archive size that is not a number": {map[string]string{"WEIR_AGENT_MAX_ARCHIVE_MB": "lots"}, `WEIR_AGENT_MAX_ARCHIVE_MB is "lots"`},
		"too large an archive for Postgres":    {map[string]string{"WEIR_AGENT_MAX_ARCHIVE_MB": "512"}, "name a bucket with WEIR_BLOB_URL"},
		"an MCP mode nobody knows":             {map[string]string{"WEIR_MCP": "yes"}, `WEIR_MCP is "yes"`},
		"a worker setting nobody knows":        {map[string]string{"WEIR_WORKER": "maybe"}, `WEIR_WORKER is "maybe"`},
		"no steps at once":                     {map[string]string{"WEIR_WORKER_CONCURRENCY": "0"}, `WEIR_WORKER_CONCURRENCY is "0"`},
		// Settings are checked in a fixed order, so the first one wrong is the one reported.
		"the runner before the agent runner": {map[string]string{"WEIR_RUNNER": "api", "WEIR_AGENT_RUNNER": "vm"}, "the api runner"},
		"the decide provider before the agent runner": {
			map[string]string{"WEIR_RUNNER": "cli", "WEIR_DECIDE_PROVIDER": "nobody", "WEIR_AGENT_RUNNER": "vm"}, "WEIR_DECIDE_PROVIDER",
		},
		"the agent runner before the bucket":   {map[string]string{"WEIR_AGENT_RUNNER": "vm", "WEIR_BLOB_URL": "nowhere://bucket"}, "WEIR_AGENT_RUNNER"},
		"the bucket before the archive size":   {map[string]string{"WEIR_BLOB_URL": "nowhere://bucket", "WEIR_AGENT_MAX_ARCHIVE_MB": "lots"}, "WEIR_BLOB_URL"},
		"the archive size before the MCP mode": {map[string]string{"WEIR_AGENT_MAX_ARCHIVE_MB": "lots", "WEIR_MCP": "yes"}, "WEIR_AGENT_MAX_ARCHIVE_MB"},
		"the MCP mode before the worker":       {map[string]string{"WEIR_MCP": "yes", "WEIR_WORKER": "maybe"}, "WEIR_MCP"},
		"the worker before its concurrency":    {map[string]string{"WEIR_WORKER": "maybe", "WEIR_WORKER_CONCURRENCY": "0"}, `WEIR_WORKER is "maybe"`},
	} {
		var out, errOut bytes.Buffer
		if code := run(ctx, []string{"serve"}, settings(with(base, tc.env)), &out, &errOut); code != 1 {
			t.Errorf("%s: exit code = %d, want 1", name, code)
		}
		if !strings.Contains(errOut.String(), tc.want) {
			t.Errorf("%s: stderr = %q, want it to say %q", name, errOut.String(), tc.want)
		}
		if out.Len() != 0 {
			t.Errorf("%s: serve printed %q before refusing", name, out.String())
		}
	}
}

// Serve says how it is set up when it starts: the runner, where decisions go,
// whether keys are needed, where files are kept and where agents run.
func TestServeSaysHowItIsSetUp(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	base := map[string]string{"WEIR_DATABASE_URL": ownDatabase(ctx, t), "WEIR_HTTP_ADDR": "127.0.0.1:0"}
	bucket := t.TempDir()
	for name, tc := range map[string]struct {
		env  map[string]string
		last string
		want []string
		not  []string
	}{
		"scripted answers and no worker": {
			env:  map[string]string{"WEIR_RUNNER": "fake", "WEIR_WORKER": "off"},
			last: "agents run by another server",
			want: []string{
				"weir is listening on 127.0.0.1:0 with the fake runner; decisions use scripted answers unless a step names a provider\n",
				"WARNING: no WEIR_ADMIN_KEY is set, so anyone who can reach this API can do anything\n",
				"files are kept in postgres\n",
				"agents run by another server: this one only answers the API (WEIR_WORKER=off)\n",
			},
			not: []string{"the worker runs"},
		},
		"the command line, beside a worker": {
			env:  map[string]string{"WEIR_ADMIN_KEY": "s3cret", "WEIR_WORKER_CONCURRENCY": "3"},
			last: "the worker runs up to 3 steps at once\n",
			want: []string{
				"with the cli runner; decisions use claude unless a step names a provider\n",
				"API keys are required\n", "files are kept in postgres\n", "agents run beside this worker\n",
			},
			not: []string{"WARNING", "s3cret"},
		},
		"Jev when it has a key, and agents in Docker": {
			env:  map[string]string{"WEIR_TYPESAFE_KEY": "k", "WEIR_AGENT_RUNNER": "docker", "WEIR_AGENT_IMAGE": "weir-agent:1"},
			last: "the worker runs up to 1 steps at once\n",
			want: []string{"decisions use jev unless", "agents run in a Docker container each, from the image weir-agent:1\n"},
		},
		"the provider named, and agents in Kubernetes": {
			env: map[string]string{
				"WEIR_TYPESAFE_KEY": "k", "WEIR_DECIDE_PROVIDER": "gemini-decision",
				"WEIR_AGENT_RUNNER": "kubernetes", "WEIR_AGENT_IMAGE": "weir-agent:1", "WEIR_AGENT_URL": "http://weir",
			},
			last: "the worker runs up to 1 steps at once\n",
			want: []string{"decisions use gemini-decision unless", "agents run in a Kubernetes Job each, from the image weir-agent:1\n"},
		},
		"a bucket, and agents on Cloud Run": {
			env: map[string]string{
				"WEIR_RUNNER": "fake", "WEIR_BLOB_URL": "file://" + bucket, "WEIR_AGENT_MAX_ARCHIVE_MB": "512",
				"WEIR_AGENT_RUNNER": "cloudrun", "WEIR_AGENT_JOB": "agents", "WEIR_AGENT_URL": "http://weir",
			},
			last: "the worker runs up to 1 steps at once\n",
			want: []string{"files are kept in file://" + bucket + "\n", "agents run in a run of the Cloud Run job agents each\n"},
		},
		"inline agents, by name": {
			env:  map[string]string{"WEIR_RUNNER": "fake", "WEIR_AGENT_RUNNER": "inline", "WEIR_WORKER": "on"},
			last: "the worker runs up to 1 steps at once\n",
			want: []string{"agents run beside this worker\n"},
		},
	} {
		out := served(ctx, t, with(base, tc.env), tc.last, nil)
		for _, want := range tc.want {
			if !strings.Contains(out, want) {
				t.Errorf("%s: serve printed %q, want it to say %q", name, out, want)
			}
		}
		for _, not := range tc.not {
			if strings.Contains(out, not) {
				t.Errorf("%s: serve printed %q, which says %q", name, out, not)
			}
		}
	}
}

// The API serve starts is the one its settings describe: it asks for a key
// when there is an admin key, and has no /mcp when that is off.
func TestServeAnswersTheAPIAsItsSettingsSay(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	addr := freeAddr(t)
	env := map[string]string{
		"WEIR_DATABASE_URL": ownDatabase(ctx, t), "WEIR_HTTP_ADDR": addr, "WEIR_RUNNER": "fake", "WEIR_WORKER": "off",
		"WEIR_ADMIN_KEY": "s3cret", "WEIR_MCP": "off", "WEIR_API_PREFIX": "/api",
	}
	status := func(method, path, key string) int {
		req, err := http.NewRequestWithContext(ctx, method, "http://"+addr+path, strings.NewReader(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		// The line serve prints comes just before it listens, so give it a moment.
		for range 200 {
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				time.Sleep(10 * time.Millisecond)
				continue
			}
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			return resp.StatusCode
		}
		t.Fatalf("%s %s: the server never answered", method, path)
		return 0
	}
	served(ctx, t, env, "agents run", func() {
		for _, tc := range []struct {
			method, path, key string
			want              int
		}{
			{"GET", "/healthz", "", http.StatusOK},
			{"GET", "/api/healthz", "", http.StatusOK},
			{"GET", "/v1/runs", "", http.StatusUnauthorized},
			{"GET", "/v1/runs", "wrong", http.StatusUnauthorized},
			{"GET", "/v1/runs", "s3cret", http.StatusOK},
			{"POST", "/mcp", "s3cret", http.StatusNotFound},
		} {
			if got := status(tc.method, tc.path, tc.key); got != tc.want {
				t.Errorf("%s %s with key %q = %d, want %d", tc.method, tc.path, tc.key, got, tc.want)
			}
		}
	})
}

// toolServer plays an MCP server that offers two tools.
func toolServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"tools":[
			{"name":"search","description":"Search the pages","inputSchema":{"type":"object"}},
			{"name":"fetch","description":"Fetch a page","inputSchema":{"type":"object"}}]}}`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// The connection command says what it stored: where the connection points,
// how its webhooks are checked, and whether each secret is there yet.
func TestConnectionSaysWhatItStored(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	env := settings(map[string]string{"WEIR_DATABASE_URL": ownDatabase(ctx, t)})
	t.Setenv("WEIR_SECRET__DEFAULT__SET_TOKEN", "s3cret")
	t.Setenv("WEIR_SECRET__DEFAULT__SET_HOOK", "sh4red")
	mcp := toolServer(t)
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"a plain connection": {
			[]string{"crm", "https://crm.example.test"},
			"connection crm points at https://crm.example.test\n",
		},
		"a secret that is not set yet": {
			[]string{"crm", "https://crm.example.test", "--auth", "bearer", "--secret", "env:TOKEN"},
			"connection crm points at https://crm.example.test\n" +
				"it signs in with env:TOKEN, read from WEIR_SECRET__DEFAULT__TOKEN, which is NOT set yet; calls through this connection will fail until it is\n",
		},
		"a secret that is set": {
			[]string{"crm", "https://crm.example.test", "--auth", "bearer", "--secret", "env:SET_TOKEN"},
			"connection crm points at https://crm.example.test\n" +
				"it signs in with env:SET_TOKEN, read from WEIR_SECRET__DEFAULT__SET_TOKEN, which is set\n",
		},
		"webhooks, with a secret that is not set yet": {
			[]string{"crm", "https://crm.example.test", "--webhook", "github", "--webhook-secret", "env:HOOK"},
			"connection crm points at https://crm.example.test\n" +
				"it receives github webhooks at /v1/webhooks/default/crm, checked with env:HOOK, read from WEIR_SECRET__DEFAULT__HOOK, which is NOT set yet; webhooks will be refused until it is\n",
		},
		"webhooks and a sign-in, both set": {
			[]string{"--webhook", "github", "--webhook-secret", "env:SET_HOOK", "crm", "https://crm.example.test", "--auth", "bearer", "--secret", "env:SET_TOKEN"},
			"connection crm points at https://crm.example.test\n" +
				"it receives github webhooks at /v1/webhooks/default/crm, checked with env:SET_HOOK, read from WEIR_SECRET__DEFAULT__SET_HOOK, which is set\n" +
				"it signs in with env:SET_TOKEN, read from WEIR_SECRET__DEFAULT__SET_TOKEN, which is set\n",
		},
		"webhooks switched off": {
			[]string{"crm", "https://crm.example.test", "--webhook", "none"},
			"connection crm points at https://crm.example.test\nit no longer receives webhooks\n",
		},
		"an MCP server": {
			[]string{"kb", mcp.URL, "--mcp", "--read-only"},
			"connection kb points at the MCP server " + mcp.URL + ", which offers 2 tool(s)\n",
		},
	} {
		var out, errOut bytes.Buffer
		if code := run(ctx, append([]string{"connection"}, tc.args...), env, &out, &errOut); code != 0 {
			t.Errorf("%s: exit code = %d, want 0 (stderr: %s)", name, code, errOut.String())
		}
		if out.String() != tc.want {
			t.Errorf("%s: printed %q, want %q", name, out.String(), tc.want)
		}
	}
}

// What the connection command cannot store it refuses, and says why.
func TestConnectionRefusesWhatItCannotStore(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	env := settings(map[string]string{"WEIR_DATABASE_URL": ownDatabase(ctx, t)})
	down := httptest.NewServer(http.NotFoundHandler())
	down.Close()
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"a workspace that is not there":       {[]string{"crm", "https://crm.example.test", "--workspace", "nobody"}, "nobody"},
		"an MCP server with a bad sign-in":    {[]string{"kb", down.URL, "--mcp", "--auth", "bearer"}, "secret"},
		"an MCP server that cannot be asked":  {[]string{"kb", down.URL, "--mcp"}, "the MCP server could not be asked for its tools: "},
		"a way to sign in that is not known":  {[]string{"crm", "https://crm.example.test", "--auth", "magic"}, "magic"},
		"a kind of webhook that is not known": {[]string{"crm", "https://crm.example.test", "--webhook", "carrier-pigeon"}, "carrier-pigeon"},
	} {
		var out, errOut bytes.Buffer
		if code := run(ctx, append([]string{"connection"}, tc.args...), env, &out, &errOut); code != 1 {
			t.Errorf("%s: exit code = %d, want 1 (stdout: %s)", name, code, out.String())
		}
		if !strings.Contains(errOut.String(), tc.want) {
			t.Errorf("%s: stderr = %q, want it to say %q", name, errOut.String(), tc.want)
		}
	}
}
