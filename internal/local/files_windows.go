// SPDX-License-Identifier: GPL-3.0-only
package local

import (
	"errors"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
)

// AtomicWrite commits on the same volume. A concurrent writer cannot cause
// accidental replacement when replace is false.
func AtomicWrite(path string, contents []byte, replace bool) error {
	dir := filepath.Dir(path)
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, ".banana-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(contents)
	if e == nil {
		e = f.Sync()
	}
	if closeErr := f.Close(); e == nil {
		e = closeErr
	}
	if e != nil {
		return e
	}
	from, e := windows.UTF16PtrFromString(f.Name())
	if e != nil {
		return e
	}
	to, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return e
	}
	flags := uint32(windows.MOVEFILE_WRITE_THROUGH)
	if replace {
		flags |= windows.MOVEFILE_REPLACE_EXISTING
	}
	return windows.MoveFileEx(from, to, flags)
}

func Locked(path string, fn func() error) error {
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	f, e := os.OpenFile(path+".lock", os.O_RDWR|os.O_CREATE, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	var o windows.Overlapped
	h := windows.Handle(f.Fd())
	if windows.LockFileEx(h, windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &o) != nil {
		return errors.New("该配置正在更新，请稍后再试")
	}
	defer windows.UnlockFileEx(h, 0, 1, 0, &o)
	return fn()
}
