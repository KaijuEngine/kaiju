// Copyright (c) 2015-present Brent Farris. MIT License.

package gpuid

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	if id, err := parse(""); err != nil || id != nil {
		t.Fatalf("default adapter: %v, %v", id, err)
	}
	for input, want := range map[string]string{
		"1:aB":           "0001:00ab",
		"1002:164E":      "1002:164e",
		"10001:FFFFFFFF": "10001:ffffffff",
	} {
		id, err := parse(input)
		if err != nil || id == nil || id.String() != want {
			t.Errorf("%q returned %v, %v, want %q", input, id, err, want)
		}
	}
	for _, input := range []string{" ", "1", ":2", "1:", "1:2:3", "-1:2", "0x1:2", "1:2 ", "1:g", "100000000:2", "1:000000000"} {
		if id, err := parse(input); err == nil || !strings.Contains(err.Error(), "KAIJU_GPU_ID") || id != nil {
			t.Errorf("invalid input %q returned %v, %v", input, id, err)
		}
	}
}
