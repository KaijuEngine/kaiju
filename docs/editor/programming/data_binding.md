---
title: Data Binding | Kaiju Engine
---

# Binding data for the editor
In the Kaiju engine, it's possible to create structures that the editor is aware
of. These structures are required to be plain-ol-data (POD), but can also be
some specialized engine structures as well. These structures are meant to provide
a method of easily binding arbitrary data for your game code.

## Creating a component

Use **Create → Gameplay component...** to create a Go component. The editor
generates a stable ID in the file. See [gameplay components](../../engine/gameplay_components.md)
for lifecycle methods, Lua declarations and migration examples.

Declare an exported struct in your game's `src` module and give it an
`Init(*engine.Entity, *engine.Host)` method. Kaiju discovers it automatically.
For example, save the following in `src/gameplay/spinner.go`.

```go
package gameplay

import (
    "kaijuengine.com/engine"
    "kaijuengine.com/matrix"
)

type Spinner struct {
    Speed matrix.Float `default:"90" clamp:"-360,360"`
    Axis  matrix.Vec3  `default:"0,1,0"`
}

func (s *Spinner) Init(e *engine.Entity, host *engine.Host) {
    // Configure this entity using s.Speed and s.Axis.
}
```

Both pointer and value receivers work. The method can be in a separate file
of the same package. Keep exported fields compatible with POD serialization.
Private state is omitted from the inspector and saved data. Recursive layouts
cannot be represented by the editor. Generic declarations and types that
only inherit `Init` through embedding are excluded from automatic registration.

## Discovery and registration

The editor uses Go package loading and type checking to inspect the project
without executing its game code. The inspector uses desktop debug build
constraints. Each build repeats discovery with its target environment and
tags. Go selects files and resolves dependencies, aliases and typed constants.
Test files are excluded. Fix any Go errors before building. A failed refresh
keeps the previous inspector snapshot when available.

Kaiju generates `src/entity_data_binding_init.go` before compilation. Rebuild
through Kaiju after adding, moving or removing components or changing build
targets so direct Go builds and IDE launches use a current registry.

Existing direct registrations in package initializers still work. For example,
the following call registers a component with a pointer receiver.

```go
func init() {
    engine.RegisterEntityData(&Spinner{})
}
```

Use a single unconditional call per type. Kaiju recognizes direct calls
through import aliases. Indirect calls through helper functions or function
variables can cause duplicate registrations. Unmarked Go component IDs use the final
import path element and the type name, such as `gameplay.Spinner`. Components
in the game entry package use `main`. Duplicate IDs produce an error.

## Inspecting a compiled game

Run a trusted debug game from the project directory to export the registered
components in ID order. On Windows, run

```powershell
.\build\game.exe -generate=schema -schema-output=components.json
```

Omit `-schema-output` to write JSON to standard output. Package initializers
can also print to standard output, so tools should use a file. The game
exits before creating a window or calling gameplay code in `Launch`.
The export omits named enum constants, which are available from Go source.

Debug Play and instrumented debug launches run this check automatically.
They compare the compiled registry with the build's source schemas and
stop on missing, unexpected, duplicate or mismatched components. Package
initializers run once in the inspection process and again in the game.
Keep side effects in the gameplay lifecycle. Compile-only and release builds
use static discovery and skip the inspection process.

Projects created before schema export need matching runtime sources and
the updated `src/main*.go` bootstrap files. Back up local engine and project
customizations before upgrading.

## Supported POD types
Below are a list of POD types that you can use for your structures.

|  Types  |         |           |            |
| ------- | ------- | --------- | ---------- |
| int     | int16   | int32     | int64      |
| uint    | uint16  | uint32    | uint64     |
| float32 | float64 | complex64 | complex128 |
| bool    | string  | EntityId  | uintptr    |

## Struct tag decorators and constraints
Struct tags allow developers to tell the editor how to treat each field in the
structure when the developer is interacting with it. They are defined using
standard go structure tagging:

```go
type SomeEntityDataModule struct {
	Speed     float32 `clamp:"3,1,30"`
	MaxCount  int     `default:"15"`
	MaxHeight float32 `default:"3.14"`
	IsPrimary bool    `default:"false"`
}
```

|   Key   |      Arguments       | Description |
| ------- | -------------------- | ----------- |
| clamp   | `min,max` or `default,min,max` | Supplies numeric bounds and an optional starting value |
| default | value | Sets the starting value and takes precedence over the default in `clamp` |
| visible | `false` | Hides the field in the inspector while keeping its saved value |
| tip | text | Describes the field in the schema |
| options | comma-separated values or `animations` | Supplies choices or asks the inspector for available animations |

## Component schemas

Kaiju derives a schema from each Go or Lua component declaration.

From [Lua or MCP](../../engine/automation.md#inspect-component-schemas), use
`components.list` to find an ID and `components.describe` to inspect its fields.

Editor tools can call `project.ComponentSchema("gameplay.Spinner")` or
`project.ComponentSchemas()` on a loaded project. Both return caller-owned
metadata and an error. The catalog is sorted by ID and rejects duplicate
IDs. A single lookup can still describe a valid component when a different
one has invalid tags. The `Spinner` example above produces this schema.

```json
{
  "id": "gameplay.Spinner",
  "name": "Spinner",
  "version": 1,
  "language": "go",
  "fields": [
    {"name": "Speed", "type": "float", "default": 90, "min": -360, "max": 360},
    {"name": "Axis", "type": "vec3", "default": [0, 1, 0]}
  ]
}
```

The ID is the existing stage registration key. Keep it and the authored
field keys stable through refactors. See [migrating saved data](../../engine/gameplay_components.md#migrate-saved-data)
when changing keys or types. Go fields appear in declaration order and Lua
fields in key order. The Go
adapter includes exported direct fields and omits private and promoted fields.

The portable types are `int`, `uint`, `float`, `bool`, `string`, `vec2`,
`vec3`, `vec4`, `color`, `entity`, `content`, `struct`, `list`, `array` and `opaque`. A struct contains ordered `fields`.
A list or array has a recursive `element` schema. An array has a fixed
`length` (zero when omitted). See [nested field examples](../../engine/gameplay_components.md#edit-nested-records-and-lists).
Content references
carry a `contentType` such as `Texture`. Enum names map to their underlying
values when source discovery provides them. Opaque fields keep their Go
binding and have no generic editor control.

Defaults initialize new fields, including fields missing from older stages.
Explicit saved values, including zero and false, win. Bounds describe
the intended editing range and do not rewrite saved values. A malformed
tag produces a diagnostic while the inspector keeps the remaining usable
metadata. Unresolved stage data retains its existing preservation rules.

The shared types and validation live in `kaijuengine.com/engine/component_schema`.
The `go_binding` subpackage handles reflection and tag parsing. Tools can
read and validate schema JSON without loading a game or starting the editor.
