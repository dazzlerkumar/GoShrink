package postgres

import (
	"context"
	"database/sql"

	"github.com/dazzlerkumar/goshrink/internal/store"

	"github.com/jmoiron/sqlx"
)

type URLStore struct {
	db *sqlx.DB
}

func NewURLStore(db *sqlx.DB) *URLStore {
	return &URLStore{db: db}
}

func (s *URLStore) Save(ctx context.Context, r store.URLRecord) error {
	const query = `
        INSERT INTO url_mappings (id, short_code, long_url, expires_at)
        VALUES ($1, $2, $3, $4)`
	_, err := s.db.ExecContext(ctx, query, r.ID, r.ShortCode, r.LongURL, r.ExpiresAt)
	return err
}

func (s *URLStore) FindByShortCode(ctx context.Context, code string) (*store.URLRecord, error) {
	const query = `
        SELECT id, short_code, long_url, expires_at
        FROM url_mappings
        WHERE short_code = $1
        LIMIT 1`

	var r store.URLRecord
	err := s.db.GetContext(ctx, &r, query, code)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &r, err
}

func (s *URLStore) IncrementClickCount(ctx context.Context, code string) error {
	const query = `UPDATE url_mappings SET click_count = click_count + 1 WHERE short_code = $1`
	_, err := s.db.ExecContext(ctx, query, code)
	return err
}
