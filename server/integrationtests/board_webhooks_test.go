package integrationtests

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/mattermost/focalboard/server/client"
	"github.com/mattermost/focalboard/server/model"
	"github.com/stretchr/testify/require"
)

func TestBoardWebhooks(t *testing.T) {
	th := SetupTestHelper(t).InitBasic()
	defer th.TearDown()
	create := func() *model.Board {
		b, err := th.Server.App().CreateBoard(&model.Board{TeamID: "0", Type: model.BoardTypePrivate}, th.GetUser1().ID, true)
		require.NoError(t, err)
		return b
	}
	board, other := create(), create()
	_, err := th.Server.App().AddMemberToBoard(&model.BoardMember{BoardID: board.ID, UserID: th.GetUser2().ID, SchemeEditor: true})
	require.NoError(t, err)
	request := func(c *client.Client, method, boardID, suffix, body string, status int) string {
		t.Helper()
		resp, err := c.DoAPIRequest(method, c.APIURL+c.GetBoardRoute(boardID)+"/webhooks"+suffix, body, "")
		require.NotNil(t, resp)
		defer resp.Body.Close()
		require.Equal(t, status, resp.StatusCode, "%v", err)
		if status != http.StatusOK {
			return ""
		}
		data, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return string(data)
	}
	request(th.Client, "GET", board.ID, "", "", 404)
	th.Server.Config().BoardWebhookHosts = "hooks.example.org"
	const body = `{"url":"https://hooks.example.org/private-path","name":"Alerts","format":"chat","enabled":true,"events":["card.updated"],"secret":"test-value-for-signing"}`
	request(th.Client2, "POST", board.ID, "", body, 403)
	request(th.Client, "POST", board.ID, "", body, 200)
	list := request(th.Client, "GET", board.ID, "", "", 200)
	require.NotContains(t, list, "private-path")
	require.NotContains(t, list, "test-value")
	require.Contains(t, list, `"signed":true`)
	var hooks []model.BoardWebhook
	require.NoError(t, json.Unmarshal([]byte(list), &hooks))
	require.Len(t, hooks, 1)
	path := "/" + hooks[0].ID
	require.JSONEq(t, "[]", request(th.Client, "GET", other.ID, "", "", 200))
	for _, tc := range []struct{ method, suffix string }{
		{"GET", ""}, {"POST", path + "/test"}, {"PUT", path}, {"DELETE", path},
	} {
		request(th.Client2, tc.method, board.ID, tc.suffix, body, 403)
		if tc.method != "GET" {
			request(th.Client, tc.method, other.ID, tc.suffix, body, 404)
		}
	}
	request(th.Client, "PUT", board.ID, path, `{"name":"Edited","format":"json","events":["comment.created"]}`, 200)
	list = request(th.Client, "GET", board.ID, "", "", 200)
	require.Contains(t, list, `"format":"json"`)
	require.Contains(t, list, `"signed":true`)
	require.Contains(t, list, `"enabled":false`)
	request(th.Client, "DELETE", board.ID, path, "", 200)
	require.JSONEq(t, "[]", request(th.Client, "GET", board.ID, "", "", 200))
}
