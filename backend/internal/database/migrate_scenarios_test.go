package database

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func seedMigrationsUpTo(t *testing.T, dbPath string, maxVersion int) *DB {
	t.Helper()
	db, err := NewDB(dbPath)
	if err != nil {
		t.Fatalf("NewDB(%s) failed: %v", dbPath, err)
	}
	if _, err := db.conn.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    INTEGER PRIMARY KEY,
			desc       TEXT NOT NULL DEFAULT '',
			applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`); err != nil {
		_ = db.Close()
		t.Fatalf("create schema_migrations failed: %v", err)
	}
	for _, m := range migrations {
		if m.version > maxVersion {
			break
		}
		if err := db.applyMigration(m); err != nil {
			_ = db.Close()
			t.Fatalf("apply migration %d failed: %v", m.version, err)
		}
	}
	return db
}

func assertAllExpectedSchemaPresent(t *testing.T, db *DB) {
	t.Helper()
	expected := deriveExpectedSchema(migrations)
	stmts, addedTables, addedCols, err := db.schemaDiff(expected)
	if err != nil {
		t.Fatalf("schemaDiff failed: %v", err)
	}
	if len(stmts) > 0 {
		t.Fatalf("schema incomplete after Migrate: missing tables=%v missing columns=%v", addedTables, addedCols)
	}
	for _, tc := range []struct {
		table string
		col   string
	}{
		{"browser_profiles", "proxy_bind_error"},
		{"browser_cores", "core_backend"},
		{"browser_cores", "core_env"},
	} {
		if !sqliteColumnExists(t, db.GetConn(), tc.table, tc.col) {
			t.Fatalf("missing expected column %s.%s", tc.table, tc.col)
		}
	}
	var tableName string
	if err := db.GetConn().QueryRow(
		`SELECT name FROM sqlite_master WHERE type='table' AND name='browser_builtin_extension_superseded'`,
	).Scan(&tableName); err != nil {
		t.Fatalf("missing table browser_builtin_extension_superseded: %v", err)
	}
	applied, err := db.appliedMigrationVersions()
	if err != nil {
		t.Fatalf("appliedMigrationVersions failed: %v", err)
	}
	for _, v := range []int{33, 34, 35} {
		if !applied[v] {
			t.Fatalf("schema_migrations missing version %d", v)
		}
	}
}

func readSchemaVersion(t *testing.T, conn *sql.DB) int {
	t.Helper()
	var v int
	if err := conn.QueryRow(`PRAGMA schema_version`).Scan(&v); err != nil {
		t.Fatalf("read PRAGMA schema_version failed: %v", err)
	}
	return v
}

type migrationRow struct {
	version   int
	desc      string
	appliedAt string
}

func readMigrationRows(t *testing.T, conn *sql.DB) []migrationRow {
	t.Helper()
	rows, err := conn.Query(`SELECT version, desc, applied_at FROM schema_migrations ORDER BY version`)
	if err != nil {
		t.Fatalf("query schema_migrations failed: %v", err)
	}
	defer rows.Close()
	var out []migrationRow
	for rows.Next() {
		var r migrationRow
		if err := rows.Scan(&r.version, &r.desc, &r.appliedAt); err != nil {
			t.Fatalf("scan schema_migrations failed: %v", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate schema_migrations failed: %v", err)
	}
	return out
}

// buildProdDev34DB 构造 S2：线上库状态（迁移记到 34，其中 34 是 dev 的 Cloak 迁移；
// browser_cores 已有 core_backend/core_env；browser_profiles 缺 proxy_bind_error；
// browser_builtin_extension_superseded 表已存在）。
func buildProdDev34DB(t *testing.T, dbPath string) {
	t.Helper()
	db := seedMigrationsUpTo(t, dbPath, 33)
	defer db.Close()

	conn := db.GetConn()
	for _, stmt := range []string{
		`ALTER TABLE browser_cores ADD COLUMN core_backend TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE browser_cores ADD COLUMN core_env TEXT NOT NULL DEFAULT '[]'`,
		`INSERT INTO schema_migrations (version, desc) VALUES (34, '内核表添加后端类型与环境变量字段')`,
		`INSERT INTO browser_cores (core_id, core_name, core_path, is_default, core_backend, core_env)
		 VALUES ('cloak-1', 'Cloak Core', '/opt/cloak', 1, 'cloak', '["CLOAKBROWSER_CACHE=/tmp/c"]')`,
		`INSERT INTO browser_profiles (profile_id, profile_name, created_at, updated_at)
		 VALUES ('prof-1', 'Prod Profile', '2026-12-01 00:00:00', '2026-12-01 00:00:00')`,
	} {
		if _, err := conn.Exec(stmt); err != nil {
			t.Fatalf("seed S2 state (%s) failed: %v", stmt, err)
		}
	}
}

// buildUpstream199DB 构造 S3：上游 1.9.9 建的库（迁移记到 34，34 为 proxy_bind_error，无 Cloak 两列）。
func buildUpstream199DB(t *testing.T, dbPath string) {
	t.Helper()
	db := seedMigrationsUpTo(t, dbPath, 34)
	defer db.Close()

	conn := db.GetConn()
	for _, stmt := range []string{
		`INSERT INTO browser_cores (core_id, core_name, core_path, is_default)
		 VALUES ('fp-1', 'Upstream Core', '/opt/chrome', 1)`,
		`INSERT INTO browser_profiles (profile_id, profile_name, proxy_bind_error, created_at, updated_at)
		 VALUES ('prof-up', 'Upstream Profile', 'proxy deleted', '2026-12-18 00:00:00', '2026-12-18 00:00:00')`,
	} {
		if _, err := conn.Exec(stmt); err != nil {
			t.Fatalf("seed S3 state (%s) failed: %v", stmt, err)
		}
	}
}

// S1: 全新空库
func TestMigrateScenarioS1FreshEmptyDB(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "s1.db")
	db, info, err := OpenWithRecovery(dbPath, filepath.Join(dir, "backups"))
	if err != nil {
		t.Fatalf("OpenWithRecovery(S1) failed: %v", err)
	}
	defer db.Close()

	if info.Recovered {
		t.Fatalf("S1 unexpectedly triggered recovery rebuild: reason=%s", info.Reason)
	}
	assertAllExpectedSchemaPresent(t, db)
}

// S2: 线上库（记到 34，34 是 Cloak，有 Cloak 两列，无 proxy_bind_error）
func TestMigrateScenarioS2ProdDev34CloakDB(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "s2.db")
	buildProdDev34DB(t, dbPath)

	db, info, err := OpenWithRecovery(dbPath, filepath.Join(dir, "backups"))
	if err != nil {
		t.Fatalf("OpenWithRecovery(S2) failed: %v", err)
	}
	defer db.Close()

	if info.Recovered {
		t.Fatalf("S2 must not trigger recovery rebuild: reason=%s", info.Reason)
	}
	assertAllExpectedSchemaPresent(t, db)

	// 验证存量数据未丢失且新列可正常读写
	var backend, env string
	if err := db.GetConn().QueryRow(
		`SELECT core_backend, core_env FROM browser_cores WHERE core_id = 'cloak-1'`,
	).Scan(&backend, &env); err != nil {
		t.Fatalf("read preserved core row failed: %v", err)
	}
	if backend != "cloak" || env != `["CLOAKBROWSER_CACHE=/tmp/c"]` {
		t.Fatalf("preserved core row mutated: backend=%q env=%q", backend, env)
	}

	var profileName, bindErr string
	if err := db.GetConn().QueryRow(
		`SELECT profile_name, proxy_bind_error FROM browser_profiles WHERE profile_id = 'prof-1'`,
	).Scan(&profileName, &bindErr); err != nil {
		t.Fatalf("read preserved profile with proxy_bind_error failed: %v", err)
	}
	if profileName != "Prod Profile" || bindErr != "" {
		t.Fatalf("unexpected profile row: name=%q proxy_bind_error=%q", profileName, bindErr)
	}
}

// S3: 上游 1.9.9 建的库（34 = proxy_bind_error，无 Cloak 两列）
func TestMigrateScenarioS3Upstream199DB(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "s3.db")
	buildUpstream199DB(t, dbPath)

	db, info, err := OpenWithRecovery(dbPath, filepath.Join(dir, "backups"))
	if err != nil {
		t.Fatalf("OpenWithRecovery(S3) failed: %v", err)
	}
	defer db.Close()

	if info.Recovered {
		t.Fatalf("S3 must not trigger recovery rebuild: reason=%s", info.Reason)
	}
	assertAllExpectedSchemaPresent(t, db)

	// 验证存量 proxy_bind_error 与 Cloak 默认值
	var bindErr string
	if err := db.GetConn().QueryRow(
		`SELECT proxy_bind_error FROM browser_profiles WHERE profile_id = 'prof-up'`,
	).Scan(&bindErr); err != nil {
		t.Fatalf("read preserved proxy_bind_error failed: %v", err)
	}
	if bindErr != "proxy deleted" {
		t.Fatalf("proxy_bind_error = %q, want %q", bindErr, "proxy deleted")
	}

	var backend, env string
	if err := db.GetConn().QueryRow(
		`SELECT core_backend, core_env FROM browser_cores WHERE core_id = 'fp-1'`,
	).Scan(&backend, &env); err != nil {
		t.Fatalf("read core defaults failed: %v", err)
	}
	if backend != "" || env != "[]" {
		t.Fatalf("unexpected Cloak defaults: backend=%q env=%q", backend, env)
	}
}

// S4: 任何一种库跑两次迁移，第二次什么都不做
func TestMigrateScenarioS4SecondMigrateIsNoop(t *testing.T) {
	scenarios := []struct {
		name  string
		setup func(t *testing.T, dbPath string)
	}{
		{name: "S1_Fresh", setup: func(t *testing.T, dbPath string) {}},
		{name: "S2_ProdDev34", setup: buildProdDev34DB},
		{name: "S3_Upstream199", setup: buildUpstream199DB},
	}

	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			dir := t.TempDir()
			dbPath := filepath.Join(dir, sc.name+".db")
			sc.setup(t, dbPath)

			db, info, err := OpenWithRecovery(dbPath, filepath.Join(dir, "backups"))
			if err != nil {
				t.Fatalf("first OpenWithRecovery(%s) failed: %v", sc.name, err)
			}
			defer db.Close()
			if info.Recovered {
				t.Fatalf("%s unexpectedly triggered recovery rebuild", sc.name)
			}

			if db.HasPendingMigrations() {
				t.Fatalf("%s still reports pending migrations after first Migrate", sc.name)
			}

			schemaVerBefore := readSchemaVersion(t, db.GetConn())
			rowsBefore := readMigrationRows(t, db.GetConn())

			if err := db.Migrate(); err != nil {
				t.Fatalf("second Migrate(%s) failed: %v", sc.name, err)
			}

			schemaVerAfter := readSchemaVersion(t, db.GetConn())
			rowsAfter := readMigrationRows(t, db.GetConn())

			if schemaVerAfter != schemaVerBefore {
				t.Fatalf("%s second Migrate altered PRAGMA schema_version: %d -> %d", sc.name, schemaVerBefore, schemaVerAfter)
			}
			if len(rowsAfter) != len(rowsBefore) {
				t.Fatalf("%s second Migrate changed schema_migrations count: %d -> %d", sc.name, len(rowsBefore), len(rowsAfter))
			}
			for i := range rowsBefore {
				if rowsBefore[i] != rowsAfter[i] {
					t.Fatalf("%s second Migrate altered schema_migrations[%d]: %+v -> %+v", sc.name, i, rowsBefore[i], rowsAfter[i])
				}
			}
		})
	}
}
