---
title: Data Binding | Kaiju Engine
---

# Binding data for the editor
In the Kaiju engine, it's possible to create structures that the editor is aware
of. These structures are required to be plain-ol-data (POD), but can also be
some specialized engine structures as well. These structures are meant to provide
a method of easily binding arbitrary data for your game code.

## Creating a structure
There are only 2 requirements for your structure, (1) it must be POD, and (2) it
must implement the interface:
```go
func Init(e *engine.Entity, host *engine.Host)
```

## Registering your structure
To register your structure, you'll need to add it to the engine registry. You
typically will do this in the `init` function of your package. The function you
will need to call is `engine.RegisterEntityData`. This will take in your POD
type and register it for the editor to use. For example:
```go
func init() {
	engine.RegisterEntityData(MyModuleStructure{})
}
```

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

Kaiju derives a schema from each discovered component. Keep declaring your
data in Go. There is no additional project file to maintain.

For example, a component registered as `gameplay.Spinner` might declare
these fields.

```go
type Spinner struct {
    Speed matrix.Float `default:"90" clamp:"-360,360"`
    Axis  matrix.Vec3  `default:"0,1,0"`
}
```

Editor tools can call `project.ComponentSchema("gameplay.Spinner")` or
`project.ComponentSchemas()` on a loaded project. Both return caller-owned
metadata and an error. The catalog is sorted by ID and rejects duplicate
IDs. A single lookup can still describe a valid component when a different
one has invalid tags. The JSON representation of the example is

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

The ID is the existing stage registration key. Version 1 uses the saved
field names as keys. Renaming a registered type or field still requires
migrating existing content. Fields appear in declaration order. The Go
adapter includes exported direct fields and omits private and promoted fields.

The portable types are `int`, `uint`, `float`, `bool`, `string`, `vec2`,
`vec3`, `vec4`, `color`, `entity`, `content`, and `opaque`. Content references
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
