// SPDX-License-Identifier: GPL-3.0-only
package local

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

func validKey(b []byte) bool {
	if len(b) < 8 || len(b) > 4096 {
		return false
	}
	for _, v := range b {
		if v < 33 || v > 126 {
			return false
		}
	}
	return true
}
func transform(src []byte, encrypt bool) ([]byte, error) {
	if len(src) == 0 || len(src) > 16384 {
		return nil, errors.New("无效的凭据长度")
	}
	in := windows.DataBlob{Size: uint32(len(src)), Data: &src[0]}
	var out windows.DataBlob
	var e error
	if encrypt {
		e = windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		e = windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if e != nil {
		return nil, errors.New("Windows 无法处理当前用户的加密凭据")
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	view := unsafe.Slice(out.Data, int(out.Size))
	result := bytes.Clone(view)
	clear(view)
	return result, nil
}
func KeyPath(dir string) string { return filepath.Join(dir, "credentials.dat") }

func SaveKey(dir string, raw []byte, replace bool) error {
	key := bytes.TrimSpace(raw)
	if !validKey(key) {
		return errors.New("API Key 格式无效")
	}
	b, e := transform(key, true)
	if e != nil {
		return e
	}
	path := KeyPath(dir)
	return Locked(path, func() error {
		if _, err := os.Stat(path); err == nil && !replace {
			return errors.New("已有 API Key，更新请明确加 --replace")
		}
		return AtomicWrite(path, b, replace)
	})
}
func ClearKey(dir string) error {
	path := KeyPath(dir)
	return Locked(path, func() error {
		if e := os.Remove(path); e != nil && !os.IsNotExist(e) {
			return e
		}
		return nil
	})
}
func GetKey(dir string) (string, error) {
	if env := os.Getenv("GEMINI_API_KEY"); env != "" {
		if !validKey([]byte(env)) {
			return "", errors.New("GEMINI_API_KEY 格式错误")
		}
		return env, nil
	}
	b, e := os.ReadFile(KeyPath(dir))
	if e != nil {
		return "", errors.New("请先用 banana login --via api 保存密钥，或设置 GEMINI_API_KEY")
	}
	key, e := transform(b, false)
	if e != nil {
		return "", e
	}
	defer clear(key)
	if !validKey(key) {
		return "", errors.New("密钥不可用，请重新配置")
	}
	return string(key), nil
}
