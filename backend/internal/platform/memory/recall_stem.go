package memory

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// The index stems words with porter, and the stop word filter in RecallQuery looks at the word as typed. So "one" passes the
// filter, is stemmed to "on", and matches every fact that says "on screen" or "on change": a generic chat question recalled
// unrelated facts and counted them as used (live case on vertex, 2026-12-06). recall_stop_fts holds the stop words in an index
// with the same tokenizer as memories_fts, so asking it whether a term matches asks whether the term stems to a stop word,
// with SQLite's own stemmer: no word list to maintain and no stemmer in Go.
const createRecallStopSQL = `CREATE VIRTUAL TABLE IF NOT EXISTS recall_stop_fts USING fts5(word, tokenize='porter unicode61')`

// seedRecallStopWords refills recall_stop_fts with every word the recall query treats as a stop word, at each start so a
// change to the lists applies without a migration.
func seedRecallStopWords(database *sql.DB) error {
	if _, err := database.Exec(createRecallStopSQL); err != nil {
		return fmt.Errorf("memory recall stop words: %w", err)
	}
	tx, err := database.Begin()
	if err != nil {
		return fmt.Errorf("memory recall stop words: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM recall_stop_fts`); err != nil {
		return fmt.Errorf("memory recall stop words: %w", err)
	}
	for _, set := range []map[string]bool{ftsStopWords, chatStopWords} {
		for w := range set {
			if _, err := tx.Exec(`INSERT INTO recall_stop_fts(word) VALUES (?)`, w); err != nil {
				return fmt.Errorf("memory recall stop words: %w", err)
			}
		}
	}
	return tx.Commit()
}

// RecallQueryFor is RecallQuery without the terms that the index would stem into a stop word. It returns "" when nothing
// meaningful is left, and the caller then recalls nothing.
func (s *Store) RecallQueryFor(ctx context.Context, message string) (string, error) {
	kept, err := s.WithoutStemStopWords(ctx, strings.Fields(RecallQuery(message)))
	if err != nil {
		return "", err
	}
	return strings.Join(kept, " "), nil
}

// WithoutStemStopWords returns the terms (plain letters and digits) that the index does not stem into a stop word. A
// memory_search query goes through it too (see MemoryToolProvider.Search). Recall alone also drops short numbers and compares overlap (recall.go, recall_overlap.go).
func (s *Store) WithoutStemStopWords(ctx context.Context, terms []string) ([]string, error) {
	kept := make([]string, 0, len(terms))
	for _, t := range terms {
		var hit int
		err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM recall_stop_fts WHERE recall_stop_fts MATCH ?`, `"`+t+`"`).Scan(&hit)
		if err != nil {
			return nil, fmt.Errorf("memory recall query: %w", err)
		}
		if hit == 0 {
			kept = append(kept, t)
		}
	}
	return kept, nil
}
