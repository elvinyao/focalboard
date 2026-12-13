package webhook

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"

	"github.com/mattermost/focalboard/server/model"
	"github.com/mattermost/focalboard/server/services/config"

	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

// NotifyUpdate calls webhooks.
func (wh *Client) NotifyUpdate(block *model.Block) {
	if len(wh.config.WebhookUpdate) < 1 {
		return
	}

	json, err := json.Marshal(block)
	if err != nil {
		wh.logger.Error("NotifyUpdate: json.Marshal", mlog.Err(err))
		return
	}
	for _, url := range wh.config.WebhookUpdate {
		resp, err := http.Post(url, "application/json", bytes.NewBuffer(json)) //nolint:gosec
		if err != nil {
			wh.logger.Warn("Global webhook delivery failed")
			continue
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
	}
}

// Client is a webhook client.
type Client struct {
	config     *config.Configuration
	logger     mlog.LoggerIFace
	store      Store
	dispatcher *dispatcher
}

// NewClient creates a new Client.
func NewClient(config *config.Configuration, logger mlog.LoggerIFace) *Client {
	return &Client{
		config: config,
		logger: logger,
	}
}
