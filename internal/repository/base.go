package repository

import (
	"database/sql"
	"fmt"
	"strings"

	_ "modernc.org/sqlite"
)

type Database struct {
	Conn *sql.DB
}

func NewDatabase(dbPath string) (*Database, error) {
	// Directory creation is handled in config validation

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}

	if err := db.Ping(); err != nil {
		return nil, err
	}

	// Performance Optimization: Enable WAL mode
	if _, err := db.Exec("PRAGMA journal_mode=WAL;"); err != nil {
		return nil, fmt.Errorf("failed to enable WAL mode: %w", err)
	}

	// Enable Foreign Keys
	if _, err := db.Exec("PRAGMA foreign_keys = ON;"); err != nil {
		return nil, fmt.Errorf("failed to enable foreign keys: %w", err)
	}

	return &Database{Conn: db}, nil
}

func (d *Database) Migrate() error {
	query := `
	CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		username TEXT NOT NULL UNIQUE,
		password_hash TEXT NOT NULL
	);

	CREATE TABLE IF NOT EXISTS posts (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT NOT NULL,
		slug TEXT NOT NULL UNIQUE,
		content TEXT NOT NULL,
		html_content TEXT,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		deleted_at DATETIME,
		status TEXT DEFAULT 'published'
	);

	CREATE TABLE IF NOT EXISTS settings (
		key TEXT PRIMARY KEY,
		value TEXT
	);

	CREATE TABLE IF NOT EXISTS tags (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE
	);

	CREATE TABLE IF NOT EXISTS post_tags (
		post_id INTEGER,
		tag_id INTEGER,
		PRIMARY KEY (post_id, tag_id),
		FOREIGN KEY (post_id) REFERENCES posts(id) ON DELETE CASCADE,
		FOREIGN KEY (tag_id) REFERENCES tags(id) ON DELETE CASCADE
	);

	INSERT OR IGNORE INTO settings (key, value) VALUES ('about', 'Welcome to my new website! Edit this text in the admin dashboard.');

	CREATE TABLE IF NOT EXISTS designs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT NOT NULL,
		slug TEXT NOT NULL UNIQUE,
		summary TEXT NOT NULL DEFAULT '',
		notes TEXT NOT NULL DEFAULT '',
		details TEXT NOT NULL DEFAULT '',
		file TEXT NOT NULL,
		cover TEXT NOT NULL DEFAULT '',
		spin TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'draft',
		featured INTEGER NOT NULL DEFAULT 0,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		deleted_at DATETIME
	);

	CREATE TABLE IF NOT EXISTS audit_logs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		action TEXT NOT NULL,
		details TEXT,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);
	`

	_, err := d.Conn.Exec(query)
	if err != nil {
		return err
	}

	// Migration for existing databases
	migrations := []string{
		`ALTER TABLE posts ADD COLUMN status TEXT DEFAULT 'published'`,
		`ALTER TABLE posts ADD COLUMN views INTEGER DEFAULT 0`,
		`ALTER TABLE posts ADD COLUMN html_content TEXT`,
		`ALTER TABLE posts ADD COLUMN summary TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE posts ADD COLUMN cover TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE posts ADD COLUMN stage TEXT NOT NULL DEFAULT 'early'`,
		`ALTER TABLE posts ADD COLUMN kind TEXT NOT NULL DEFAULT 'thought'`,
		// v1.1 and v1.2 used woodworking terms
		`UPDATE posts SET stage = 'early' WHERE stage = 'rough'`,
		`UPDATE posts SET stage = 'in progress' WHERE stage = 'sanded'`,
		`UPDATE OR IGNORE settings SET key = 'ideas' WHERE key = 'offcuts'`,
	}

	// ... existing migration loop ...
	for _, q := range migrations {
		_, err := d.Conn.Exec(q)
		if err != nil && !strings.Contains(err.Error(), "duplicate column name") {
			return fmt.Errorf("migration %q: %w", q, err)
		}
	}

	return nil
}
