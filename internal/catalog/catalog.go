// SPDX-License-Identifier: GPL-3.0-only
// Package catalog defines local model names and API capabilities.
package catalog

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const DefaultModel = "gemini-nano-banana-3"

type Model struct {
	Alias       string   `json:"alias"`
	ID          string   `json:"id"`
	Sizes       []string `json:"sizes"`
	Transparent bool     `json:"transparent"`
	Wide        bool     `json:"extreme_ratios"`
}

// These are local presets. A gateway may use different model identifiers.
var Models = []Model{
	{"nb3", DefaultModel, []string{"1K", "2K", "4K", "8K"}, true, true},
	{"nb2.1", "gemini-nano-banana-2.1", []string{"1K", "2K", "4K"}, false, true},
	{"nb2", "gemini-3.1-flash-image", []string{"512", "1K", "2K", "4K"}, false, true},
	{"pro", "gemini-3-pro-image", []string{"1K", "2K", "4K"}, false, false},
}

var modelID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:+@-]*(/[A-Za-z0-9][A-Za-z0-9._:+@-]*)*$`)

func ValidModel(s string) bool { return s == "" || (len(s) <= 160 && modelID.MatchString(s)) }
func Resolve(s string) string {
	for _, m := range Models {
		if strings.EqualFold(s, m.Alias) || s == m.ID {
			return m.ID
		}
	}
	return s
}
func CheckModel(id, kind, size, ratio string, transparent bool) error {
	if id == "" || !ValidModel(id) || kind == "gemini" && strings.ContainsAny(id, ":/") {
		return errors.New("模型 ID 无效。Gemini 原生接口请使用不含路径的 ID")
	}
	for _, m := range Models {
		if id != m.ID {
			continue
		}
		if size != "" && !(kind == "openai" && Exact(size)) && !slices.Contains(m.Sizes, size) {
			return fmt.Errorf("%s 支持的尺寸为 %s", m.Alias, strings.Join(m.Sizes, "、"))
		}
		if !m.Wide && slices.Contains([]string{"1:4", "4:1", "1:8", "8:1"}, ratio) {
			return fmt.Errorf("%s 不支持该宽高比", m.Alias)
		}
		if transparent && !m.Transparent {
			return fmt.Errorf("%s 不支持透明背景，请选择 nb3", m.Alias)
		}
	}
	return nil
}

var pixels = regexp.MustCompile(`^([1-9][0-9]{1,3})x([1-9][0-9]{1,3})$`)

func Size(s string) string {
	s = strings.ToUpper(s)
	if s == "AUTO" {
		return ""
	}
	if s == "512PX" || s == "0.5K" {
		return "512"
	}
	return strings.ReplaceAll(s, "X", "x")
}
func Exact(s string) bool { return pixels.MatchString(s) }
func ValidSize(s string) bool {
	if slices.Contains([]string{"", "512", "1K", "2K", "4K", "8K"}, s) {
		return true
	}
	v := pixels.FindStringSubmatch(s)
	if v == nil {
		return false
	}
	w, _ := strconv.Atoi(v[1])
	h, _ := strconv.Atoi(v[2])
	return w <= 8192 && h <= 8192
}
func ValidRatio(s string) bool {
	return slices.Contains([]string{"", "1:1", "1:4", "1:8", "2:3", "3:2", "3:4", "4:3", "4:1", "4:5", "5:4", "8:1", "9:16", "16:9", "21:9"}, s)
}

// OpenAI Images takes one pixel size instead of two independent settings.
// Fit the ratio within both a pixel budget and a long edge limit. Keep each
// side divisible by 16 without rounding the two dimensions independently.
func Dimensions(size, ratio string) (string, error) {
	if !ValidSize(size) || !ValidRatio(ratio) {
		return "", errors.New("无效的尺寸或比例")
	}
	if Exact(size) {
		if ratio != "" {
			return "", errors.New("已指定像素宽高，请移除 --ratio")
		}
		return size, nil
	}
	if ratio == "" && size == "" {
		return "", nil
	}
	if ratio == "" {
		ratio = "1:1"
	}
	if size == "" {
		size = "1K"
	}
	if size == "1K" {
		if preset := map[string]string{"3:2": "1536x1024", "2:3": "1024x1536", "16:9": "1536x864", "9:16": "864x1536"}[ratio]; preset != "" {
			return preset, nil
		}
	}
	type limit struct{ edge, area int }
	cap := map[string]limit{
		"512": {1024, 512 * 512}, "1K": {2048, 1024 * 1024}, "2K": {2048, 2048 * 2048},
		"4K": {3840, 3840 * 2160}, "8K": {7680, 7680 * 4320},
	}[size]
	a, b, _ := strings.Cut(ratio, ":")
	x, _ := strconv.Atoi(a)
	y, _ := strconv.Atoi(b)
	if ratio == "21:9" {
		x, y = 7, 3
	}
	scale := min(int(math.Sqrt(float64(cap.area)/float64(x*y))), cap.edge/max(x, y))
	scale = scale / 16 * 16
	return fmt.Sprintf("%dx%d", x*scale, y*scale), nil
}
