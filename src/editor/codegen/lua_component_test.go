package codegen

import (
	"strings"
	"testing"

	"kaijuengine.com/lua"
)

func TestLuaDeclaration(t *testing.T) {
	L := lua.LuaL_NewState()
	defer L.Close()
	g, err := luaComponent(L, "spin.component.lua", []byte(`-- no callbacks run during discovery
return {
	id='movement', name="Spinner", version=2,
	migrations={{from=1,rename={Velocity='speed'},convert={speed='float'}}},
	fields={
		speed={type='float',default=-3.5,min=-90,max=90,formerly={'old'}},
		direction={type='vec3',default={0,1,0}}, alive={type='bool',default=false},
		texture={type='content',contentType='Texture'}, target={type='entity'},
		["display-name"]={type='string',default=[=[text "end"]=]},
	},
	update=function(self,dt)
		for i=1,3 do if dt>0 then error("end") end end
	end,
	fixedUpdate=function(self,dt) local f=function() return {} end end
}`))
	if err != nil {
		t.Fatal(err)
	}
	c, err := g.ComponentSchema()
	if err != nil || c.Name != "Spinner" || c.Language != "lua" || c.Version != 2 || len(c.Fields) != 6 || !g.Lifecycle.Update || !g.Lifecycle.FixedUpdate || g.Lifecycle.LateUpdate {
		t.Fatalf("%+v %v", c, err)
	}
	f, _ := c.Field("speed")
	if string(f.Default) != "-3.5" || string(f.Max) != "90" || f.Formerly[0] != "old" {
		t.Fatal(f)
	}
	if fields, err := c.Migrate(1, map[string]any{"Velocity": "15"}); err != nil || fields["speed"] == nil {
		t.Fatalf("migration: %v %v", fields, err)
	}
	if lua.GetTop(L) != 0 {
		t.Fatal("compiler stack leaked")
	}
	for _, bad := range []string{
		"error('ran'); return {id='x'}", "return {id='a'..'b'}", "return {id='dup',id='dup'}",
		"return {id='x',fields={entity={type='bool'}}}", "return {id='x', update=123}",
		"return {id='x',fields={x={type='vec3',default={1}}}}", "return {id='x',version=2}",
		"return {id='x',fields={x={type='string',defualt='a'}}}", "return {id='x', start=function(self) end", "",
	} {
		if _, err := luaComponent(L, "bad.component.lua", []byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestLuaAndGoShareIdentity(t *testing.T) {
	dir := testModule(t, map[string]string{
		"src/game.go":                   "package main\n//kaiju:component movement\ntype Move struct{}",
		"src/sub/spinner.component.lua": "return { id='movement' }",
		"src/other.component.lua":       "return {id='other',fields={}}",
		"src/ignored.lua":               "not a component",
	})
	got, err := Discover(dir, []string{"./src/..."}, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "duplicate component ID") || len(got) != 1 || got[0].RegisterKey != "other" {
		t.Fatalf("%v %v", got, err)
	}
}

func TestDiscoverMigrationDirectives(t *testing.T) {
	dir := testModule(t, map[string]string{
		"src/game.go": `package main
//kaiju:component stable
//kaiju:version 2
//kaiju:migrate {"from":1,"rename":{"old":"Speed"}}
type Move struct{Speed int}
//kaiju:component invalid
//kaiju:version 2
//kaiju:migrate {"from":1,"renam":{}}
type Broken struct{}`,
	})
	got, err := Discover(dir, []string{"./src/..."}, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "renam") || len(got) != 1 {
		t.Fatalf("%v %v", got, err)
	}
	s, err := got[0].ComponentSchema()
	if err != nil || s.Version != 2 || s.Migrations[0].Rename["old"] != "Speed" {
		t.Fatalf("%v %v", s, err)
	}
}

func TestNestedLuaSchemaValidation(t *testing.T) {
	L := lua.LuaL_NewState()
	defer L.Close()
	for _, bad := range []string{
		"type='list'",
		"type='list',element={type='array',length=3,element={type='int'},default={1}}",
		"type='array',element={type='float'}",
		"type='array',length=-1,element={type='int'}",
		"type='array',length=2,element={type='int'},default={1}",
		"type='struct',fields={a={type='wrong'}}",
		"type='struct',fields={a={type='float',min=4,max=1}}",
		"type='list',element={type='struct',fields={a={type='int'}}},default={{other=1}}",
		"type='int',element={type='int'}",
	} {
		src := "return {id='bad',fields={items={" + bad + "}}}"
		if _, err := luaComponent(L, "bad.component.lua", []byte(src)); err == nil {
			t.Error("accepted", bad)
		}
	}
}
