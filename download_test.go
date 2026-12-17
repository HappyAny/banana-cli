// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestURLRelayOptIn(t *testing.T) {
	dir := isolated(t)
	add := func(host string, rc int) {
		invoke(t, rc, "", "provider", "add", "urltest", "--type", "openai", "--base-url", "https://proxy.example/v1", "--image-host", host)
	}
	for _, host := range []string{"*.example", "localhost", "127.0.0.1", "cdn.example:123", "https://cdn.example", "cdn.example/private"} {
		add(host, 2)
	}
	add("cdn.example", 0)
	t.Setenv(providerEnv(t, "urltest"), "fake-download-key")
	for i, tc := range []struct {
		link      string
		wantCalls int
		rc        int
	}{
		{"https://cdn.example/image.png?token=signature", 2, 0},
		{"https://cdn.example/redirect", 2, 1},
		{"https://elsewhere.example/image", 1, 1},
		{"http://cdn.example/image", 1, 1},
		{"https://cdn.example.evil.example/image", 1, 1},
		{"https://cdn.example:4443/image", 1, 1},
		{"https://cdn.example/image?key=fake-download-key", 1, 1},
		{"https://user@cdn.example/image", 1, 1},
	} {
		calls := 0
		tr := transportFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			res := &http.Response{StatusCode: 200, Header: make(http.Header)}
			if calls == 1 {
				if r.URL.Host != "proxy.example" || r.Method != "POST" || r.Header.Get("Authorization") != "Bearer fake-download-key" {
					t.Fatal("API request")
				}
				b, _ := json.Marshal(map[string]any{"data": []any{map[string]string{"url": tc.link}}})
				res.Body = io.NopCloser(bytes.NewReader(b))
			} else {
				if calls != 2 || r.Method != "GET" || r.Header.Get("Authorization") != "" || r.Header.Get("X-Goog-Api-Key") != "" || r.Header.Get("Cookie") != "" || r.URL.Host != "cdn.example" || r.URL.String() != tc.link {
					t.Fatal("download crossed trust boundary")
				}
				res.Body = io.NopCloser(bytes.NewReader(pngData(54)))
				if r.URL.Path == "/redirect" {
					res.StatusCode = 302
					res.Header.Set("Location", "https://external.example")
				}
			}
			return res, nil
		})
		path := filepath.Join(dir, "result.png")
		s := viaAPI(t, tc.rc, tr, "draw", "x", "--provider", "urltest", "--force", "-o", path)
		if calls != tc.wantCalls || strings.Contains(s, "signature") || strings.Contains(s, "fake-download-key") {
			t.Fatalf("bad link handling %d, calls %d", i, calls)
		}
		if tc.rc == 0 {
			b, _ := os.ReadFile(path)
			if !bytes.Equal(b, pngData(54)) {
				t.Fatal("wrong image")
			}
		}
	}
}
