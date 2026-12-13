package webhook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mattermost/focalboard/server/model"
	"github.com/mattermost/focalboard/server/services/config"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/stretchr/testify/require"
)

type testStore struct {
	Store
	hooks       []model.BoardWebhook
	cardDeleted bool
}

func (s testStore) BoardWebhooks(id string) ([]model.BoardWebhook, error) {
	if id == "board" {
		return s.hooks, nil
	}
	return nil, nil
}

func (s testStore) GetBoard(id string) (*model.Board, error) {
	return &model.Board{ID: id, Title: "Release"}, nil
}

func (s testStore) GetBlock(id string) (*model.Block, error) {
	if s.cardDeleted {
		return nil, model.NewErrNotFound("card")
	}
	return &model.Block{ID: id, BoardID: "board", Title: "Ship", Type: model.TypeCard}, nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestQueuedBoardWebhooks(t *testing.T) {
	hook := func(id string) model.BoardWebhook {
		return model.BoardWebhook{
			ID: id, Revision: 1, Enabled: true, Format: "json",
			URL: "https://hooks.example.org/" + id, Events: []string{"comment.created"},
		}
	}
	for _, tc := range []struct {
		name           string
		beforeDelivery func(*testStore)
		afterFirst     func(*testStore)
		retry          bool
	}{
		{name: "added after enqueue", beforeDelivery: func(s *testStore) { s.hooks = append(s.hooks, hook("later")) }},
		{name: "card deleted after comment", beforeDelivery: func(s *testStore) { s.cardDeleted = true }},
		{name: "deleted while earlier destination was sending", afterFirst: func(s *testStore) { s.hooks = s.hooks[:1] }},
		{name: "paused while earlier destination was sending", afterFirst: func(s *testStore) { s.hooks[1].Enabled = false }},
		{name: "reconfigured while earlier destination was sending", afterFirst: func(s *testStore) { s.hooks[1].Revision++ }},
		{name: "reconfigured before retry", retry: true, afterFirst: func(s *testStore) { s.hooks[0].Revision++ }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &testStore{hooks: []model.BoardWebhook{hook("one")}}
			if tc.afterFirst != nil && !tc.retry {
				store.hooks = append(store.hooks, hook("two"))
			}
			var paths []string
			transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				paths = append(paths, r.URL.Path)
				var body event
				require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
				require.Equal(t, "Ship", body.CardTitle)
				require.Equal(t, "Ready", body.Comment)
				if tc.afterFirst != nil {
					tc.afterFirst(store)
				}
				status := http.StatusOK
				if tc.retry {
					status = http.StatusServiceUnavailable
				}
				return &http.Response{StatusCode: status, Body: http.NoBody}, nil
			})
			c := NewClient(&config.Configuration{AuthMode: "native", BoardWebhookHosts: "hooks.example.org"}, nil)
			c.store = store
			c.dispatcher = &dispatcher{ctx: context.Background(), queue: make(chan event, 1), http: &http.Client{Transport: transport}}
			c.NotifyBoard(&model.Block{ID: "comment", ParentID: "card", BoardID: "board", Type: model.TypeComment, Title: "Ready"}, "created", "user")
			require.Len(t, c.dispatcher.queue, 1)
			if tc.beforeDelivery != nil {
				tc.beforeDelivery(store)
			}
			require.NoError(t, c.deliver(<-c.dispatcher.queue))
			require.Equal(t, []string{"/one"}, paths)
		})
	}
}

func TestDelivery(t *testing.T) {
	type received struct {
		path, id, timestamp, signature, body string
	}
	got := make(chan received, 10)
	var requests atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		got <- received{r.URL.Path, r.Header.Get("X-Focalboard-Event-ID"), r.Header.Get("X-Focalboard-Timestamp"), r.Header.Get("X-Focalboard-Signature"), string(data)}
		if requests.Add(1) == 1 {
			w.WriteHeader(503)
		}
	}))
	defer server.Close()
	u, err := url.Parse(server.URL)
	require.NoError(t, err)
	logger, _ := mlog.NewLogger()
	defer logger.Shutdown()
	c := NewClient(&config.Configuration{AuthMode: "native", BoardWebhookHosts: u.Host}, logger)
	const key = "example-signing-key"
	c.Start(testStore{hooks: []model.BoardWebhook{
		{ID: "json", URL: server.URL + "/json", Format: "json", Events: []string{"card.created", "card.deleted", "card.updated"}, Enabled: true, Secret: key},
		{ID: "chat", URL: server.URL + "/chat", Format: "chat", Events: []string{"comment.created"}, Enabled: true},
		{ID: "off", URL: server.URL + "/off", Format: "chat", Events: []string{"card.created"}},
	}})
	defer c.Shutdown()
	c.dispatcher.http.Transport = server.Client().Transport
	next := func() received {
		t.Helper()
		select {
		case msg := <-got:
			return msg
		case <-time.After(3 * time.Second):
			t.Fatal("missing delivery")
			return received{}
		}
	}
	block := &model.Block{ID: "card", Title: "Ship", BoardID: "board", Type: model.TypeCard}
	c.NotifyBoard(block, "created", "user")
	first, retry := next(), next()
	require.Equal(t, first.id, retry.id)
	require.NotEmpty(t, first.id)
	require.Equal(t, first.body, retry.body)
	require.Equal(t, "/json", first.path)
	require.Contains(t, first.body, `"actorId":"user"`)
	require.Contains(t, first.body, `"event":"card.created"`)
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(first.timestamp + "." + first.body))
	require.Equal(t, "sha256="+hex.EncodeToString(mac.Sum(nil)), first.signature)
	for _, action := range []string{"updated", "deleted"} {
		c.NotifyBoard(block, action, "user")
		require.Contains(t, next().body, `"event":"card.`+action+`"`)
	}
	c.NotifyBoard(&model.Block{ID: "comment", ParentID: "card", BoardID: "board", Type: model.TypeComment, Title: "Ready @all"}, "created", "user")
	chat := next()
	require.Equal(t, "/chat", chat.path)
	require.JSONEq(t, `{"text":"[Release] New comment: Ship\nReady @\u200ball"}`, chat.body)
	require.NoError(t, c.Test(context.Background(), &model.Board{ID: "board", Title: "Release"}, "chat"))
	require.JSONEq(t, `{"text":"[Release] Webhook test"}`, next().body)
	other := event{BoardID: "other", Event: "card.created"}
	require.NoError(t, c.snapshot(&other))
	require.Empty(t, other.targets)
	require.Empty(t, got)
}

func TestBoardDestinations(t *testing.T) {
	c := NewClient(&config.Configuration{BoardWebhookHosts: "hooks.example.org, other.example.org:8443"}, nil)
	require.True(t, c.allowed("https://hooks.example.org/receive?channel=one"))
	require.True(t, c.allowed("https://other.example.org:8443/"))
	for _, endpoint := range []string{"https://user@hooks.example.org/", "http://hooks.example.org/", "https://other.example.org/", "https://hooks.example.org.invalid/"} {
		require.False(t, c.allowed(endpoint))
	}
	for _, addr := range []string{"127.0.0.1:443", "192.168.1.1:443", "169.254.1.1:443", "[::1]:443", "[::ffff:10.0.0.1]:443", "[fd01::1]:443"} {
		require.Error(t, checkAddress("tcp", addr, nil))
	}
	require.NoError(t, checkAddress("tcp", "203.0.113.10:443", nil))
}
