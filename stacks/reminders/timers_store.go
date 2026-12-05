package reminders

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// SetTimer inserts the timer or moves the one with the same ref.
func (s *Store) SetTimer(ctx context.Context, ref string, at time.Time) error {
	db, err := s.conn(true)
	if err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO timers (ref, fire_at) VALUES (?, ?) ON CONFLICT(ref) DO UPDATE SET fire_at = excluded.fire_at`, ref, at.Unix()); err != nil {
		return fmt.Errorf("reminders timer set: %w", err)
	}
	return nil
}

// DeleteTimer removes a timer; a file that is not there, or a timer that is not, is already gone.
func (s *Store) DeleteTimer(ctx context.Context, ref string) error {
	db, err := s.conn(false)
	if errors.Is(err, errAbsent) {
		return nil
	} else if err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM timers WHERE ref = ?`, ref); err != nil {
		return fmt.Errorf("reminders timer delete: %w", err)
	}
	return nil
}

// DueTimers returns the timers whose time is at or before now, earliest first.
func (s *Store) DueTimers(ctx context.Context, now time.Time) ([]timer, error) {
	return s.timers(ctx, `SELECT ref, fire_at FROM timers WHERE fire_at <= ? ORDER BY fire_at, ref`, now.Unix())
}

// ListTimers returns every timer, earliest first.
func (s *Store) ListTimers(ctx context.Context) ([]timer, error) {
	return s.timers(ctx, `SELECT ref, fire_at FROM timers ORDER BY fire_at, ref`)
}

func (s *Store) timers(ctx context.Context, q string, args ...any) ([]timer, error) {
	db, err := s.conn(false)
	if errors.Is(err, errAbsent) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("reminders timers: %w", err)
	}
	defer rows.Close()
	var out []timer
	for rows.Next() {
		var t timer
		var at int64
		if err := rows.Scan(&t.Ref, &at); err != nil {
			return nil, fmt.Errorf("reminders timers: %w", err)
		}
		t.FireAt = time.Unix(at, 0).UTC()
		out = append(out, t)
	}
	return out, rows.Err()
}
