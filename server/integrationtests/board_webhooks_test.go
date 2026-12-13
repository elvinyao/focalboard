package integrationtests

import (
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"testing"

	"github.com/mattermost/focalboard/server/client"
	"github.com/mattermost/focalboard/server/model"
	"github.com/mattermost/focalboard/server/services/webhook"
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
	require.NotContains(t, list, "revision")
	store := th.Server.Store().(webhook.Store)
	before, err := store.BoardWebhooks(board.ID)
	require.NoError(t, err)
	require.Len(t, before, 1)
	require.NotEmpty(t, before[0].Revision)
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
	after, err := store.BoardWebhooks(board.ID)
	require.NoError(t, err)
	require.Len(t, after, 1)
	require.NotEqual(t, before[0].Revision, after[0].Revision)
	list = request(th.Client, "GET", board.ID, "", "", 200)
	require.Contains(t, list, `"format":"json"`)
	require.Contains(t, list, `"signed":true`)
	require.Contains(t, list, `"enabled":false`)
	request(th.Client, "DELETE", board.ID, path, "", 200)
	require.JSONEq(t, "[]", request(th.Client, "GET", board.ID, "", "", 200))
}

type concurrentWebhookStore struct {
	webhook.Store
	ready sync.WaitGroup
}

func (s *concurrentWebhookStore) SaveBoardWebhook(boardID string, hook model.BoardWebhook, create bool) error {
	// Both requests have observed the same free slot before either starts writing.
	s.ready.Done()
	s.ready.Wait()
	return s.Store.SaveBoardWebhook(boardID, hook, create)
}

func TestBoardWebhookConcurrentCreate(t *testing.T) {
	th := SetupTestHelper(t).InitBasic()
	defer th.TearDown()
	board, err := th.Server.App().CreateBoard(&model.Board{TeamID: "0", Type: model.BoardTypePrivate}, th.GetUser1().ID, true)
	require.NoError(t, err)
	th.Server.Config().BoardWebhookHosts = "hooks.example.org"
	input := webhook.Input{Name: "Alerts", URL: "https://hooks.example.org/receive", Format: "json", Events: []string{"card.created"}}
	manager := th.Server.App().Webhooks()
	for i := 0; i < model.MaxBoardWebhooks-1; i++ {
		require.NoError(t, manager.Save(board.ID, "", input))
	}

	store := &concurrentWebhookStore{Store: th.Server.Store().(webhook.Store)}
	store.ready.Add(2)
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		c := webhook.NewClient(th.Server.Config(), th.Server.Logger())
		c.Start(store)
		defer c.Shutdown()
		go func() { results <- c.Save(board.ID, "", input) }()
	}
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	require.NoError(t, first)
	require.True(t, model.IsErrBadRequest(second), "expected one quota error, got %v", second)
	hooks, err := manager.List(board.ID)
	require.NoError(t, err)
	require.Len(t, hooks, model.MaxBoardWebhooks)
	require.NoError(t, manager.Delete(board.ID, hooks[0].ID))
	require.NoError(t, manager.Save(board.ID, "", input))
}
