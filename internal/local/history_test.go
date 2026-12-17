// SPDX-License-Identifier: GPL-3.0-only
package local

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestExistingHistory(t *testing.T) {
	dir := t.TempDir()
	db, e := sql.Open("sqlite", filepath.Join(dir, "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if _, e = db.Exec(table); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("INSERT INTO images VALUES(17,'2026-12-16','api','draw','old.png','','old-hash',16,9)"); e != nil {
		t.Fatal(e)
	}
	check := func() {
		rows, err := History(dir, 17, 1)
		if err != nil || len(rows) != 1 || rows[0].Provider != "" || rows[0].Model != "" || rows[0].Hash != "old-hash" {
			t.Fatalf("old row changed: %+v %v", rows, err)
		}
	}
	check()
	id, e := RecordImage(dir, Record{Kind: "draw", Via: "api", Provider: "relay", Model: "new-model", Hash: "new-hash"})
	if e != nil || id != 18 {
		t.Fatal(id, e)
	}
	check()
	rows, e := History(dir, 0, 20)
	if e != nil || len(rows) != 2 || rows[0].Model != "new-model" || rows[0].Provider != "relay" {
		t.Fatal(rows, e)
	}
	var count int
	if db.QueryRow("SELECT count(*) FROM images").Scan(&count) != nil || count != 2 {
		t.Fatal("old schema no longer readable")
	}
}
