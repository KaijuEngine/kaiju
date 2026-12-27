// Copyright (c) 2015-present Brent Farris. MIT License.

package texfilter

import (
	"os"
	"runtime"
	"testing"
)

func TestAnisotropyStartupValue(t *testing.T) {
	const key = "KAIJU_MAX_ANISOTROPY"
	want := parseLimit(runtime.GOOS, os.Getenv(key))
	if MaxAnisotropy() != want {
		t.Fatalf("startup value %d, want %d", MaxAnisotropy(), want)
	}
	for _, value := range []string{"1", "8"} {
		t.Setenv(key, value)
		if MaxAnisotropy() != want {
			t.Fatal("an environment change invalidated cached samplers")
		}
	}
}

func TestDesktopAnisotropyLimit(t *testing.T) {
	for _, platform := range []string{"windows", "linux", "darwin"} {
		for value, want := range map[string]uint32{
			"1": 1, "2": 2, "4": 4, "8": 8, "16": 16,
			"": 0, "0": 0, "-1": 0, "3": 0, "32": 0, "4x": 0, "auto": 0,
		} {
			if got := parseLimit(platform, value); got != want {
				t.Errorf("%s %q: got %d, want %d", platform, value, got, want)
			}
		}
	}
	for _, platform := range []string{"android", "ios", "js"} {
		if parseLimit(platform, "1") != 0 {
			t.Errorf("desktop anisotropy applied to %s", platform)
		}
	}
}

func TestAnisotropyProfileCap(t *testing.T) {
	for _, tc := range []struct {
		profile       int
		startup, want uint32
	}{
		{0, 0, 0}, {0, 4, 4}, {2, 4, 2}, {16, 4, 4}, {4, 1, 1},
		{8, parseLimit("android", "1"), 8}, {-1, 4, 4}, {3, 0, 0},
	} {
		if got := resolve(tc.profile, tc.startup); got != tc.want {
			t.Errorf("profile %d, startup %d: got %d, want %d", tc.profile, tc.startup, got, tc.want)
		}
	}
}
