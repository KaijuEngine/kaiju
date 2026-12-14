/******************************************************************************/
/* shader_layout_vulkan.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import "kaijuengine.com/rendering/vulkan_const"

var (
	defTypes = map[string]shaderFieldType{
		"float":  {uint32(floatSize), vulkan_const.FormatR32Sfloat, 1},
		"vec2":   {uint32(floatSize) * 2, vulkan_const.FormatR32g32Sfloat, 1},
		"vec3":   {uint32(floatSize) * 3, vulkan_const.FormatR32g32b32Sfloat, 1},
		"vec4":   {uint32(vec4Size), vulkan_const.FormatR32g32b32a32Sfloat, 1},
		"ivec4":  {uint32(vec4Size), vulkan_const.FormatR32g32b32a32Sint, 1},
		"ivec2":  {8, vulkan_const.FormatR32g32Sint, 1},
		"ivec3":  {12, vulkan_const.FormatR32g32b32Sint, 1},
		"uvec2":  {8, vulkan_const.FormatR32g32Uint, 1},
		"uvec3":  {12, vulkan_const.FormatR32g32b32Uint, 1},
		"uvec4":  {16, vulkan_const.FormatR32g32b32a32Uint, 1},
		"mat2":   {8, vulkan_const.FormatR32g32Sfloat, 2},
		"mat3":   {12, vulkan_const.FormatR32g32b32Sfloat, 3},
		"mat2x3": {12, vulkan_const.FormatR32g32b32Sfloat, 2},
		"mat2x4": {16, vulkan_const.FormatR32g32b32a32Sfloat, 2},
		"mat3x2": {8, vulkan_const.FormatR32g32Sfloat, 3},
		"mat3x4": {16, vulkan_const.FormatR32g32b32a32Sfloat, 3},
		"mat4x2": {8, vulkan_const.FormatR32g32Sfloat, 4},
		"mat4x3": {12, vulkan_const.FormatR32g32b32Sfloat, 4},
		"mat4":   {uint32(vec4Size), vulkan_const.FormatR32g32b32a32Sfloat, 4},
		"int":    {uint32(int32Size), vulkan_const.FormatR32Sint, 1},
		"int32":  {uint32(int32Size), vulkan_const.FormatR32Sint, 1},
		"uint":   {uint32(uint32Size), vulkan_const.FormatR32Uint, 1},
		"uint32": {uint32(uint32Size), vulkan_const.FormatR32Uint, 1},
	}
)
