package model

const MaxBoardWebhooks = 10

type BoardWebhook struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Format   string   `json:"format"`
	Events   []string `json:"events"`
	Enabled  bool     `json:"enabled"`
	Revision int64    `json:"-"`
	URL      string   `json:"-"`
	Secret   string   `json:"-"`
}
