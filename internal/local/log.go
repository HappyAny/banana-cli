// SPDX-License-Identifier: GPL-3.0-only
package local

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// Keep raw provider text, prompts, credentials and local paths out of logs.
func Log(dir string, start time.Time, via, action string, ok bool) error {
	path := filepath.Join(dir, "logs")
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(path, start.Format("2006-01-02")+".jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewEncoder(f).Encode(map[string]any{"time": start.Format(time.RFC3339), "duration_ms": time.Since(start).Milliseconds(), "via": via, "action": action, "ok": ok})
}
