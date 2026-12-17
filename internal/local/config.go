// SPDX-License-Identifier: GPL-3.0-only
package local

import (
	"banana-cli/internal/catalog"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
)

type Config struct {
	Provider     string                      `toml:"provider" json:"provider"`
	Model        string                      `toml:"model,omitempty" json:"model,omitempty"`
	Size         string                      `toml:"size,omitempty" json:"size,omitempty"`
	Ratio        string                      `toml:"ratio,omitempty" json:"ratio,omitempty"`
	Providers    map[string]catalog.Provider `toml:"providers,omitempty" json:"providers,omitempty"`
	Via          string                      `toml:"via" json:"via"`
	Timeout      string                      `toml:"timeout" json:"timeout"`
	OutputDir    string                      `toml:"output_dir" json:"output_dir"`
	History      bool                        `toml:"history" json:"history"`
	StorePrompts bool                        `toml:"store_prompts" json:"store_prompts"`
	Logs         bool                        `toml:"logs" json:"logs"`
	AgyPath      string                      `toml:"agy_path" json:"agy_path"`
}

func Home() (string, error) {
	dir := os.Getenv("BANANA_HOME")
	if dir == "" {
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			return "", errors.New("找不到 LOCALAPPDATA，请设置 BANANA_HOME")
		}
		dir = filepath.Join(base, "BananaCLI")
	}
	if !filepath.IsAbs(dir) {
		return "", errors.New("BANANA_HOME 需要绝对路径")
	}
	return filepath.Clean(dir), nil
}

func Load(dir string) (Config, error) {
	c := Config{Via: "agy", Timeout: "5m", History: true, Provider: "google", Providers: map[string]catalog.Provider{}}
	b, e := os.ReadFile(filepath.Join(dir, "config.toml"))
	if os.IsNotExist(e) {
		return c, nil
	}
	if e != nil {
		return c, e
	}
	if toml.NewDecoder(strings.NewReader(strings.TrimPrefix(string(b), "\uFEFF"))).DisallowUnknownFields().Decode(&c) != nil {
		return c, errors.New("config.toml 格式错误或含未知选项，请运行 banana config --help")
	}
	return c, c.Validate()
}

func (c Config) Lookup(name string) (catalog.Provider, bool) {
	if name == "google" {
		return catalog.Google(), true
	}
	p, ok := c.Providers[name]
	return p, ok
}
func (c Config) Validate() error {
	for name, p := range c.Providers {
		if !catalog.ValidName(name) || name == "google" {
			return errors.New("无效或保留的 provider 名称")
		}
		if e := p.Normalize(); e != nil {
			return e
		}
		c.Providers[name] = p
	}
	if _, ok := c.Lookup(c.Provider); !ok {
		return errors.New("找不到默认 provider，请查看 banana provider list")
	}
	if !catalog.ValidModel(c.Model) || !catalog.ValidSize(c.Size) || !catalog.ValidRatio(c.Ratio) {
		return errors.New("模型、尺寸或比例无效，请查看 banana models")
	}
	if c.Via != "agy" && c.Via != "api" {
		return errors.New("via 只支持 agy 或 api")
	}
	d, e := time.ParseDuration(c.Timeout)
	if e != nil || d < time.Second || d > time.Hour {
		return errors.New("timeout 范围为 1s 至 1h")
	}
	for _, p := range []string{c.OutputDir, c.AgyPath} {
		if p != "" && (!filepath.IsAbs(p) || strings.ContainsAny(p, "\n\r\x00")) {
			return errors.New("配置中的路径应为绝对路径")
		}
	}
	return nil
}

func Set(dir, key, value string) (Config, error) {
	return Update(dir, func(c *Config) error {
		switch key {
		case "provider":
			c.Provider = strings.ToLower(value)
		case "model":
			c.Model = value
			if value == "auto" {
				c.Model = ""
			}
		case "size":
			c.Size = catalog.Size(value)
		case "ratio":
			c.Ratio = value
			if value == "auto" {
				c.Ratio = ""
			}
		case "via":
			c.Via = value
		case "timeout":
			c.Timeout = value
		case "output_dir":
			c.OutputDir = value
		case "agy_path":
			c.AgyPath = value
		case "history", "store_prompts", "logs":
			v, err := strconv.ParseBool(value)
			if err != nil {
				return errors.New("请指定 true 或 false")
			}
			switch key {
			case "history":
				c.History = v
			case "store_prompts":
				c.StorePrompts = v
			case "logs":
				c.Logs = v
			}
		default:
			return fmt.Errorf("不支持配置项 %q", key)
		}
		return nil
	})
}

func Update(dir string, edit func(*Config) error) (Config, error) {
	var c Config
	path := filepath.Join(dir, "config.toml")
	e := Locked(path, func() error {
		var e error
		c, e = Load(dir)
		if e != nil {
			return e
		}
		if e = edit(&c); e != nil {
			return e
		}
		if e = c.Validate(); e != nil {
			return e
		}
		b, e := toml.Marshal(c)
		if e != nil {
			return e
		}
		return AtomicWrite(path, b, true)
	})
	return c, e
}
