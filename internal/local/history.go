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
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
	ID       int64  `json:"id"`
	When     string `json:"created"`
	Via      string `json:"via"`
	Kind     string `json:"action"`
	Output   string `json:"output"`
	Prompt   string `json:"prompt,omitempty"`
	Hash     string `json:"sha256"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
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
	tx, e := db.Begin()
	if e != nil {
		return 0, e
	}
	defer tx.Rollback()
	result, e := tx.Exec("INSERT INTO images (created,via,kind,file,prompt,hash,width,height) VALUES(?,?,?,?,?,?,?,?)",
		time.Now().Format(time.RFC3339), r.Via, r.Kind, r.Output, r.Prompt, r.Hash, r.Width, r.Height)
	if e != nil {
		return 0, e
	}
	id, e := result.LastInsertId()
	if e != nil {
		return 0, e
	}
	if r.Provider != "" {
		// Keep the original images table usable by older portable versions.
		if _, e = tx.Exec("CREATE TABLE IF NOT EXISTS image_api (image_id INTEGER PRIMARY KEY, provider TEXT NOT NULL, model TEXT NOT NULL)"); e != nil {
			return 0, e
		}
		if _, e = tx.Exec("INSERT INTO image_api VALUES(?,?,?)", id, r.Provider, r.Model); e != nil {
			return 0, e
		}
	}
	return id, tx.Commit()
}
func History(dir string, id int64, limit int) ([]Record, error) {
	data := make([]Record, 0)
	db, e := database(dir, false)
	if e != nil {
		return nil, e
	}
	if db != nil {
		defer db.Close()
		var hasAPI bool
		if e = db.QueryRow("SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='image_api')").Scan(&hasAPI); e != nil {
			return nil, e
		}
		extra := "'','' FROM images"
		if hasAPI {
			extra = "coalesce(provider,''),coalesce(model,'') FROM images LEFT JOIN image_api ON id=image_id"
		}
		rows, e := db.Query("SELECT id,created,via,kind,file,prompt,hash,width,height,"+extra+" WHERE ?=0 OR id=? ORDER BY id DESC LIMIT ?", id, id, limit)
		if e != nil {
			return nil, e
		}
		defer rows.Close()
		for rows.Next() {
			var r Record
			if e = rows.Scan(&r.ID, &r.When, &r.Via, &r.Kind, &r.Output, &r.Prompt, &r.Hash, &r.Width, &r.Height, &r.Provider, &r.Model); e != nil {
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
