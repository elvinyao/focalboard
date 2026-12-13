package sqlstore

import (
	"strings"

	sq "github.com/Masterminds/squirrel"

	"github.com/mattermost/focalboard/server/model"
)

func (s *SQLStore) BoardWebhooks(boardID string) ([]model.BoardWebhook, error) {
	rows, err := s.getQueryBuilder(s.db).
		Select("id", "name", "endpoint", "payload_format", "events", "signing_secret", "enabled").
		From(s.tablePrefix+"board_webhooks").Where(sq.Eq{"board_id": boardID}).OrderBy("name", "id").Query()
	if err != nil {
		return nil, err
	}
	defer s.CloseRows(rows)
	var hooks []model.BoardWebhook
	for rows.Next() {
		var hook model.BoardWebhook
		var events string
		if err := rows.Scan(&hook.ID, &hook.Name, &hook.URL, &hook.Format, &events, &hook.Secret, &hook.Enabled); err != nil {
			return nil, err
		}
		hook.Events = strings.Split(events, ",")
		hooks = append(hooks, hook)
	}
	return hooks, rows.Err()
}

func (s *SQLStore) SaveBoardWebhook(boardID string, hook model.BoardWebhook, create bool) error {
	values := map[string]any{
		"name": hook.Name, "endpoint": hook.URL, "payload_format": hook.Format,
		"events": strings.Join(hook.Events, ","), "signing_secret": hook.Secret, "enabled": hook.Enabled,
	}
	q := s.getQueryBuilder(s.db)
	table := s.tablePrefix + "board_webhooks"
	if create {
		values["board_id"], values["id"] = boardID, hook.ID
		_, err := q.Insert(table).SetMap(values).Exec()
		return err
	}
	_, err := q.Update(table).SetMap(values).Where(sq.Eq{"board_id": boardID, "id": hook.ID}).Exec()
	return err
}

func (s *SQLStore) DeleteBoardWebhook(boardID, id string) error {
	result, err := s.getQueryBuilder(s.db).Delete(s.tablePrefix + "board_webhooks").
		Where(sq.Eq{"board_id": boardID, "id": id}).Exec()
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return model.NewErrNotFound("webhook")
	}
	return err
}
