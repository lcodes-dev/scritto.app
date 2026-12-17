package core

import "testing"

func TestAnOlderBuildRefusesAProfileANewerOneUpdated(t *testing.T) {
	database := newTestDatabase(t)
	mustExec(t, database, "PRAGMA user_version = 9999")
	if err := bringSchemaUpToDate(database); err == nil {
		t.Fatal("an older build opened a newer profile")
	}
	var version int
	database.QueryRow("PRAGMA user_version").Scan(&version)
	expectEqual(t, version, 9999)
}
