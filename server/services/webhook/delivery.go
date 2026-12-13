package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/mattermost/focalboard/server/model"
	"github.com/mattermost/focalboard/server/utils"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

type dispatcher struct {
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	queue  chan event
	http   *http.Client
}

// Check the actual dial address after DNS resolution, including on retries.
func checkAddress(_ string, address string, _ syscall.RawConn) error {
	target, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	ip := target.Addr().Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" ||
		netip.MustParsePrefix("100.64.0.0/10").Contains(ip) ||
		netip.MustParsePrefix("0.0.0.0/8").Contains(ip) ||
		netip.MustParsePrefix("224.0.0.0/3").Contains(ip) ||
		(ip.Is6() && !netip.MustParsePrefix("2000::/3").Contains(ip)) {
		return errors.New("not a public address")
	}
	return nil
}

func (c *Client) Start(store Store) {
	c.store = store
	ctx, cancel := context.WithCancel(context.Background())
	dialer := &net.Dialer{Control: checkAddress}
	c.dispatcher = &dispatcher{
		ctx: ctx, cancel: cancel, queue: make(chan event, 256),
		http: &http.Client{
			Timeout:       5 * time.Second,
			Transport:     &http.Transport{DialContext: dialer.DialContext, DisableKeepAlives: true, MaxResponseHeaderBytes: 16 << 10},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
	for i := 0; i < 4; i++ {
		c.dispatcher.wg.Add(1)
		go c.run()
	}
}

func (c *Client) Shutdown() {
	if c != nil && c.dispatcher != nil {
		c.dispatcher.cancel()
		c.dispatcher.wg.Wait()
	}
}

type event struct {
	targets    []target
	ID         string `json:"id"`
	Event      string `json:"event"`
	Timestamp  int64  `json:"timestamp"`
	BoardID    string `json:"boardId"`
	BoardTitle string `json:"boardTitle"`
	ActorID    string `json:"actorId,omitempty"`
	CardID     string `json:"cardId,omitempty"`
	CardTitle  string `json:"cardTitle,omitempty"`
	CommentID  string `json:"commentId,omitempty"`
	Comment    string `json:"comment,omitempty"`
}

type target struct {
	id       string
	revision int64
}

func (c *Client) NotifyBoard(block *model.Block, action, actor string) {
	if !c.Enabled() || actor == model.SystemUserID {
		return
	}
	e := event{BoardID: block.BoardID, ActorID: actor, Timestamp: utils.GetMillis()}
	switch {
	case block.Type == model.TypeCard:
		e.Event, e.CardID, e.CardTitle = "card."+action, block.ID, block.Title
	case block.Type == model.TypeComment && action == "created":
		e.Event, e.CardID, e.CommentID, e.Comment = "comment.created", block.ParentID, block.ID, block.Title
	default:
		return
	}
	e.ID = utils.NewID(utils.IDTypeNone)
	if err := c.snapshot(&e); err != nil {
		c.logger.Warn("Cannot load board webhook data", mlog.String("eventID", e.ID))
		return
	}
	if len(e.targets) == 0 {
		return
	}
	select {
	case c.dispatcher.queue <- e:
	default:
		c.logger.Warn("Board webhook queue full", mlog.String("eventID", e.ID))
	}
}

// Freeze the audience and payload before returning to the caller. Do not queue URLs or secrets.
func (c *Client) snapshot(e *event) error {
	hooks, err := c.store.BoardWebhooks(e.BoardID)
	if err != nil {
		return err
	}
	for _, hook := range hooks {
		if hook.Enabled && slices.Contains(hook.Events, e.Event) {
			e.targets = append(e.targets, target{id: hook.ID, revision: hook.Revision})
		}
	}
	if len(e.targets) == 0 {
		return nil
	}
	board, err := c.store.GetBoard(e.BoardID)
	if err != nil {
		return err
	}
	e.BoardTitle = board.Title
	if e.CommentID != "" {
		card, err := c.store.GetBlock(e.CardID)
		if err != nil || card == nil || card.BoardID != e.BoardID || card.Type != model.TypeCard {
			return errors.New("missing comment parent")
		}
		e.CardTitle = card.Title
	}
	return nil
}

func (c *Client) run() {
	d := c.dispatcher
	defer d.wg.Done()
	for d.ctx.Err() == nil {
		select {
		case <-d.ctx.Done():
			return
		case e := <-d.queue:
			if err := c.deliver(e); err != nil && d.ctx.Err() == nil {
				c.logger.Warn("Board webhook delivery failed", mlog.String("eventID", e.ID), mlog.Err(err))
			}
		}
	}
}

func (c *Client) deliver(e event) error {
	ctx := c.dispatcher.ctx
	var failures error
	for _, dest := range e.targets {
		if err := c.deliverTo(ctx, e, dest); err != nil {
			failures = errors.Join(failures, fmt.Errorf("webhook %s failed", dest.id))
		}
	}
	return failures
}

func (c *Client) deliverTo(ctx context.Context, e event, dest target) error {
	for _, delay := range []time.Duration{0, time.Second, 4 * time.Second} {
		if delay != 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay):
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		current, err := c.store.BoardWebhooks(e.BoardID)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(current, func(h model.BoardWebhook) bool {
			return h.ID == dest.id && h.Revision == dest.revision && h.Enabled && slices.Contains(h.Events, e.Event)
		})
		if i < 0 {
			return nil
		}
		ok, retry := c.send(ctx, current[i], e)
		if ok {
			return nil
		}
		if !retry {
			break
		}
	}
	return errors.New("delivery unsuccessful")
}

func (c *Client) Test(ctx context.Context, board *model.Board, id string) error {
	hooks, err := c.store.BoardWebhooks(board.ID)
	if err != nil {
		return err
	}
	for _, hook := range hooks {
		if hook.ID == id {
			e := event{ID: utils.NewID(utils.IDTypeNone), Event: "test", Timestamp: utils.GetMillis(), BoardID: board.ID, BoardTitle: board.Title}
			if ok, _ := c.send(ctx, hook, e); !ok {
				return model.NewErrBadRequest("test delivery failed")
			}
			return nil
		}
	}
	return model.NewErrNotFound("webhook")
}

func (e event) payload(format string) ([]byte, error) {
	if format == "json" {
		return json.Marshal(e)
	}
	label := map[string]string{
		"card.created": "Card created", "card.updated": "Card updated", "card.deleted": "Card deleted",
		"comment.created": "New comment", "test": "Webhook test",
	}[e.Event]
	text := fmt.Sprintf("[%s] %s", e.BoardTitle, label)
	if e.CardID != "" {
		text += ": " + e.CardTitle
	}
	if e.CommentID != "" {
		text += "\n" + e.Comment
	}
	// Do not let board content issue channel mentions.
	text = strings.NewReplacer("@", "@\u200b", "<", "&lt;", ">", "&gt;", "&", "&amp;").Replace(text)
	if runes := []rune(text); len(runes) > 3500 {
		text = string(runes[:3499]) + "…"
	}
	return json.Marshal(map[string]string{"text": text})
}

func (c *Client) send(ctx context.Context, hook model.BoardWebhook, e event) (ok, retry bool) {
	if !c.allowed(hook.URL) {
		return false, false
	}
	body, err := e.payload(hook.Format)
	if err != nil || len(body) > 256<<10 {
		return false, false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, hook.URL, bytes.NewReader(body))
	if err != nil {
		return false, false
	}
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Focalboard-Event-ID", e.ID)
	req.Header.Set("X-Focalboard-Timestamp", ts)
	if hook.Secret != "" {
		mac := hmac.New(sha256.New, []byte(hook.Secret))
		mac.Write([]byte(ts + "."))
		mac.Write(body)
		req.Header.Set("X-Focalboard-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}
	resp, err := c.dispatcher.http.Do(req)
	if err != nil {
		return false, true
	}
	resp.Body.Close()
	code := resp.StatusCode
	return code >= 200 && code < 300, code == 408 || code == 429 || code >= 500
}
