package api

import (
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/bobbydeveaux/weir/engine"
	"github.com/bobbydeveaux/weir/spec"
)

// Checking a definition, and drafts.
//
// A draft is how a workflow is suggested: by a chat assistant, or by a person
// whose role does not let them publish. Saving one changes nothing that runs.
// Publishing one needs the role that publishing a definition needs.

// check applies every rule of publishing to the YAML in the body and stores
// nothing. A definition that would be refused is still answered 200: the
// answer is what is wrong with it.
func (s *server) check(w http.ResponseWriter, r *http.Request) {
	source, ok := body(w, r)
	if !ok {
		return
	}
	checked, err := s.in(r).Check(r.Context(), source, nil)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, http.StatusOK, checked)
}

// reviewURL is the address of a draft's page in the console, or "" when the
// server has not been told where its console is.
func (s *server) reviewURL(r *http.Request, id string) string {
	if s.consoleURL == "" {
		return ""
	}
	// The address names the workspace, so that it opens in the right one for
	// whoever follows it.
	return s.consoleURL + "/drafts/" + id + "?workspace=" + url.QueryEscape(s.in(r).Slug())
}

// mayPublish reports whether whoever is asking may publish. With keys off,
// anyone may.
func mayPublish(r *http.Request) bool {
	p := principalOf(r)
	return p == nil || engine.RoleAllows(p.role, engine.RoleWriter)
}

// ownOnly reports whether whoever is asking may close only the drafts they
// saved themselves: a proposer, who may suggest and may not decide.
func ownOnly(r *http.Request) bool {
	p := principalOf(r)
	return p != nil && !engine.RoleAllows(p.role, engine.RoleWriter)
}

func (s *server) saveDraft(w http.ResponseWriter, r *http.Request) {
	who, ok := needActor(w, r)
	if !ok {
		return
	}
	var in engine.DraftInput
	if !decode(w, r, &in) {
		return
	}
	in.Own = ownOnly(r)
	saved, checked, err := s.in(r).SaveDraft(r.Context(), in, who)
	if err != nil {
		fail(w, err)
		return
	}
	if saved == nil {
		reply(w, http.StatusBadRequest, map[string]any{
			"error":    "the draft was not saved: it would not publish as it stands",
			"problems": checked.Problems, "warnings": checked.Warnings, "not_yet_enforced": checked.Unsupported,
		})
		return
	}
	reply(w, http.StatusCreated, map[string]any{
		"id": saved.ID, "state": saved.State, "namespace": saved.Namespace, "name": saved.Name,
		"based_on_version": saved.BasedOn, "review_url": s.reviewURL(r, saved.ID), "may_publish": mayPublish(r),
		"warnings": checked.Warnings, "not_yet_enforced": checked.Unsupported,
	})
}

// draft returns one draft, with the address of its review page.
func (s *server) draft(w http.ResponseWriter, r *http.Request) {
	raw, err := s.in(r).Draft(r.Context(), r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		fail(w, err)
		return
	}
	out["review_url"] = s.reviewURL(r, r.PathValue("id"))
	// What a reviewer should know before publishing: a loop with no limit,
	// and parts that are accepted and not acted on.
	// What it names is read from the parsed definition, as the checker reads
	// it, so the page shows a connection however the YAML spells it.
	out["warnings"], out["not_yet_enforced"], out["uses"] = []string{}, []string{}, spec.Uses{}
	if source, ok := out["definition"].(string); ok {
		if def, err := spec.Parse([]byte(source)); err == nil {
			out["uses"] = def.Uses()
			if w := def.Warnings(); w != nil {
				out["warnings"] = w
			}
			if u := def.Unsupported(); u != nil {
				out["not_yet_enforced"] = u
			}
		}
	}
	reply(w, http.StatusOK, out)
}

func (s *server) publishDraft(w http.ResponseWriter, r *http.Request) {
	who, ok := needActor(w, r)
	if !ok {
		return
	}
	out, err := s.in(r).PublishDraft(r.Context(), r.PathValue("id"), who, engine.ViaAPI)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, http.StatusCreated, published(out))
}

func (s *server) discardDraft(w http.ResponseWriter, r *http.Request) {
	who, ok := needActor(w, r)
	if !ok {
		return
	}
	// A proposer may discard what it saved, and nobody else's.
	if err := s.in(r).DiscardDraft(r.Context(), r.PathValue("id"), who, ownOnly(r)); err != nil {
		fail(w, err)
		return
	}
	reply(w, http.StatusOK, map[string]string{"id": r.PathValue("id"), "state": engine.DraftDiscarded})
}
