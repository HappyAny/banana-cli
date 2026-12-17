// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"banana-cli/internal/catalog"
	"banana-cli/internal/picture"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
)

const Endpoint = catalog.GoogleURL + "/interactions"

type API struct {
	Provider  catalog.Provider
	Key       string
	Transport http.RoundTripper
}

// Do not follow redirect targets, echo provider response text, or retry a POST.
// A disconnected client cannot tell whether the server billed the request.
func (a API) send(ctx context.Context, method, endpoint, contentType string, body []byte, limit int64) ([]byte, error) {
	if a.Key == "" {
		return nil, errors.New("请先为所选服务配置 API Key")
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("服务地址无效")
	}
	if a.Provider.Auth == "bearer" {
		req.Header.Set("Authorization", "Bearer "+a.Key)
	} else {
		req.Header.Set("x-goog-api-key", a.Key)
	}
	if a.Provider.Type == "interactions" && method == "POST" {
		req.Header.Set("Api-Revision", "2026-05-20")
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Accept", "application/json")
	client := http.Client{Transport: a.Transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if method == "GET" {
			return nil, errors.New("无法连接模型列表接口")
		}
		return nil, errors.New("API 连接中断，可能已计费，未重试")
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 401, 403:
		return nil, errors.New("API 拒绝访问，请核对服务、认证方式、API Key 和额度")
	case 429:
		return nil, errors.New("API 超出配额或频率限制，未重试")
	case 400, 422:
		return nil, errors.New("API 参数错误，请核对模型、尺寸、比例和参考图")
	case 404:
		return nil, errors.New("API 返回 HTTP 404，请检查协议、基础地址、版本路径和模型 ID")
	}
	if res.StatusCode >= 300 && res.StatusCode < 400 {
		return nil, errors.New("已拒绝重定向，未转发 API Key")
	}
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("API 返回 HTTP %d，未重试", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil || int64(len(data)) > limit {
		return nil, errors.New("API 响应过大或读取失败")
	}
	return data, nil
}
func (a API) Generate(ctx context.Context, q Request) ([]byte, error) {
	var body []byte
	var err error
	var decode func([]byte) ([]byte, error)
	contentType := "application/json"
	switch a.Provider.Type {
	case "gemini":
		body, err = nativeBody(q)
		decode = nativeResult
	case "openai":
		body, contentType, err = imagesBody(q, a.Provider.B64)
		decode = func(data []byte) ([]byte, error) { return a.imagesResult(ctx, data) }
	case "interactions":
		body, err = interactionsBody(q)
		decode = interactionsResult
	default:
		return nil, errors.New("未知 API 协议")
	}
	if err != nil {
		return nil, err
	}
	data, err := a.send(ctx, http.MethodPost, a.Provider.Endpoint(q.Model, len(q.Inputs)), contentType, body, picture.MaxBytes*4/3+(8<<20))
	if err != nil {
		return nil, err
	}
	return decode(data)
}

func (a API) Models(ctx context.Context) ([]string, error) {
	data, err := a.send(ctx, http.MethodGet, a.Provider.BaseURL+"/models", "", nil, 4<<20)
	if err != nil {
		return nil, err
	}
	var body struct {
		Models []struct{ Name string }
		Data   []struct{ ID string }
	}
	if json.Unmarshal(data, &body) != nil {
		return nil, errors.New("无法识别模型列表响应")
	}
	var ids []string
	seen := map[string]bool{}
	add := func(s string) {
		if s != "" && catalog.ValidModel(s) && !strings.Contains(s, a.Key) && !seen[s] {
			ids = append(ids, s)
			seen[s] = true
		}
	}
	for _, m := range body.Models {
		add(strings.TrimPrefix(m.Name, "models/"))
	}
	for _, m := range body.Data {
		add(m.ID)
	}
	if len(ids) == 0 {
		return nil, errors.New("服务没有返回可识别的模型列表，请查阅该服务文档")
	}
	sort.Strings(ids)
	return ids, nil
}
