// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestModelsAndDefaults(t *testing.T) {
	dir := isolated(t)
	// Config files from 0.1.0 have no model or provider fields.
	home := os.Getenv("BANANA_HOME")
	if e := os.MkdirAll(home, 0700); e != nil {
		t.Fatal(e)
	}
	mustWrite(t, filepath.Join(home, "config.toml"), []byte("via='agy'\ntimeout='40s'\nhistory=false\n"))
	if v := invoke(t, 0, "", "models", "--json"); !strings.Contains(v, "gemini-3.1-flash-image") || !strings.Contains(v, "gemini-nano-banana-3") {
		t.Fatal(v)
	}
	for k, v := range map[string]string{"model": "nb2", "size": "2k", "ratio": "16:9"} {
		invoke(t, 0, "", "config", "set", k, v)
	}
	if v := invoke(t, 0, "", "draw", "x", "--dry-run", "--json"); !strings.Contains(v, `"via":"agy"`) || strings.Contains(v, `"model":`) {
		t.Fatal(v)
	}
	if v := invoke(t, 0, "", "draw", "x", "--via", "api", "--dry-run", "--json"); !strings.Contains(v, `"model":"gemini-3.1-flash-image"`) || !strings.Contains(v, "2K") || !strings.Contains(v, "16:9") {
		t.Fatal(v)
	}
	if v := invoke(t, 0, "", "draw", "x", "--provider", "google", "--model", "nb3", "--size", "8K", "--ratio", "auto", "--transparent", "--dry-run", "--json"); !strings.Contains(v, "gemini-nano-banana-3") || strings.Contains(v, "16:9") {
		t.Fatal(v)
	}
	for _, opts := range [][]string{{"--size", "8K"}, {"--transparent"}, {"--model", "pro", "--ratio", "1:8"}, {"--model", "../escape"}, {"--size", "1536x1024"}, {"--quality", "high"}} {
		invoke(t, 2, "", append([]string{"draw", "x", "--via", "api", "--dry-run"}, opts...)...)
	}
	invoke(t, 1, "", "config", "set", "size", "3K")
	manifest := filepath.Join(dir, "jobs.jsonl")
	mustWrite(t, manifest, []byte(`{"prompt":"a","output":"a.png","model":"pro"}
{"prompt":"b","output":"b.png"}`))
	v := invoke(t, 0, "", "batch", manifest, "--via", "api", "--dry-run", "--model", "nb3", "--json")
	if !strings.Contains(v, "gemini-3-pro-image") || !strings.Contains(v, "gemini-nano-banana-3") {
		t.Fatal(v)
	}
}

func providerEnv(t *testing.T, name string) string {
	t.Helper()
	v := invoke(t, 0, "", "provider", "show", name, "--json")
	var info serviceInfo
	if json.Unmarshal([]byte(v), &info) != nil || !strings.HasPrefix(info.Env, "BANANA_API_KEY_") {
		t.Fatal("provider key variable missing")
	}
	return info.Env
}

func TestProviderIsolation(t *testing.T) {
	isolated(t)
	t.Setenv("GEMINI_API_KEY", "google-secret-not-real")
	t.Setenv("OPENAI_API_KEY", "other-secret-not-real")
	for _, s := range []string{"http://example.org", "https://user@example.org", "https://example.org?key=secret", "https://example.org/#secret", "https://example.org/v1/../a", "https://example.org/%2e%2e/", "https://example.org/v1/images/generations"} {
		v := invoke(t, 2, "", "provider", "add", "test", "--type", "openai", "--base-url", s)
		if strings.Contains(v, "secret") || strings.Contains(v, "pass") {
			t.Fatal("url leak")
		}
	}
	add := func(name, base string, rc int) {
		invoke(t, rc, "", "provider", "add", name, "--type", "openai", "--base-url", base, "--model", "company/image-1")
	}
	add("google", "https://test.invalid", 2)
	add("test", "https://test.invalid", 0)
	originalVar := providerEnv(t, "test")
	t.Setenv(originalVar, "")
	add("test", "https://new.invalid", 1)
	invoke(t, 0, "", "provider", "use", "test")
	invoke(t, 2, "", "draw", "x", "--provider", "test", "--via", "agy", "--dry-run")
	invoke(t, 2, "", "draw", "x", "--provider", "test")
	never := transportFunc(func(*http.Request) (*http.Response, error) { t.Fatal("wrong credential forwarded"); return nil, nil })
	viaAPI(t, 1, never, "draw", "x")
	const key = "example-test-only-relay"
	invoke(t, 0, key, "login", "--provider", "test", "--key-stdin")
	for _, args := range [][]string{{"config", "--json"}, {"provider", "list", "--json"}, {"doctor", "--provider", "test", "--json"}, {"provider", "show", "test"}, {"draw", "x", "--via", "api", "--dry-run", "--json"}} {
		v := invoke(t, 0, "", args...)
		if strings.Contains(v, key) || strings.Contains(v, "google-secret") {
			t.Fatal("leak")
		}
	}
	path := filepath.Join(os.Getenv("BANANA_HOME"), "config.toml")
	cfg, _ := os.ReadFile(path)
	if bytes.Contains(cfg, []byte(key)) {
		t.Fatal("key in config")
	}
	t.Setenv(originalVar, "old-site-fake-key")
	mustWrite(t, path, bytes.ReplaceAll(cfg, []byte("test.invalid"), []byte("new.invalid")))
	if providerEnv(t, "test") == originalVar {
		t.Fatal("provider environment key not scoped to address")
	}
	viaAPI(t, 1, never, "draw", "x")
	mustWrite(t, path, cfg)
	t.Setenv(originalVar, "")
	invoke(t, 1, "", "provider", "remove", "test")
	invoke(t, 0, "", "logout", "--provider", "test", "--yes")
	invoke(t, 0, "", "config", "set", "via", "api")
	invoke(t, 2, "", "provider", "remove", "test")
	invoke(t, 0, "", "provider", "use", "google")
	invoke(t, 0, "", "provider", "remove", "test")
	invoke(t, 2, "", "draw", "x", "--provider", "test", "--dry-run")
}

func TestNativeRelayTLS(t *testing.T) {
	dir := isolated(t)
	src := filepath.Join(dir, "orig.png")
	mustWrite(t, src, pngData(30))
	t.Setenv("GEMINI_API_KEY", "not-for-this-site")
	const key = "test-native-credential"
	count := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count++
		if r.Method != "POST" || r.URL.Path != "/edge/v1beta/models/gemini-nano-banana-3:generateContent" || r.Header.Get("x-goog-api-key") != key || r.Header.Get("Authorization") != "" {
			t.Error("native route or credentials")
		}
		var body struct {
			Contents []struct {
				Parts []struct {
					Text       string
					InlineData struct {
						MimeType string
						Data     []byte
					}
				}
			}
			GenerationConfig struct {
				ImageConfig        map[string]string
				ResponseModalities []string
			}
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Contents) != 1 || len(body.Contents[0].Parts) != 2 || !bytes.Equal(body.Contents[0].Parts[0].InlineData.Data, pngData(30)) || body.Contents[0].Parts[1].Text != "edit" {
			t.Error("bad native image")
		}
		cfg := body.GenerationConfig.ImageConfig
		if cfg["imageSize"] != "4K" || cfg["aspectRatio"] != "16:9" || cfg["background"] != "TRANSPARENT" || len(body.GenerationConfig.ResponseModalities) != 2 {
			t.Error("bad imageConfig")
		}
		parts := []any{map[string]any{"thought": true, "inlineData": map[string]any{"data": pngData(1)}}, map[string]any{"inline_data": map[string]any{"mime_type": "image/png", "data": pngData(45)}}}
		json.NewEncoder(w).Encode(map[string]any{"candidates": []any{map[string]any{"content": map[string]any{"parts": parts}}}})
	}))
	defer srv.Close()
	invoke(t, 0, "", "provider", "add", "gw", "--type", "gemini", "--base-url", srv.URL+"/edge/v1beta/")
	invoke(t, 0, key, "login", "--provider", "gw", "--key-stdin")
	dst := filepath.Join(dir, "native.png")
	viaAPI(t, 0, srv.Client().Transport, "edit", src, "edit", "--provider", "gw", "--model", "nb3", "--transparent", "--size", "4K", "--ratio", "16:9", "-o", dst)
	data, _ := os.ReadFile(dst)
	if count != 1 || !bytes.Equal(data, pngData(45)) {
		t.Fatal("bad native response")
	}
	if v := invoke(t, 0, "", "history", "show", "1", "--json"); !strings.Contains(v, "gemini-nano-banana-3") || !strings.Contains(v, `"provider":"gw"`) {
		t.Fatal(v)
	}
}
