// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"banana-cli/internal/picture"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

const Model = "gemini-nano-banana-3"
const Endpoint = "https://generativelanguage.googleapis.com/v1beta/interactions"

type Gemini struct {
	Key       string
	Transport http.RoundTripper
}
type part struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
	Data []byte `json:"data,omitempty"`
	MIME string `json:"mime_type,omitempty"`
}
type response struct {
	Status string `json:"status"`
	Steps  []struct {
		Type    string `json:"type"`
		Content []part `json:"content"`
	} `json:"steps"`
}

func (g Gemini) Generate(ctx context.Context, q Request) ([]byte, error) {
	if g.Key == "" {
		return nil, errors.New("没有 API Key，请运行 banana login --via api")
	}
	parts := make([]part, 0, len(q.Inputs)+1)
	for _, im := range q.Inputs {
		parts = append(parts, part{Type: "image", MIME: im.Mime, Data: im.Data})
	}
	parts = append(parts, part{Type: "text", Text: q.Prompt})
	format := map[string]string{"type": "image", "mime_type": "image/png"}
	if q.Size != "" {
		format["image_size"] = q.Size
	}
	if q.Ratio != "" {
		format["aspect_ratio"] = q.Ratio
	}
	if q.Transparent {
		format["background"] = "transparent"
	}
	payload, err := json.Marshal(map[string]any{"model": Model, "input": parts, "response_format": format, "store": false})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, Endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("x-goog-api-key", g.Key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Api-Revision", "2026-05-20")
	req.Header.Set("Accept", "application/json")
	client := http.Client{Transport: g.Transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	// Deliberately send a single POST. The service may have accepted a request
	// even when an interrupted connection yields no response.
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("Gemini API 连接中断，可能已计费，未重试")
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 401, 403:
		return nil, errors.New("Gemini API 拒绝访问，请核对 API Key、地区、项目和计费设置")
	case 429:
		return nil, errors.New("Gemini API 超出配额或频率限制，未重试")
	case 400:
		return nil, errors.New("Gemini API 参数错误，请核对尺寸、比例与参考图")
	}
	if res.StatusCode >= 300 && res.StatusCode < 400 {
		return nil, errors.New("已拒绝重定向，未转发 API Key")
	}
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("Gemini API 返回 HTTP %d，未重试", res.StatusCode)
	}
	const limit = picture.MaxBytes*4/3 + (8 << 20)
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(data) > limit {
		return nil, errors.New("Gemini 响应过大或读取失败")
	}
	var answer response
	if err = json.Unmarshal(data, &answer); err != nil {
		return nil, errors.New("Gemini 响应格式无效")
	}
	if answer.Status != "" && answer.Status != "completed" {
		return nil, errors.New("服务端未完成生成，未自动重试")
	}
	for i := len(answer.Steps) - 1; i >= 0; i-- {
		s := answer.Steps[i]
		if s.Type != "model_output" {
			continue
		}
		for j := len(s.Content) - 1; j >= 0; j-- {
			v := s.Content[j]
			if v.Type == "image" && len(v.Data) > 0 && len(v.Data) <= picture.MaxBytes {
				return v.Data, nil
			}
		}
	}
	return nil, errors.New("响应没有可用图片，未写入输出文件")
}
