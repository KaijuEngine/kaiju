package component_schema

import (
	"encoding/json"
	"reflect"
	"testing"
)

func migrationFixture() Component {
	return Component{
		ID: "player", Version: 3, Name: "Player", Language: "go",
		Fields: []Field{
			{Name: "max", Kind: Uint, Formerly: []string{"health", "Maximum"}},
			{Name: "active", Kind: Bool},
		},
		Migrations: []Migration{
			{From: 1, Rename: map[string]string{"hp": "life"}},
			{From: 2, Rename: map[string]string{"life": "max"},
				Convert:  map[string]Kind{"max": Uint},
				Defaults: map[string]json.RawMessage{"active": json.RawMessage("true")}},
		},
	}
}

func TestMigrationChain(t *testing.T) {
	c := migrationFixture()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, language := range []string{"go", "lua"} {
		c.Language = language
		for _, tc := range []struct {
			version      int
			before, want map[string]any
		}{
			{0, map[string]any{"hp": "18446744073709551615", "active": false, "notes": 5},
				map[string]any{"max": ^uint64(0), "active": false, "notes": 5}},
			{1, nil, map[string]any{"active": true}},
			{2, map[string]any{"life": "0"}, map[string]any{"max": uint64(0), "active": true}},
			{3, map[string]any{"health": 30}, map[string]any{"max": 30}},
			{3, map[string]any{"Maximum": 12}, map[string]any{"max": 12}},
		} {
			raw, _ := json.Marshal(tc.before)
			got, err := c.Migrate(tc.version, tc.before)
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("%s v%d %v: got %v, %v", language, tc.version, tc.before, got, err)
			}
			if after, _ := json.Marshal(tc.before); string(raw) != string(after) {
				t.Fatalf("modified original %s to %s", raw, after)
			}
			if again, err := c.Migrate(c.Version, got); err != nil || !reflect.DeepEqual(got, again) {
				t.Fatalf("reapplied migration: %v, %v", again, err)
			}
		}
	}
}

func TestMigrationRejectsUnsafeBindings(t *testing.T) {
	c := migrationFixture()
	for _, tc := range []struct {
		version int
		before  map[string]any
	}{
		{-1, nil}, {4, nil},
		{1, map[string]any{"hp": "3", "max": 4}},
		{2, map[string]any{"life": "18446744073709551616"}},
		{1, map[string]any{"hp": 2.75}},
		{2, map[string]any{"life": -1}},
		{2, map[string]any{"life": nil}},
		{2, map[string]any{"life": []int{2}}},
		{3, map[string]any{"Maximum": 0, "max": 10}},
		{3, map[string]any{"Maximum": 0, "health": 10}},
	} {
		raw, _ := json.Marshal(tc.before)
		if _, err := c.Migrate(tc.version, tc.before); err == nil {
			t.Fatalf("accepted v%d %s", tc.version, raw)
		}
		if after, _ := json.Marshal(tc.before); string(raw) != string(after) {
			t.Fatalf("modified original %s to %s", raw, after)
		}
	}
}

func TestMigrationMetadataValidation(t *testing.T) {
	for _, invalidate := range []func(*Component){
		func(c *Component) { c.Version++ },
		func(c *Component) { c.Migrations[0].From = 2 },
		func(c *Component) { c.Migrations[0].Rename["hp"] = "missing" },
		func(c *Component) { c.Migrations[0].Rename["duplicate"] = "life" },
		func(c *Component) { c.Migrations[1].Convert["max"] = Opaque },
		func(c *Component) { c.Migrations[1].Convert["max"] = String },
		func(c *Component) { c.Migrations[1].Defaults["active"] = json.RawMessage("1") },
		func(c *Component) { c.Fields[1].Formerly = []string{"health"} },
		func(c *Component) { c.Fields[1].Formerly = []string{"max"} },
		func(c *Component) { c.Fields[1].Formerly = []string{""} },
	} {
		c := migrationFixture()
		invalidate(&c)
		if err := c.Validate(); err == nil {
			t.Fatalf("accepted invalid migration: %+v", c)
		}
	}
}
