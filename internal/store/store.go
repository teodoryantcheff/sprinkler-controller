// Package store keeps all state in one SQLite file (WAL mode). Schema
// changes ship as numbered migrations inside the binary.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"strings"
	"time"

	"sprinkler/internal/core"

	_ "modernc.org/sqlite" // registers the "sqlite" database/sql driver
)

var migrations = []string{
	// 1: initial schema
	`
CREATE TABLE zones (
  id            INTEGER PRIMARY KEY,
  output_index  INTEGER NOT NULL UNIQUE,
  name          TEXT    NOT NULL,
  enabled       INTEGER NOT NULL DEFAULT 1,
  group_id      INTEGER NOT NULL DEFAULT 1,
  uses_master   INTEGER NOT NULL DEFAULT 0,
  ignore_rain   INTEGER NOT NULL DEFAULT 0,
  ignore_sensor INTEGER NOT NULL DEFAULT 0,
  max_minutes   INTEGER NOT NULL DEFAULT 120,
  sort_order    INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE programs (
  id             INTEGER PRIMARY KEY,
  name           TEXT    NOT NULL,
  enabled        INTEGER NOT NULL DEFAULT 1,
  day_rule       TEXT    NOT NULL,
  start_rule     TEXT    NOT NULL,
  season_from    TEXT    NOT NULL DEFAULT '',
  season_to      TEXT    NOT NULL DEFAULT '',
  weather_scaled INTEGER NOT NULL DEFAULT 1,
  sort_order     INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE program_zones (
  program_id INTEGER NOT NULL REFERENCES programs(id) ON DELETE CASCADE,
  zone_id    INTEGER NOT NULL REFERENCES zones(id) ON DELETE CASCADE,
  seconds    INTEGER NOT NULL,
  sort_order INTEGER NOT NULL,
  PRIMARY KEY (program_id, sort_order)
);
CREATE TABLE runs (
  id              INTEGER PRIMARY KEY,
  zone_id         INTEGER NOT NULL,
  program_id      INTEGER,
  planned_start   INTEGER NOT NULL,
  start           INTEGER,
  end             INTEGER,
  planned_seconds INTEGER NOT NULL,
  actual_seconds  INTEGER NOT NULL DEFAULT 0,
  scale_pct       INTEGER NOT NULL DEFAULT 100,
  litres          REAL,
  outcome         TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX runs_planned ON runs(planned_start);
CREATE INDEX runs_zone ON runs(zone_id, planned_start);
CREATE INDEX runs_program_start ON runs(program_id, planned_start);
CREATE TABLE events (
  id     INTEGER PRIMARY KEY,
  time   INTEGER NOT NULL,
  kind   TEXT    NOT NULL,
  detail TEXT    NOT NULL DEFAULT '{}'
);
CREATE INDEX events_time ON events(time);
CREATE TABLE weather_daily (
  date      TEXT NOT NULL,
  provider  TEXT NOT NULL,
  rain_mm   REAL,
  t_min     REAL,
  t_max     REAL,
  humidity  REAL,
  wind      REAL,
  et0_mm    REAL,
  scale_pct INTEGER,
  PRIMARY KEY (date, provider)
);
CREATE TABLE settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);
CREATE TABLE users (
  id            INTEGER PRIMARY KEY,
  name          TEXT NOT NULL UNIQUE,
  password_hash TEXT NOT NULL,
  created       INTEGER NOT NULL
);
`,
	// 2: planned starts skipped by hand (Week view); tighter default cap.
	// Zones still at the old default of 120 min drop to 60 unless a
	// program asks for longer than 60 min on them.
	`
CREATE TABLE skips (
  program_id    INTEGER NOT NULL,
  planned_start INTEGER NOT NULL,
  PRIMARY KEY (program_id, planned_start)
);
UPDATE zones SET max_minutes = 60
 WHERE max_minutes = 120
   AND id NOT IN (SELECT zone_id FROM program_zones WHERE seconds > 3600);
`,
}

// Store wraps the database.
type Store struct {
	DB   *sql.DB
	path string
}

// Path is the database file.
func (s *Store) Path() string { return s.path }

// ErrCorrupt means the database file failed its integrity check.
var ErrCorrupt = errors.New("database is corrupt")

// isCorrupt reports whether err is SQLite's "malformed" or "not a database".
func isCorrupt(err error) bool {
	if err == nil {
		return false
	}
	m := err.Error()
	return strings.Contains(m, "malformed") || strings.Contains(m, "not a database") ||
		strings.Contains(m, "SQLITE_CORRUPT") || strings.Contains(m, "SQLITE_NOTADB")
}

func corrupt(err error) error {
	if isCorrupt(err) {
		return fmt.Errorf("%w: %w", ErrCorrupt, err)
	}
	return err
}

// Open opens (and migrates) the database at path. It checks the file's
// integrity first and returns an error wrapping ErrCorrupt if the check
// fails (e.g. after a power loss on a worn SD card).
//
// synchronous(FULL): in WAL mode NORMAL can lose the last commits on a
// power loss; FULL syncs every commit. Writes are rare (run start and end,
// a heartbeat every 30 s while watering), so the SD card hardly notices.
func Open(path string) (*Store, error) {
	dsn := "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=synchronous(FULL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // one writer; keeps the Pi 1 light
	s := &Store{DB: db, path: path}
	if err := s.QuickCheck(); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, corrupt(err)
	}
	return s, nil
}

// QuickCheck runs SQLite's quick integrity check. It returns an error
// wrapping ErrCorrupt when the file is damaged.
func (s *Store) QuickCheck() error {
	rows, err := s.DB.Query("PRAGMA quick_check")
	if err != nil {
		return corrupt(err)
	}
	defer rows.Close()
	var msgs []string
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			return corrupt(err)
		}
		msgs = append(msgs, m)
	}
	if err := rows.Err(); err != nil {
		return corrupt(err)
	}
	if len(msgs) != 1 || msgs[0] != "ok" {
		if len(msgs) > 5 {
			msgs = msgs[:5]
		}
		return fmt.Errorf("%w: %s", ErrCorrupt, strings.Join(msgs, "; "))
	}
	return nil
}

// Ping checks that the database answers.
func (s *Store) Ping(ctx context.Context) error {
	var one int
	return s.DB.QueryRowContext(ctx, "SELECT 1").Scan(&one)
}

// OpenReadOnly opens an existing database without migrating or writing,
// e.g. to inspect the live database with a newer binary.
func OpenReadOnly(path string) (*Store, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{DB: db}, nil
}

// ActiveRuns counts runs that are queued or watering now.
func (s *Store) ActiveRuns() (int, error) {
	var n int
	err := s.DB.QueryRow("SELECT COUNT(*) FROM runs WHERE outcome = ''").Scan(&n)
	return n, err
}

// Close closes the database.
func (s *Store) Close() error { return s.DB.Close() }

func (s *Store) migrate() error {
	var v int
	if err := s.DB.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return err
	}
	for i := v; i < len(migrations); i++ {
		tx, err := s.DB.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", i+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// ---- helpers

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func unix(t time.Time) int64 { return t.Unix() }

func tptr(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := time.Unix(v.Int64, 0).UTC()
	return &t
}

func nullTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Unix()
}

// ---- settings

// Settings loads typed settings, starting from defaults.
func (s *Store) Settings() (core.Settings, error) {
	st := core.DefaultSettings()
	rows, err := s.DB.Query("SELECT key, value FROM settings")
	if err != nil {
		return st, err
	}
	defer rows.Close()
	m := map[string]json.RawMessage{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return st, err
		}
		m[k] = json.RawMessage(v)
	}
	if err := rows.Err(); err != nil {
		return st, err
	}
	// Apply one key at a time over the defaults: unknown keys are ignored
	// (raw settings and secrets share the table), missing ones keep their
	// defaults, and one damaged value keeps its default instead of keeping
	// the controller from starting.
	cur, _ := json.Marshal(st)
	var base map[string]json.RawMessage
	_ = json.Unmarshal(cur, &base)
	for k, v := range m {
		if _, known := base[k]; !known || !json.Valid(v) {
			continue
		}
		one, err := json.Marshal(map[string]json.RawMessage{k: v})
		if err != nil {
			continue
		}
		next := st
		if err := json.Unmarshal(one, &next); err != nil {
			continue // keep the value so far
		}
		if err := next.Validate(); err != nil {
			slog.Warn("ignoring invalid setting", "key", k, "err", err)
			continue
		}
		st = next
	}
	return st, nil
}

// SaveSettings writes every field of st.
func (s *Store) SaveSettings(st core.Settings) error {
	return s.saveSettings(st, true)
}

// SavePreferences cannot overwrite a concurrent rain delay change.
func (s *Store) SavePreferences(st core.Settings) error {
	return s.saveSettings(st, false)
}

// SaveRainDelay writes just the rain delay, independent of the settings form.
func (s *Store) SaveRainDelay(until *time.Time) error {
	b, err := json.Marshal(until)
	if err != nil {
		return err
	}
	return s.SetRawSetting("rain_delay_until", string(b))
}

func (s *Store) saveSettings(st core.Settings, includeDelay bool) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := saveSettingsTx(tx, st, includeDelay); err != nil {
		return err
	}
	return tx.Commit()
}

func saveSettingsTx(tx *sql.Tx, st core.Settings, includeDelay bool) error {
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	if !includeDelay {
		delete(m, "rain_delay_until")
	}
	for k, v := range m {
		if _, err := tx.Exec("INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", k, string(v)); err != nil {
			return err
		}
	}
	return nil
}

// RawSetting reads a non-typed setting (secrets, internal state).
func (s *Store) RawSetting(key string) (string, error) {
	var v string
	err := s.DB.QueryRow("SELECT value FROM settings WHERE key=?", key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// SetRawSetting writes a non-typed setting.
func (s *Store) SetRawSetting(key, value string) error {
	_, err := s.DB.Exec("INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, value)
	return err
}

// ---- zones

const zoneCols = "id, output_index, name, enabled, group_id, uses_master, ignore_rain, ignore_sensor, max_minutes, sort_order"

func scanZone(sc interface{ Scan(...any) error }) (core.Zone, error) {
	var z core.Zone
	var en, um, ir, is int
	err := sc.Scan(&z.ID, &z.OutputIndex, &z.Name, &en, &z.GroupID, &um, &ir, &is, &z.MaxMinutes, &z.SortOrder)
	z.Enabled, z.UsesMaster, z.IgnoreRain, z.IgnoreSensor = en == 1, um == 1, ir == 1, is == 1
	return z, err
}

// Zones lists all zones in display order.
func (s *Store) Zones() ([]core.Zone, error) {
	rows, err := s.DB.Query("SELECT " + zoneCols + " FROM zones ORDER BY sort_order, output_index")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []core.Zone
	for rows.Next() {
		z, err := scanZone(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, z)
	}
	return out, rows.Err()
}

// Zone loads one zone.
func (s *Store) Zone(id int64) (core.Zone, error) {
	return scanZone(s.DB.QueryRow("SELECT "+zoneCols+" FROM zones WHERE id=?", id))
}

// SaveZone inserts (ID == 0) or updates a zone.
func (s *Store) SaveZone(z *core.Zone) error {
	if z.MaxMinutes <= 0 {
		z.MaxMinutes = core.DefaultMaxMinutes
	}
	if z.ID == 0 {
		res, err := s.DB.Exec(`INSERT INTO zones(output_index,name,enabled,group_id,uses_master,ignore_rain,ignore_sensor,max_minutes,sort_order)
			VALUES(?,?,?,?,?,?,?,?,?)`, z.OutputIndex, z.Name, b2i(z.Enabled), z.GroupID, b2i(z.UsesMaster), b2i(z.IgnoreRain), b2i(z.IgnoreSensor), z.MaxMinutes, z.SortOrder)
		if err != nil {
			return err
		}
		z.ID, err = res.LastInsertId()
		return err
	}
	_, err := s.DB.Exec(`UPDATE zones SET output_index=?,name=?,enabled=?,group_id=?,uses_master=?,ignore_rain=?,ignore_sensor=?,max_minutes=?,sort_order=? WHERE id=?`,
		z.OutputIndex, z.Name, b2i(z.Enabled), z.GroupID, b2i(z.UsesMaster), b2i(z.IgnoreRain), b2i(z.IgnoreSensor), z.MaxMinutes, z.SortOrder, z.ID)
	return err
}

// ---- programs

// Programs lists all programs with their zones.
func (s *Store) Programs() ([]core.Program, error) {
	rows, err := s.DB.Query("SELECT id,name,enabled,day_rule,start_rule,season_from,season_to,weather_scaled,sort_order FROM programs ORDER BY sort_order, id")
	if err != nil {
		return nil, err
	}
	defer rows.Close() // also closed early below, before the next query
	var out []core.Program
	for rows.Next() {
		var p core.Program
		var en, ws int
		var dr, sr string
		if err := rows.Scan(&p.ID, &p.Name, &en, &dr, &sr, &p.SeasonFrom, &p.SeasonTo, &ws, &p.SortOrder); err != nil {
			return nil, err
		}
		p.Enabled, p.WeatherScaled = en == 1, ws == 1
		if err := json.Unmarshal([]byte(dr), &p.DayRule); err != nil {
			return nil, fmt.Errorf("program %d day_rule: %w", p.ID, err)
		}
		if err := json.Unmarshal([]byte(sr), &p.StartRule); err != nil {
			return nil, fmt.Errorf("program %d start_rule: %w", p.ID, err)
		}
		p.Zones = []core.ProgramZone{}
		out = append(out, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	idx := map[int64]int{}
	for i, p := range out {
		idx[p.ID] = i
	}
	zr, err := s.DB.Query("SELECT program_id, zone_id, seconds FROM program_zones ORDER BY program_id, sort_order")
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	for zr.Next() {
		var pid int64
		var pz core.ProgramZone
		if err := zr.Scan(&pid, &pz.ZoneID, &pz.Seconds); err != nil {
			return nil, err
		}
		if i, ok := idx[pid]; ok {
			out[i].Zones = append(out[i].Zones, pz)
		}
	}
	return out, zr.Err()
}

// Program loads one program.
func (s *Store) Program(id int64) (core.Program, error) {
	ps, err := s.Programs()
	if err != nil {
		return core.Program{}, err
	}
	for _, p := range ps {
		if p.ID == id {
			return p, nil
		}
	}
	return core.Program{}, sql.ErrNoRows
}

// SaveProgram validates and inserts (ID == 0) or updates a program.
func (s *Store) SaveProgram(p *core.Program) error {
	if err := p.Validate(); err != nil {
		return err
	}
	dr, _ := json.Marshal(p.DayRule)
	sr, _ := json.Marshal(p.StartRule)
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if p.ID == 0 {
		if p.SortOrder == 0 {
			_ = tx.QueryRow("SELECT COALESCE(MAX(sort_order),0)+1 FROM programs").Scan(&p.SortOrder)
		}
		res, err := tx.Exec(`INSERT INTO programs(name,enabled,day_rule,start_rule,season_from,season_to,weather_scaled,sort_order) VALUES(?,?,?,?,?,?,?,?)`,
			p.Name, b2i(p.Enabled), string(dr), string(sr), p.SeasonFrom, p.SeasonTo, b2i(p.WeatherScaled), p.SortOrder)
		if err != nil {
			return err
		}
		if p.ID, err = res.LastInsertId(); err != nil {
			return err
		}
	} else {
		res, err := tx.Exec(`UPDATE programs SET name=?,enabled=?,day_rule=?,start_rule=?,season_from=?,season_to=?,weather_scaled=?,sort_order=? WHERE id=?`,
			p.Name, b2i(p.Enabled), string(dr), string(sr), p.SeasonFrom, p.SeasonTo, b2i(p.WeatherScaled), p.SortOrder, p.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return sql.ErrNoRows
		}
		if _, err := tx.Exec("DELETE FROM program_zones WHERE program_id=?", p.ID); err != nil {
			return err
		}
	}
	for i, z := range p.Zones {
		if _, err := tx.Exec("INSERT INTO program_zones(program_id,zone_id,seconds,sort_order) VALUES(?,?,?,?)", p.ID, z.ZoneID, z.Seconds, i); err != nil {
			return fmt.Errorf("program zone %d: %w", z.ZoneID, err)
		}
	}
	return tx.Commit()
}

// DeleteProgram removes a program (its past runs keep the id).
func (s *Store) DeleteProgram(id int64) error {
	_, err := s.DB.Exec("DELETE FROM programs WHERE id=?", id)
	return err
}

// ---- runs

const runCols = "id, zone_id, program_id, planned_start, start, end, planned_seconds, actual_seconds, scale_pct, litres, outcome"

func scanRun(sc interface{ Scan(...any) error }) (core.Run, error) {
	var r core.Run
	var pid sql.NullInt64
	var ps int64
	var st, en sql.NullInt64
	var lit sql.NullFloat64
	err := sc.Scan(&r.ID, &r.ZoneID, &pid, &ps, &st, &en, &r.PlannedSeconds, &r.ActualSeconds, &r.ScalePct, &lit, &r.Outcome)
	if pid.Valid {
		v := pid.Int64
		r.ProgramID = &v
	}
	r.PlannedStart = time.Unix(ps, 0).UTC()
	r.Start, r.End = tptr(st), tptr(en)
	if lit.Valid {
		v := lit.Float64
		r.Litres = &v
	}
	return r, err
}

// InsertRun stores a new run and sets its ID.
func (s *Store) InsertRun(r *core.Run) error {
	res, err := s.DB.Exec(`INSERT INTO runs(zone_id,program_id,planned_start,start,end,planned_seconds,actual_seconds,scale_pct,litres,outcome) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		r.ZoneID, r.ProgramID, unix(r.PlannedStart), nullTime(r.Start), nullTime(r.End), r.PlannedSeconds, r.ActualSeconds, r.ScalePct, r.Litres, r.Outcome)
	if err != nil {
		return err
	}
	r.ID, err = res.LastInsertId()
	return err
}

// UpdateRun writes the mutable parts of a run.
func (s *Store) UpdateRun(r *core.Run) error {
	_, err := s.DB.Exec(`UPDATE runs SET start=?, end=?, actual_seconds=?, outcome=?, litres=? WHERE id=?`,
		nullTime(r.Start), nullTime(r.End), r.ActualSeconds, r.Outcome, r.Litres, r.ID)
	return err
}

// ProgramStarted reports whether runs already exist for a program start
// (so the same planned start is never queued twice).
func (s *Store) ProgramStarted(programID int64, plannedStart time.Time) (bool, error) {
	var n int
	err := s.DB.QueryRow("SELECT COUNT(*) FROM runs WHERE program_id=? AND planned_start=?", programID, unix(plannedStart)).Scan(&n)
	return n > 0, err
}

// RunFilter selects runs for the history view.
type RunFilter struct {
	ZoneID    int64
	ProgramID int64 // -1 = manual only
	Outcome   string
	Before    time.Time
	After     time.Time
	Limit     int
}

// Runs lists runs newest first.
func (s *Store) Runs(f RunFilter) ([]core.Run, error) {
	var where []string
	var args []any
	where = append(where, "outcome != ''")
	if f.ZoneID > 0 {
		where = append(where, "zone_id=?")
		args = append(args, f.ZoneID)
	}
	if f.ProgramID > 0 {
		where = append(where, "program_id=?")
		args = append(args, f.ProgramID)
	} else if f.ProgramID == -1 {
		where = append(where, "program_id IS NULL")
	}
	if f.Outcome != "" {
		where = append(where, "outcome=?")
		args = append(args, f.Outcome)
	}
	if !f.Before.IsZero() {
		where = append(where, "planned_start < ?")
		args = append(args, unix(f.Before))
	}
	if !f.After.IsZero() {
		where = append(where, "planned_start >= ?")
		args = append(args, unix(f.After))
	}
	if f.Limit <= 0 || f.Limit > 1000 {
		f.Limit = 100
	}
	// where holds only fixed clauses with ? placeholders.
	q := "SELECT " + runCols + " FROM runs WHERE " + strings.Join(where, " AND ") + " ORDER BY COALESCE(start, planned_start) DESC, id DESC LIMIT ?" //nolint:gosec // G202: no user input in the SQL text
	args = append(args, f.Limit)
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []core.Run
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// OpenRuns returns runs with no outcome (queued or running when the
// process stopped).
func (s *Store) OpenRuns() ([]core.Run, error) {
	rows, err := s.DB.Query("SELECT " + runCols + " FROM runs WHERE outcome = ''")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []core.Run
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// LastRunID marks the boundary between previous boots and new manual runs.
func (s *Store) LastRunID() (int64, error) {
	var id int64
	err := s.DB.QueryRow("SELECT COALESCE(MAX(id), 0) FROM runs").Scan(&id)
	return id, err
}

// ZoneSecondsSince sums actual watering per zone since t (for the daily cap).
func (s *Store) ZoneSecondsSince(t time.Time) (map[int64]int, error) {
	return s.ZoneSecondsThrough(t, math.MaxInt64)
}

// ZoneSecondsThrough excludes later runs already accounted for by the runner.
func (s *Store) ZoneSecondsThrough(t time.Time, lastID int64) (map[int64]int, error) {
	rows, err := s.DB.Query("SELECT zone_id, SUM(actual_seconds) FROM runs WHERE start >= ? AND id <= ? GROUP BY zone_id", unix(t), lastID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int{}
	for rows.Next() {
		var z int64
		var n int
		if err := rows.Scan(&z, &n); err != nil {
			return nil, err
		}
		out[z] = n
	}
	return out, rows.Err()
}

// WeeklyMinutes returns watered minutes per zone per ISO week start (local
// Monday) for runs since t.
type WeekZone struct {
	Week    string  `json:"week"`
	ZoneID  int64   `json:"zone_id"`
	Minutes float64 `json:"minutes"`
}

// WeeklyMinutes groups watering by week and zone in loc.
func (s *Store) WeeklyMinutes(since time.Time, loc *time.Location) ([]WeekZone, error) {
	rows, err := s.DB.Query("SELECT zone_id, start, actual_seconds FROM runs WHERE start >= ? AND actual_seconds > 0", unix(since))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type key struct {
		w string
		z int64
	}
	agg := map[key]float64{}
	for rows.Next() {
		var z, st int64
		var secs int
		if err := rows.Scan(&z, &st, &secs); err != nil {
			return nil, err
		}
		t := time.Unix(st, 0).In(loc)
		wd := (int(t.Weekday()) + 6) % 7
		monday := time.Date(t.Year(), t.Month(), t.Day()-wd, 0, 0, 0, 0, loc)
		agg[key{monday.Format("2006-01-02"), z}] += float64(secs) / 60
	}
	var out []WeekZone
	for k, v := range agg {
		out = append(out, WeekZone{Week: k.w, ZoneID: k.z, Minutes: v})
	}
	return out, rows.Err()
}

// ---- events

// AddEvent records an event; detail is marshalled to JSON.
func (s *Store) AddEvent(t time.Time, kind string, detail any) error {
	b, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	if detail == nil {
		b = []byte("{}")
	}
	_, err = s.DB.Exec("INSERT INTO events(time,kind,detail) VALUES(?,?,?)", unix(t), kind, string(b))
	return err
}

// Prune deletes finished runs planned before t and events older than t,
// and returns how many rows of each went. Open runs are kept.
func (s *Store) Prune(t time.Time) (runs, events int64, err error) {
	res, err := s.DB.Exec("DELETE FROM runs WHERE planned_start < ? AND outcome <> ''", unix(t))
	if err != nil {
		return 0, 0, err
	}
	if runs, err = res.RowsAffected(); err != nil {
		return 0, 0, err
	}
	res, err = s.DB.Exec("DELETE FROM events WHERE time < ?", unix(t))
	if err != nil {
		return runs, 0, err
	}
	events, err = res.RowsAffected()
	if err != nil {
		return runs, events, err
	}
	_, err = s.DB.Exec("DELETE FROM skips WHERE planned_start < ?", unix(t))
	return runs, events, err
}

// ---- skips (planned starts the user skipped in the Week view)

// SkipKey identifies one planned program start.
type SkipKey struct {
	ProgramID int64
	Start     int64 // unix seconds
}

// SetSkip marks (skip) or unmarks a planned program start.
func (s *Store) SetSkip(programID int64, plannedStart time.Time, skip bool) error {
	var err error
	if skip {
		_, err = s.DB.Exec("INSERT OR IGNORE INTO skips(program_id, planned_start) VALUES(?,?)", programID, unix(plannedStart))
	} else {
		_, err = s.DB.Exec("DELETE FROM skips WHERE program_id=? AND planned_start=?", programID, unix(plannedStart))
	}
	return err
}

// Skips returns the skipped starts at or after t.
func (s *Store) Skips(t time.Time) (map[SkipKey]bool, error) {
	rows, err := s.DB.Query("SELECT program_id, planned_start FROM skips WHERE planned_start >= ?", unix(t))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[SkipKey]bool{}
	for rows.Next() {
		var k SkipKey
		if err := rows.Scan(&k.ProgramID, &k.Start); err != nil {
			return nil, err
		}
		out[k] = true
	}
	return out, rows.Err()
}

// Events lists events newest first.
func (s *Store) Events(before time.Time, limit int) ([]core.Event, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	if before.IsZero() {
		before = time.Now().Add(time.Hour)
	}
	rows, err := s.DB.Query("SELECT id,time,kind,detail FROM events WHERE time < ? ORDER BY time DESC, id DESC LIMIT ?", unix(before), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []core.Event
	for rows.Next() {
		var e core.Event
		var t int64
		var d string
		if err := rows.Scan(&e.ID, &t, &e.Kind, &d); err != nil {
			return nil, err
		}
		e.Time = time.Unix(t, 0).UTC()
		e.Detail = json.RawMessage(d)
		out = append(out, e)
	}
	return out, rows.Err()
}

// ---- users

// User is an account.
type User struct {
	ID           int64
	Name         string
	PasswordHash string
}

// UserCount returns the number of users.
func (s *Store) UserCount() (int, error) {
	var n int
	err := s.DB.QueryRow("SELECT COUNT(*) FROM users").Scan(&n)
	return n, err
}

// UserByName loads a user.
func (s *Store) UserByName(name string) (User, error) {
	var u User
	err := s.DB.QueryRow("SELECT id,name,password_hash FROM users WHERE name=?", name).Scan(&u.ID, &u.Name, &u.PasswordHash)
	return u, err
}

// SaveUser inserts or updates the password of a user.
func (s *Store) SaveUser(name, hash string) error {
	_, err := s.DB.Exec(`INSERT INTO users(name,password_hash,created) VALUES(?,?,?)
		ON CONFLICT(name) DO UPDATE SET password_hash=excluded.password_hash`, name, hash, time.Now().Unix())
	return err
}

// ---- backup

// Backup is the JSON export of configuration (not history).
type Backup struct {
	Version  int            `json:"version"`
	Exported time.Time      `json:"exported"`
	Settings core.Settings  `json:"settings"`
	Zones    []core.Zone    `json:"zones"`
	Programs []core.Program `json:"programs"`
}

// Export builds a backup.
func (s *Store) Export() (Backup, error) {
	st, err := s.Settings()
	if err != nil {
		return Backup{}, err
	}
	zs, err := s.Zones()
	if err != nil {
		return Backup{}, err
	}
	ps, err := s.Programs()
	if err != nil {
		return Backup{}, err
	}
	return Backup{Version: 1, Exported: time.Now().UTC(), Settings: st, Zones: zs, Programs: ps}, nil
}

// Validate checks a backup with the same rules as the API's zone, program
// and settings endpoints. outputs is the driver's output count.
func (b *Backup) Validate(outputs int) error {
	if b.Version != 1 {
		return fmt.Errorf("unsupported backup version %d", b.Version)
	}
	if err := b.Settings.Validate(); err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	zones := map[int64]bool{}
	used := map[int]bool{}
	for i := range b.Zones {
		z := &b.Zones[i]
		if err := z.Validate(outputs); err != nil {
			return fmt.Errorf("zone %q: %w", z.Name, err)
		}
		if zones[z.ID] || used[z.OutputIndex] {
			return fmt.Errorf("zone %q: duplicate zone ID or output", z.Name)
		}
		used[z.OutputIndex] = true
		zones[z.ID] = true
	}
	if b.Settings.MasterZoneID != 0 && !zones[b.Settings.MasterZoneID] {
		return errors.New("settings: master zone does not exist")
	}
	programs := map[int64]bool{}
	for i := range b.Programs {
		p := &b.Programs[i]
		if programs[p.ID] {
			return fmt.Errorf("program %q: duplicate program ID", p.Name)
		}
		programs[p.ID] = true
		if err := p.Validate(); err != nil {
			return fmt.Errorf("program %q: %w", p.Name, err)
		}
		for _, pz := range p.Zones {
			if !zones[pz.ZoneID] {
				return fmt.Errorf("program %q: unknown zone %d", p.Name, pz.ZoneID)
			}
			if pz.ZoneID == b.Settings.MasterZoneID {
				return fmt.Errorf("program %q: the master valve cannot be part of a program", p.Name)
			}
		}
	}
	return nil
}

// Restore validates the backup, then replaces zones, programs and settings
// with it in one transaction. Run history is kept.
func (s *Store) Restore(ctx context.Context, b Backup, outputs int) error {
	if err := b.Validate(outputs); err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{"DELETE FROM program_zones", "DELETE FROM programs", "DELETE FROM zones"} {
		if _, err := tx.Exec(q); err != nil {
			return err
		}
	}
	for _, z := range b.Zones {
		if _, err := tx.Exec(`INSERT INTO zones(id,output_index,name,enabled,group_id,uses_master,ignore_rain,ignore_sensor,max_minutes,sort_order) VALUES(?,?,?,?,?,?,?,?,?,?)`,
			z.ID, z.OutputIndex, z.Name, b2i(z.Enabled), z.GroupID, b2i(z.UsesMaster), b2i(z.IgnoreRain), b2i(z.IgnoreSensor), z.MaxMinutes, z.SortOrder); err != nil {
			return err
		}
	}
	for _, p := range b.Programs {
		dr, _ := json.Marshal(p.DayRule)
		sr, _ := json.Marshal(p.StartRule)
		if _, err := tx.Exec(`INSERT INTO programs(id,name,enabled,day_rule,start_rule,season_from,season_to,weather_scaled,sort_order) VALUES(?,?,?,?,?,?,?,?,?)`,
			p.ID, p.Name, b2i(p.Enabled), string(dr), string(sr), p.SeasonFrom, p.SeasonTo, b2i(p.WeatherScaled), p.SortOrder); err != nil {
			return err
		}
		for i, z := range p.Zones {
			if _, err := tx.Exec("INSERT INTO program_zones(program_id,zone_id,seconds,sort_order) VALUES(?,?,?,?)", p.ID, z.ZoneID, z.Seconds, i); err != nil {
				return err
			}
		}
	}
	if err := saveSettingsTx(tx, b.Settings, true); err != nil {
		return err
	}
	return tx.Commit()
}
