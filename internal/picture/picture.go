// SPDX-License-Identifier: GPL-3.0-only

// Package picture validates images on both sides of a remote job.
package picture

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	_ "golang.org/x/image/webp"
)

const MaxBytes = 96 << 20
const MaxInput = 14 << 20
const maxPixels = 72_000_000

type Input struct {
	Data []byte
	Mime string
}
type Result struct {
	Data          []byte
	Width, Height int
	SHA           string
	Alpha         bool
	Format        string
}

func Sum(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
func read(f *os.File, limit int) ([]byte, error) {
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > int64(limit) {
		return nil, errors.New("文件必须是大小符合限制的非空普通文件")
	}
	data, e := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if e != nil || len(data) > limit {
		return nil, errors.New("读取图片失败或文件过大")
	}
	return data, nil
}
func ReadInput(path string, limit int) (Input, error) {
	var result Input
	f, e := os.Open(path)
	if e != nil {
		return result, e
	}
	raw, e := read(f, limit)
	if e != nil {
		return result, e
	}
	_, format, e := decode(raw)
	if e != nil {
		return result, e
	}
	return Input{Data: raw, Mime: "image/" + format}, nil
}

// ReadArtifact confines reads to the job directory, including symlink resolution.
func ReadArtifact(root, name string) ([]byte, error) {
	r, e := os.OpenRoot(root)
	if e != nil {
		return nil, e
	}
	defer r.Close()
	if !filepath.IsLocal(name) {
		return nil, errors.New("图片路径越界")
	}
	f, e := r.Open(name)
	if e != nil {
		return nil, e
	}
	return read(f, MaxBytes)
}

func decode(data []byte) (image.Image, string, error) {
	cfg, format, e := image.DecodeConfig(bytes.NewReader(data))
	if e != nil || (format != "png" && format != "jpeg" && format != "webp") {
		return nil, "", errors.New("图片格式无效，仅支持 PNG、JPEG、WebP")
	}
	// The 8K preset at 8:1 can be 22528 x 2816.
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 24576 || cfg.Height > 24576 || cfg.Width > maxPixels/cfg.Height {
		return nil, "", errors.New("图片尺寸超出限制")
	}
	im, got, e := image.Decode(bytes.NewReader(data))
	if e != nil || got != format || im.Bounds().Dx() != cfg.Width || im.Bounds().Dy() != cfg.Height {
		return nil, "", errors.New("图片内容损坏或不完整")
	}
	return im, format, nil
}

func Prepare(raw []byte, path string, transparent bool) (Result, error) {
	var res Result
	if len(raw) > MaxBytes {
		return res, errors.New("图片超过 96 MiB")
	}
	im, kind, e := decode(raw)
	if e != nil {
		return res, e
	}
	res.Width = im.Bounds().Dx()
	res.Height = im.Bounds().Dy()
	if v, ok := im.(interface{ Opaque() bool }); ok {
		res.Alpha = !v.Opaque()
	}
	if transparent && !res.Alpha {
		return res, errors.New("返回图片没有透明像素，未按透明图保存")
	}
	target := "png"
	if ext := strings.ToLower(filepath.Ext(path)); ext == ".jpg" || ext == ".jpeg" {
		target = "jpeg"
	}
	if target != kind {
		var b bytes.Buffer
		if target == "jpeg" {
			if res.Alpha {
				return res, errors.New("JPEG 不支持透明像素，请改用 PNG")
			}
			e = jpeg.Encode(&b, im, &jpeg.Options{Quality: 95})
		} else {
			e = png.Encode(&b, im)
		}
		if e != nil {
			return res, e
		}
		raw = b.Bytes()
	}
	res.Data = raw
	res.Format = target
	res.SHA = Sum(raw)
	return res, nil
}

func (r Result) Matches(ratio string) bool {
	if ratio == "" {
		return true
	}
	var w, h float64
	if _, e := fmt.Sscanf(ratio, "%f:%f", &w, &h); e != nil {
		return false
	}
	return math.Abs((float64(r.Width)*h)/(float64(r.Height)*w)-1) < 0.03
}
