// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"banana-cli/internal/catalog"
	"banana-cli/internal/engine"
	"banana-cli/internal/local"
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

func optional(values ...string) string {
	for _, s := range values {
		if s != "" {
			return s
		}
	}
	return ""
}
func (a *app) apiModel(requested string) string {
	return effectiveModel(requested, a.target, a.config)
}
func effectiveModel(requested string, p catalog.Provider, c local.Config) string {
	return catalog.Resolve(optional(requested, p.Model, c.Model, "nb3"))
}

func (a *app) modelsCommand() *cobra.Command {
	var remote bool
	c := command("models", "查看本地模型别名和图片参数，--remote 向 API 查询模型", 0, 0, func(_ []string) error {
		if remote {
			key, err := a.credential.Get()
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(a.ctx, min(a.timeout, 30*time.Second))
			defer cancel()
			ids, err := (engine.API{Provider: a.target, Key: key, Transport: a.transport}).Models(ctx)
			if err != nil {
				return err
			}
			return a.print(map[string]any{"provider": a.provider, "models": ids}, a.provider+"  ·  服务返回的模型 ID，可能包含非图片模型\n"+strings.Join(ids, "\n"))
		}
		var b strings.Builder
		fmt.Fprintf(&b, "API 服务  %s  ·  默认模型  %s\n\n本地别名  模型 ID                        尺寸档位\n", a.provider, a.apiModel(""))
		for _, m := range catalog.Models {
			fmt.Fprintf(&b, "%-9s %-30s %s", m.Alias, m.ID, strings.Join(m.Sizes, "  "))
			if m.Transparent {
				b.WriteString("  透明背景")
			}
			b.WriteByte('\n')
		}
		b.WriteString("\n比例支持 1:1、2:3、3:2、3:4、4:3、4:5、5:4、9:16、16:9、21:9。\n除 pro 外还支持 1:4、4:1、1:8、8:1。中转站可用自定义模型 ID。\n以上为离线预设。agy 仅接收模型偏好，实际模型由官方客户端决定。")
		return a.print(map[string]any{"provider": a.provider, "default_model": a.apiModel(""), "models": catalog.Models, "offline": true}, b.String())
	})
	c.Flags().BoolVar(&remote, "remote", false, "使用所选 API 密钥查询 /models 首屏，服务可能不支持")
	return c
}

type serviceInfo struct {
	Name    string `json:"name"`
	Default bool   `json:"default"`
	catalog.Provider
	Effective string `json:"effective_model"`
	Env       string `json:"key_env"`
	Source    string `json:"key_source"`
}

func (a *app) providerCommand() *cobra.Command {
	show := func(args []string) error {
		names := []string{"google"}
		for name := range a.config.Providers {
			names = append(names, name)
		}
		sort.Strings(names[1:])
		if len(args) > 0 {
			names = []string{strings.ToLower(args[0])}
		}
		rows := []serviceInfo{}
		var b strings.Builder
		for _, name := range names {
			p, ok := a.config.Lookup(name)
			if !ok {
				return bad("未知 provider，请查看 banana provider list")
			}
			key := local.ForProvider(a.home, name, p)
			row := serviceInfo{Name: name, Default: name == a.config.Provider, Provider: p, Effective: effectiveModel("", p, a.config), Source: key.Source(), Env: key.Env}
			rows = append(rows, row)
			marker := " "
			if row.Default {
				marker = "*"
			}
			fmt.Fprintf(&b, "%s %-14s %-13s %s  %s\n  %s  ·  %s  ·  %s\n", marker, name, p.Type, row.Effective, p.BaseURL, p.Auth, row.Source, key.Env)
			if p.B64 {
				b.WriteString("  请求 response_format=b64_json\n")
			}
			if p.ImageHost != "" {
				fmt.Fprintf(&b, "  允许下载图片的域名  %s\n", p.ImageHost)
			}
		}
		if len(args) > 0 {
			return a.print(rows[0], b.String())
		}
		return a.print(rows, b.String()+"* 表示 API 默认服务。当前默认后端为 "+a.config.Via+"。")
	}
	c := command("provider", "管理 API 服务和独立凭据", 0, 0, show)
	c.Example = "  banana provider add relay --type gemini --base-url https://relay.example/v1beta --model nb3\n  banana login --provider relay\n  banana provider use relay\n  banana draw \"星空\" --provider relay --dry-run"
	var p catalog.Provider
	add := command("add <名称>", "添加中转站，只保存接口信息。请使用可信 HTTPS 地址", 1, 1, func(args []string) error {
		name := strings.ToLower(args[0])
		if !catalog.ValidName(name) || name == "google" {
			return bad("名称需以英文字母开头，最多 32 位，可用数字、连字符或下划线分隔。google 为保留名称")
		}
		if e := p.Normalize(); e != nil {
			return bad("%s", e)
		}
		cfg, e := local.Update(a.home, func(c *local.Config) error {
			if _, ok := c.Lookup(name); ok {
				return errors.New("该名称已存在。请使用新名称，或先移除旧配置")
			}
			c.Providers[name] = p
			return nil
		})
		if e != nil {
			return e
		}
		a.config = cfg
		a.progress("已添加。运行 banana login --provider %s 配置独立密钥。默认后端和服务保持不变。", name)
		return show([]string{name})
	})
	add.Flags().StringVar(&p.Type, "type", "", "协议 gemini、openai 或 interactions")
	add.Flags().StringVar(&p.BaseURL, "base-url", "", "HTTPS 基础地址。只写域名时自动加 /v1beta 或 /v1")
	add.Flags().StringVar(&p.Model, "model", "", "该服务优先使用的别名或完整模型 ID")
	add.Flags().StringVar(&p.Auth, "auth", "", "认证方式，Gemini 默认 x-goog-api-key，OpenAI 默认 bearer")
	add.Flags().BoolVar(&p.B64, "b64", false, "让 OpenAI 兼容中转站显式返回 b64_json（仅限支持 response_format 的站点）")
	add.Flags().StringVar(&p.ImageHost, "image-host", "", "可选，OpenAI Images 仅允许从此 HTTPS 域名下载返回的图片")
	use := command("use <名称>", "切换 API 默认服务，保留 agy 或 api 后端选择", 1, 1, func(args []string) error {
		cfg, e := local.Set(a.home, "provider", args[0])
		if e != nil {
			return e
		}
		a.config = cfg
		a.progress("已选择默认 API 服务。使用 --via api 调用。")
		return show(args)
	})
	setModel := command("set-model <名称> <模型>", "设置该中转站的默认模型，auto 恢复全局默认值", 2, 2, func(args []string) error {
		name := strings.ToLower(args[0])
		cfg, e := local.Update(a.home, func(c *local.Config) error {
			profile, ok := c.Providers[name]
			if !ok {
				return bad("请选择自定义服务，google 请用 banana config set model")
			}
			profile.Model = args[1]
			if profile.Model == "auto" {
				profile.Model = ""
			}
			c.Providers[name] = profile
			return nil
		})
		if e != nil {
			return e
		}
		a.config = cfg
		return show([]string{name})
	})
	remove := command("remove <名称>", "移除本地中转站配置，已存密钥请先 logout", 1, 1, func(args []string) error {
		name := strings.ToLower(args[0])
		cfg, e := local.Update(a.home, func(c *local.Config) error {
			p, ok := c.Providers[name]
			if !ok {
				return bad("请选择已添加的中转站，内置 google 不可移除")
			}
			if _, e := os.Stat(local.ForProvider(a.home, name, p).Path); !os.IsNotExist(e) {
				return fmt.Errorf("请先执行 banana logout --provider %s", name)
			}
			if c.Provider == name && c.Via == "api" {
				return bad("该服务是当前默认生图服务，请先运行 banana provider use 选择其他服务")
			}
			delete(c.Providers, name)
			if c.Provider == name {
				c.Provider = "google"
			}
			return nil
		})
		if e != nil {
			return e
		}
		return a.print(map[string]any{"removed": name, "default": cfg.Provider}, "已移除 "+name+"。当前 API 默认服务为 "+cfg.Provider+"。")
	})
	c.AddCommand(add, use, setModel, remove, command("list", "列出服务，星号表示 API 默认项", 0, 0, show), command("show <名称>", "查看服务、模型和密钥来源", 1, 1, show))
	return c
}
