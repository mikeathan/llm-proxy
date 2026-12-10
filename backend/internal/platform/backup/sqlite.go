package backup

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"

	_ "modernc.org/sqlite"
)

const (
	sqliteDriver   = "sqlite"
	busyTimeoutArg = "busy_timeout(5000)"
	quickCheckOK   = "ok"
)

// readOnlyDSN opens a database without changing it, waiting a little when the service is writing.
func readOnlyDSN(file string) string {
	q := url.Values{}
	q.Set("mode", "ro")
	q.Add("_pragma", busyTimeoutArg)
	return "file:" + (&url.URL{Path: file}).EscapedPath() + "?" + q.Encode()
}

// snapshotDB copies a database, with whatever its WAL holds, into dst as one consistent file.
func snapshotDB(ctx context.Context, src, dst string) error {
	db, err := sql.Open(sqliteDriver, readOnlyDSN(src))
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", dst); err != nil {
		return fmt.Errorf("vacuum into: %w", err)
	}
	return nil
}

// checkDB says whether a restored database file is whole.
func checkDB(ctx context.Context, file string) error {
	db, err := sql.Open(sqliteDriver, readOnlyDSN(file))
	if err != nil {
		return err
	}
	defer db.Close()
	var result string
	if err := db.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&result); err != nil {
		return err
	}
	if result != quickCheckOK {
		return fmt.Errorf("quick_check: %s", result)
	}
	return nil
}
