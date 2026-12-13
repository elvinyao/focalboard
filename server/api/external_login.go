package api

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/mux"
	"golang.org/x/oauth2"

	"github.com/mattermost/focalboard/server/app"
	"github.com/mattermost/focalboard/server/model"
	"github.com/mattermost/focalboard/server/services/audit"
	"github.com/mattermost/focalboard/server/services/auth"
)

type loginFlow struct {
	expires time.Time
	oidc    *auth.OIDCFlow
	link    *app.PendingLink
}

// Flow keys are single-use, delivered in JSON only, never in redirect URLs.
type loginFlows struct {
	mu      sync.Mutex
	entries map[string]loginFlow
}

func (f *loginFlows) save(flow loginFlow) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.entries == nil {
		f.entries = make(map[string]loginFlow)
	}
	now := time.Now()
	for key, entry := range f.entries {
		if !now.Before(entry.expires) {
			delete(f.entries, key)
		}
	}
	if len(f.entries) >= 1024 {
		return ""
	}
	key := oauth2.GenerateVerifier()
	flow.expires = now.Add(5 * time.Minute)
	f.entries[key] = flow
	return key
}

func (f *loginFlows) take(key string) loginFlow {
	f.mu.Lock()
	defer f.mu.Unlock()
	flow := f.entries[key]
	delete(f.entries, key)
	if !time.Now().Before(flow.expires) {
		return loginFlow{}
	}
	return flow
}

func (a *API) externalLoginAllowed() bool {
	return !a.MattermostAuth && a.singleUserToken == "" && a.authService == "native"
}

type externalRequest struct {
	Flow     string `json:"flow"`
	State    string `json:"state"`
	Code     string `json:"code"`
	Username string `json:"username"`
	Password string `json:"password"`
}

func (a *API) handleExternalLogin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !a.externalLoginAllowed() {
		http.NotFound(w, r)
		return
	}
	var input externalRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&input); err != nil {
		a.errorResponse(w, r, model.NewErrBadRequest("invalid login request"))
		return
	}
	action := mux.Vars(r)["action"]
	rec := a.makeAuditRecord(r, "login_"+action, audit.Fail)
	defer a.audit.LogRecord(audit.LevelAuth, rec)
	result := a.externalLogin(r, action, input)
	if result == nil {
		a.errorResponse(w, r, model.NewErrUnauthorized("external login failed"))
		return
	}
	data, err := json.Marshal(result)
	if err != nil {
		a.errorResponse(w, r, err)
		return
	}
	jsonBytesResponse(w, http.StatusOK, data)
	rec.Success()
}

func (a *API) externalLogin(r *http.Request, action string, input externalRequest) map[string]string {
	cfg := a.app.GetConfig()
	var identity auth.Identity
	var err error
	switch action {
	case "oidc-start":
		flow, url, err := auth.StartOIDC(r.Context(), cfg)
		if err != nil {
			return nil
		}
		key := a.flows.save(loginFlow{oidc: flow})
		if key == "" {
			return nil
		}
		return map[string]string{"flow": key, "url": url}
	case "oidc":
		flow := a.flows.take(input.Flow)
		if !cfg.OIDCEnabled || flow.oidc == nil {
			return nil
		}
		identity, err = flow.oidc.Finish(r.Context(), input.State, input.Code)
	case "ldap":
		identity, err = auth.LoginLDAP(r.Context(), cfg, input.Username, input.Password)
	case "link":
		link := a.flows.take(input.Flow).link
		if link == nil || (link.Identity.Provider == "oidc" && !cfg.OIDCEnabled) ||
			(link.Identity.Provider == "ldap" && !cfg.LDAPEnabled) {
			return nil
		}
		token, err := a.app.ConfirmLink(*link, input.Password)
		if err != nil {
			return nil
		}
		return map[string]string{"token": token}
	default:
		return nil
	}
	if err != nil {
		return nil
	}
	token, pending, err := a.app.ExternalLogin(identity)
	if err != nil {
		return nil
	}
	if pending != nil {
		key := a.flows.save(loginFlow{link: pending})
		if key == "" {
			return nil
		}
		return map[string]string{"flow": key, "email": pending.Identity.Email}
	}
	return map[string]string{"token": token}
}
