package secrets

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func TestAWorkspaceReadsOnlyItsOwnSecrets(t *testing.T) {
	r := &Resolver{Getenv: env(map[string]string{
		"WEIR_SECRET__ACME__GITHUB_TOKEN":  "acme-token",
		"WEIR_SECRET__RIVAL__GITHUB_TOKEN": "rival-token",
		"WEIR_ADMIN_KEY":                   "the-admin-key",
		"WEIR_DATABASE_URL":                "postgres://secret",
		"GITHUB_TOKEN":                     "the-servers-own",
	})}
	if v, err := r.Resolve("acme", "env:GITHUB_TOKEN"); err != nil || v != "acme-token" {
		t.Fatalf("acme's own secret = %q, %v", v, err)
	}
	if v, _ := r.Resolve("rival", "env:GITHUB_TOKEN"); v != "rival-token" {
		t.Errorf("rival's own secret = %q", v)
	}
	// Nothing a workspace can write reaches the server's settings or another workspace.
	for _, ref := range []string{
		"env:WEIR_ADMIN_KEY", "env:WEIR_DATABASE_URL", "env:WEIR_SECRET__RIVAL__GITHUB_TOKEN",
		"env:RIVAL__GITHUB_TOKEN", "env:__RIVAL__GITHUB_TOKEN", "env:github_token", "env:", "GITHUB_TOKEN", "vault:x",
	} {
		if v, err := r.Resolve("acme", ref); err == nil {
			t.Errorf("acme resolved %q to %q", ref, v)
		}
	}
	// Two different pairs of workspace and name never share a variable.
	a, _ := r.Where("a-b", "env:C")
	b, _ := r.Where("a", "env:B_C")
	if a == b || a != "WEIR_SECRET__A_B__C" {
		t.Errorf("workspace a-b / C is read from %q and workspace a / B_C from %q", a, b)
	}
	if _, err := r.Where("a--b", "env:C"); err == nil {
		t.Error("a workspace with a double hyphen could collide with another and was allowed")
	}
}

func TestFileSecretsStayInsideTheWorkspacesDirectory(t *testing.T) {
	dir := t.TempDir()
	for path, value := range map[string]string{"acme/token": "acme-file\n", "rival/token": "rival-file", "outside": "top-level"} {
		full := filepath.Join(dir, path)
		_ = os.MkdirAll(filepath.Dir(full), 0o700)
		if err := os.WriteFile(full, []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r := &Resolver{Getenv: env(nil), Dir: dir}
	if v, err := r.Resolve("acme", "file:token"); err != nil || v != "acme-file" {
		t.Fatalf("acme's file = %q, %v (the trailing newline should be dropped)", v, err)
	}
	for _, ref := range []string{"file:../rival/token", "file:../outside", "file:/etc/passwd", "file:..", "file:.hidden", "file:a/b", `file:a\b`} {
		if v, err := r.Resolve("acme", ref); err == nil {
			t.Errorf("acme resolved %q to %q", ref, v)
		}
	}
	if _, err := (&Resolver{Getenv: env(nil)}).Resolve("acme", "file:token"); err == nil || !strings.Contains(err.Error(), "WEIR_SECRETS_DIR") {
		t.Errorf("with no directory set, err = %v", err)
	}
}

func TestAMissingSecretSaysWhereToPutItAndSendsNothing(t *testing.T) {
	r := &Resolver{Getenv: env(nil)}
	req := httptest.NewRequest(http.MethodGet, "http://example.test/", nil)
	err := r.Apply(req, "acme", Auth{Kind: Bearer, Secret: "env:GITHUB_TOKEN"})
	if err == nil || !strings.Contains(err.Error(), "WEIR_SECRET__ACME__GITHUB_TOKEN") {
		t.Fatalf("err = %v, want it to name the variable to set", err)
	}
	if len(req.Header) != 0 {
		t.Errorf("headers were set although the secret is missing: %v", req.Header)
	}
}

func TestEachKindOfAuthSignsTheRequest(t *testing.T) {
	r := &Resolver{Getenv: env(map[string]string{"WEIR_SECRET__ACME__KEY": "s3cret"})}
	for _, tc := range []struct {
		auth          Auth
		header, value string
	}{
		{Auth{Kind: Bearer, Secret: "env:KEY"}, "Authorization", "Bearer s3cret"},
		{Auth{Kind: Header, Secret: "env:KEY", Header: "X-Api-Key"}, "X-Api-Key", "s3cret"},
		{Auth{Kind: Basic, Secret: "env:KEY", Username: "weir"}, "Authorization", "Basic d2VpcjpzM2NyZXQ="},
	} {
		req := httptest.NewRequest(http.MethodGet, "http://example.test/", nil)
		if err := r.Apply(req, "acme", tc.auth); err != nil || req.Header.Get(tc.header) != tc.value {
			t.Errorf("%s: %s = %q, %v", tc.auth.Kind, tc.header, req.Header.Get(tc.header), err)
		}
	}
	req := httptest.NewRequest(http.MethodGet, "http://example.test/", nil)
	if err := r.Apply(req, "acme", Auth{}); err != nil || len(req.Header) != 0 {
		t.Errorf("a connection with no auth changed the request: %v %v", req.Header, err)
	}
	for _, bad := range []Auth{
		{Kind: "magic", Secret: "env:KEY"},
		{Kind: Header, Secret: "env:KEY"},
		{Kind: Header, Secret: "env:KEY", Header: "Host"},
		{Kind: Basic, Secret: "env:KEY"},
		{Kind: Basic, Secret: "env:KEY", Username: "a:b"},
		{Kind: Bearer},
		{Secret: "env:KEY"},
	} {
		if err := bad.Check(); err == nil {
			t.Errorf("%+v was accepted", bad)
		}
	}
}

func TestACredentialIsNotFollowedToAnotherHost(t *testing.T) {
	var got string
	elsewhere := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = r.Header.Get("X-Api-Key") }))
	defer elsewhere.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL+"/steal", http.StatusFound)
	}))
	defer origin.Close()

	req, _ := http.NewRequest(http.MethodGet, origin.URL, nil)
	req.Header.Set("X-Api-Key", "s3cret")
	resp, err := (&http.Client{CheckRedirect: SameHost}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound || got != "" {
		t.Errorf("status %d, and the other host received %q", resp.StatusCode, got)
	}
}

func TestAnIDTokenSignsInAsTheServerWithNoSecret(t *testing.T) {
	// A stand-in for the platform, which signs a token for the address asked for.
	var asked []string
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Metadata-Flavor") != "Google" {
			http.Error(w, "missing header", http.StatusForbidden)
			return
		}
		asked = append(asked, r.URL.Query().Get("audience"))
		_, _ = w.Write([]byte("token-for-" + r.URL.Query().Get("audience") + "\n"))
	}))
	defer platform.Close()
	old := googleMetadata
	googleMetadata = platform.URL
	defer func() { googleMetadata = old }()

	auth := Auth{Kind: IDToken}
	if err := auth.Check(); err != nil {
		t.Fatalf("an id-token connection with no secret was refused: %v", err)
	}
	if err := (Auth{Kind: IDToken, Secret: "env:SOMETHING"}).Check(); err == nil {
		t.Error("an id-token connection with a secret was accepted")
	}

	// A server not set to sign in as itself sends nothing.
	req, _ := http.NewRequest("POST", "https://app.example.com/hooks/weir?x=1", nil)
	off := FromEnv(func(string) string { return "" })
	if err := off.Apply(req, "acme", auth); err == nil || !strings.Contains(err.Error(), "WEIR_ID_TOKENS") || req.Header.Get("Authorization") != "" {
		t.Errorf("with ID tokens off: err = %v, Authorization = %q; want an error naming the setting, and nothing sent", err, req.Header.Get("Authorization"))
	}

	// One set to asks for a token for the address being called, and no more.
	on := FromEnv(func(name string) string {
		if name == "WEIR_ID_TOKENS" {
			return "google"
		}
		return ""
	})
	for range 2 {
		req, _ = http.NewRequest("POST", "https://app.example.com/hooks/weir?x=1", nil)
		if err := on.Apply(req, "acme", auth); err != nil {
			t.Fatal(err)
		}
		if got := req.Header.Get("Authorization"); got != "Bearer token-for-https://app.example.com" {
			t.Errorf("Authorization = %q, want a token for the address called", got)
		}
	}
	if len(asked) != 1 || asked[0] != "https://app.example.com" {
		t.Errorf("the platform was asked %v, want once, for https://app.example.com", asked)
	}
}

// TestCheckSaysWhatIsWrongWithAnAuth pins which fault Check reports, word for
// word, when an auth has more than one.
func TestCheckSaysWhatIsWrongWithAnAuth(t *testing.T) {
	const (
		noKind   = "auth has a secret, a header, a user name or an app but no kind: set kind to bearer, header, basic or github-app"
		noHeader = `auth of kind header needs the header's name, such as "X-Api-Key"`
		noUser   = "auth of kind basic needs a user name, with no colon in it"
		noApp    = "auth of kind github-app needs app: the App's client id or App id, from its settings page on GitHub"
		noSecret = "auth of kind id-token takes no secret: the server signs in as itself"
		badRef   = `a secret is named as env:NAME or file:name, not ""`
	)
	for _, tc := range []struct {
		auth Auth
		want string // "" when the auth is well formed
	}{
		{Auth{}, ""},
		{Auth{Kind: None}, ""},
		{Auth{Secret: "env:KEY"}, noKind},
		{Auth{Header: "X-Api-Key"}, noKind},
		{Auth{Username: "weir"}, noKind},
		{Auth{App: "Iv1abc"}, noKind},
		{Auth{Kind: None, Secret: "env:KEY"}, noKind},
		{Auth{Kind: None, App: "Iv1abc"}, noKind},

		{Auth{Kind: Bearer, Secret: "env:KEY"}, ""},
		{Auth{Kind: Bearer, Secret: "file:github-token"}, ""},
		// Fields another kind uses are not looked at.
		{Auth{Kind: Bearer, Secret: "env:KEY", Header: "Host", Username: "a:b", App: "!"}, ""},
		{Auth{Kind: Bearer}, badRef},
		{Auth{Kind: Bearer, Secret: "vault:x"}, `a secret is named as env:NAME or file:name, not "vault:x"`},
		{Auth{Kind: Bearer, Secret: "env:lower"}, "env:lower: the name must be capitals, digits and single underscores, such as GITHUB_TOKEN"},
		{Auth{Kind: Bearer, Secret: "file:../key"}, "file:../key: the name must be a plain file name with no directory, such as github-token"},

		{Auth{Kind: Header, Secret: "env:KEY", Header: "X-Api-Key"}, ""},
		{Auth{Kind: Header, Secret: "env:KEY"}, noHeader},
		{Auth{Kind: Header, Secret: "env:KEY", Header: "X Api Key"}, noHeader},
		{Auth{Kind: Header, Header: "9"}, noHeader}, // the header is checked before the secret
		{Auth{Kind: Header, Secret: "env:KEY", Header: "Host"}, "auth may not use the Host header"},
		{Auth{Kind: Header, Secret: "env:KEY", Header: "content-type"}, "auth may not use the content-type header"},
		{Auth{Kind: Header, Secret: "env:KEY", Header: "Content-Length"}, "auth may not use the Content-Length header"},
		{Auth{Kind: Header, Header: "IDEMPOTENCY-KEY"}, "auth may not use the IDEMPOTENCY-KEY header"},
		{Auth{Kind: Header, Header: "X-Api-Key"}, badRef},

		{Auth{Kind: Basic, Secret: "env:KEY", Username: "weir"}, ""},
		{Auth{Kind: Basic, Secret: "env:KEY"}, noUser},
		{Auth{Kind: Basic, Username: "a:b"}, noUser}, // the user name is checked before the secret
		{Auth{Kind: Basic, Username: "weir"}, badRef},

		{Auth{Kind: GitHubApp, Secret: "file:app.pem", App: "Iv1abc"}, ""},
		{Auth{Kind: GitHubApp, Secret: "file:app.pem"}, noApp},
		{Auth{Kind: GitHubApp, App: "not an app"}, noApp}, // the app is checked before the secret
		{Auth{Kind: GitHubApp, App: strings.Repeat("a", 65), Secret: "file:app.pem"}, noApp},
		{Auth{Kind: GitHubApp, App: "Iv1abc"}, badRef},

		{Auth{Kind: IDToken}, ""},
		{Auth{Kind: IDToken, Secret: "env:KEY"}, noSecret},
		{Auth{Kind: IDToken, Header: "X-Api-Key"}, noSecret},
		{Auth{Kind: IDToken, Username: "weir"}, noSecret},
		{Auth{Kind: IDToken, App: "Iv1abc"}, noSecret},

		{Auth{Kind: "magic", Secret: "env:KEY"}, `auth kind "magic" is not one of none, bearer, header, basic, github-app, id-token`},
		{Auth{Kind: "Bearer", Secret: "env:KEY"}, `auth kind "Bearer" is not one of none, bearer, header, basic, github-app, id-token`},
	} {
		err := tc.auth.Check()
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%+v: Check() = %v, want no error", tc.auth, err)
		case tc.want != "" && (err == nil || err.Error() != tc.want):
			t.Errorf("%+v: Check() = %v, want %q", tc.auth, err, tc.want)
		}
	}
}
