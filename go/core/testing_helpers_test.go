package core

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func newTestDatabase(t *testing.T) *sql.DB {
	t.Helper()
	database, err := openDatabase(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	if err := bringSchemaUpToDate(database); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	return database
}

func mustExec(t *testing.T, runner sqlRunner, query string, arguments ...any) {
	t.Helper()
	if _, err := runner.Exec(query, arguments...); err != nil {
		t.Fatalf("%v\n%s", err, query)
	}
}

func must[Value any](t *testing.T) func(Value, error) Value {
	return func(value Value, err error) Value {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
}
