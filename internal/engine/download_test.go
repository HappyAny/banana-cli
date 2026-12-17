// SPDX-License-Identifier: GPL-3.0-only
package engine

import "testing"

func TestDownloadAddress(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:443", "10.0.0.1:443", "192.168.2.1:443", "169.254.169.254:443", "[::1]:443", "[::ffff:127.0.0.1]:443", "[fc00::1]:443", "[64:ff9b::a00:1]:443", "100.64.1.2:443", "203.0.113.1:443", "8.8.8.8:80", "example.org:443"} {
		if checkDownloadAddress("", addr, nil) == nil {
			t.Error(addr)
		}
	}
	for _, addr := range []string{"8.8.8.8:443", "[2606:4700:4700::1111]:443"} {
		if checkDownloadAddress("", addr, nil) != nil {
			t.Error(addr)
		}
	}
}
