package model

import "errors"

const MaxBoardWebhooks = 10

var ErrBoardWebhookConflict = errors.New("webhook changed; reload before editing")

type BoardWebhook struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Format   string   `json:"format"`
	Events   []string `json:"events"`
	Enabled  bool     `json:"enabled"`
	Revision int64    `json:"revision"`
	URL      string   `json:"-"`
	Secret   string   `json:"-"`
}
