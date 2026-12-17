// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestConversationBoundary(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	dir := filepath.Join(home, ".gemini", "antigravity-cli", "brain", "abc-01")
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(dir, "new.png")
	if e := os.WriteFile(file, []byte("test"), 0600); e != nil {
		t.Fatal(e)
	}
	work := t.TempDir()
	if _, e := artifact(work, "abc-01", file, time.Now()); e != nil {
		t.Fatal(e)
	}
	if _, e := artifact(work, "abc-02", file, time.Now()); e == nil {
		t.Fatal("wrong conversation")
	}
	if _, e := artifact(work, "abc-01", file, time.Now().Add(time.Minute)); e == nil {
		t.Fatal("stale picture")
	}
	if _, e := artifact(work, "..", file, time.Now()); e == nil {
		t.Fatal("invalid conversation")
	}
}
