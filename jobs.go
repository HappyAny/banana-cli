// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"banana-cli/internal/catalog"
	"banana-cli/internal/engine"
	"banana-cli/internal/local"
	"banana-cli/internal/picture"
	"github.com/spf13/cobra"
)

type job struct {
	Model       string `json:"model,omitempty"`
	Quality     string `json:"quality,omitempty"`
	pixels      string
	Prompt      string   `json:"prompt"`
	Kind        string   `json:"action,omitempty"`
	Inputs      []string `json:"inputs,omitempty"`
	Output      string   `json:"output"`
	Size        string   `json:"size,omitempty"`
	Ratio       string   `json:"ratio,omitempty"`
	Transparent bool     `json:"transparent,omitempty"`
	from        int64
	previous    string
}
type flags struct{ dry, yes, force, noHistory bool }
type outcome struct {
	Provider    string   `json:"provider,omitempty"`
	Protocol    string   `json:"protocol,omitempty"`
	Endpoint    string   `json:"endpoint,omitempty"`
	Preference  string   `json:"model_preference,omitempty"`
	Pixels      string   `json:"api_size,omitempty"`
	Quality     string   `json:"quality,omitempty"`
	Action      string   `json:"action"`
	Via         string   `json:"via"`
	Model       string   `json:"model,omitempty"`
	Output      string   `json:"output"`
	Inputs      int      `json:"input_count"`
	Size        string   `json:"requested_size,omitempty"`
	Ratio       string   `json:"requested_ratio,omitempty"`
	Transparent bool     `json:"transparent"`
	DryRun      bool     `json:"dry_run"`
	ID          int64    `json:"id,omitempty"`
	Width       int      `json:"width,omitempty"`
	Height      int      `json:"height,omitempty"`
	Format      string   `json:"format,omitempty"`
	SHA         string   `json:"sha256,omitempty"`
	Warnings    []string `json:"warnings,omitempty"`
}

func (a *app) generateCommand(edit bool) *cobra.Command {
	use, title := "draw <描述>", "创建图片，可提供多张参考图"
	if edit {
		use, title = "edit <原图> <描述>", "编辑本地图片，或通过 --from 编号继续编辑"
	}
	var j job
	var f flags
	maxArgs := 1
	if edit {
		maxArgs = 2
	}
	c := command(use, title, 1, maxArgs, func(v []string) error {
		j.Kind = "draw"
		j.Prompt = v[len(v)-1]
		if edit {
			j.Kind = "edit"
			switch {
			case j.from > 0 && len(v) == 1:
				rows, e := local.History(a.home, j.from, 1)
				if e != nil {
					return e
				}
				j.Inputs = append([]string{rows[0].Output}, j.Inputs...)
				j.previous = rows[0].Hash
			case j.from == 0 && len(v) == 2:
				j.Inputs = append([]string{v[0]}, j.Inputs...)
			default:
				return bad("请用 banana edit 原图 描述，或 banana edit --from 编号 描述")
			}
		}
		if j.Output == "" {
			j.Output = filepath.Join(a.config.OutputDir, "banana-"+time.Now().Format("20060102-150405.000000")+".png")
		}
		if e := a.resolve(&j); e != nil {
			return e
		}
		if e := j.validate(f.force); e != nil {
			return e
		}
		req, e := j.prepare()
		if e != nil {
			return e
		}
		if f.dry {
			return a.preview(j)
		}
		gen, e := a.generator(f.yes, 1)
		if e != nil {
			return e
		}
		return a.process(j, req, gen, f)
	})
	opts := c.Flags()
	opts.StringVarP(&j.Output, "output", "o", "", "输出 PNG 或 JPEG 路径，默认生成新 PNG")
	opts.StringArrayVarP(&j.Inputs, "input", "i", nil, "参考图，可重复指定")
	imageOptions(c, &j)
	opts.BoolVar(&j.Transparent, "transparent", false, "要求 PNG 透明背景并检查透明像素")
	opts.BoolVar(&f.force, "force", false, "允许替换已有输出图，不能覆盖输入")
	if edit {
		opts.Int64Var(&j.from, "from", 0, "读取指定历史编号对应的图片")
		c.Example = "  banana edit a.png \"天空换成晚霞\" -o b.png\n  banana edit --from 5 \"保留构图，改成水彩\""
	}
	options(c, &f)
	return c
}
func imageOptions(c *cobra.Command, j *job) {
	opts := c.Flags()
	opts.StringVar(&j.Model, "model", "", "模型别名 nb3、nb2、nb2.1、pro 或模型 ID。agy 仅作偏好")
	opts.StringVar(&j.Ratio, "ratio", "", "宽高比，例如 16:9、1:1、3:4。auto 忽略默认值")
	opts.StringVar(&j.Size, "size", "", "512、1K、2K、4K、8K、auto。OpenAI 可用 1536x1024")
	opts.StringVar(&j.Quality, "quality", "", "OpenAI Images 质量 auto、low、medium、high、xhigh 或 max")
}

// Resolve all routing and image options during preflight, before reading a key.
func (a *app) resolve(j *job) error {
	j.Size = catalog.Size(optional(j.Size, a.config.Size))
	if !catalog.ValidSize(j.Size) {
		return bad("无效的 --size，请用 banana models 查看尺寸")
	}
	if !catalog.Exact(j.Size) {
		j.Ratio = optional(j.Ratio, a.config.Ratio)
	}
	if j.Ratio == "auto" {
		j.Ratio = ""
	}
	if !catalog.ValidRatio(j.Ratio) {
		return bad("不支持该宽高比，请选用 1:1、16:9、9:16 等")
	}
	kind := a.target.Type
	if a.via == "api" {
		j.Model = a.apiModel(j.Model)
	} else {
		kind = "agy"
		j.Model = catalog.Resolve(j.Model)
		// Only propagate known global image presets to the official agent.
		if j.Model == "" {
			for _, m := range catalog.Models {
				if m.ID == catalog.Resolve(a.config.Model) {
					j.Model = m.ID
					break
				}
			}
		}
	}
	if j.Model != "" {
		if e := catalog.CheckModel(j.Model, kind, j.Size, j.Ratio, j.Transparent); e != nil {
			return bad("%s", e)
		}
	}
	if kind == "openai" {
		if !slices.Contains([]string{"", "auto", "low", "medium", "high", "xhigh", "max"}, j.Quality) {
			return bad("无效的 --quality")
		}
		var e error
		j.pixels, e = catalog.Dimensions(j.Size, j.Ratio)
		if e != nil {
			return bad("%s", e)
		}
	} else if j.Quality != "" || catalog.Exact(j.Size) {
		return bad("--quality 和像素宽高仅支持 OpenAI Images 服务")
	}
	return nil
}
func options(c *cobra.Command, f *flags) {
	c.Flags().BoolVar(&f.dry, "dry-run", false, "只做本地校验，不调用后端")
	c.Flags().BoolVarP(&f.yes, "yes", "y", false, "确认付费 API 请求，不改变 agy 权限")
	c.Flags().BoolVar(&f.noHistory, "no-history", false, "本次不写 Banana 的图片历史")
}

var reserved = regexp.MustCompile(`(?i)^(?:CON|PRN|AUX|NUL|CONIN\$|CONOUT\$|(?:COM|LPT)[1-9¹²³])$`)

func absPath(path string) (string, error) {
	if strings.TrimSpace(path) == "" || strings.ContainsAny(path, "\r\n\x00") {
		return "", bad("路径不能为空或包含控制字符")
	}
	abs, e := filepath.Abs(path)
	if e != nil {
		return "", e
	}
	vol := filepath.VolumeName(abs)
	if len(vol) != 2 || !filepath.IsLocal(strings.TrimLeft(abs[len(vol):], `\/`)) || strings.Contains(abs[len(vol):], ":") {
		return "", bad("请指定本地磁盘上的普通文件路径")
	}
	for _, name := range strings.Split(strings.TrimLeft(abs[len(vol):], `\/`), `\`) {
		base, _, _ := strings.Cut(name, ".")
		if strings.ContainsAny(name, `<>"/|?*`) || strings.TrimRight(name, " .") != name || reserved.MatchString(strings.TrimRight(base, " ")) {
			return "", bad("路径含 Windows 保留名称或无效字符")
		}
	}
	return filepath.Clean(abs), nil
}

func (j *job) validate(force bool) error {
	if j.Kind == "" {
		j.Kind = "draw"
	}
	if j.Kind != "edit" && j.Kind != "draw" {
		return bad("action 应为 draw 或 edit")
	}
	if !utf8.ValidString(j.Prompt) || strings.TrimSpace(j.Prompt) == "" || len(j.Prompt) > 12000 || strings.ContainsRune(j.Prompt, 0) {
		return bad("描述不能为空，最长 12000 个 UTF-8 字节")
	}
	if j.Kind == "edit" && len(j.Inputs) == 0 {
		return bad("编辑需要原图")
	}
	if len(j.Inputs) > 8 {
		return bad("单次最多提供 8 张图片")
	}
	out, e := absPath(j.Output)
	if e != nil {
		return e
	}
	j.Output = out
	ext := strings.ToLower(filepath.Ext(out))
	if ext != ".png" && ext != ".jpg" && ext != ".jpeg" {
		return bad("输出文件名需以 .png、.jpg 或 .jpeg 结尾")
	}
	if j.Transparent && ext != ".png" {
		return bad("透明图片应保存为 .png")
	}
	existing, e := os.Lstat(out)
	if e == nil {
		if !force || !existing.Mode().IsRegular() {
			return bad("输出已存在或不是普通文件，请指定新路径。要覆盖普通图片需加 --force")
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	for i, p := range j.Inputs {
		src, e := absPath(p)
		if e != nil {
			return e
		}
		if strings.EqualFold(src, out) {
			return bad("不能覆盖输入图片")
		}
		if existing != nil {
			if info, e := os.Stat(src); e == nil && os.SameFile(info, existing) {
				return bad("不能覆盖输入图片")
			}
		}
		j.Inputs[i] = src
	}
	return nil
}
func (j job) prepare() (engine.Request, error) {
	q := engine.Request{Prompt: j.Prompt, Edit: j.Kind == "edit", Ratio: j.Ratio, Size: j.Size, Transparent: j.Transparent, Model: j.Model, Pixels: j.pixels, Quality: j.Quality}
	remaining := picture.MaxInput
	for i, path := range j.Inputs {
		im, e := picture.ReadInput(path, remaining)
		if e != nil {
			return q, fmt.Errorf("第 %d 张输入图无法读取（合计上限 14 MiB）%w", i+1, e)
		}
		if i == 0 && j.previous != "" && picture.Sum(im.Data) != j.previous {
			return q, errors.New("历史图片内容已改变。请核实后直接指定文件")
		}
		q.Inputs = append(q.Inputs, im)
		remaining -= len(im.Data)
	}
	return q, nil
}
func (a *app) generator(yes bool, n int) (engine.Generator, error) {
	if a.via == "agy" {
		exe, e := engine.FindAgy(a.config.AgyPath)
		if e != nil {
			return nil, e
		}
		return engine.Antigravity{Exe: exe}, nil
	}
	if e := a.confirm(yes, fmt.Sprintf("将向 %s（%s）提交 %d 个图片任务，含提示词和所选输入文件，可能计费", a.provider, a.target.BaseURL, n)); e != nil {
		return nil, e
	}
	key, e := a.credential.Get()
	if e != nil {
		return nil, e
	}
	return engine.API{Provider: a.target, Key: key, Transport: a.transport}, nil
}
func (a *app) plan(j job) outcome {
	o := outcome{Via: a.via, Action: j.Kind, Output: j.Output, Size: j.Size, Ratio: j.Ratio, Transparent: j.Transparent, Inputs: len(j.Inputs)}
	if a.via == "api" {
		o.Provider, o.Protocol, o.Model = a.provider, a.target.Type, j.Model
		o.Endpoint = a.target.Endpoint(j.Model, len(j.Inputs))
		o.Pixels, o.Quality = j.pixels, j.Quality
	} else {
		o.Preference = j.Model
	}
	return o
}
func (a *app) preview(j job) error {
	o := a.plan(j)
	o.DryRun = true
	details := ""
	if o.Provider != "" {
		details = fmt.Sprintf("\n服务  %s  ·  %s  ·  %s\n请求  %s", o.Provider, o.Protocol, o.Model, o.Endpoint)
		if o.Protocol == "openai" {
			details += fmt.Sprintf("\n提交尺寸  %s  ·  质量  %s", optional(o.Pixels, "服务默认"), optional(o.Quality, "服务默认"))
		}
	} else if o.Preference != "" {
		details = "\n模型偏好  " + o.Preference + "（由 agy 决定实际模型）"
	}
	return a.print(o, fmt.Sprintf("离线预览  ·  %s  ·  %s  ·  %d 张输入图  %s %s  透明=%t%s\n输出  %s\n未发送请求。", o.Via, o.Action, o.Inputs, o.Ratio, o.Size, o.Transparent, details, clean(o.Output)))
}
func (a *app) process(j job, q engine.Request, gen engine.Generator, f flags) (err error) {
	if a.ctx.Err() != nil {
		return a.ctx.Err()
	}
	if a.config.Logs && !f.noHistory {
		start := time.Now()
		defer func() {
			if e := local.Log(a.home, start, a.via, j.Kind, err == nil); e != nil {
				a.progress("未能写入本机诊断日志")
			}
		}()
	}
	dir := filepath.Dir(j.Output)
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	probe, e := os.CreateTemp(dir, ".banana-write-*")
	if e != nil {
		return e
	}
	if e = probe.Close(); e != nil {
		return e
	}
	if e = os.Remove(probe.Name()); e != nil {
		return e
	}
	target := a.via
	if a.via == "api" {
		target = a.provider + "  " + j.Model + "  " + j.pixels
	} else if j.Model != "" {
		target += "  模型偏好 " + j.Model
	}
	a.progress("正在生成  ·  %s  ·  %d 张输入图  ·  最长等待 %s", target, len(q.Inputs), a.timeout)
	ctx, cancel := context.WithTimeout(a.ctx, a.timeout)
	defer cancel()
	raw, e := gen.Generate(ctx, q)
	if e != nil {
		return e
	}
	image, e := picture.Prepare(raw, j.Output, j.Transparent)
	if e != nil {
		return fmt.Errorf("生成结果校验失败，未重试。%w", e)
	}
	if e = local.AtomicWrite(j.Output, image.Data, f.force); e != nil {
		return fmt.Errorf("已生成，但无法写入目标文件，未重试。%w", e)
	}
	o := a.plan(j)
	o.Width, o.Height, o.SHA, o.Format = image.Width, image.Height, image.SHA, image.Format
	if !image.Matches(j.Ratio) {
		o.Warnings = append(o.Warnings, "宽高比与请求不符，已保留实际结果")
	}
	if j.pixels != "" && fmt.Sprintf("%dx%d", o.Width, o.Height) != j.pixels {
		o.Warnings = append(o.Warnings, "实际像素尺寸与请求不符，已保留实际结果")
	} else if j.pixels == "" && strings.HasSuffix(j.Size, "K") && max(o.Width, o.Height) < int(j.Size[0]-'0')*900 {
		o.Warnings = append(o.Warnings, "实际长边低于请求尺寸，未放大图片")
	}
	if a.config.History && !f.noHistory {
		r := local.Record{Via: a.via, Provider: o.Provider, Model: o.Model, Kind: j.Kind, Output: j.Output, Hash: image.SHA, Width: o.Width, Height: o.Height}
		if a.config.StorePrompts {
			r.Prompt = j.Prompt
		}
		o.ID, e = local.RecordImage(a.home, r)
		if e != nil {
			o.Warnings = append(o.Warnings, "图片已保存，但写入本地历史失败")
		}
	}
	for _, warning := range o.Warnings {
		a.progress("提示  %s", warning)
	}
	summary := fmt.Sprintf("已保存  ·  %dx%d  ·  %s", o.Width, o.Height, o.Via)
	if o.ID > 0 {
		summary += fmt.Sprintf("  ·  #%d", o.ID)
	}
	return a.print(o, summary+"\n"+clean(j.Output))
}

// A batch is a finite, sequential API-only queue. Validate all rows and all
// inputs first, and stop on the first error without resubmitting earlier jobs.
func (a *app) batchCommand() *cobra.Command {
	var f flags
	var defaults job
	c := command("batch <任务.jsonl>", "按顺序处理 JSONL，每行一张图。仅支持 --via api", 1, 1, func(args []string) error {
		if a.via != "api" {
			return bad("批量生成请显式选择 --via api，不能使用 agy 队列")
		}
		if !f.dry && !f.yes {
			return bad("批量生成需要 --via api --yes。建议先 --dry-run")
		}
		path, e := absPath(args[0])
		if e != nil {
			return e
		}
		file, e := os.Open(path)
		if e != nil {
			return e
		}
		defer file.Close()
		st, e := file.Stat()
		if e != nil || !st.Mode().IsRegular() || st.Size() > 2<<20 {
			return bad("任务文件必须是 2 MiB 内的普通文件")
		}
		seen := map[string]bool{}
		var jobs []job
		sc := bufio.NewScanner(file)
		line := 0
		for sc.Scan() {
			line++
			raw := bytes.TrimSpace(bytes.TrimPrefix(sc.Bytes(), []byte{0xef, 0xbb, 0xbf}))
			if len(raw) == 0 {
				continue
			}
			j := defaults
			d := json.NewDecoder(bytes.NewReader(raw))
			d.DisallowUnknownFields()
			if d.Decode(&j) != nil || d.Decode(new(any)) != io.EOF || j.Output == "" {
				return bad("第 %d 行 JSON 无效，必须包含 prompt 和 output", line)
			}
			if len(jobs) >= 100 {
				return bad("每批上限为 100 个任务")
			}
			base := filepath.Dir(path)
			if !filepath.IsAbs(j.Output) {
				j.Output = filepath.Join(base, j.Output)
			}
			for i, v := range j.Inputs {
				if !filepath.IsAbs(v) {
					j.Inputs[i] = filepath.Join(base, v)
				}
			}
			if e = a.resolve(&j); e != nil {
				return fmt.Errorf("第 %d 行，%w", line, e)
			}
			if e = j.validate(false); e != nil {
				return fmt.Errorf("第 %d 行，%w", line, e)
			}
			k := strings.ToLower(j.Output)
			if seen[k] {
				return bad("第 %d 行输出文件重复", line)
			}
			seen[k] = true
			if _, e = j.prepare(); e != nil {
				return fmt.Errorf("第 %d 行，%w", line, e)
			}
			jobs = append(jobs, j)
		}
		if e = sc.Err(); e != nil {
			return e
		}
		if len(jobs) == 0 {
			return bad("没有可执行的任务")
		}
		if f.dry {
			for _, j := range jobs {
				if e = a.preview(j); e != nil {
					return e
				}
			}
			return nil
		}
		gen, e := a.generator(true, len(jobs))
		if e != nil {
			return e
		}
		for i, j := range jobs {
			a.progress("[%d/%d]", i+1, len(jobs))
			if e = j.validate(false); e == nil {
				var q engine.Request
				q, e = j.prepare()
				if e == nil {
					e = a.process(j, q, gen, f)
				}
			}
			if e != nil {
				return fmt.Errorf("第 %d 个任务失败，队列已停止。%w", i+1, e)
			}
		}
		return nil
	})
	imageOptions(c, &defaults)
	options(c, &f)
	return c
}
