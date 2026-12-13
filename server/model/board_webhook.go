package model

type BoardWebhook struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Format  string   `json:"format"`
	Events  []string `json:"events"`
	Enabled bool     `json:"enabled"`
	URL     string   `json:"-"`
	Secret  string   `json:"-"`
}
