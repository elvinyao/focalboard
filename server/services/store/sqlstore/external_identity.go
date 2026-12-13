package sqlstore

import (
	"database/sql"
	"errors"

	sq "github.com/Masterminds/squirrel"

	"github.com/mattermost/focalboard/server/model"
)

func (s *SQLStore) ExternalUserID(provider, hash string) (string, error) {
	var id string
	err := s.getQueryBuilder(s.db).Select("user_id").
		From(s.tablePrefix + "external_identities").
		Where(sq.Eq{"provider": provider, "identity_hash": hash}).
		QueryRow().Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

func (s *SQLStore) ExternalLinkCandidate(email string) (*model.User, error) {
	users, err := s.getUsersByCondition(s.db, sq.Expr("LOWER(email) = LOWER(?)", email), 2)
	if err != nil {
		return nil, err
	}
	if len(users) != 1 {
		return nil, errors.New("ambiguous account")
	}
	return users[0], nil
}

func (s *SQLStore) LinkExternalIdentity(provider, hash, userID string) error {
	_, err := s.getQueryBuilder(s.db).Insert(s.tablePrefix+"external_identities").
		Columns("provider", "identity_hash", "user_id").
		Values(provider, hash, userID).Exec()
	return err
}
