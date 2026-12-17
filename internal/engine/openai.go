// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"banana-cli/internal/picture"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/textproto"
	"strings"
)

// The Images API uses JSON for text-to-image and multipart for edits.
// Never include a local path or the user's original file name.
func imagesBody(q Request, b64 bool) ([]byte, string, error) {
	fields := map[string]any{"model": q.Model, "prompt": q.Prompt, "n": 1}
	if q.Pixels != "" {
		fields["size"] = q.Pixels
	}
	if q.Quality != "" {
		fields["quality"] = q.Quality
	}
	if q.Transparent {
		fields["background"] = "transparent"
		fields["output_format"] = "png"
	}
	if b64 {
		fields["response_format"] = "b64_json"
	}
	if len(q.Inputs) == 0 {
		b, e := json.Marshal(fields)
		return b, "application/json", e
	}
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	for name, v := range fields {
		if e := writer.WriteField(name, fmt.Sprint(v)); e != nil {
			return nil, "", e
		}
	}
	field := "image"
	if len(q.Inputs) > 1 {
		field = "image[]"
	}
	for i, im := range q.Inputs {
		ext := map[string]string{"image/png": "png", "image/jpeg": "jpg", "image/webp": "webp"}[im.Mime]
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="image-%d.%s"`, field, i+1, ext))
		h.Set("Content-Type", im.Mime)
		part, e := writer.CreatePart(h)
		if e != nil {
			return nil, "", e
		}
		if _, e = part.Write(im.Data); e != nil {
			return nil, "", e
		}
	}
	if e := writer.Close(); e != nil {
		return nil, "", e
	}
	return buf.Bytes(), writer.FormDataContentType(), nil
}
func (a API) imagesResult(ctx context.Context, data []byte) ([]byte, error) {
	var res struct {
		Data []struct {
			B64 string `json:"b64_json"`
			URL string `json:"url"`
		}
	}
	if json.Unmarshal(data, &res) != nil || len(res.Data) == 0 {
		return nil, errors.New("OpenAI Images 未返回图片数据")
	}
	v := res.Data[0]
	s := v.B64
	if s == "" && strings.HasPrefix(v.URL, "data:image/") {
		s = v.URL
	}
	if s == "" && v.URL != "" {
		return a.download(ctx, v.URL)
	}
	if strings.HasPrefix(s, "data:image/") {
		_, s, _ = strings.Cut(s, ";base64,")
	}
	decoded, e := base64.StdEncoding.DecodeString(s)
	if e != nil || len(decoded) == 0 || len(decoded) > picture.MaxBytes {
		return nil, errors.New("OpenAI Images 的 b64_json 图片无效或过大")
	}
	return decoded, nil
}
