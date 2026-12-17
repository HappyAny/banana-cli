// SPDX-License-Identifier: GPL-3.0-only
package catalog

import "testing"

func TestSizePresets(t *testing.T) {
	for _, tc := range []struct{ size, ratio, want string }{
		{"", "", ""}, {"1K", "", "1024x1024"}, {"", "3:2", "1536x1024"}, {"2K", "1:1", "2048x2048"},
		{"2K", "16:9", "2048x1152"}, {"2K", "9:16", "1152x2048"}, {"4K", "16:9", "3840x2160"},
		{"4K", "1:1", "2880x2880"}, {"4K", "4:3", "3264x2448"}, {"1024x1536", "", "1024x1536"},
	} {
		got, e := Dimensions(tc.size, tc.ratio)
		if got != tc.want || e != nil {
			t.Errorf("%v: got %s %v", tc, got, e)
		}
	}
	if CheckModel(Resolve("nb2"), "openai", "8K", "", false) == nil {
		t.Fatal("8K on nb2")
	}
	if CheckModel(Resolve("nb2"), "openai", "1536x1024", "", false) != nil {
		t.Fatal("explicit pixel setting")
	}
}
