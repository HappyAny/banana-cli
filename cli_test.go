// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func isolated(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("BANANA_HOME", filepath.Join(dir, "用户 配置"))
	t.Setenv("BANANA_AGY", filepath.Join(dir, "absent.exe"))
	t.Setenv("GEMINI_API_KEY", "")
	return dir
}

func invoke(t *testing.T, want int, input string, args ...string) string {
	t.Helper()
	var out, err bytes.Buffer
	rc := run(context.Background(), args, strings.NewReader(input), &out, &err, nil)
	if rc != want {
		t.Fatalf("args=%v, want %d got %d stdout=%s stderr=%s", args, want, rc, out.String(), err.String())
	}
	if want != 0 {
		return err.String()
	}
	return out.String()
}

func TestOfflineCommands(t *testing.T) {
	dir := isolated(t)
	invoke(t, 0, "", "--help")
	invoke(t, 0, "", "version")
	invoke(t, 0, "", "doctor", "--json")
	result := invoke(t, 0, "", "draw", "黄昏的海", "--ratio", "16:9", "--dry-run", "--json", "-o", filepath.Join(dir, "海.png"))
	var p map[string]any
	if json.Unmarshal([]byte(result), &p) != nil || p["via"] != "agy" || p["dry_run"] != true || strings.Contains(result, "黄昏") {
		t.Fatal(result)
	}
	invoke(t, 2, "", "draw", "x", "--via", "api")
	invoke(t, 2, "", "edit", "没图")
	invoke(t, 2, "", "draw", "x", "--ratio", "11:13", "--dry-run")
	invoke(t, 2, "", "draw", "x", "--transparent", "-o", "x.jpg", "--dry-run")
	invoke(t, 2, "", "draw", "x", "--size", "64K")
	invoke(t, 2, "", "draw", "x", "--dry-run", "--via", "other")
	invoke(t, 1, "", "draw", "x", "-o", filepath.Join(dir, "none.png"))
	if _, err := os.Stat(os.Getenv("BANANA_HOME")); !os.IsNotExist(err) {
		t.Fatal("unexpected local state")
	}
}
func TestNoSilentPayment(t *testing.T) {
	isolated(t)
	t.Setenv("GEMINI_API_KEY", "fake-key-for-unit-test")
	v := invoke(t, 1, "", "draw", "no fallback", "--json")
	if !strings.Contains(v, "agy") || strings.Contains(v, "fake-key") {
		t.Fatal(v)
	}
	invoke(t, 2, "", "draw", "test", "--via", "api", "--json")
	invoke(t, 2, "", "batch", "no-file", "--via", "agy")
}
