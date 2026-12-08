package projects

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"ccviewer/internal/redact"
	"ccviewer/internal/transcript"
)

// The errors of tags a page shows as they are (spec 04 section 2).
var (
	ErrTooManyTags = errors.New("at most 30 tags")
	ErrTagNotFound = errors.New("tag not found")
	ErrTagEmpty    = errors.New("tag name is empty")
)

const (
	maxTags     = 30
	maxTagRunes = 40
	// maxShownTagRunes is where an error cuts the tag it names.
	maxShownTagRunes = 80
)

// SessionTags are the tags of one session.
type SessionTags struct {
	Tags []string `json:"tags"`
}

// TagCount is a tag with the number of sessions that have it.
type TagCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// TagName is the name a tag has after a rename.
type TagName struct {
	Name string `json:"name"`
}

// normalizeTag lowercases a tag and joins its words with dashes. The result is
// NFC, so a tag with accents typed in two ways is one (G11).
func normalizeTag(tag string) string {
	tag = strings.Join(strings.Fields(strings.ToLower(norm.NFC.String(tag))), "-")
	// Lowercasing can leave characters that compose.
	return norm.NFC.String(tag)
}

// checkTagLength names the tag it refuses, which the user typed, cut short: the
// error is not redacted.
func checkTagLength(tag string) error {
	if utf8.RuneCountInString(tag) <= maxTagRunes {
		return nil
	}
	shown := 0
	for i := range tag {
		if shown == maxShownTagRunes {
			tag = tag[:i] + "…"
			break
		}
		shown++
	}
	return redact.Safe(fmt.Sprintf(`tag "%s" longer than %d chars`, tag, maxTagRunes))
}

// NormalizeTags returns the tags of a session as they are stored: normalized,
// without empty ones and repeats, sorted (spec 04 section 2.1). The result is
// never nil.
func NormalizeTags(tags []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, tag := range tags {
		if tag = normalizeTag(tag); tag != "" && !seen[tag] {
			seen[tag] = true
			out = append(out, tag)
		}
	}
	for _, tag := range out {
		if err := checkTagLength(tag); err != nil {
			return nil, err
		}
	}
	if len(out) > maxTags {
		return nil, ErrTooManyTags
	}
	slices.Sort(out)
	return out, nil
}

// SetSessionTags replaces the tags of the session with the id, which does not
// have to exist.
func (s *Service) SetSessionTags(ctx context.Context, id string, tags []string) (SessionTags, error) {
	var result SessionTags
	if !transcript.ValidID(id) {
		return result, ErrBadID
	}
	clean, err := NormalizeTags(tags)
	if err != nil {
		return result, err
	}
	err = s.inTx(ctx, func(tx *sql.Tx) error { return replaceTags(ctx, tx, id, clean) })
	if err != nil {
		return result, err
	}
	result.Tags = clean
	return result, nil
}

// MergeTags adds tags to those of the session with the id, as part of a
// transaction (spec 04 section 2.5).
func MergeTags(ctx context.Context, tx *sql.Tx, id string, tags []string) error {
	if !transcript.ValidID(id) {
		return ErrBadID
	}
	all := slices.Clone(tags)
	err := each(ctx, tx, func(rows *sql.Rows) error {
		var tag string
		err := rows.Scan(&tag)
		all = append(all, tag)
		return err
	}, "SELECT tag FROM session_tags WHERE session_id = ?", id)
	if err != nil {
		return err
	}
	clean, err := NormalizeTags(all)
	if err != nil {
		return err
	}
	return replaceTags(ctx, tx, id, clean)
}

func replaceTags(ctx context.Context, tx *sql.Tx, id string, tags []string) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM session_tags WHERE session_id = ?", id); err != nil {
		return err
	}
	for _, tag := range tags {
		if _, err := tx.ExecContext(ctx, "INSERT INTO session_tags (session_id, tag) VALUES (?, ?)", id, tag); err != nil {
			return err
		}
	}
	return nil
}

// Tags returns the tags of the listed sessions, the most used first, counted
// as the projects are. A tag recorded only for sessions that are not listed, as
// trashed ones are not, is left out; what is recorded stays.
func (s *Service) Tags(ctx context.Context) ([]TagCount, error) {
	refs, err := s.sessions(ctx)
	if err != nil {
		return nil, err
	}
	bySession := map[string][]string{}
	err = each(ctx, s.db, func(rows *sql.Rows) error {
		var id, tag string
		err := rows.Scan(&id, &tag)
		bySession[id] = append(bySession[id], tag)
		return err
	}, "SELECT session_id, tag FROM session_tags")
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, ref := range refs {
		for _, tag := range bySession[ref.ID] {
			counts[tag]++
		}
	}
	list := make([]TagCount, 0, len(counts))
	for name, count := range counts {
		list = append(list, TagCount{Name: name, Count: count})
	}
	slices.SortFunc(list, func(a, b TagCount) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Name, b.Name))
	})
	return list, nil
}

// RenameTag renames a tag on every session that has it. When the new name is a
// tag already, the two become one.
func (s *Service) RenameTag(ctx context.Context, name, newName string) (TagName, error) {
	var none TagName
	name, newName = normalizeTag(name), normalizeTag(newName)
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var used bool
		// No session has the empty tag.
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM session_tags WHERE tag = ?)", name).Scan(&used); err != nil {
			return err
		}
		if !used {
			return ErrTagNotFound
		}
		if newName == "" {
			return ErrTagEmpty
		}
		if err := checkTagLength(newName); err != nil {
			return err
		}
		if newName == name {
			return nil
		}
		return moveTag(ctx, tx, name, newName)
	})
	if err != nil {
		return none, err
	}
	return TagName{Name: newName}, nil
}

// moveTag gives the sessions that have the tag from the tag to instead. A
// session that has both keeps one. The two must differ.
func moveTag(ctx context.Context, tx *sql.Tx, from, to string) error {
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO session_tags (session_id, tag)
		SELECT session_id, ? FROM session_tags WHERE tag = ?`, to, from); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "DELETE FROM session_tags WHERE tag = ?", from)
	return err
}

// NormalizeStoredTags rewrites the recorded tags that NormalizeTags would write
// otherwise, as an earlier build kept decomposed (NFD) text. Left alone, one tag
// would be listed twice and the older one could not be renamed. It changes
// nothing when there are none, so it runs at every start.
func (s *Service) NormalizeStoredTags(ctx context.Context) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		stale := map[string]string{} // as recorded → as it is written now
		err := each(ctx, tx, func(rows *sql.Rows) error {
			var tag string
			err := rows.Scan(&tag)
			if clean := normalizeTag(tag); clean != tag && clean != "" {
				stale[tag] = clean
			}
			return err
		}, "SELECT DISTINCT tag FROM session_tags")
		if err != nil {
			return err
		}
		for from, to := range stale {
			if err := moveTag(ctx, tx, from, to); err != nil {
				return err
			}
		}
		return nil
	})
}
