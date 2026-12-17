// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"banana-cli/internal/engine"
	"banana-cli/internal/local"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
func viaAPI(t *testing.T, want int, tr http.RoundTripper, args ...string) string {
	t.Helper()
	if tr == nil {
		t.Fatal("missing test transport")
	}
	var b, e bytes.Buffer
	args = append(args, "--via", "api", "--yes", "--json")
	code := run(context.Background(), args, strings.NewReader(""), &b, &e, tr)
	if code != want {
		t.Fatalf("expected %d, got %d: %s %s", want, code, b.String(), e.String())
	}
	if code != 0 {
		return e.String()
	}
	return b.String()
}
func TestRESTOverTLS(t *testing.T) {
	dir := isolated(t)
	const key = "demo-mock-user-key"
	t.Setenv("GEMINI_API_KEY", key)
	src := filepath.Join(dir, "input.png")
	mustWrite(t, src, pngData(30))
	var calls int
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/v1beta/interactions" || r.URL.RawQuery != "" || r.Method != "POST" || r.Header.Get("x-goog-api-key") != key || r.Header.Get("Api-Revision") != "2026-05-20" {
			t.Error("request headers")
		}
		var body struct {
			Model string `json:"model"`
			Store *bool  `json:"store"`
			Input []struct {
				Type string
				Text string
				Data []byte
				Mime string `json:"mime_type"`
			}
			Format map[string]string `json:"response_format"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Model != "gemini-nano-banana-3" || body.Store == nil || *body.Store || body.Format["type"] != "image" || body.Format["mime_type"] != "image/png" || body.Format["background"] != "transparent" || body.Format["aspect_ratio"] != "16:9" || body.Format["image_size"] != "2K" {
			t.Error("bad body")
		}
		if len(body.Input) != 2 || body.Input[0].Type != "image" || body.Input[0].Mime != "image/png" || !bytes.Equal(body.Input[0].Data, pngData(30)) || body.Input[1].Text != "edit test" {
			t.Error("reference not preserved")
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "completed", "steps": []any{
			map[string]any{"type": "user_input", "content": []any{map[string]any{"type": "image", "data": pngData(30)}}},
			map[string]any{"type": "model_output", "content": []any{map[string]any{"type": "image", "data": pngData(87), "mime_type": "image/png"}}},
		}})
	}))
	defer server.Close()
	target, _ := url.Parse(server.URL)
	tr := transportFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != engine.Endpoint {
			t.Fatal(req.URL)
		}
		r := req.Clone(req.Context())
		r.URL.Host = target.Host
		r.Host = target.Host
		return server.Client().Transport.RoundTrip(r)
	})
	dst := filepath.Join(dir, "输出.png")
	result := viaAPI(t, 0, tr, "edit", src, "edit test", "--transparent", "--size", "2k", "--ratio", "16:9", "-o", dst)
	b, _ := os.ReadFile(dst)
	if calls != 1 || !bytes.Equal(b, pngData(87)) || strings.Contains(result, key) || !strings.Contains(result, "warnings") {
		t.Fatal(result)
	}
}
func TestSingleSubmissionAndRedaction(t *testing.T) {
	dir := isolated(t)
	const key = "test-only-hidden-credential"
	t.Setenv("GEMINI_API_KEY", key)
	for _, code := range []int{0, 200, 302, 400, 401, 403, 429, 500} {
		calls := 0
		dst := filepath.Join(dir, "output.png")
		tr := transportFunc(func(req *http.Request) (*http.Response, error) {
			calls++
			if code == 0 {
				return nil, errors.New("lost connection " + key)
			}
			return &http.Response{StatusCode: code, Header: http.Header{"Location": {"https://example.invalid"}}, Body: io.NopCloser(strings.NewReader("server-private " + key))}, nil
		})
		s := viaAPI(t, 1, tr, "draw", "private-prompt", "-o", dst)
		if calls != 1 || strings.Contains(s, key) || strings.Contains(s, "private") || !json.Valid([]byte(s)) {
			t.Fatal(code, calls, s)
		}
		if _, e := os.Stat(dst); !os.IsNotExist(e) {
			t.Fatal("unexpected output")
		}
	}
}
func TestKeyPersistence(t *testing.T) {
	isolated(t)
	home := os.Getenv("BANANA_HOME")
	key := "example-unit-test-key123"
	s := invoke(t, 0, key+"\r\n", "login", "--via", "api", "--key-stdin", "--json")
	data, e := os.ReadFile(local.KeyPath(home))
	if e != nil || bytes.Contains(data, []byte(key)) || strings.Contains(s, key) {
		t.Fatal("not encrypted")
	}
	invoke(t, 1, "example-different-key", "login", "--via", "api", "--key-stdin")
	if stored, e := local.GetKey(home); e != nil || stored != key {
		t.Fatal("readback")
	}
	invoke(t, 0, "example-replace-key", "login", "--via", "api", "--key-stdin", "--replace")
	if stored, e := local.GetKey(home); e != nil || stored != "example-replace-key" {
		t.Fatal("replace")
	}
	t.Setenv("GEMINI_API_KEY", key)
	if stored, e := local.GetKey(home); e != nil || stored != key {
		t.Fatal("env")
	}
	invoke(t, 2, "", "logout", "--via", "api")
	invoke(t, 0, "", "logout", "--via", "api", "--yes")
	if _, e := os.Stat(local.KeyPath(home)); !os.IsNotExist(e) {
		t.Fatal("logout")
	}
}
func TestBatchPreflightAndStop(t *testing.T) {
	dir := isolated(t)
	t.Setenv("GEMINI_API_KEY", "test-batch-not-real")
	manifest := filepath.Join(dir, "batch.jsonl")
	one := `{"output":"a.png","prompt":"first"}`
	mustWrite(t, manifest, []byte(one+"\n"+one))
	invoke(t, 2, "", "batch", manifest, "--via", "api", "--dry-run")
	mustWrite(t, manifest, []byte(one+"\n"+`{"output":"b.png","prompt":"two","secret":"bad"}`))
	invoke(t, 2, "", "batch", manifest, "--via", "api", "--dry-run")
	mustWrite(t, manifest, []byte("\uFEFF"+one+"\n"+strings.ReplaceAll(one, "a.png", "b.png")+"\n"+strings.ReplaceAll(one, "a.png", "c.png")))
	s := invoke(t, 0, "", "batch", manifest, "--via", "api", "--dry-run", "--json")
	if strings.Count(s, "dry_run") != 3 {
		t.Fatal(s)
	}
	invoke(t, 2, "", "batch", manifest, "--via", "api")
	n := 0
	tr := transportFunc(func(r *http.Request) (*http.Response, error) {
		n++
		if n == 2 {
			return nil, fmt.Errorf("mock disconnect")
		}
		data, _ := json.Marshal(pngData(90))
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"steps":[{"type":"model_output","content":[{"type":"image","data":` + string(data) + `}]}]}`))}, nil
	})
	viaAPI(t, 1, tr, "batch", manifest)
	if n != 2 {
		t.Fatal(n)
	}
	if _, e := os.Stat(filepath.Join(dir, "a.png")); e != nil {
		t.Fatal(e)
	}
	for _, file := range []string{"b.png", "c.png"} {
		if _, e := os.Stat(filepath.Join(dir, file)); !os.IsNotExist(e) {
			t.Fatal(file)
		}
	}
}
