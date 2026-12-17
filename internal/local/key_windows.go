// SPDX-License-Identifier: GPL-3.0-only
package local

import (
	"banana-cli/internal/catalog"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
func transform(src []byte, encrypt bool, scope []byte) ([]byte, error) {
	if len(src) == 0 || len(src) > 16384 {
		return nil, errors.New("无效的凭据长度")
	}
	in := windows.DataBlob{Size: uint32(len(src)), Data: &src[0]}
	var out windows.DataBlob
	var extra *windows.DataBlob
	if len(scope) > 0 {
		extra = &windows.DataBlob{Size: uint32(len(scope)), Data: &scope[0]}
	}
	var e error
	if encrypt {
		e = windows.CryptProtectData(&in, nil, extra, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		e = windows.CryptUnprotectData(&in, nil, extra, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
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

type Credential struct {
	Path, Env, Name string
	scope           []byte
}

func ForProvider(dir, name string, p catalog.Provider) Credential {
	if name == "google" && p == catalog.Google() {
		return Credential{Path: KeyPath(dir), Env: "GEMINI_API_KEY", Name: name}
	}
	// Scope both the storage path and DPAPI entropy to this destination.
	hash := sha256.Sum256([]byte(strings.Join([]string{name, p.Type, p.BaseURL, p.Auth}, "\x00")))
	// Environment overrides must not follow a recycled name to another site.
	suffix := strings.ToUpper(strings.ReplaceAll(name, "-", "_") + "_" + hex.EncodeToString(hash[:8]))
	return Credential{Path: filepath.Join(dir, "providers", hex.EncodeToString(hash[:])+".dat"), Env: "BANANA_API_KEY_" + suffix, Name: name, scope: hash[:]}
}
func (c Credential) Source() string {
	if os.Getenv(c.Env) != "" {
		return c.Env
	}
	if _, e := os.Stat(c.Path); e == nil {
		return "Windows DPAPI 文件"
	}
	return "未设置"
}
func (c Credential) Save(raw []byte, replace bool) error {
	key := bytes.TrimSpace(raw)
	if !validKey(key) {
		return errors.New("API Key 格式无效")
	}
	b, e := transform(key, true, c.scope)
	if e != nil {
		return e
	}
	path := c.Path
	return Locked(path, func() error {
		if _, err := os.Stat(path); err == nil && !replace {
			return errors.New("已有 API Key，更新请明确加 --replace")
		}
		return AtomicWrite(path, b, replace)
	})
}
func (c Credential) Clear() error {
	path := c.Path
	return Locked(path, func() error {
		if e := os.Remove(path); e != nil && !os.IsNotExist(e) {
			return e
		}
		return nil
	})
}
func GetKey(dir string) (string, error) {
	return ForProvider(dir, "google", catalog.Google()).Get()
}
func (c Credential) Get() (string, error) {
	if env := os.Getenv(c.Env); env != "" {
		if !validKey([]byte(env)) {
			return "", fmt.Errorf("%s 格式错误", c.Env)
		}
		return env, nil
	}
	b, e := os.ReadFile(c.Path)
	if e != nil {
		return "", fmt.Errorf("请先用 banana login --provider %s 保存密钥，或设置 %s", c.Name, c.Env)
	}
	key, e := transform(b, false, c.scope)
	if e != nil {
		return "", e
	}
	defer clear(key)
	if !validKey(key) {
		return "", errors.New("密钥不可用，请重新配置")
	}
	return string(key), nil
}
