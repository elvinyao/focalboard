package app

import (
	"errors"

	"github.com/mattermost/focalboard/server/model"
	"github.com/mattermost/focalboard/server/services/auth"
)

// Only the standalone store supports native account linking.
type identityStore interface {
	ExternalUserID(provider, hash string) (string, error)
	ExternalLinkCandidate(email string) (*model.User, error)
	LinkExternalIdentity(provider, hash, userID string) error
}

var errExternalLogin = errors.New("external login failed")

type PendingLink struct {
	Identity auth.Identity
	UserID   string
}

// ExternalLogin returns either a native session or a server-side password challenge.
func (a *App) ExternalLogin(identity auth.Identity) (string, *PendingLink, error) {
	store, ok := a.store.(identityStore)
	if !ok || a.config.AuthMode != "native" || identity.Subject == "" || identity.Issuer == "" ||
		(identity.Provider != "oidc" && identity.Provider != "ldap") || !auth.IsEmailValid(identity.Email) {
		return "", nil, errExternalLogin
	}
	id, err := store.ExternalUserID(identity.Provider, identity.Hash())
	if err != nil {
		return "", nil, err
	}
	if id != "" {
		user, err := a.GetUser(id)
		if err != nil {
			return "", nil, err
		}
		token, err := a.createLoginSession(user)
		return token, nil, err
	}

	user, err := store.ExternalLinkCandidate(identity.Email)
	if err != nil || user.Password == "" || (user.AuthService != "" && user.AuthService != "native") {
		return "", nil, errExternalLogin
	}
	return "", &PendingLink{Identity: identity, UserID: user.ID}, nil
}

func (a *App) ConfirmLink(link PendingLink, password string) (string, error) {
	store, ok := a.store.(identityStore)
	if !ok || a.config.AuthMode != "native" {
		return "", errExternalLogin
	}
	user, err := store.ExternalLinkCandidate(link.Identity.Email)
	if err != nil || user.ID != link.UserID || !auth.ComparePassword(user.Password, password) {
		return "", errExternalLogin
	}
	// Insert only: a competing confirmation must never replace an existing link.
	if err := store.LinkExternalIdentity(link.Identity.Provider, link.Identity.Hash(), user.ID); err != nil {
		return "", err
	}
	return a.createLoginSession(user)
}
