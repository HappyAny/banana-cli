// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"banana-cli/internal/catalog"
	"banana-cli/internal/local"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/spf13/cobra"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"
	"unicode"
)

const version = "0.2.0"

type app struct {
	ctx         context.Context
	in          io.Reader
	out, errout io.Writer
	transport   http.RoundTripper
	home        string
	config      local.Config
	via         string
	provider    string
	target      catalog.Provider
	credential  local.Credential
	timeout     time.Duration
	json        bool
}
type usage struct{ error }

func bad(s string, args ...any) error { return usage{fmt.Errorf(s, args...)} }
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, s)
}
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr, nil)
	stop()
	os.Exit(code)
}
func run(ctx context.Context, args []string, in io.Reader, out, errout io.Writer, transport http.RoundTripper) int {
	a := &app{ctx: ctx, in: in, out: out, errout: errout, transport: transport}
	root := a.commands()
	root.SetIn(in)
	root.SetOut(out)
	root.SetErr(errout)
	root.SetArgs(args)
	_, e := root.ExecuteContextC(ctx)
	if e == nil {
		return 0
	}
	var u usage
	rc := 1
	if errors.As(e, &u) || strings.HasPrefix(e.Error(), "unknown command") {
		rc = 2
	}
	if errors.Is(e, context.DeadlineExceeded) {
		rc = 124
		e = errors.New("已超时。远端可能已接受任务，未重试")
	}
	if ctx.Err() != nil {
		rc = 130
		e = errors.New("已取消本地等待，远端可能继续执行")
	}
	msg := clean(e.Error())
	for _, name := range []string{"GEMINI_API_KEY", a.credential.Env} {
		if k := os.Getenv(name); k != "" {
			msg = strings.ReplaceAll(msg, k, "[已隐藏]")
		}
	}
	if a.json {
		_ = json.NewEncoder(errout).Encode(map[string]any{"error": msg, "exit_code": rc})
	} else {
		fmt.Fprintln(errout, "banana ·", msg)
	}
	return rc
}
func (a *app) print(data any, human string) error {
	if a.json {
		enc := json.NewEncoder(a.out)
		enc.SetEscapeHTML(false)
		return enc.Encode(data)
	}
	_, e := fmt.Fprintln(a.out, strings.TrimSuffix(human, "\n"))
	return e
}
func (a *app) progress(format string, args ...any) {
	if !a.json {
		fmt.Fprintf(a.errout, format+"\n", args...)
	}
}
func command(use, short string, min, max int, fn func([]string) error) *cobra.Command {
	return &cobra.Command{Use: use, Short: short, Args: func(c *cobra.Command, args []string) error {
		if len(args) < min || len(args) > max {
			return bad("用法  %s", c.UseLine())
		}
		return nil
	}, RunE: func(_ *cobra.Command, args []string) error { return fn(args) }}
}

func (a *app) commands() *cobra.Command {
	root := &cobra.Command{
		Use: "banana", Short: "在 Windows 上生成和编辑图片", Version: version, SilenceErrors: true, SilenceUsage: true,
		Long:    "Banana CLI  ·  在 Windows 上生成和编辑图片\n\n默认调用官方 Antigravity CLI。首次使用请运行 banana doctor 和 banana login。\n用 banana models 查看模型，用 banana provider 管理 Gemini 和 OpenAI Images 服务。API 生图需确认。",
		Example: "  banana draw \"极光下的雪山\" -o aurora.png --dry-run\n  banana draw \"精细的光学装置示意图\" --ratio 16:9 -o optics.png\n  banana edit optics.png \"把背景变成浅灰色\" -o gray.png\n  banana draw \"蓝色透明图标\" --transparent --via api --yes -o icon.png",
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Name() == "version" || cmd.Name() == "help" || cmd.Name() == "completion" {
				return nil
			}
			var e error
			a.home, e = local.Home()
			if e != nil {
				return e
			}
			a.config, e = local.Load(a.home)
			if e != nil {
				return e
			}
			if !cmd.Flags().Changed("via") {
				a.via = a.config.Via
			}
			if a.via != "agy" && a.via != "api" {
				return bad("--via 只支持 agy 或 api")
			}
			if cmd.Flags().Changed("provider") {
				if cmd.Flags().Changed("via") && a.via != "api" {
					return bad("--provider 只能搭配 --via api")
				}
				a.provider = strings.ToLower(a.provider)
				a.via = "api"
			} else {
				a.provider = a.config.Provider
			}
			var ok bool
			a.target, ok = a.config.Lookup(a.provider)
			if !ok {
				return bad("未知 provider，请运行 banana provider list")
			}
			a.credential = local.ForProvider(a.home, a.provider, a.target)
			if !cmd.Flags().Changed("timeout") {
				a.timeout, _ = time.ParseDuration(a.config.Timeout)
			}
			if a.timeout < time.Second || a.timeout > time.Hour {
				return bad("--timeout 范围为 1s 至 1h")
			}
			return nil
		},
	}
	root.SetVersionTemplate("banana {{.Version}}\n")
	root.SetFlagErrorFunc(func(c *cobra.Command, e error) error {
		return bad("参数错误，请查看 %s --help", c.CommandPath())
	})
	root.PersistentFlags().StringVar(&a.via, "via", "", "本次使用 agy 或 api，默认 agy")
	root.PersistentFlags().StringVar(&a.provider, "provider", "", "本次使用指定的 API 服务，等同于选择 --via api")
	root.PersistentFlags().DurationVar(&a.timeout, "timeout", 5*time.Minute, "单张图超时，例如 3m")
	root.PersistentFlags().BoolVar(&a.json, "json", false, "结构化输出，适合脚本和 Codex")
	root.AddGroup(&cobra.Group{ID: "image", Title: "图片"}, &cobra.Group{ID: "setup", Title: "配置和诊断"})
	for _, c := range []*cobra.Command{a.generateCommand(false), a.generateCommand(true), a.batchCommand(), a.historyCommand()} {
		c.GroupID = "image"
		root.AddCommand(c)
	}
	for _, c := range []*cobra.Command{a.loginCommand(), a.logoutCommand(), a.doctorCommand(), a.configCommand(), a.modelsCommand(), a.providerCommand(),
		command("version", "显示版本", 0, 0, func(_ []string) error { return a.print(map[string]string{"version": version}, "banana "+version) })} {
		c.GroupID = "setup"
		root.AddCommand(c)
	}
	root.SetHelpCommandGroupID("setup")
	root.SetCompletionCommandGroupID("setup")
	root.SetHelpFunc(func(c *cobra.Command, args []string) {
		c.InitDefaultHelpFlag()
		c.InitDefaultVersionFlag()
		for _, d := range c.Commands() {
			if d.Name() == "help" {
				d.Short = "查看详细用法"
			} else if d.Name() == "completion" {
				d.Short = "生成终端自动补全脚本"
			}
		}
		for name, h := range map[string]string{"help": "显示帮助", "version": "显示版本"} {
			if f := c.Flags().Lookup(name); f != nil {
				f.Usage = h
			}
		}
		header := c.Long
		if header == "" {
			header = c.Short
		}
		replacer := strings.NewReplacer("Usage:", "用法", "Available Commands:", "子命令", "Aliases:", "别名", "Examples:", "示例", "Global Flags:", "通用选项", "Flags:", "选项", "[flags]", "[选项]", "[command]", "<子命令>", "Use \""+c.CommandPath()+" [command] --help\" for more information about a command.", "运行 "+c.CommandPath()+" <子命令> --help 查看详细用法。")
		fmt.Fprintf(c.OutOrStdout(), "%s\n\n%s", header, replacer.Replace(c.UsageString()))
	})
	return root
}
