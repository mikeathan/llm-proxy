package places

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite" // the "sqlite" driver

	"llm-proxy-stacks/sdk"
)

// MapFile is the database that holds the map kept on this computer: the tiles looked at lately, the areas the owner saved, and what was read about places.
// Everything in it can be fetched again, so a backup leaves it out.
const MapFile = "places-map.db"

const (
	// defaultCacheMB is what tiles of no saved area may take; the owner can change it between the two bounds.
	defaultCacheMB = 500
	minCacheMB     = 50
	maxCacheMB     = 5000
	megabyte       = 1 << 20
	// usedEvery is how exactly the last use of a tile is written down, so reading the map does not write all the time.
	usedEvery = day
	// trimTo is the share of the limit that is left after old tiles go, so not every new tile makes room again.
	trimTo = 0.9
	// trimBatch is how many tiles go at a time.
	trimBatch = 200
	// detailLife is how long what was read about a place is kept.
	detailLife = 14 * day
	// maxDetails is how many readings and pictures are kept; the oldest go first.
	maxDetails = 2000
)

const shelfSchema = `
CREATE TABLE IF NOT EXISTS tiles (
  layer TEXT NOT NULL, z INTEGER NOT NULL, x INTEGER NOT NULL, y INTEGER NOT NULL,
  body BLOB NOT NULL, size INTEGER NOT NULL, got INTEGER NOT NULL, used INTEGER NOT NULL,
  held INTEGER NOT NULL DEFAULT 0,
  UNIQUE (layer, z, x, y));
CREATE INDEX IF NOT EXISTS tiles_by_use ON tiles (held, used, size);
CREATE TABLE IF NOT EXISTS areas (
  id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, lat REAL NOT NULL, lon REAL NOT NULL, meters INTEGER NOT NULL,
  layers TEXT NOT NULL, state TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', asked INTEGER NOT NULL, done INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS area_tiles (
  area INTEGER NOT NULL, layer TEXT NOT NULL, z INTEGER NOT NULL, x INTEGER NOT NULL, y INTEGER NOT NULL,
  PRIMARY KEY (area, layer, z, x, y)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS details (id TEXT PRIMARY KEY, body BLOB NOT NULL, got INTEGER NOT NULL);`

// shelf is the map on disk. It opens its file at the first use, and again after a reset removed it.
type shelf struct {
	path string
	now  func() time.Time
	// limit is what tiles of no saved area may take, in bytes, read each time.
	limit func(context.Context) int64

	mu sync.Mutex
	db *sql.DB
}

func (s *shelf) open() (*sql.DB, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db != nil {
		return s.db, nil
	}
	db, err := openMapFile(s.path)
	if err != nil {
		return nil, err
	}
	s.db = db
	return db, nil
}

func openMapFile(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=auto_vacuum(2)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)&_pragma=journal_size_limit(16777216)")
	if err != nil {
		return nil, fmt.Errorf("failed to open the kept map: %w", err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(shelfSchema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("failed to prepare the kept map: %w", err)
	}
	// The map says where the owner looks, so only this account may read it.
	if err := os.Chmod(path, 0o600); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("failed to protect the kept map: %w", err)
	}
	return db, nil
}

func (s *shelf) close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil
	}
	err := s.db.Close()
	s.db = nil
	return err
}

// keptTile is a tile from disk.
type keptTile struct {
	body []byte
	got  time.Time
}

// get returns a kept tile and notes that it was used.
func (s *shelf) get(ctx context.Context, q square) (keptTile, bool) {
	db, err := s.open()
	if err != nil {
		return keptTile{}, false
	}
	var k keptTile
	var got, used int64
	if err := db.QueryRowContext(ctx, `SELECT body, got, used FROM tiles WHERE layer = ? AND z = ? AND x = ? AND y = ?`, q.Layer, q.Z, q.X, q.Y).Scan(&k.body, &got, &used); err != nil {
		return keptTile{}, false
	}
	k.got = time.Unix(got, 0)
	if now := s.now(); now.Sub(time.Unix(used, 0)) >= usedEvery {
		_, _ = db.ExecContext(ctx, `UPDATE tiles SET used = ? WHERE layer = ? AND z = ? AND x = ? AND y = ?`, now.Unix(), q.Layer, q.Z, q.X, q.Y)
	}
	return k, true
}

// put keeps a tile, for a saved area when area is not zero, and makes room when the loose ones grew past their limit.
func (s *shelf) put(ctx context.Context, q square, body []byte, area int64) error {
	db, err := s.open()
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to keep a map tile: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if body == nil {
		body = []byte{} // a tile of open sea is empty, and SQL would take nil for "no value"
	}
	now := s.now().Unix()
	if _, err := tx.ExecContext(ctx, `INSERT INTO tiles (layer, z, x, y, body, size, got, used) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (layer, z, x, y) DO UPDATE SET body = excluded.body, size = excluded.size, got = excluded.got, used = excluded.used`,
		q.Layer, q.Z, q.X, q.Y, body, len(body), now, now); err != nil {
		return fmt.Errorf("failed to keep a map tile: %w", err)
	}
	if err := hold(ctx, tx, q, area); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to keep a map tile: %w", err)
	}
	return s.makeRoom(ctx, db)
}

// hold counts a tile as part of a saved area, once.
func hold(ctx context.Context, tx *sql.Tx, q square, area int64) error {
	if area == 0 {
		return nil
	}
	res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO area_tiles (area, layer, z, x, y) SELECT id, ?, ?, ?, ? FROM areas WHERE id = ?`, q.Layer, q.Z, q.X, q.Y, area)
	if err != nil {
		return fmt.Errorf("failed to add a tile to the area: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE tiles SET held = held + 1 WHERE layer = ? AND z = ? AND x = ? AND y = ?`, q.Layer, q.Z, q.X, q.Y); err != nil {
		return fmt.Errorf("failed to add a tile to the area: %w", err)
	}
	return nil
}

// makeRoom removes the loose tiles used longest ago while they take more than their limit.
func (s *shelf) makeRoom(ctx context.Context, db *sql.DB) error {
	loose, err := looseBytes(ctx, db)
	if err != nil {
		return err
	}
	if limit := s.limit(ctx); loose > limit {
		return trim(ctx, db, int64(float64(limit)*trimTo))
	}
	return nil
}

func looseBytes(ctx context.Context, db *sql.DB) (n int64, err error) {
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(SUM(size), 0) FROM tiles WHERE held = 0`).Scan(&n); err != nil {
		return 0, fmt.Errorf("failed to size the kept map: %w", err)
	}
	return n, nil
}

// trim removes loose tiles, longest unused first, until they take at most to bytes, and gives the space back to the disk.
func trim(ctx context.Context, db *sql.DB, to int64) error {
	for {
		loose, err := looseBytes(ctx, db)
		if err != nil {
			return err
		}
		if loose <= to {
			return giveBack(ctx, db)
		}
		if _, err := db.ExecContext(ctx, `DELETE FROM tiles WHERE rowid IN (SELECT rowid FROM tiles WHERE held = 0 ORDER BY used LIMIT ?)`, trimBatch); err != nil {
			return fmt.Errorf("failed to make room for the map: %w", err)
		}
	}
}

func giveBack(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, "PRAGMA incremental_vacuum"); err != nil {
		return fmt.Errorf("failed to give back the space of the map: %w", err)
	}
	return nil
}

// clearLoose removes every tile of no saved area and what was read about places.
func (s *shelf) clearLoose(ctx context.Context) error {
	db, err := s.open()
	if err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM details`); err != nil {
		return fmt.Errorf("failed to clear the kept map: %w", err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM tiles WHERE held = 0`); err != nil {
		return fmt.Errorf("failed to clear the kept map: %w", err)
	}
	if err := giveBack(ctx, db); err != nil {
		return err
	}
	return s.makeRoom(ctx, db)
}

// fit applies a changed limit at once.
func (s *shelf) fit(ctx context.Context) error {
	db, err := s.open()
	if err != nil {
		return err
	}
	return s.makeRoom(ctx, db)
}

// detail returns what was read about a place, while it is fresh.
func (s *shelf) detail(ctx context.Context, id string) ([]byte, bool) {
	db, err := s.open()
	if err != nil {
		return nil, false
	}
	var body []byte
	oldest := s.now().Add(-detailLife).Unix()
	err = db.QueryRowContext(ctx, `SELECT body FROM details WHERE id = ? AND got > ?`, id, oldest).Scan(&body)
	return body, err == nil
}

func (s *shelf) putDetail(ctx context.Context, id string, body []byte) error {
	db, err := s.open()
	if err != nil {
		return err
	}
	now := s.now()
	if _, err := db.ExecContext(ctx, `INSERT INTO details (id, body, got) VALUES (?, ?, ?) ON CONFLICT (id) DO UPDATE SET body = excluded.body, got = excluded.got`, id, body, now.Unix()); err != nil {
		return fmt.Errorf("failed to keep what was read about a place: %w", err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM details WHERE got <= ? OR id IN (SELECT id FROM details ORDER BY got DESC LIMIT -1 OFFSET ?)`, now.Add(-detailLife).Unix(), maxDetails); err != nil {
		return fmt.Errorf("failed to drop old readings about places: %w", err)
	}
	return nil
}

// use is what the loose tiles and the saved areas take. A tile two areas share counts once.
type use struct {
	Loose, Held int64
	Tiles       int
}

func (s *shelf) use(ctx context.Context) (u use, err error) {
	db, err := s.open()
	if err != nil {
		return u, err
	}
	err = db.QueryRowContext(ctx, `SELECT COALESCE(SUM(CASE WHEN held = 0 THEN size END), 0), COALESCE(SUM(CASE WHEN held > 0 THEN size END), 0), COUNT(*) FROM tiles`).Scan(&u.Loose, &u.Held, &u.Tiles)
	if err != nil {
		return u, fmt.Errorf("failed to size the kept map: %w", err)
	}
	return u, nil
}

// addArea writes an area down before its first tile is fetched, so a restart goes on with it.
func (s *shelf) addArea(ctx context.Context, a Area) (int64, error) {
	db, err := s.open()
	if err != nil {
		return 0, err
	}
	res, err := db.ExecContext(ctx, `INSERT INTO areas (name, lat, lon, meters, layers, state, asked) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		a.Name, a.Lat, a.Lon, a.Meters, joinLayers(a.Layers), a.State, s.now().Unix())
	if err != nil {
		return 0, fmt.Errorf("failed to save the area: %w", err)
	}
	return res.LastInsertId()
}

// setArea changes where an area stands. A finished one is dated.
func (s *shelf) setArea(ctx context.Context, id int64, state areaState, note string) error {
	db, err := s.open()
	if err != nil {
		return err
	}
	now := s.now().Unix()
	res, err := db.ExecContext(ctx, `UPDATE areas SET state = ?, note = ?, asked = CASE WHEN ? THEN ? ELSE asked END, done = CASE WHEN ? THEN ? ELSE done END WHERE id = ?`,
		state, note, state == areaWaiting, now, state == areaKept, now, id)
	if err != nil {
		return fmt.Errorf("failed to change the area: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return stacksdk.Errorf(stacksdk.CodeNotFound, "that area is no longer saved")
	}
	return nil
}

// removeArea forgets an area and removes the tiles no other area holds, so its space is free at once.
func (s *shelf) removeArea(ctx context.Context, id int64) error {
	db, err := s.open()
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to remove the area: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `DELETE FROM areas WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("failed to remove the area: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return stacksdk.Errorf(stacksdk.CodeNotFound, "that area is no longer saved")
	}
	const inArea = ` AND EXISTS (SELECT 1 FROM area_tiles a WHERE a.area = ? AND a.layer = tiles.layer AND a.z = tiles.z AND a.x = tiles.x AND a.y = tiles.y)`
	for _, q := range []string{
		`UPDATE tiles SET held = held - 1 WHERE held > 0` + inArea,
		`DELETE FROM tiles WHERE held = 0` + inArea,
		`DELETE FROM area_tiles WHERE area = ?`,
	} {
		if _, err := tx.ExecContext(ctx, q, id); err != nil {
			return fmt.Errorf("failed to remove the area: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to remove the area: %w", err)
	}
	return giveBack(ctx, db)
}

// areas lists the saved areas, newest first, with what each holds.
func (s *shelf) areas(ctx context.Context) ([]Area, error) {
	db, err := s.open()
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT a.id, a.name, a.lat, a.lon, a.meters, a.layers, a.state, a.note, a.asked, a.done, COUNT(t.size), COALESCE(SUM(t.size), 0)
		FROM areas a LEFT JOIN area_tiles k ON k.area = a.id LEFT JOIN tiles t ON t.layer = k.layer AND t.z = k.z AND t.x = k.x AND t.y = k.y
		GROUP BY a.id ORDER BY a.id DESC`)
	if err != nil {
		return nil, fmt.Errorf("failed to list the saved areas: %w", err)
	}
	defer rows.Close()
	out := []Area{}
	for rows.Next() {
		var a Area
		var layers string
		var asked, done int64
		if err := rows.Scan(&a.ID, &a.Name, &a.Lat, &a.Lon, &a.Meters, &layers, &a.State, &a.Note, &asked, &done, &a.Tiles, &a.Bytes); err != nil {
			return nil, fmt.Errorf("failed to read a saved area: %w", err)
		}
		a.Layers, a.asked = splitLayers(layers), time.Unix(asked, 0)
		if done > 0 {
			at := time.Unix(done, 0).UTC()
			a.Kept = &at
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func joinLayers(list []mapLayer) string {
	out := make([]string, len(list))
	for i, l := range list {
		out[i] = string(l)
	}
	return strings.Join(out, ",")
}

func splitLayers(s string) []mapLayer {
	var out []mapLayer
	for _, part := range strings.Split(s, ",") {
		if l := mapLayer(part); l.valid() {
			out = append(out, l)
		}
	}
	return out
}

// newShelf gives the map on disk, or nil where the data folder cannot name a file. A file that is no database is set aside: all of it can be fetched again.
func newShelf(dir stacksdk.DataDir, now func() time.Time, limit func(context.Context) int64) (*shelf, error) {
	fp, ok := dir.(stacksdk.FilePather)
	if !ok {
		return nil, nil
	}
	path, err := fp.Path(MapFile)
	if err != nil {
		return nil, fmt.Errorf("failed to place the kept map: %w", err)
	}
	s := &shelf{path: path, now: now, limit: limit}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if _, err := s.open(); err != nil {
		if err := dir.Quarantine(MapFile); err != nil {
			return nil, fmt.Errorf("failed to set the unreadable map file aside: %w", err)
		}
	}
	return s, nil
}

// holdKept makes a tile that is on disk already part of an area.
func (s *shelf) holdKept(ctx context.Context, q square, area int64) error {
	db, err := s.open()
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to add a tile to the area: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := hold(ctx, tx, q, area); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to add a tile to the area: %w", err)
	}
	return nil
}

func (s *shelf) exists() bool {
	_, err := os.Stat(s.path)
	return err == nil
}
