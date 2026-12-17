// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func pngData(c uint8) []byte {
	im := image.NewNRGBA(image.Rect(0, 0, 16, 9))
	im.SetNRGBA(1, 1, color.NRGBA{R: c, G: 30, A: 255})
	var b bytes.Buffer
	if png.Encode(&b, im) != nil {
		panic("PNG")
	}
	return b.Bytes()
}
func mustWrite(t *testing.T, path string, b []byte) {
	t.Helper()
	if e := os.WriteFile(path, b, 0600); e != nil {
		t.Fatal(e)
	}
}

// The Go test executable doubles as a black-box CLI fixture in a child process.
// Without the opt-in sentinel it always behaves as a normal test binary.
func TestMain(m *testing.M) {
	if v := os.Getenv("BANANA_TEST_AGENT"); v != "" && len(os.Args) > 1 {
		args := os.Args[1:]
		if os.Getenv("GEMINI_API_KEY") != "" || os.Getenv("BANANA_API_KEY_TEST") != "" || os.Getenv("BANANA_HOME") != "" || slices.Contains(args, "--dangerously-skip-permissions") {
			os.Exit(3)
		}
		switch args[0] {
		case "login":
			if len(args) != 2 || args[1] != "--no-browser" {
				os.Exit(5)
			}
			fmt.Print("fake sign-in")
			return
		case "--version":
			fmt.Print("1.5.32")
			return
		case "-p":
		default:
			os.Exit(4)
		}
		for _, flag := range []string{"--settings", "--print-timeout", "--disable-slash-commands", "--json-schema", "--output-format"} {
			if !slices.Contains(args, flag) {
				os.Exit(11)
			}
		}
		schema, e := os.ReadFile("result-schema.json")
		if e != nil || !json.Valid(schema) {
			os.Exit(12)
		}
		if v == "quota" {
			fmt.Fprintln(os.Stderr, "resource_exhausted PRIVATE_MARKER")
			os.Exit(20)
		}
		if v == "preference" && (!strings.Contains(args[1], `"preferred_image_model":"gemini-3-pro-image"`) || slices.Contains(args, "--model")) {
			os.Exit(17)
		}
		if v == "timeout" {
			time.Sleep(12 * time.Second)
		}
		if v == "login" {
			fmt.Print(`{"status":"ERROR","error":"authentication required"}`)
			return
		}
		if v == "empty" {
			fmt.Print(`{"status":"SUCCESS","response":"ok"}`)
			return
		}
		if v == "edit" {
			b, _ := os.ReadFile("ref-01.png")
			if !bytes.Equal(b, pngData(31)) || !strings.Contains(args[1], "明亮") || !strings.Contains(args[1], `"edit":true`) {
				os.Exit(13)
			}
		}
		if v == "multi" {
			for _, file := range []string{"ref-01.png", "ref-02.png"} {
				if _, e := os.Stat(file); e != nil {
					os.Exit(14)
				}
			}
		}
		file := "out.png"
		if v == "outside" {
			file = os.Getenv("BANANA_TEST_FORBIDDEN")
		} else {
			data := pngData(31)
			if v == "multi" {
				data = pngData(65)
			}
			if v == "edit" {
				data = pngData(80)
			}
			if v == "bad" {
				data = []byte("not an image")
			}
			if e := os.WriteFile(file, data, 0600); e != nil {
				os.Exit(15)
			}
		}
		_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"conversation_id": "test-01", "status": "SUCCESS", "structured_output": map[string]string{"path": file}})
		return
	}
	os.Exit(m.Run())
}
func useAgent(t *testing.T) string {
	dir := isolated(t)
	t.Setenv("BANANA_API_KEY_TEST", "dummy-secret-relay")
	self, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	t.Setenv("BANANA_AGY", self)
	t.Setenv("BANANA_TEST_AGENT", "ok")
	t.Setenv("GEMINI_API_KEY", "pretend-key-only")
	return dir
}
func TestAgentOutputAndHistory(t *testing.T) {
	dir := useAgent(t)
	if !strings.Contains(invoke(t, 0, "", "login", "--no-browser"), "fake sign-in") {
		t.Fatal("login")
	}
	if !strings.Contains(invoke(t, 0, "", "doctor", "--json"), "1.5.32") {
		t.Fatal("doctor")
	}
	file := filepath.Join(dir, "中文 空格", "猫.png")
	prompt := "黄昏下的猫 & \"游戏\""
	s := invoke(t, 0, "", "draw", prompt, "--transparent", "--ratio", "16:9", "--json", "-o", file)
	var o outcome
	if json.Unmarshal([]byte(s), &o) != nil || o.Output != file || o.ID != 1 || o.Width != 16 || o.Height != 9 || o.Via != "agy" {
		t.Fatal(s)
	}
	if b, _ := os.ReadFile(file); !bytes.Equal(b, pngData(31)) {
		t.Fatal("image mismatch")
	}
	if s = invoke(t, 0, "", "history", "show", "1", "--json"); strings.Contains(s, "黄昏") || !strings.Contains(s, o.SHA) {
		t.Fatal(s)
	}
	invoke(t, 2, "", "draw", "x", "-o", file)
	invoke(t, 2, "", "edit", file, "x", "-o", file, "--force")
	invoke(t, 0, "", "config", "set", "store_prompts", "true")
	t.Setenv("BANANA_TEST_AGENT", "edit")
	next := filepath.Join(dir, "新.png")
	invoke(t, 0, "", "edit", "--from", "1", "更明亮", "-o", next)
	s = invoke(t, 0, "", "history", "show", "2")
	if !strings.Contains(s, "更明亮") {
		t.Fatal(s)
	}
	t.Setenv("BANANA_TEST_AGENT", "multi")
	invoke(t, 0, "", "draw", "mix", "-i", file, "-i", next, "-o", filepath.Join(dir, "mix.png"), "--no-history")
	t.Setenv("BANANA_TEST_AGENT", "unchanged")
	invoke(t, 1, "", "edit", file, "change", "-o", filepath.Join(dir, "unchanged.png"))
	mustWrite(t, file, pngData(33))
	invoke(t, 1, "", "edit", "--from", "1", "修改", "-o", filepath.Join(dir, "stop.png"))
	if s = invoke(t, 0, "", "history", "--json"); strings.Contains(s, "mix.png") {
		t.Fatal(s)
	}
}
func TestAgentFailureBoundaries(t *testing.T) {
	dir := useAgent(t)
	x := filepath.Join(dir, "private.png")
	mustWrite(t, x, pngData(54))
	t.Setenv("BANANA_TEST_FORBIDDEN", x)
	p := filepath.Join(dir, "out.png")
	for _, mode := range []string{"quota", "login", "bad", "outside", "empty", "timeout"} {
		t.Setenv("BANANA_TEST_AGENT", mode)
		code := 1
		if mode == "timeout" {
			code = 124
		}
		s := invoke(t, code, "", "draw", "test", "--json", "--timeout", "1s", "-o", p)
		if strings.Contains(s, "PRIVATE_MARKER") || !json.Valid([]byte(s)) {
			t.Fatal(s)
		}
		if _, e := os.Stat(p); !os.IsNotExist(e) {
			t.Fatal("unexpected output")
		}
	}
	if s := invoke(t, 0, "", "history", "--json"); strings.TrimSpace(s) != "[]" {
		t.Fatal(s)
	}
}
