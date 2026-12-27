package main

import (
	"path/filepath"
	"testing"
)

func TestNESCLIRejectsUnknownFlags(t *testing.T) {
	if _, err := parseConfig([]string{"capture", "--mystery"}); err == nil {
		t.Fatal("unknown CLI flag accepted")
	}
}

func TestCacheOutput(t *testing.T) {
	root := filepath.Join(t.TempDir(), "cache dir")
	for _, tc := range []struct{ root, explicit, want string }{
		{"", "", "../.cache/uiconform/nes"},
		{root, "", filepath.Join(root, "uiconform", "nes")},
		{root, "custom", "custom"},
	} {
		t.Setenv("KAIJU_ENGINE_CACHE", tc.root)
		args := []string{"capture"}
		if tc.explicit != "" {
			args = append(args, "--out", tc.explicit)
		}
		c, err := parseConfig(args)
		if err != nil || c.out != tc.want {
			t.Fatalf("output %q, want %q, error %v", c.out, tc.want, err)
		}
	}
}
