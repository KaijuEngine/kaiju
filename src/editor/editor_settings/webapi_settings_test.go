/******************************************************************************/
/* webapi_settings_test.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_settings

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLegacyCredentialsNeverActivateMCP(t *testing.T) {
	s := Settings{}
	s.setDefaults()
	err := s.decodeSettings(json.NewDecoder(strings.NewReader(`{"WebAPI":{"Enabled":true,"AllowSave":true,"Port":2200,"APIKey":"old"}}`)))
	if err != nil || s.MCP != (MCPSettings{Port: 2200, APIKey: "old"}) {
		t.Fatal(s.MCP, err)
	}
	err = s.decodeSettings(json.NewDecoder(strings.NewReader(`{"MCP":{"Enabled":true,"Port":2201,"AllowBuild":true,"APIKey":"new"}}`)))
	if err != nil || s.MCP != (MCPSettings{Port: 2201, APIKey: "new", Enabled: true, AllowBuild: true}) {
		t.Fatal(s.MCP, err)
	}
}

func TestPluginRebuildRequiresExplicitOptIn(t *testing.T) {
	var s Settings
	if err := s.decodeSettings(json.NewDecoder(strings.NewReader(`{"MCP":{"Enabled":true,"AllowBuild":true,"AllowLaunch":true}}`))); err != nil {
		t.Fatal(err)
	}
	if s.MCP.AllowPluginRebuild {
		t.Fatal("existing build and launch grants enabled plugin replacement")
	}
	s.MCP.AllowPluginRebuild = true
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var reopened Settings
	if err := reopened.decodeSettings(json.NewDecoder(strings.NewReader(string(raw)))); err != nil {
		t.Fatal(err)
	}
	if !reopened.MCP.AllowPluginRebuild {
		t.Fatal("lost explicit plugin rebuild permission on restart")
	}
}

func TestNormalizeMCPUsesDefaultPortAndGeneratesKey(t *testing.T) {
	settings := Settings{}
	settings.NormalizeMCP()
	if settings.MCP.Port != 39393 {
		t.Fatalf("port = %d, want 39393", settings.MCP.Port)
	}
	if settings.MCP.APIKey == "" {
		t.Fatal("expected generated API key")
	}
}

func TestNormalizeMCPPreservesValidValues(t *testing.T) {
	settings := Settings{
		MCP: MCPSettings{
			Enabled: true,
			Port:    2020,
			APIKey:  "secret",
		},
	}
	settings.NormalizeMCP()
	if !settings.MCP.Enabled {
		t.Fatal("enabled should be preserved")
	}
	if settings.MCP.Port != 2020 {
		t.Fatalf("port = %d, want 2020", settings.MCP.Port)
	}
	if settings.MCP.APIKey != "secret" {
		t.Fatalf("APIKey = %q, want secret", settings.MCP.APIKey)
	}
}
