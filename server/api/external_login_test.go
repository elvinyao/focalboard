package api

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/focalboard/server/app"
)

func TestLoginFlows(t *testing.T) {
	var flows loginFlows
	key := flows.save(loginFlow{link: &app.PendingLink{UserID: "user"}})
	require.NotEmpty(t, key)
	require.Nil(t, flows.take("unknown").link)
	require.Equal(t, "user", flows.take(key).link.UserID)
	require.Nil(t, flows.take(key).link)
	flows.entries[key] = loginFlow{link: &app.PendingLink{}, expires: time.Now().Add(-time.Second)}
	require.Nil(t, flows.take(key).link)
}
