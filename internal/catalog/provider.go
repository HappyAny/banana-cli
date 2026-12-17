// SPDX-License-Identifier: GPL-3.0-only
package catalog

import (
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

const GoogleURL = "https://generativelanguage.googleapis.com/v1beta"

type Provider struct {
	Type      string `toml:"type" json:"type"`
	BaseURL   string `toml:"base_url" json:"base_url"`
	Model     string `toml:"model,omitempty" json:"model,omitempty"`
	Auth      string `toml:"auth,omitempty" json:"auth"`
	B64       bool   `toml:"b64,omitempty" json:"b64,omitempty"`
	ImageHost string `toml:"image_host,omitempty" json:"image_host,omitempty"`
}

func Google() Provider {
	return Provider{Type: "interactions", BaseURL: GoogleURL, Auth: "x-goog-api-key"}
}

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9]*([-_][a-z0-9]+)*$`)

func ValidName(s string) bool { return len(s) <= 32 && namePattern.MatchString(s) }

var basePath = regexp.MustCompile(`^(/[a-zA-Z0-9_-][a-zA-Z0-9._~-]*)*$`)
var hostname = regexp.MustCompile(`^[a-z0-9.-]+$`)
var downloadDomain = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,61}[a-z0-9]$`)

func (p *Provider) Normalize() error {
	switch p.Type {
	case "openai", "gemini", "interactions":
	default:
		return errors.New("--type 请选择 gemini、openai 或 interactions")
	}
	if p.Auth == "" {
		p.Auth = "x-goog-api-key"
		if p.Type == "openai" {
			p.Auth = "bearer"
		}
	}
	if p.Auth != "bearer" && p.Auth != "x-goog-api-key" {
		return errors.New("--auth 请选择 bearer 或 x-goog-api-key")
	}
	if p.B64 && p.Type != "openai" {
		return errors.New("--b64 仅用于 OpenAI Images")
	}
	if p.ImageHost != "" {
		p.ImageHost = strings.ToLower(p.ImageHost)
		if p.Type != "openai" || len(p.ImageHost) > 253 || !downloadDomain.MatchString(p.ImageHost) {
			return errors.New("--image-host 仅用于 OpenAI Images。请指定一个完整的下载域名，例如 cdn.example.com")
		}
	}
	if p.Model != "" {
		if e := CheckModel(Resolve(p.Model), p.Type, "", "", false); e != nil {
			return e
		}
	}
	u, e := url.Parse(p.BaseURL)
	invalid := errors.New("请使用 HTTPS 基础地址，可包含版本路径，不能含账号、查询参数、片段或完整接口路径")
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.ContainsAny(p.BaseURL, "?#%\\") || strings.HasSuffix(u.Host, ":") {
		return invalid
	}
	u.Host = strings.ToLower(u.Host)
	if !hostname.MatchString(u.Hostname()) && u.Hostname() != "::1" {
		return invalid
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return invalid
		}
	}
	u.Path = strings.TrimRight(u.Path, "/")
	if !basePath.MatchString(u.Path) {
		return invalid
	}
	for _, suffix := range []string{"/images/generations", "/images/edits", "/models", "/interactions", "/chat/completions"} {
		if strings.HasSuffix(strings.ToLower(u.Path), suffix) {
			return invalid
		}
	}
	if u.Path == "" {
		if p.Type == "openai" {
			u.Path = "/v1"
		} else {
			u.Path = "/v1beta"
		}
	}
	p.BaseURL = u.String()
	return nil
}
func (p Provider) Endpoint(model string, inputs int) string {
	switch p.Type {
	case "gemini":
		return p.BaseURL + "/models/" + model + ":generateContent"
	case "openai":
		if inputs > 0 {
			return p.BaseURL + "/images/edits"
		}
		return p.BaseURL + "/images/generations"
	default:
		return p.BaseURL + "/interactions"
	}
}
