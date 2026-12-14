package vfx

import _ "embed"

//go:embed effect.schema.json
var effectSchema string

// Schema returns a fresh copy of the JSON Schema for .vfx source files.
// Use Parse for checks that need the whole effect, such as resolving names,
// evaluating recipe overrides and checking the combined particle budget.
func Schema() []byte { return []byte(effectSchema) }
