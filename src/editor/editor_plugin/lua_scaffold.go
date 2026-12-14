package editor_plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/automation"
)

const starterTool = `return kaiju.editor.tool{
    name = %q,
    parameters = {
        count = {type = "int", min = 1, max = 50, default = 4}
    },
    execute = function(p)
        local stage = kaiju.stage.current()
        for i = 1, p.count do
            stage:create("cube", {position = vec3(i, 0, 0)})
        end
        return p.count
    end
}
`

const starterTest = `local stage = kaiju.stage.current()
local before = stage:summary().count
local created = kaiju.editor.run_tool(%q, {count = 3})
assert(created == 3, "expected the tool to return 3")
assert(stage:summary().count == before + 3, "expected three new entities")
`

var scaffoldWords = regexp.MustCompile(`[A-Za-z0-9]+`)

func localExtensionID(name string) string {
	return "local." + strings.ToLower(strings.Join(scaffoldWords.FindAllString(name, -1), "-"))
}

// ScaffoldLuaExtension creates a new directory containing a runnable tool and
// its editor support files. Empty id and name derive from the folder name.
// An empty body selects the starter. Recorded Lua runs only on invocation.
func ScaffoldLuaExtension(ctx context.Context, path, id, name, body string) (LuaExtension, error) {
	path = filepath.Clean(path)
	if _, err := os.Lstat(path); err == nil {
		return LuaExtension{}, fmt.Errorf("%s already exists, choose a new directory", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return LuaExtension{}, err
	}
	if id == "" {
		id = localExtensionID(filepath.Base(path))
	}
	if name == "" {
		words := scaffoldWords.FindAllString(filepath.Base(path), -1)
		for i, word := range words {
			words[i] = strings.ToUpper(word[:1]) + word[1:]
		}
		name = strings.Join(words, " ")
	}
	source := fmt.Sprintf(starterTool, name)
	test := fmt.Sprintf(starterTest, id+"."+name)
	if body != "" {
		// Preserve the original text, including whitespace in multiline strings.
		source = fmt.Sprintf("return kaiju.editor.tool{\n    name = %q,\n    execute = function()\n%s\n    end\n}\n", name, body)
		test = fmt.Sprintf("kaiju.editor.run_tool(%q)\n", id+"."+name)
	}
	if _, err := session.PrepareExtension(ctx, id, source); err != nil {
		return LuaExtension{}, err
	}
	ext := LuaExtension{ID: id, Name: name, Version: "1.0.0", Entry: "main.lua", Path: path, Source: source, Enabled: true}
	manifest, err := json.MarshalIndent(luaManifest{Type: "lua", APIVersion: 1, LuaExtension: ext}, "", "  ")
	if err != nil {
		return LuaExtension{}, err
	}
	files, err := automation.ExtensionAPI()
	if err != nil {
		return LuaExtension{}, err
	}
	files[pluginConfigFile] = append(manifest, '\n')
	files[ext.Entry] = []byte(source)
	files[filepath.Join("tests", "smoke.lua")] = []byte(test)
	// Keep the hot reloader from seeing a half-written scaffold.
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return LuaExtension{}, err
	}
	temp, err := os.MkdirTemp(parent, luaStaging+"*")
	if err != nil {
		return LuaExtension{}, err
	}
	defer os.RemoveAll(temp)
	if err := os.Mkdir(filepath.Join(temp, "tests"), 0o755); err != nil {
		return LuaExtension{}, err
	}
	for file, data := range files {
		if err := os.WriteFile(filepath.Join(temp, file), data, 0o644); err != nil {
			return LuaExtension{}, err
		}
	}
	if err := ctx.Err(); err != nil {
		return LuaExtension{}, err
	}
	if err := os.Rename(temp, path); err != nil {
		return LuaExtension{}, err
	}
	return ext, nil
}

// SaveLuaRecording installs a recorded script in the global extension folder.
func SaveLuaRecording(ctx context.Context, name, body string) (LuaExtension, error) {
	dir, err := PluginsFolder()
	if err != nil {
		return LuaExtension{}, err
	}
	return saveLuaRecording(ctx, dir, strings.TrimSpace(name), body)
}

func saveLuaRecording(ctx context.Context, dir, name, body string) (LuaExtension, error) {
	if name == "" || strings.TrimSpace(body) == "" {
		return LuaExtension{}, errors.New("enter a tool name and a nonempty recording")
	}
	id := localExtensionID(name)
	_, counts, err := scanLuaExtensions(dir, nil)
	if counts == nil {
		return LuaExtension{}, err
	}
	if counts[id] > 0 {
		return LuaExtension{}, fmt.Errorf("extension %q already exists, choose another name", id)
	}
	return ScaffoldLuaExtension(ctx, filepath.Join(dir, "lua_"+id), id, name, body)
}
