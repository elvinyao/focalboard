package sqlstore

import (
	"database/sql"
	"errors"
	"strings"

	sq "github.com/Masterminds/squirrel"

	"github.com/mattermost/focalboard/server/model"
)

func (s *SQLStore) BoardWebhooks(boardID string) ([]model.BoardWebhook, error) {
	rows, err := s.getQueryBuilder(s.db).
		Select("id", "name", "endpoint", "payload_format", "events", "signing_secret", "enabled", "revision").
		From(s.tablePrefix+"board_webhooks").Where(sq.Eq{"board_id": boardID}).OrderBy("name", "id").Query()
	if err != nil {
		return nil, err
	}
	defer s.CloseRows(rows)
	var hooks []model.BoardWebhook
	for rows.Next() {
		var hook model.BoardWebhook
		var events string
		if err := rows.Scan(&hook.ID, &hook.Name, &hook.URL, &hook.Format, &events, &hook.Secret, &hook.Enabled, &hook.Revision); err != nil {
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
	table := s.tablePrefix + "board_webhooks"
	if !create {
		if hook.URL == "" {
			delete(values, "endpoint")
		}
		if hook.Secret == "" {
			delete(values, "signing_secret")
		}
		values["revision"] = sq.Expr("revision + 1")
		q := s.getQueryBuilder(s.db)
		key := sq.Eq{"board_id": boardID, "id": hook.ID}
		result, err := q.Update(table).SetMap(values).Where(key).Where(sq.Eq{"revision": hook.Revision}).Exec()
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil || n != 0 {
			return err
		}
		var revision int64
		err = q.Select("revision").From(table).Where(key).QueryRow().Scan(&revision)
		if errors.Is(err, sql.ErrNoRows) {
			return model.NewErrNotFound("webhook")
		}
		if err != nil {
			return err
		}
		return model.ErrBoardWebhookConflict
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := s.getQueryBuilder(tx)
	// Serialize creates before counting, even when the board has no hooks yet.
	boards := s.tablePrefix + "boards"
	if s.dbType == model.SqliteDBType {
		// SQLite has no FOR UPDATE. Acquire its writer lock before the first read.
		result, err := q.Update(boards).Set("id", sq.Expr("id")).Where(sq.Eq{"id": boardID}).Exec()
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return model.NewErrNotFound("board")
		}
	} else {
		var id string
		err = q.Select("id").From(boards).Where(sq.Eq{"id": boardID}).Suffix("FOR UPDATE").QueryRow().Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return model.NewErrNotFound("board")
		}
		if err != nil {
			return err
		}
	}
	var count int
	if err := q.Select("COUNT(*)").From(table).Where(sq.Eq{"board_id": boardID}).QueryRow().Scan(&count); err != nil {
		return err
	}
	if count >= model.MaxBoardWebhooks {
		return model.NewErrBadRequest("maximum 10 webhooks per board")
	}
	values["board_id"], values["id"] = boardID, hook.ID
	if _, err := q.Insert(table).SetMap(values).Exec(); err != nil {
		return err
	}
	return tx.Commit()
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
