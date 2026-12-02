package api

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"

	"github.com/bobbydeveaux/weir/engine"
)

// Option changes how the API behaves.
type Option func(*server)

// WithAdminKey turns authentication on. Every request must then carry a key:
// this one, which may do anything in any workspace, or one made for a
// workspace. Without it the API trusts its callers, which is only safe where
// every caller is trusted.
func WithAdminKey(key string) Option {
	return func(s *server) { s.adminKey = key }
}

// principal is who a request was made by, once its key has been checked.
type principal struct {
	name string
	// workspace is the only workspace the key may use. Empty means any: the admin key.
	workspace string
	role      string
	actAs     bool
	// signedIn is true for a person a sign-in proxy vouched for, not a key.
	signedIn bool
}

type principalKey struct{}

func principalOf(r *http.Request) *principal {
	p, _ := r.Context().Value(principalKey{}).(*principal)
	return p
}

// open reports whether a path needs no key. A callback and a tool call carry
// a one-time token for a single attempt, which is their credential. A webhook
// carries a signature made with the connection's shared secret.
func open(path string) bool {
	return path == "/healthz" || strings.HasPrefix(path, "/v1/callbacks/") || strings.HasPrefix(path, "/v1/tools/") || strings.HasPrefix(path, "/v1/agent/") ||
		strings.HasPrefix(path, "/v1/webhooks/")
}

func unauthorized(w http.ResponseWriter, why string) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="weir"`)
	reply(w, http.StatusUnauthorized, map[string]string{"error": why})
}

// authenticate checks the request's key and decides what it may do. It
// returns the workspace the request is for, or false after replying.
func (s *server) authenticate(w http.ResponseWriter, r *http.Request, asked string) (*http.Request, string, bool) {
	// A person the sign-in proxy vouches for needs no key. The proxy may send
	// a credential of its own in the Authorization header, so that is not read.
	if who := s.signedIn(r); who != "" {
		p := &principal{name: who, role: engine.RoleAdmin, signedIn: true}
		return r.WithContext(context.WithValue(r.Context(), principalKey{}, p)), asked, true
	}
	secret, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || secret == "" || s.adminKey == "" {
		unauthorized(w, "send your API key as: Authorization: Bearer <key>")
		return nil, "", false
	}
	var p *principal
	if subtle.ConstantTimeCompare([]byte(secret), []byte(s.adminKey)) == 1 {
		p = &principal{name: "admin", role: engine.RoleAdmin, actAs: true}
	} else {
		key, err := s.eng.Authenticate(r.Context(), secret)
		if errors.Is(err, engine.ErrBadKey) {
			unauthorized(w, "the API key is not valid, or has been revoked")
			return nil, "", false
		}
		if err != nil {
			fail(w, err)
			return nil, "", false
		}
		p = &principal{name: key.Name, workspace: key.Workspace, role: key.Role, actAs: key.ActAs}
	}

	// A workspace's key works in that workspace and no other.
	workspace := asked
	if p.workspace != "" {
		if asked != "" && asked != p.workspace {
			reply(w, http.StatusForbidden, map[string]string{"error": "this key belongs to the " + p.workspace + " workspace"})
			return nil, "", false
		}
		workspace = p.workspace
	}

	if why := refuse(p, r); why != "" {
		reply(w, http.StatusForbidden, map[string]string{"error": why})
		return nil, "", false
	}
	return r.WithContext(context.WithValue(r.Context(), principalKey{}, p)), workspace, true
}

// refuse says why a key may not make a request, or "" if it may.
func refuse(p *principal, r *http.Request) string {
	reading := r.Method == http.MethodGet || r.Method == http.MethodHead
	switch {
	case r.URL.Path == "/v1/workspaces" && !reading && p.workspace != "":
		return "only the admin key can create a workspace"
	case strings.HasPrefix(r.URL.Path, "/v1/keys") && p.role != engine.RoleAdmin:
		return "managing keys needs a key with the admin role"
	case reading, r.URL.Path == "/v1/definitions/check", r.URL.Path == "/mcp":
		// Checking a definition stores nothing, so anyone who may read may
		// check. A chat assistant's request says what it wants inside its
		// body, so each tool checks the role itself.
		return ""
	case !engine.RoleAllows(p.role, engine.RoleProposer):
		return "this key can only read"
	case !engine.RoleAllows(p.role, engine.RoleWriter) && !suggesting(r.URL.Path):
		return "this key can read and save drafts, and nothing else: publishing needs a key with the writer role"
	}
	return ""
}

// suggesting reports whether a path is one a proposer may write to: saving a
// draft, and discarding one. Whose draft it may discard is the handler's to check.
func suggesting(path string) bool {
	if path == "/v1/drafts" {
		return true
	}
	rest, ok := strings.CutPrefix(path, "/v1/drafts/")
	id, action, _ := strings.Cut(rest, "/")
	return ok && id != "" && action == "discard"
}
