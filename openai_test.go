// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestImagesRelayTLS(t *testing.T) {
	dir := isolated(t)
	t.Setenv("GEMINI_API_KEY", "google-not-for-the-relay")
	t.Setenv("OPENAI_API_KEY", "openai-not-for-the-relay")
	src := filepath.Join(dir, "私有图片.png")
	mustWrite(t, src, pngData(22))
	var calls atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer relay-secret-fake" || r.Header.Get("x-goog-api-key") != "" || r.Header.Get("Api-Revision") != "" || r.URL.RawQuery != "" {
			t.Error("credentials")
		}
		switch n {
		case 1:
			if r.Method != "GET" || r.URL.Path != "/v1/models" {
				t.Error("GET models")
			}
			fmt.Fprint(w, `{"data":[{"id":"vendor/custom"},{"id":"vendor/custom"},{"id":"relay-secret-fake"},{"id":"\ninvalid"}]}`)
			return
		case 2:
			if r.Method != "POST" || r.URL.Path != "/v1/images/generations" || r.Header.Get("Content-Type") != "application/json" {
				t.Error("generations route")
			}
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body) != nil || body["model"] != "vendor/custom" || body["size"] != "2048x1152" || body["prompt"] != "画一朵雪花" || body["quality"] != "high" || body["response_format"] != "b64_json" || body["n"] != float64(1) || body["background"] != "transparent" || body["output_format"] != "png" {
				t.Error("image generation fields")
			}
		case 3, 4:
			if r.Method != "POST" || r.URL.Path != "/v1/images/edits" {
				t.Error("edits route")
			}
			if r.ParseMultipartForm(1<<20) != nil || r.FormValue("size") != "1536x1024" || r.FormValue("prompt") != "修改" || r.FormValue("model") != "custom-2" || r.FormValue("n") != "1" || r.FormValue("response_format") != "b64_json" {
				t.Error("edit parameters")
				return
			}
			field := "image"
			if n == 4 {
				field = "image[]"
			}
			files := r.MultipartForm.File[field]
			if len(files) != int(n)-2 {
				t.Error("edit file count")
				return
			}
			for i, f := range files {
				if f.Filename != fmt.Sprintf("image-%d.png", i+1) || f.Header.Get("Content-Type") != "image/png" {
					t.Error("file metadata")
				}
				file, e := f.Open()
				if e != nil {
					t.Error(e)
					return
				}
				b, _ := io.ReadAll(file)
				file.Close()
				if !bytes.Equal(b, pngData(22)) {
					t.Error("file data")
				}
			}
		default:
			t.Error("unrequested call")
		}
		if n == 3 {
			fmt.Fprintf(w, `{"data":[{"url":"data:image/png;base64,%s"}]}`, base64.StdEncoding.EncodeToString(pngData(85)))
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": pngData(85)}}})
	}))
	defer srv.Close()
	invoke(t, 0, "", "provider", "add", "test", "--type", "openai", "--base-url", srv.URL, "--model", "vendor/custom", "--b64")
	t.Setenv(providerEnv(t, "test"), "relay-secret-fake")
	invoke(t, 0, "", "provider", "use", "test")
	var stdout, stderr bytes.Buffer
	if run(context.Background(), []string{"models", "--remote", "--json"}, strings.NewReader(""), &stdout, &stderr, srv.Client().Transport) != 0 || strings.Count(stdout.String(), "vendor/custom") != 1 || strings.Contains(stdout.String(), "secret") || strings.Contains(stdout.String(), "invalid") {
		t.Fatal(stdout.String(), stderr.String())
	}
	invoke(t, 0, "", "config", "set", "ratio", "16:9")
	v := viaAPI(t, 0, srv.Client().Transport, "draw", "画一朵雪花", "--transparent", "--size", "2K", "--quality", "high", "-o", filepath.Join(dir, "first.png"))
	if !strings.Contains(v, "2048x1152") || strings.Contains(v, "雪花") {
		t.Fatal(v)
	}
	for i := 0; i < 2; i++ {
		dst := filepath.Join(dir, fmt.Sprintf("edit%d.png", i))
		args := []string{"edit", src, "修改", "--size", "1536x1024", "--model", "custom-2", "-o", dst}
		if i == 1 {
			args = append(args, "-i", src)
		}
		viaAPI(t, 0, srv.Client().Transport, args...)
		data, _ := os.ReadFile(dst)
		if !bytes.Equal(data, pngData(85)) {
			t.Fatal("edit data")
		}
	}
	if calls.Load() != 4 {
		t.Fatal("submission count")
	}
	invoke(t, 0, "", "provider", "set-model", "test", "nb3")
	s := invoke(t, 0, "", "draw", "x", "--provider", "test", "--dry-run", "--size", "1K")
	if !strings.Contains(s, "1536x864") || !strings.Contains(s, "gemini-nano-banana-3") {
		t.Fatal(s)
	}
	invoke(t, 2, "", "draw", "x", "--provider", "test", "--dry-run", "--size", "1024x1024", "--ratio", "2:3")
	invoke(t, 2, "", "draw", "x", "--provider", "test", "--dry-run", "--quality", "invalid")
}

func TestRejectExternalURLAndRedirect(t *testing.T) {
	dir := isolated(t)
	invoke(t, 0, "", "provider", "add", "test", "--type", "openai", "--base-url", "https://test.invalid/v1")
	t.Setenv(providerEnv(t, "test"), "mock-key-service")
	for _, status := range []int{200, 307, 401, 500} {
		calls := 0
		tr := transportFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.URL.Host != "test.invalid" {
				t.Error("stray request")
			}
			body := `{"data":[{"url":"https://other.invalid/out.png?secret=mock-key-service"}]}`
			return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://other.invalid/"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
		})
		s := viaAPI(t, 1, tr, "draw", "hello", "--provider", "test", "-o", filepath.Join(dir, "a.png"))
		if calls != 1 || strings.Contains(s, "mock-key-service") || strings.Contains(s, "other.invalid") {
			t.Fatal("leak or extra call")
		}
	}
}

func TestModelRoutingAndBatchPreflight(t *testing.T) {
	dir := isolated(t)
	manifest := filepath.Join(dir, "batch.jsonl")
	invoke(t, 0, "", "provider", "add", "my-gate", "--type", "interactions", "--auth", "bearer", "--base-url", "https://example.invalid/edge/alpha", "--model", "pro")
	invoke(t, 0, "", "provider", "use", "my-gate")
	t.Setenv(providerEnv(t, "my-gate"), "fake-scope-only")
	tr := transportFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://example.invalid/edge/alpha/interactions" || r.Header.Get("Authorization") != "Bearer fake-scope-only" || r.Header.Get("x-goog-api-key") != "" {
			t.Fatal("route")
		}
		var v map[string]any
		if json.NewDecoder(r.Body).Decode(&v) != nil || v["model"] != "gemini-3-pro-image" {
			t.Fatal("model")
		}
		data, _ := json.Marshal(pngData(91))
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"steps":[{"type":"model_output","content":[{"type":"image","data":` + string(data) + `}]}]}`))}, nil
	})
	viaAPI(t, 0, tr, "draw", "yes", "-o", filepath.Join(dir, "valid.png"))
	for _, entry := range []string{`"provider":"google"`, `"size":"8K"`, `"model":"../../x"`} {
		mustWrite(t, manifest, []byte(`{"prompt":"p","output":"1.png"}
{"prompt":"p","output":"2.png",`+entry+"}"))
		never := transportFunc(func(*http.Request) (*http.Response, error) { t.Fatal("invalid batch submitted"); return nil, nil })
		viaAPI(t, 2, never, "batch", manifest)
	}
}
