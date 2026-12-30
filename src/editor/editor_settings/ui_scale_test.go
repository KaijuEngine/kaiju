package editor_settings

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDecodeUIScale(t *testing.T) {
	for _, raw := range []string{"null", "0", "99", "301", "-1", "160.5", `"auto"`} {
		s := Settings{UIScalePercent: 175}
		if err := s.decodeSettings(json.NewDecoder(strings.NewReader(`{"UIScalePercent":` + raw + `,"RefreshRate":45}`))); err != nil {
			t.Fatal(err)
		}
		if s.UIScalePercent != 0 || s.RefreshRate != 45 {
			t.Fatalf("invalid value %s should restore automatic without losing other settings", raw)
		}
	}
}

func TestUIScaleRoundTrip(t *testing.T) {
	useTestSettingsDirectory(t)
	var s Settings
	if err := s.Load(); err != nil {
		t.Fatal(err)
	}
	if s.UIScalePercent != 0 {
		t.Fatal("new settings should follow the display")
	}
	for _, percent := range []int{100, 175, 160, 300, 0} {
		s.UIScalePercent = percent
		if err := s.Save(); err != nil {
			t.Fatal(err)
		}
		var reopened Settings
		if err := reopened.Load(); err != nil {
			t.Fatal(err)
		}
		if reopened.UIScalePercent != percent {
			t.Fatalf("reopened %d%%, want %d%%", reopened.UIScalePercent, percent)
		}
	}
}
