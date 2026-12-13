package webhook

import (
	"net/url"
	"slices"
	"strings"

	"github.com/mattermost/focalboard/server/model"
	"github.com/mattermost/focalboard/server/utils"
)

type Store interface {
	GetBoard(id string) (*model.Board, error)
	GetBlock(id string) (*model.Block, error)
	BoardWebhooks(boardID string) ([]model.BoardWebhook, error)
	SaveBoardWebhook(boardID string, hook model.BoardWebhook, create bool) error
	DeleteBoardWebhook(boardID, id string) error
}

type Input struct {
	Revision int64    `json:"revision"`
	Name     string   `json:"name"`
	URL      string   `json:"url"`
	Format   string   `json:"format"`
	Events   []string `json:"events"`
	Enabled  bool     `json:"enabled"`
	Secret   *string  `json:"secret"`
}

type Summary struct {
	model.BoardWebhook
	Host   string `json:"host"`
	Signed bool   `json:"signed"`
}

func (c *Client) Enabled() bool {
	return c != nil && c.store != nil && c.config.AuthMode == "native" && strings.TrimSpace(c.config.BoardWebhookHosts) != ""
}

func (c *Client) allowed(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || len(endpoint) > 4096 || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return false
	}
	for _, host := range strings.Split(c.config.BoardWebhookHosts, ",") {
		if strings.EqualFold(u.Host, strings.TrimSpace(host)) {
			return true
		}
	}
	return false
}

func (c *Client) List(boardID string) ([]Summary, error) {
	hooks, err := c.store.BoardWebhooks(boardID)
	if err != nil {
		return nil, err
	}
	result := make([]Summary, 0, len(hooks))
	for _, hook := range hooks {
		u, err := url.Parse(hook.URL)
		if err != nil {
			return nil, model.NewErrBadRequest("invalid stored webhook")
		}
		result = append(result, Summary{BoardWebhook: hook, Host: u.Host, Signed: hook.Secret != ""})
	}
	return result, nil
}

func (c *Client) Save(boardID, id string, input Input) error {
	hooks, err := c.store.BoardWebhooks(boardID)
	if err != nil {
		return err
	}
	hook := model.BoardWebhook{Name: strings.TrimSpace(input.Name), Format: input.Format, Enabled: input.Enabled, Events: input.Events, URL: strings.TrimSpace(input.URL)}
	destination := hook.URL
	if id == "" {
		if len(hooks) >= model.MaxBoardWebhooks {
			return model.NewErrBadRequest("maximum 10 webhooks per board")
		}
		hook.ID = utils.NewID(utils.IDTypeNone)
	} else {
		i := slices.IndexFunc(hooks, func(h model.BoardWebhook) bool { return h.ID == id })
		if i < 0 {
			return model.NewErrNotFound("webhook")
		}
		hook.ID, hook.Revision = id, input.Revision
		if hook.Revision != hooks[i].Revision {
			return model.ErrBoardWebhookConflict
		}
		if hook.URL == "" {
			destination = hooks[i].URL
		}
	}
	if input.Secret != nil {
		hook.Secret = *input.Secret
	}
	if hook.Name == "" || len(hook.Name) > 100 || !c.allowed(destination) ||
		(hook.Format != "json" && hook.Format != "chat") || len(hook.Events) == 0 ||
		(hook.Secret != "" && (len(hook.Secret) < 16 || len(hook.Secret) > 256)) {
		return model.NewErrBadRequest("invalid webhook configuration or destination not allowed")
	}
	for i, event := range hook.Events {
		if !slices.Contains([]string{"card.created", "card.updated", "card.deleted", "comment.created"}, event) ||
			slices.Contains(hook.Events[:i], event) {
			return model.NewErrBadRequest("invalid webhook events")
		}
	}
	return c.store.SaveBoardWebhook(boardID, hook, id == "")
}

func (c *Client) Delete(boardID, id string) error {
	return c.store.DeleteBoardWebhook(boardID, id)
}
