package store

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
)

const (
	// originKeyName names the row of app_settings holding the origin key.
	originKeyName = "artifact_origin_key"
	originKeySize = 32
)

// OriginKey returns the secret from which the hosts of artifacts are made
// (docs/plan/04-security.md R12): 32 random bytes, made on the first call for a
// database and the same ever after. No error carries it, and nothing may log it
// or give it to a page.
func (s *Store) OriginKey(ctx context.Context) ([]byte, error) {
	fresh := make([]byte, originKeySize)
	if _, err := rand.Read(fresh); err != nil {
		return nil, fmt.Errorf("origin key: %w", err)
	}
	// Kept only if there is none yet.
	if _, err := s.db.ExecContext(ctx,
		"INSERT INTO app_settings (name, value) VALUES (?, ?) ON CONFLICT (name) DO NOTHING",
		originKeyName, fresh); err != nil {
		return nil, fmt.Errorf("origin key: %w", err)
	}
	var key []byte
	if err := s.db.QueryRowContext(ctx, "SELECT value FROM app_settings WHERE name = ?", originKeyName).Scan(&key); err != nil {
		return nil, fmt.Errorf("origin key: %w", err)
	}
	// Not made anew: that would move every artifact to another origin, and
	// what they stored in the webview with it, without a word.
	if len(key) != originKeySize {
		return nil, errors.New("origin key: the stored value is damaged")
	}
	return key, nil
}
