//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import _ "embed"

//go:generate glslc --target-env=vulkan1.2 -O -I ../../../editor/editor_embedded_content/editor_content/renderer/src -o interleave.spv interleave.comp
//go:generate spirv-val --target-env vulkan1.2 interleave.spv

//go:embed interleave.spv
var InterleaveShader []byte

//go:generate glslc --target-env=vulkan1.2 -O -I ../../../editor/editor_embedded_content/editor_content/renderer/src -o interleave_resolve.spv interleave_resolve.comp
//go:generate spirv-val --target-env vulkan1.2 interleave_resolve.spv

//go:embed interleave_resolve.spv
var InterleaveResolveShader []byte
