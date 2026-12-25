package storage

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/tom2almighty/mipulse/internal/config"
	_ "modernc.org/sqlite"
)

const (
	HourlyBucketMs int64 = 3_600_000
	DailyBucketMs  int64 = 86_400_000
)

type BackendRecord struct {
	ID        int64
	Name      string
	URL       string
	Secret    string
	Enabled   bool
	IsManaged bool
}

type TrafficBucketEntry struct {
	BackendID     int64
	BucketStart   int64
	BucketEnd     int64
	SourceIP      string
	Host          string
	DestinationIP string // Kept in-memory for match_records.last_dst_ip; not persisted to traffic_buckets.
	Process       string
	Outbound      string
	IsDirect      bool
	ChainsJSON    string // Optional legacy input fallback for IsDirect detection.
	RuleGroup     string
	DNSMode       string
	Network       string // Optional legacy input field; not persisted to traffic_buckets.
	Upload        int64
	Download      int64
	HitCount      int64
}

type StorageBreakdownItem struct {
	Key   string // "traffic_detail", "traffic_daily", "rule_data", "match_records", "wal", "freelist", "other"
	Rows  int64  // -1 for non-row segments (wal, freelist)
	Bytes int64
}

type StorageStats struct {
	DBSizeBytes     int64
	WALSizeBytes    int64
	FreelistBytes   int64
	DetailRowCount  int64
	SummaryRowCount int64
	OldestDetailTs  *int64
	OldestSummaryTs *int64
	NewestTs        *int64
	Breakdown       []StorageBreakdownItem
}

type Storage struct {
	lifecycleMu sync.RWMutex // RLock for reads/writes; Lock for Close() and Vacuum()
	writeMu     sync.Mutex   // serializes writes on db
	db          *sql.DB      // single-connection writer
	readDB      *sql.DB      // read-only WAL connection pool
	dbPath      string
}

func sqliteReadOnlyDSN(dbPath string) string {
	absPath, err := filepath.Abs(dbPath)
	if err != nil {
		absPath = dbPath
	}
	slash := filepath.ToSlash(absPath)
	esc := strings.NewReplacer("%", "%25", "?", "%3F", "#", "%23").Replace(slash)
	var prefix string
	switch {
	case len(esc) >= 2 && esc[1] == ':':
		prefix = "file:///"
	case strings.HasPrefix(esc, "/"):
		prefix = "file://"
	default:
		prefix = "file:"
	}
	return prefix + esc + "?mode=ro&_pragma=query_only(ON)&_pragma=busy_timeout(5000)&_pragma=temp_store(MEMORY)&_pragma=cache_size(-2048)"
}

func Open(dbPath string) (*Storage, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	pragmas := []string{
		"PRAGMA auto_vacuum = INCREMENTAL;",
		"PRAGMA journal_mode = WAL;",
		"PRAGMA synchronous = NORMAL;",
		"PRAGMA temp_store = MEMORY;",
		"PRAGMA cache_size = -4096;",
		"PRAGMA busy_timeout = 5000;",
		"PRAGMA foreign_keys = ON;",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("apply pragma %q: %w", p, err)
		}
	}

	s := &Storage{db: db, dbPath: dbPath}
	if err := s.initSchema(); err != nil {
		_ = db.Close()
		return nil, err
	}

	readDB, err := sql.Open("sqlite", sqliteReadOnlyDSN(dbPath))
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("open read pool: %w", err)
	}
	readDB.SetMaxOpenConns(4)
	readDB.SetMaxIdleConns(2)
	var probe int
	if err := readDB.QueryRow(`SELECT 1`).Scan(&probe); err != nil {
		_ = readDB.Close()
		_ = db.Close()
		return nil, fmt.Errorf("verify read pool: %w", err)
	}
	s.readDB = readDB
	return s, nil
}

func (s *Storage) Close() error {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	var firstErr error
	if s.readDB != nil {
		if err := s.readDB.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		s.readDB = nil
	}
	if s.db != nil {
		if err := s.db.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		s.db = nil
	}
	return firstErr
}

func (s *Storage) DBPath() string {
	return s.dbPath
}

func (s *Storage) ShrinkMemory() {
	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	s.writeMu.Lock()
	if s.db != nil {
		_, _ = s.db.Exec("PRAGMA shrink_memory;")
	}
	s.writeMu.Unlock()
	if s.readDB != nil {
		_, _ = s.readDB.Exec("PRAGMA shrink_memory;")
	}
}

func (s *Storage) initSchema() error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	stmts := []string{
		`CREATE TABLE IF NOT EXISTS app_settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS backends (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			url TEXT NOT NULL,
			secret TEXT NOT NULL DEFAULT '',
			enabled INTEGER NOT NULL DEFAULT 1,
			is_managed INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS traffic_buckets (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			backend_id INTEGER NOT NULL REFERENCES backends(id) ON DELETE CASCADE,
			bucket_start INTEGER NOT NULL,
			bucket_end INTEGER NOT NULL,
			source_ip TEXT NOT NULL,
			host TEXT NOT NULL,
			process TEXT NOT NULL,
			outbound TEXT NOT NULL,
			is_direct INTEGER NOT NULL DEFAULT 0,
			rule_group TEXT NOT NULL,
			dns_mode TEXT NOT NULL,
			upload INTEGER NOT NULL DEFAULT 0,
			download INTEGER NOT NULL DEFAULT 0,
			hit_count INTEGER NOT NULL DEFAULT 1,
			UNIQUE(backend_id, bucket_start, bucket_end, source_ip, host, process, outbound, is_direct, rule_group, dns_mode)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_buckets_time ON traffic_buckets (bucket_start, bucket_end);`,
		`CREATE INDEX IF NOT EXISTS idx_buckets_backend_time ON traffic_buckets (backend_id, bucket_start, bucket_end);`,
		`CREATE TABLE IF NOT EXISTS traffic_daily (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			backend_id INTEGER NOT NULL REFERENCES backends(id) ON DELETE CASCADE,
			day_start INTEGER NOT NULL,
			day_end INTEGER NOT NULL,
			dimension TEXT NOT NULL,
			label TEXT NOT NULL,
			secondary_label TEXT NOT NULL DEFAULT '',
			dns_mode TEXT NOT NULL,
			is_direct INTEGER NOT NULL DEFAULT 0,
			upload INTEGER NOT NULL DEFAULT 0,
			download INTEGER NOT NULL DEFAULT 0,
			hit_count INTEGER NOT NULL DEFAULT 0,
			UNIQUE(backend_id, day_start, day_end, dimension, label, secondary_label, dns_mode, is_direct)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_daily_dim_time ON traffic_daily (dimension, day_start, day_end);`,
		`CREATE INDEX IF NOT EXISTS idx_daily_backend_dim_time ON traffic_daily (backend_id, dimension, day_start, day_end);`,
		`CREATE TABLE IF NOT EXISTS rule_catalog (
			backend_id INTEGER NOT NULL REFERENCES backends(id) ON DELETE CASCADE,
			rule_type TEXT NOT NULL,
			payload TEXT NOT NULL,
			proxy TEXT NOT NULL,
			rule_index INTEGER NOT NULL DEFAULT 0,
			size INTEGER NOT NULL DEFAULT -1,
			disabled INTEGER NOT NULL DEFAULT 0,
			active INTEGER NOT NULL DEFAULT 1,
			raw_hit INTEGER NOT NULL DEFAULT 0,
			raw_miss INTEGER NOT NULL DEFAULT 0,
			last_hit_at INTEGER NOT NULL DEFAULT 0,
			last_miss_at INTEGER NOT NULL DEFAULT 0,
			updated_at INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (backend_id, rule_type, payload, proxy)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_rule_catalog_backend_active ON rule_catalog (backend_id, active);`,
		`CREATE TABLE IF NOT EXISTS rule_hit_buckets (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			backend_id INTEGER NOT NULL REFERENCES backends(id) ON DELETE CASCADE,
			bucket_start INTEGER NOT NULL,
			bucket_end INTEGER NOT NULL,
			rule_type TEXT NOT NULL,
			payload TEXT NOT NULL,
			proxy TEXT NOT NULL,
			hit_count INTEGER NOT NULL DEFAULT 0,
			miss_count INTEGER NOT NULL DEFAULT 0,
			last_hit_at INTEGER NOT NULL DEFAULT 0,
			UNIQUE(backend_id, bucket_start, bucket_end, rule_type, payload, proxy)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_rule_buckets_time ON rule_hit_buckets (bucket_start, bucket_end);`,
		`CREATE INDEX IF NOT EXISTS idx_rule_buckets_backend_time ON rule_hit_buckets (backend_id, bucket_start, bucket_end);`,
		`CREATE TABLE IF NOT EXISTS rule_hit_daily (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			backend_id INTEGER NOT NULL REFERENCES backends(id) ON DELETE CASCADE,
			day_start INTEGER NOT NULL,
			day_end INTEGER NOT NULL,
			rule_type TEXT NOT NULL,
			payload TEXT NOT NULL,
			proxy TEXT NOT NULL,
			hit_count INTEGER NOT NULL DEFAULT 0,
			miss_count INTEGER NOT NULL DEFAULT 0,
			last_hit_at INTEGER NOT NULL DEFAULT 0,
			UNIQUE(backend_id, day_start, day_end, rule_type, payload, proxy)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_rule_daily_time ON rule_hit_daily (day_start, day_end);`,
		`CREATE INDEX IF NOT EXISTS idx_rule_daily_backend_time ON rule_hit_daily (backend_id, day_start, day_end);`,
		`CREATE TABLE IF NOT EXISTS match_records (
			backend_id INTEGER NOT NULL REFERENCES backends(id) ON DELETE CASCADE,
			host TEXT NOT NULL,
			process TEXT NOT NULL DEFAULT '',
			last_outbound TEXT NOT NULL DEFAULT '',
			last_dst_ip TEXT NOT NULL DEFAULT '',
			dns_mode TEXT NOT NULL DEFAULT '',
			first_seen INTEGER NOT NULL,
			last_seen INTEGER NOT NULL,
			hit_count INTEGER NOT NULL DEFAULT 0,
			upload INTEGER NOT NULL DEFAULT 0,
			download INTEGER NOT NULL DEFAULT 0,
			status TEXT NOT NULL DEFAULT 'pending',
			updated_at INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (backend_id, host, process)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_match_records_status_last ON match_records (status, last_seen DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_match_records_backend_status ON match_records (backend_id, status);`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	if err := s.migrateTrafficDailyIfNeededLocked(); err != nil {
		return err
	}
	if err := s.backfillMatchRecordsIfEmptyLocked(); err != nil {
		return err
	}
	if err := s.migrateTrafficBucketsIfNeededLocked(); err != nil {
		return err
	}
	return s.compactLegacyMinuteBucketsLocked()
}

func (s *Storage) tableHasColumnLocked(tableName, colName string) (bool, error) {
	rows, err := s.db.Query("PRAGMA table_info(" + tableName + ");")
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, typ string
		var notNull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == colName {
			return true, nil
		}
	}
	return false, rows.Err()
}

// migrateTrafficBucketsIfNeededLocked upgrades legacy traffic_buckets tables by dropping
// high-cardinality/unused columns (destination_ip, chains_json, network), replacing chains_json
// with a 1-byte is_direct flag, compacting all rows into hourly buckets, and enabling
// incremental auto-vacuum with a one-time VACUUM to immediately reclaim disk space.
func (s *Storage) migrateTrafficBucketsIfNeededLocked() error {
	hasIsDirect, err := s.tableHasColumnLocked("traffic_buckets", "is_direct")
	if err != nil {
		return err
	}
	hasChains, err := s.tableHasColumnLocked("traffic_buckets", "chains_json")
	if err != nil {
		return err
	}
	if hasIsDirect && !hasChains {
		return nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`
		CREATE TABLE traffic_buckets_v2 (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			backend_id INTEGER NOT NULL REFERENCES backends(id) ON DELETE CASCADE,
			bucket_start INTEGER NOT NULL,
			bucket_end INTEGER NOT NULL,
			source_ip TEXT NOT NULL,
			host TEXT NOT NULL,
			process TEXT NOT NULL,
			outbound TEXT NOT NULL,
			is_direct INTEGER NOT NULL DEFAULT 0,
			rule_group TEXT NOT NULL,
			dns_mode TEXT NOT NULL,
			upload INTEGER NOT NULL DEFAULT 0,
			download INTEGER NOT NULL DEFAULT 0,
			hit_count INTEGER NOT NULL DEFAULT 1,
			UNIQUE(backend_id, bucket_start, bucket_end, source_ip, host, process, outbound, is_direct, rule_group, dns_mode)
		);
	`); err != nil {
		return err
	}

	directExpr := `CASE WHEN UPPER(outbound) = 'DIRECT' THEN 1 ELSE 0 END`
	if hasChains {
		directExpr = `CASE WHEN UPPER(outbound) = 'DIRECT' OR LOWER(chains_json) LIKE '%"direct"%' THEN 1 ELSE 0 END`
	} else if hasIsDirect {
		directExpr = `is_direct`
	}

	if _, err := tx.Exec(`
		INSERT INTO traffic_buckets_v2 (
			backend_id, bucket_start, bucket_end,
			source_ip, host, process, outbound, is_direct, rule_group, dns_mode,
			upload, download, hit_count
		)
		SELECT
			backend_id,
			(bucket_start / 3600000) * 3600000 AS bs,
			((bucket_start / 3600000) * 3600000) + 3600000 AS be,
			source_ip, host, process, outbound,
			` + directExpr + ` AS is_dir,
			rule_group, dns_mode,
			SUM(upload), SUM(download), SUM(hit_count)
		FROM traffic_buckets
		GROUP BY backend_id, bs, be, source_ip, host, process, outbound, is_dir, rule_group, dns_mode;
	`); err != nil {
		return err
	}

	postStmts := []string{
		`DROP TABLE traffic_buckets;`,
		`ALTER TABLE traffic_buckets_v2 RENAME TO traffic_buckets;`,
		`CREATE INDEX IF NOT EXISTS idx_buckets_time ON traffic_buckets (bucket_start, bucket_end);`,
		`CREATE INDEX IF NOT EXISTS idx_buckets_backend_time ON traffic_buckets (backend_id, bucket_start, bucket_end);`,
	}
	for _, stmt := range postStmts {
		if _, err := tx.Exec(stmt); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}

	// Switch legacy database to incremental auto-vacuum and reclaim space immediately.
	_, _ = s.db.Exec("PRAGMA auto_vacuum = INCREMENTAL;")
	_, _ = s.db.Exec("VACUUM;")
	_, _ = s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE);")
	return nil
}

// compactLegacyMinuteBucketsLocked collapses any remaining sub-hour buckets in traffic_buckets
// or rule_hit_buckets into 1-hour buckets on startup so all stored detail data is uniformly hourly.
func (s *Storage) compactLegacyMinuteBucketsLocked() error {
	removed, err := s.compactSubHourBucketsLocked()
	if err != nil {
		return err
	}
	if removed > 0 {
		_, _ = s.db.Exec("PRAGMA incremental_vacuum(512);")
		_, _ = s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE);")
	}
	return nil
}

func (s *Storage) migrateTrafficDailyIfNeededLocked() error {
	rows, err := s.db.Query("PRAGMA table_info(traffic_daily);")
	if err != nil {
		return err
	}
	hasIsDirect := false
	for rows.Next() {
		var cid int
		var name, typ string
		var notNull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
			_ = rows.Close()
			return err
		}
		if name == "is_direct" {
			hasIsDirect = true
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()

	if hasIsDirect {
		return nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	migStmts := []string{
		`CREATE TABLE traffic_daily_v2 (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			backend_id INTEGER NOT NULL REFERENCES backends(id) ON DELETE CASCADE,
			day_start INTEGER NOT NULL,
			day_end INTEGER NOT NULL,
			dimension TEXT NOT NULL,
			label TEXT NOT NULL,
			secondary_label TEXT NOT NULL DEFAULT '',
			dns_mode TEXT NOT NULL,
			is_direct INTEGER NOT NULL DEFAULT 0,
			upload INTEGER NOT NULL DEFAULT 0,
			download INTEGER NOT NULL DEFAULT 0,
			hit_count INTEGER NOT NULL DEFAULT 0,
			UNIQUE(backend_id, day_start, day_end, dimension, label, secondary_label, dns_mode, is_direct)
		);`,
		`INSERT INTO traffic_daily_v2 (backend_id, day_start, day_end, dimension, label, secondary_label, dns_mode, is_direct, upload, download, hit_count)
		SELECT backend_id, day_start, day_end, dimension, label, secondary_label, dns_mode,
			CASE WHEN dimension = 'outbound' AND UPPER(label) = 'DIRECT' THEN 1 ELSE 0 END,
			upload, download, hit_count
		FROM traffic_daily;`,
		`DROP TABLE traffic_daily;`,
		`ALTER TABLE traffic_daily_v2 RENAME TO traffic_daily;`,
		`CREATE INDEX IF NOT EXISTS idx_daily_dim_time ON traffic_daily (dimension, day_start, day_end);`,
		`CREATE INDEX IF NOT EXISTS idx_daily_backend_dim_time ON traffic_daily (backend_id, dimension, day_start, day_end);`,
		`DELETE FROM traffic_daily WHERE day_start >= COALESCE((SELECT (MIN(bucket_start) / 86400000) * 86400000 FROM traffic_buckets), 9223372036854775807);`,
	}
	for _, stmt := range migStmts {
		if _, err := tx.Exec(stmt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Storage) LoadAppConfig() (*config.AppConfig, error) {
	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	if s.readDB == nil {
		return nil, sql.ErrConnDone
	}

	var raw string
	err := s.readDB.QueryRow(`SELECT value FROM app_settings WHERE key = 'app_config'`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	cfg := config.DefaultAppConfig()
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil, err
	}
	cfg.Normalize()
	return &cfg, nil
}

func (s *Storage) SaveAppConfig(cfg config.AppConfig) error {
	cfg.Normalize()
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	nowMs := time.Now().UnixMilli()

	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, err = s.db.Exec(
		`INSERT INTO app_settings (key, value, updated_at) VALUES ('app_config', ?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		string(raw), nowMs,
	)
	return err
}

func (s *Storage) ListBackends() ([]BackendRecord, error) {
	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	if s.readDB == nil {
		return nil, sql.ErrConnDone
	}
	rows, err := s.readDB.Query(`SELECT id, name, url, secret, enabled, is_managed FROM backends ORDER BY is_managed DESC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []BackendRecord
	for rows.Next() {
		var r BackendRecord
		var en, managed int
		if err := rows.Scan(&r.ID, &r.Name, &r.URL, &r.Secret, &en, &managed); err != nil {
			return nil, err
		}
		r.Enabled = en != 0
		r.IsManaged = managed != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Storage) UpsertManagedBackend(name, rawURL, secret string) (BackendRecord, error) {
	cleanName := strings.TrimSpace(name)
	cleanURL := strings.TrimRight(strings.TrimSpace(rawURL), "/")
	cleanSecret := strings.TrimSpace(secret)
	nowMs := time.Now().UnixMilli()

	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	var id int64
	err := s.db.QueryRow(`SELECT id FROM backends WHERE is_managed = 1 ORDER BY id ASC LIMIT 1`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		res, err := s.db.Exec(
			`INSERT INTO backends (name, url, secret, enabled, is_managed, created_at, updated_at) VALUES (?, ?, ?, 1, 1, ?, ?)`,
			cleanName, cleanURL, cleanSecret, nowMs, nowMs,
		)
		if err != nil {
			return BackendRecord{}, err
		}
		newID, err := res.LastInsertId()
		if err != nil {
			return BackendRecord{}, err
		}
		return BackendRecord{
			ID:        newID,
			Name:      cleanName,
			URL:       cleanURL,
			Secret:    cleanSecret,
			Enabled:   true,
			IsManaged: true,
		}, nil
	}
	if err != nil {
		return BackendRecord{}, err
	}

	if _, err := s.db.Exec(
		`UPDATE backends SET name = ?, url = ?, secret = ?, enabled = 1, updated_at = ? WHERE id = ?`,
		cleanName, cleanURL, cleanSecret, nowMs, id,
	); err != nil {
		return BackendRecord{}, err
	}
	return BackendRecord{
		ID:        id,
		Name:      cleanName,
		URL:       cleanURL,
		Secret:    cleanSecret,
		Enabled:   true,
		IsManaged: true,
	}, nil
}

func (s *Storage) CreateBackend(name, rawURL, secret string, enabled bool) (BackendRecord, error) {
	cleanName := strings.TrimSpace(name)
	cleanURL := strings.TrimRight(strings.TrimSpace(rawURL), "/")
	cleanSecret := strings.TrimSpace(secret)
	if cleanName == "" || cleanURL == "" {
		return BackendRecord{}, errors.New("backend name and URL cannot be empty")
	}
	nowMs := time.Now().UnixMilli()
	en := 0
	if enabled {
		en = 1
	}

	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	res, err := s.db.Exec(
		`INSERT INTO backends (name, url, secret, enabled, is_managed, created_at, updated_at) VALUES (?, ?, ?, ?, 0, ?, ?)`,
		cleanName, cleanURL, cleanSecret, en, nowMs, nowMs,
	)
	if err != nil {
		return BackendRecord{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return BackendRecord{}, err
	}
	return BackendRecord{
		ID:        id,
		Name:      cleanName,
		URL:       cleanURL,
		Secret:    cleanSecret,
		Enabled:   enabled,
		IsManaged: false,
	}, nil
}

func (s *Storage) DeleteBackend(id int64) error {
	s.lifecycleMu.RLock()
	defer s.lifecycleMu.RUnlock()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, err := s.db.Exec(`DELETE FROM backends WHERE id = ? AND is_managed = 0`, id)
	return err
}
