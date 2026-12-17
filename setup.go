// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"banana-cli/internal/engine"
	"banana-cli/internal/local"
	"bufio"
	"fmt"
	"github.com/spf13/cobra"
	"golang.org/x/term"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func (a *app) terminal() bool {
	f, ok := a.in.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}
func (a *app) confirm(yes bool, notice string) error {
	if yes {
		return nil
	}
	if a.json || !a.terminal() {
		return bad("%s。请明确加 --yes，未发送请求", notice)
	}
	fmt.Fprintf(a.errout, "%s。确认执行？[y/N] ", notice)
	s, e := bufio.NewReader(a.in).ReadString('\n')
	if e == nil && (strings.EqualFold(strings.TrimSpace(s), "yes") || strings.EqualFold(strings.TrimSpace(s), "y")) {
		return nil
	}
	return bad("操作已取消")
}
func (a *app) loginCommand() *cobra.Command {
	var stdin, replace, noBrowser bool
	c := command("login", "登录官方 agy，或用 --via api 加密保存 API Key", 0, 0, func(_ []string) error {
		if a.via == "agy" {
			if stdin || replace || a.json {
				return bad("agy 登录是交互操作，去掉 --key-stdin、--replace 或 --json")
			}
			path, e := engine.FindAgy(a.config.AgyPath)
			if e != nil {
				return e
			}
			return (engine.Antigravity{Exe: path}).Login(a.ctx, noBrowser, a.in, a.out, a.errout)
		}
		if noBrowser {
			return bad("--no-browser 仅适用于 agy")
		}
		var data []byte
		var e error
		if stdin {
			if a.terminal() {
				return bad("--key-stdin 仅用于管道")
			}
			data, e = io.ReadAll(io.LimitReader(a.in, 4100))
		} else {
			if !a.terminal() || a.json {
				return bad("请在终端输入密钥或使用 --key-stdin 管道")
			}
			fmt.Fprint(a.errout, "输入 Gemini API Key（不回显）> ")
			data, e = term.ReadPassword(int(a.in.(*os.File).Fd()))
			fmt.Fprintln(a.errout)
		}
		defer clear(data)
		if e != nil {
			return e
		}
		if len(data) >= 4100 {
			return bad("密钥输入过长")
		}
		if e = local.SaveKey(a.home, data, replace); e != nil {
			return e
		}
		message := "已使用 Windows DPAPI 加密保存 API Key。未联网验证，未切换默认后端。"
		if os.Getenv("GEMINI_API_KEY") != "" {
			message += " 环境变量 GEMINI_API_KEY 仍优先。"
		}
		return a.print(map[string]any{"saved": true, "validated": false, "via": "api"}, message)
	})
	c.Flags().BoolVar(&noBrowser, "no-browser", false, "由官方客户端打印授权网址，不自动启动浏览器")
	c.Flags().BoolVar(&stdin, "key-stdin", false, "通过管道从安全工具传入 Gemini API Key")
	c.Flags().BoolVar(&replace, "replace", false, "明确更新本机保存的 Gemini API Key")
	return c
}
func (a *app) logoutCommand() *cobra.Command {
	var yes bool
	c := command("logout", "使用 --via api 移除本机 API Key。官方登录由 agy logout 管理", 0, 0, func(_ []string) error {
		if a.via != "api" {
			return bad("请直接运行 agy logout 退出官方账号，Banana 不管理官方登录")
		}
		if e := a.confirm(yes, "移除本机加密保存的 API Key，不影响环境变量"); e != nil {
			return e
		}
		if e := local.ClearKey(a.home); e != nil {
			return e
		}
		return a.print(map[string]bool{"removed": true}, "本地密钥已移除。环境变量和服务端密钥不受影响。")
	})
	c.Flags().BoolVarP(&yes, "yes", "y", false, "确认移除")
	return c
}
func (a *app) doctorCommand() *cobra.Command {
	return command("doctor", "检查本地依赖和配置，不登录、不生图", 0, 0, func(_ []string) error {
		exe, e := engine.FindAgy(a.config.AgyPath)
		agyVersion := ""
		state := "未找到，请安装官方 agy"
		if e == nil {
			agyVersion = (engine.Antigravity{Exe: exe}).Version(a.ctx)
			state = clean(exe) + "  " + agyVersion
			if agyVersion == "" {
				state = "无法读取版本，请检查 agy.exe"
			}
		}
		key := "未设置"
		if os.Getenv("GEMINI_API_KEY") != "" {
			key = "GEMINI_API_KEY"
		} else if _, e := os.Stat(local.KeyPath(a.home)); e == nil {
			key = "Windows DPAPI 文件"
		}
		info := map[string]any{"version": version, "via": a.via, "home": a.home, "agy_path": exe, "agy_version": agyVersion, "api_key_source": key, "history": a.config.History, "store_prompts": a.config.StorePrompts}
		return a.print(info, fmt.Sprintf("Banana CLI  %s  ·  Windows x64\n当前后端    %s\n官方 agy    %s\nAPI Key     %s\n配置目录    %s\n记录历史    %t    保存提示词  %t\n未访问云端。用 agy login --status 检查官方登录状态。", version, a.via, state, key, clean(a.home), a.config.History, a.config.StorePrompts))
	})
}
func (a *app) configCommand() *cobra.Command {
	show := func(_ []string) error {
		c := a.config
		return a.print(c, fmt.Sprintf("%s\nvia            %s\ntimeout        %s\nhistory        %t\nstore_prompts  %t\nlogs           %t\noutput_dir     %s\nagy_path       %s", clean(filepath.Join(a.home, "config.toml")), c.Via, c.Timeout, c.History, c.StorePrompts, c.Logs, clean(c.OutputDir), clean(c.AgyPath)))
	}
	c := command("config", "查看或修改配置", 0, 0, show)
	c.Long = "选项有 via、timeout、history、store_prompts、logs、output_dir 和 agy_path。路径使用绝对路径。"
	c.Example = "  banana config set timeout 8m\n  banana config set history false\n  banana config set via agy"
	c.AddCommand(command("set <选项> <值>", "仅更改一个配置项", 2, 2, func(v []string) error {
		cfg, e := local.Set(a.home, v[0], v[1])
		if e != nil {
			return e
		}
		a.config = cfg
		return show(nil)
	}))
	return c
}
func (a *app) historyCommand() *cobra.Command {
	var limit int
	c := command("history", "列出本机成功生成的图片", 0, 0, func(_ []string) error {
		if limit < 1 || limit > 500 {
			return bad("--limit 仅支持 1 到 500")
		}
		rows, e := local.History(a.home, 0, limit)
		if e != nil {
			return e
		}
		var b strings.Builder
		if len(rows) == 0 {
			b.WriteString("暂无图片记录。")
		}
		for _, r := range rows {
			fmt.Fprintf(&b, "#%-5d %s  %-4s  %dx%d  %s\n", r.ID, r.When, r.Via, r.Width, r.Height, clean(r.Output))
		}
		return a.print(rows, b.String())
	})
	c.Flags().IntVarP(&limit, "limit", "n", 20, "最近记录数量")
	c.AddCommand(command("show <ID>", "按编号查看图片及 SHA-256", 1, 1, func(v []string) error {
		id, e := strconv.ParseInt(v[0], 10, 64)
		if e != nil || id < 1 {
			return bad("ID 需要正整数")
		}
		rows, e := local.History(a.home, id, 1)
		if e != nil {
			return e
		}
		r := rows[0]
		text := fmt.Sprintf("#%d  %s  %s  %s  %dx%d\n%s\nSHA-256  %s", r.ID, r.When, r.Via, r.Kind, r.Width, r.Height, clean(r.Output), r.Hash)
		if r.Prompt != "" {
			text += "\n提示词  " + clean(r.Prompt)
		}
		return a.print(r, text)
	}))
	return c
}
