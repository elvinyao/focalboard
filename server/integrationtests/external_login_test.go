package integrationtests

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/focalboard/server/services/auth"
)

func TestExternalLogin(t *testing.T) {
	th := SetupTestHelper(t).Start()
	defer th.TearDown()
	app := th.Server.App()
	th.RegisterAndLogin(th.Client, fakeUsername, fakeEmail, password, "")
	user, err := th.Server.Store().GetUserByEmail(fakeEmail)
	require.NoError(t, err)

	checkSession := func(token string, err error) {
		t.Helper()
		require.NoError(t, err)
		session, err := app.GetSession(token)
		require.NoError(t, err)
		require.Equal(t, user.ID, session.UserID)
		require.Equal(t, "native", session.AuthService)
	}
	for _, provider := range []string{"oidc", "ldap"} {
		identity := auth.Identity{Provider: provider, Issuer: "issuer", Subject: "stable", Email: "MOCK@test.com"}
		token, pending, err := app.ExternalLogin(identity)
		require.NoError(t, err)
		require.Empty(t, token)
		require.NotNil(t, pending)
		require.Equal(t, user.ID, pending.UserID)
		_, err = app.ConfirmLink(*pending, "incorrect")
		require.Error(t, err)
		checkSession(app.ConfirmLink(*pending, password))
		_, err = app.ConfirmLink(*pending, password)
		require.Error(t, err)

		identity.Email = "changed@example.org"
		token, pending, err = app.ExternalLogin(identity)
		require.Nil(t, pending)
		checkSession(token, err)
		identity.Subject = "other"
		_, _, err = app.ExternalLogin(identity)
		require.Error(t, err)
		identity.Email = fakeEmail
		_, pending, err = app.ExternalLogin(identity)
		require.NoError(t, err)
		_, err = app.ConfirmLink(*pending, password)
		require.Error(t, err)
	}
	checkSession(app.Login(fakeUsername, "", password, ""))
	count, err := app.GetRegisteredUserCount()
	require.NoError(t, err)
	require.Equal(t, 1, count)
}
