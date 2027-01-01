# Localizing Kaiju

Kaiju ships English, Brazilian Portuguese, French, Italian, German and Spanish
catalogs for the launcher and editor. The main menus, action palette, shared
dialogs and built-in workspaces use the same catalog. Coverage includes Stage,
Content, UI Studio, Animation, VFX, Motion FX, Materials, Lighting, Terrain,
Scripting and Settings.

The editor translates built-in tooltips and preset descriptions, validation
messages, log captions and reports such as playtest image comparisons. It
preserves project names, authored descriptions, code, paths and identifiers.
Machine-readable reports and log files keep their original values. Unrecognized
diagnostics and details supplied by external tools, plugins or the operating
system can still appear in their original language.

Choose a language in the launcher to switch immediately. In an open project, choose
**Settings → Editor → Language**, leave Settings to save and restart the editor.
System uses the OS preference at startup. The preference is per user. It does
not change the project, key bindings, entity names, asset identifiers or the
language of a running game. The editor accepts a comma or a period in a scalar
decimal field. It displays a period after commit. File formats are unchanged.

## Use the same service in a game

Place a directory named `locales` alongside `src/game_host/game_host.go` in the
game. Create `manifest.json` with the following contents.

```json
{
  "version": 1,
  "default": "en",
  "languages": [
    {"tag":"en","name":"English","file":"en.json"},
    {"tag":"es","name":"Español","file":"es.json"}
  ]
}
```

In `en.json` define the complete set of keys.

```json
{"version":1,"locale":"en","messages":{
  "hud.ready":"Ready",
  "hud.welcome":"Welcome, {name}!",
  "hud.lives":{"one":"{count} life","other":"{count} lives"}
}}
```

In `es.json` translate whole messages. Translation values are plain text.

```json
{"version":1,"locale":"es","messages":{
  "hud.ready":"Listo",
  "hud.welcome":"¡Hola, {name}!",
  "hud.lives":{"one":"{count} vida","other":"{count} vidas"}
}}
```

Import `embed` and declare the files at package scope in the game.

```go
//go:embed locales
var translations embed.FS
```

Call the following helper from `NewGameHost` before loading the Stage. Pass
`translations` as the filesystem and a function that updates a label or rebuilds
a screen. Handle the returned error and retain the cleanup function for teardown.

```go
package example

import (
    "io/fs"

    "kaijuengine.com/engine"
    "kaijuengine.com/localization"
)

func Install(host *engine.Host, files fs.FS, refresh func(string)) (func(), error) {
    m, err := localization.Load(files, "locales/manifest.json")
    if err != nil {
        return nil, err
    }
    if err := m.SetLocale(localization.String()); err != nil {
        return nil, err
    }
    host.Messages = m
    update := func() { refresh(m.Text("hud.ready")) }
    id := m.Changed.Add(update)
    update()
    return func() { m.Changed.Remove(id) }, nil
}
```

Call `host.Messages.SetLocale("es-MX")` on the UI thread to switch to Spanish.
Each host owns its selection. A change publishes the new selection before
notifying subscribers once. Repeating the same request has no effect. An invalid
tag returns an error and preserves the previous selection. A valid unsupported
tag uses the application default. Existing documents need a refresh.

Use `m.Format("hud.welcome", localization.Args{"name": name})` and
`m.Plural("hud.lives", lives, nil)` in Go. Inside a Kaiju Go template the
same host provides these helpers. Pass a `localization.Args` value as
`.Args` and an integer as `.Lives`.

```html
<button onclick="start">{{t "hud.ready"}}</button>
<span title="{{tf "hud.welcome" .Args}}">{{tp "hud.lives" .Lives}}</span>
```

`document.TransformHTMLWithMessages` accepts an explicit catalog for a preview.
The two-argument form `{{t "hud.ready" "Ready"}}` supplies a fallback for tools
with no installed catalog. HTML escaping still applies. Use `{{` and `}}` in
JSON messages for literal braces. Keep argument names identical across variants.
Arguments are printable values. The plural selector takes an integer. Supply
`other` and the applicable cardinal forms. The rule follows the language of the
message that actually supplied the text. An unknown key displays in brackets
and emits one warning per key and requested locale.

## Add a language or region

Use canonical BCP 47 tags. Register a file and native name in the manifest.
The default catalog defines message names, plain versus plural shape and
required arguments. Regional files can contain only the differences.
The lookup order is exact tag, language with any explicit script, configured
regional default and application default. Duplicate candidates are skipped.
For example, the editor sets `"defaults":{"pt":"pt-BR"}`. Both `pt` and
`pt-PT` can use Brazilian Portuguese. `es-MX` uses general Spanish. A request
for a specific script does not silently select a different script via the base
language. Register explicit script variants before adding those locales.

For additional glyphs, supply matching metrics, atlases and strikes using
[Building fonts](fonts/building_fonts.md). Configure alternate faces with
`host.FontCache().SetFallbackFaces(...)` before building labels. Check names
as well as translated messages. Additional scripts may need shaping,
bidirectional layout, line breaking and native composition support.

## Review editor translations

The catalogs live in
[`editor/locales`](../../src/editor/editor_embedded_content/editor_content/editor/locales/).
The five translations of the English source are AI drafts for community review.
No online service runs during lookup. Use these terms consistently in menu
commands and search results. Preserve Kaiju, file extensions, search operators,
shortcuts, project data, IDs and handler names.

| English | Português (Brasil) | Français | Italiano | Deutsch | Español |
| --- | --- | --- | --- | --- | --- |
| Stage | cena | scène | scena | Szene | escena |
| Entity | entidade | entité | entità | Entität | entidad |
| Workspace | espaço de trabalho | espace de travail | area di lavoro | Arbeitsbereich | espacio de trabajo |
| Asset | recurso | ressource | risorsa | Asset | recurso |

To try one correction, create `locales/pt-BR.json` beside the editor's
per-user `settings.json` under `filesystem.GameDirectory()`. Save UTF-8 JSON.

```json
{"version":1,"locale":"pt-BR","messages":{"editor.saveStage.label":"Gravar cena"}}
```

Restart, select Portuguese and check the File menu and shortcut search.
Remove the file and restart to restore the shipped text. A malformed file,
unknown key or mismatched placeholder invalidates the whole override. Check
the log for its path. Project content cannot install editor overrides.

Run these commands from the engine's `src` directory.

```sh
go run ./tools/localize extract
go run ./tools/localize check
go run ./tools/localize pseudo
go test ./localization ./tools/localize
go test -count=1 -run '^TestDocumentedSDKExamples$' ./editor/project/project_file_system
```

Extraction lists literal references with paths, lines, usage and expected
arguments. Keep keys literal. The check audits translated keys, placeholder
agreement, literal Go arguments, plural forms and font metrics. It checks
tooltip and accessibility attributes across editor templates, plus visible
text in the launcher, shared dialogs, menu, status bar, Stage toolbar,
hierarchy, content browser and navigation panel.

Use `FormatLabel` with named arguments when a caption needs an English fallback.
Keep user values out of the format string. When validation errors also go to
automation, use `localization.Errorf` to retain the original arguments and
translate the diagnostic where the editor displays it. Keep the original
error available to logs and callers.

Check runtime captions, clipping and technical terminology in the editor.
Pseudo writes an expanded English test catalog
to standard output. Save it as UTF-8 without a byte order mark and set
`KAIJU_TEST_PSEUDO` to its path with `KAIJU_TEST_LOCALE=en` for a stress test.

For visual verification build from `src` with
`go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./`. From the checkout root
set `KAIJU_TEST_LOCALE` to a manifest tag and run
`./kaijuengine.com.exe -integrationtest=localization`. The test creates a new
project using the checkout SDK, edits a transform with a decimal comma, saves
the Stage and opens each built-in workspace. It checks that workspace tabs fit,
opens all six Settings pages, checks shortcut search and reopens the saved
Stage under a different locale. It waits for UI Studio and Material Studio
previews before capture. If a preview times out, check the diagnostic image.

Set `KAIJU_TEST_OUTPUT` to an existing directory for the 21 screenshots per
locale. Use separate directories for the two sizes. Leave `KAIJU_TEST_SMALL`
unset for the normal run and set it to `1` for 1100 × 700 at 125%. Review
controls, placeholders and translated text in both sets. Paths, identifiers
and editable sample content retain the source language. Set `KAIJU_TEST_KEEP=1`
to keep the disposable project for disk validation. Repeat with a bundled
editor by omitting `rawsrc`. Also verify dead keys, AltGr, paste and shortcuts
on native layouts. Scripted input cannot prove OS keyboard behavior.

Submit corrections as small catalog diffs with the key, screen, locale and a
screenshot if spacing changed. When English changes, compare the same keys in
all five catalogs and request review from speakers. Keep accepted corrections
when preparing the next draft. Record review decisions in the change history.
