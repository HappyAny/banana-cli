// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"banana-cli/internal/local"
	"banana-cli/internal/picture"
)

func TestPictureValidation(t *testing.T) {
	var b bytes.Buffer
	canvas := image.NewRGBA(image.Rect(0, 0, 8, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 8; x++ {
			canvas.Set(x, y, color.White)
		}
	}
	if e := png.Encode(&b, canvas); e != nil {
		t.Fatal(e)
	}
	img, e := picture.Prepare(b.Bytes(), "new.jpg", false)
	if e != nil || img.Format != "jpeg" || img.Width != 8 || img.Alpha {
		t.Fatal(e)
	}
	pngImg, e := picture.Prepare(img.Data, "new.png", false)
	if e != nil || pngImg.Format != "png" || !bytes.HasPrefix(pngImg.Data, []byte{137, 80, 78, 71}) {
		t.Fatal(e)
	}
	if _, e = picture.Prepare(b.Bytes(), "test.png", true); e == nil {
		t.Fatal("opaque output accepted")
	}
	if _, e = picture.Prepare(pngData(23), "test.jpeg", false); e == nil {
		t.Fatal("alpha discarded")
	}
	if _, e = picture.Prepare(b.Bytes()[:36], "test.png", false); e == nil {
		t.Fatal("partial image accepted")
	}
	dir := isolated(t)
	x := filepath.Join(dir, "a.png")
	mustWrite(t, x, pngData(11))
	if e = local.AtomicWrite(x, []byte("oops"), false); e == nil {
		t.Fatal("unexpected overwrite")
	}
	if b, _ := os.ReadFile(x); !bytes.Equal(b, pngData(11)) {
		t.Fatal("original image changed")
	}
	if _, e = picture.ReadArtifact(dir, "../outside.png"); e == nil {
		t.Fatal("traversal")
	}
}
func TestOptionsAndDiagnostics(t *testing.T) {
	dir := useAgent(t)
	invoke(t, 0, "", "config", "set", "logs", "true")
	invoke(t, 0, "", "config", "set", "history", "false")
	invoke(t, 0, "", "config", "set", "timeout", "45s")
	invoke(t, 0, "", "config", "set", "output_dir", dir)
	invoke(t, 1, "", "config", "set", "api_key", "not-valid")
	invoke(t, 1, "", "config", "set", "timeout", "0s")
	invoke(t, 1, "", "config", "set", "via", "unexpected")
	invoke(t, 2, "", "draw", "abc", "--timeout", "0s")
	invoke(t, 2, "", "draw", "abc", "-o", "NUL.png", "--dry-run")
	invoke(t, 2, "", "draw", "abc", "-o", "unsafe.png:secret.png", "--dry-run")
	result := invoke(t, 0, "", "draw", "secret-prompt", "--json")
	var r outcome
	if json.Unmarshal([]byte(result), &r) != nil || r.ID != 0 || !strings.HasPrefix(r.Output, dir) {
		t.Fatal(result)
	}
	log := filepath.Join(os.Getenv("BANANA_HOME"), "logs", time.Now().Format("2006-01-02")+".jsonl")
	data, e := os.ReadFile(log)
	if e != nil || !json.Valid(data) || bytes.Contains(data, []byte("secret-prompt")) || bytes.Contains(data, []byte("pretend-key-only")) || bytes.Contains(data, []byte("banana-")) {
		t.Fatal("unexpected log")
	}
	if _, e = os.Stat(filepath.Join(os.Getenv("BANANA_HOME"), "history.db")); !os.IsNotExist(e) {
		t.Fatal("unexpected history")
	}
}
func TestPortableExecutable(t *testing.T) {
	exe := os.Getenv("BANANA_TEST_EXE")
	if exe == "" {
		t.Skip("set BANANA_TEST_EXE to the compiled Windows executable")
	}
	dir := useAgent(t)
	run := func(input string, args ...string) string {
		t.Helper()
		cmd := exec.Command(exe, args...)
		cmd.Dir = dir
		cmd.Stdin = strings.NewReader(input)
		var log bytes.Buffer
		cmd.Stderr = &log
		b, e := cmd.Output()
		if e != nil {
			t.Fatal(args, e, log.String())
		}
		return string(b)
	}
	if strings.TrimSpace(run("", "version")) != "banana "+version {
		t.Fatal("version")
	}
	if !strings.Contains(run("", "--help"), "batch") {
		t.Fatal("help")
	}
	if s := run("", "doctor", "--json"); !strings.Contains(s, "1.5.32") {
		t.Fatal(s)
	}
	run("", "draw", "a", "--dry-run", "--json")
	if _, e := os.Stat(os.Getenv("BANANA_HOME")); !os.IsNotExist(e) {
		t.Fatal("dry run created state")
	}
	run("", "draw", "中文描述", "--ratio", "16:9", "--json", "-o", "中文 目录/初稿.png")
	t.Setenv("BANANA_TEST_AGENT", "edit")
	run("", "edit", "--from", "1", "更明亮", "--json", "-o", "中文 目录/定稿.png")
	if s := run("", "history", "show", "2", "--json"); !strings.Contains(s, "定稿.png") || strings.Contains(s, "明亮") {
		t.Fatal(s)
	}
	key := "not-a-real-credential"
	run(key, "login", "--via", "api", "--key-stdin", "--json")
	t.Setenv("GEMINI_API_KEY", "")
	if v, e := local.GetKey(os.Getenv("BANANA_HOME")); e != nil || v != key {
		t.Fatal("cross-process DPAPI")
	}
	run("", "logout", "--via", "api", "--yes")
	run("", "config", "set", "size", "2K")
	run("", "config", "set", "ratio", "16:9")
	run("", "provider", "add", "portable", "--type", "openai", "--base-url", "https://images.example/v1", "--model", "example/image-v2")
	run("", "provider", "use", "portable")
	t.Setenv(providerEnv(t, "portable"), "")
	run(key, "login", "--provider", "portable", "--key-stdin")
	if s := run("", "provider", "show", "portable", "--json"); !strings.Contains(s, "DPAPI") || strings.Contains(s, key) {
		t.Fatal("key source")
	}
	if s := run("", "draw", "测试", "--via", "api", "--dry-run", "--json"); !strings.Contains(s, "2048x1152") || !strings.Contains(s, "images.example/v1/images/generations") || !strings.Contains(s, "example/image-v2") {
		t.Fatal(s)
	}
	if s := run("", "edit", "中文 目录/初稿.png", "变色", "--provider", "portable", "--size", "1024x1536", "--dry-run"); !strings.Contains(s, "/v1/images/edits") || !strings.Contains(s, "1024x1536") {
		t.Fatal(s)
	}
	if s := run("", "draw", "测试", "--provider", "google", "--dry-run", "--json"); !strings.Contains(s, "generativelanguage.googleapis.com") || strings.Contains(s, "example/image-v2") {
		t.Fatal(s)
	}
	t.Setenv("BANANA_TEST_AGENT", "preference")
	if s := run("", "draw", "测试", "--model", "pro", "--json", "-o", "偏好.png"); !strings.Contains(s, "model_preference") || strings.Contains(s, `"model":`) {
		t.Fatal(s)
	}
	run("", "logout", "--provider", "portable", "--yes")
	run("", "provider", "remove", "portable")
}
