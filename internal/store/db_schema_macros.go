package store

const macroGroupsTableSQL = `CREATE TABLE IF NOT EXISTS macro_groups (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE,
	is_default INTEGER NOT NULL DEFAULT 0,
	sort_order INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL DEFAULT (datetime('now')),
	updated_at TEXT NOT NULL DEFAULT (datetime('now'))
)`

const macrosTableSQL = `CREATE TABLE IF NOT EXISTS macros (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	command TEXT NOT NULL DEFAULT '',
	file_path TEXT NOT NULL DEFAULT '',
	shortcut TEXT,
	delay_ms INTEGER NOT NULL DEFAULT 0,
	group_id INTEGER NOT NULL DEFAULT 1 REFERENCES macro_groups(id) ON DELETE RESTRICT,
	sort_order INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL DEFAULT (datetime('now'))
)`
