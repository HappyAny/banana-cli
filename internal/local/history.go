// SPDX-License-Identifier: GPL-3.0-only
package local

import (
	"database/sql"
	"errors"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
	"time"
)

type Record struct {
	ID     int64  `json:"id"`
	When   string `json:"created"`
	Via    string `json:"via"`
	Kind   string `json:"action"`
	Output string `json:"output"`
	Prompt string `json:"prompt,omitempty"`
	Hash   string `json:"sha256"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

const table = `CREATE TABLE IF NOT EXISTS images (
 id INTEGER PRIMARY KEY, created TEXT NOT NULL, via TEXT NOT NULL, kind TEXT NOT NULL,
 file TEXT NOT NULL, prompt TEXT NOT NULL, hash TEXT NOT NULL, width INTEGER NOT NULL, height INTEGER NOT NULL)`

func database(dir string, create bool) (*sql.DB, error) {
	path := filepath.Join(dir, "history.db")
	if !create {
		if _, e := os.Stat(path); os.IsNotExist(e) {
			return nil, nil
		} else if e != nil {
			return nil, e
		}
	} else if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	db, e := sql.Open("sqlite", path)
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	if _, e = db.Exec("PRAGMA busy_timeout=5000"); e == nil && create {
		_, e = db.Exec(table)
	}
	if e != nil {
		db.Close()
		return nil, e
	}
	return db, nil
}
func RecordImage(dir string, r Record) (int64, error) {
	db, e := database(dir, true)
	if e != nil {
		return 0, e
	}
	defer db.Close()
	result, e := db.Exec("INSERT INTO images (created,via,kind,file,prompt,hash,width,height) VALUES(?,?,?,?,?,?,?,?)",
		time.Now().Format(time.RFC3339), r.Via, r.Kind, r.Output, r.Prompt, r.Hash, r.Width, r.Height)
	if e != nil {
		return 0, e
	}
	return result.LastInsertId()
}
func History(dir string, id int64, limit int) ([]Record, error) {
	data := make([]Record, 0)
	db, e := database(dir, false)
	if e != nil {
		return nil, e
	}
	if db != nil {
		defer db.Close()
		rows, e := db.Query("SELECT id,created,via,kind,file,prompt,hash,width,height FROM images WHERE ?=0 OR id=? ORDER BY id DESC LIMIT ?", id, id, limit)
		if e != nil {
			return nil, e
		}
		defer rows.Close()
		for rows.Next() {
			var r Record
			if e = rows.Scan(&r.ID, &r.When, &r.Via, &r.Kind, &r.Output, &r.Prompt, &r.Hash, &r.Width, &r.Height); e != nil {
				return nil, e
			}
			data = append(data, r)
		}
		if rows.Err() != nil {
			return nil, rows.Err()
		}
	}
	if id != 0 && len(data) == 0 {
		return nil, errors.New("没有找到这条历史记录")
	}
	return data, nil
}
