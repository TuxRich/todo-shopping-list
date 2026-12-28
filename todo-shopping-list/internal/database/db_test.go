package database

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// A database from before statuses existed must gain them without losing which
// tasks were done, and starting again on it must change nothing.
func TestStatusMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE TABLE todo_lists (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, category_id INTEGER,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE todo_items (id INTEGER PRIMARY KEY AUTOINCREMENT, list_id INTEGER NOT NULL, title TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '', completed BOOLEAN NOT NULL DEFAULT 0, deadline TEXT, date_start TEXT, date_end TEXT,
			sort_order INTEGER NOT NULL DEFAULT 0, created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
		`INSERT INTO todo_lists (name) VALUES ('Jobs')`,
		`INSERT INTO todo_items (list_id, title, completed) VALUES (1, 'Open', 0), (1, 'Finished', 1)`,
	} {
		if _, err := old.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	old.Close()

	for start, want := range []map[string]string{
		{"Open": TodoTodo, "Finished": TodoDone},
		{"Open": TodoInProgress, "Finished": TodoDone},
	} {
		db, err := New(path)
		if err != nil {
			t.Fatal(err)
		}
		items, err := db.GetTodoItems(1)
		if err != nil {
			t.Fatal(err)
		}
		if len(items) != len(want) {
			t.Errorf("start %d: got %d items, want %d", start+1, len(items), len(want))
		}
		for _, item := range items {
			if item.Status != want[item.Title] {
				t.Errorf("start %d: %s is %q, want %q", start+1, item.Title, item.Status, want[item.Title])
			}
		}
		if err := db.SetTodoItemStatus(1, TodoInProgress); err != nil {
			t.Fatal(err)
		}
		db.Close()
	}
}
