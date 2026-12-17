// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"banana-cli/internal/picture"
	"encoding/json"
	"errors"
)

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

func interactionsBody(q Request) ([]byte, error) {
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
	return json.Marshal(map[string]any{"model": q.Model, "input": parts, "response_format": format, "store": false})
}
func interactionsResult(data []byte) ([]byte, error) {
	var answer response
	if err := json.Unmarshal(data, &answer); err != nil {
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

func nativeBody(q Request) ([]byte, error) {
	parts := make([]any, 0, len(q.Inputs)+1)
	for _, im := range q.Inputs {
		parts = append(parts, map[string]any{"inlineData": map[string]any{"mimeType": im.Mime, "data": im.Data}})
	}
	parts = append(parts, map[string]string{"text": q.Prompt})
	image := map[string]string{}
	if q.Size != "" {
		image["imageSize"] = q.Size
	}
	if q.Ratio != "" {
		image["aspectRatio"] = q.Ratio
	}
	if q.Transparent {
		image["background"] = "TRANSPARENT"
	}
	config := map[string]any{"responseModalities": []string{"TEXT", "IMAGE"}}
	if len(image) > 0 {
		config["imageConfig"] = image
	}
	return json.Marshal(map[string]any{
		"contents":         []any{map[string]any{"role": "user", "parts": parts}},
		"generationConfig": config,
	})
}
func nativeResult(data []byte) ([]byte, error) {
	type blob struct{ Data []byte }
	var res struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Thought bool
					Inline  blob `json:"inlineData"`
					Snake   blob `json:"inline_data"`
				}
			}
		}
	}
	if json.Unmarshal(data, &res) != nil {
		return nil, errors.New("Gemini generateContent 响应格式无效")
	}
	for _, candidate := range res.Candidates {
		for _, part := range candidate.Content.Parts {
			if part.Thought {
				continue
			}
			for _, b := range []blob{part.Inline, part.Snake} {
				if len(b.Data) > 0 && len(b.Data) <= picture.MaxBytes {
					return b.Data, nil
				}
			}
		}
	}
	return nil, errors.New("响应中没有可用的 Gemini inlineData 图片")
}
