#version 460

#include "inc_vertex.inl"

layout(location = LOCATION_START) in vec4 uvs;
layout(location = LOCATION_START+1) in vec4 fgColor;
layout(location = LOCATION_START+2) in vec4 bgColor;
layout(location = LOCATION_START+3) in vec4 scissor;
layout(location = LOCATION_START+4) in vec4 size2D;
layout(location = LOCATION_START+5) in vec4 borderRadius;
layout(location = LOCATION_START+6) in vec4 borderSize;
layout(location = LOCATION_START+7) in mat4 borderColor;
layout(location = LOCATION_START+11) in vec2 borderLen;
layout(location = LOCATION_START+12) in vec4 outlineColor;
layout(location = LOCATION_START+13) in vec2 outlineSize;

layout(location = 0) out vec4 fragColor;
layout(location = 1) out vec4 fragBGColor;
layout(location = 2) out vec4 fragSize2D;
layout(location = 3) out vec4 fragBorderRadius;
layout(location = 4) out vec4 fragBorderSize;
layout(location = 5) out mat4 fragBorderColor;
layout(location = 9) out vec2 fragTexCoord;
layout(location = 10) out vec2 fragBorderLen;
layout(location = 11) out vec4 fragUvs;
layout(location = 12) out vec4 fragOutlineColor;
layout(location = 13) out vec2 fragOutlineSize;

#ifdef CSS_PAINT
layout(location=14) out vec2 paintPoint;
#include "inc_ui_paint.inl"
#endif

void main() {
#ifdef CSS_PAINT
	vec4 vPos = uiPaintModel(model) * vec4(Position, 1.0);
	vec4 clip = uiPaintScissor(scissor);
#else
	vec4 vPos = model * vec4(Position, 1.0);
	vec4 clip = scissor;
#endif
	float outlineOutset = max(0.0, outlineSize.x + outlineSize.y);
	vPos.xy += sign(Position.xy) * outlineOutset;
#ifdef CSS_PAINT
	paintPoint = vPos.xy;
#else
	vPos.xy = round(vPos.xy);
#endif
	gl_Position = uiProjection * uiView * vPos;
	vec2 uv = UV0;
	float v = (1.0 - uvs.w) - uvs.y;
	uv *= uvs.zw;
	uv.y += v;
	uv.x += uvs.x;
	fragTexCoord = uv;
	fragColor = Color * fgColor;
	fragBGColor = bgColor;
	fragSize2D = size2D;
	fragBorderRadius = borderRadius;
	fragBorderSize = borderSize;
	fragBorderColor = borderColor;
	fragBorderLen = borderLen;
	fragUvs = uvs;
	fragUvs.y = v;
	fragOutlineColor = outlineColor;
	fragOutlineSize = outlineSize;

	gl_ClipDistance[0] = vPos.x - clip.x;
	gl_ClipDistance[1] = vPos.y - clip.y;
	gl_ClipDistance[2] = clip.z - vPos.x;
	gl_ClipDistance[3] = clip.w - vPos.y;
}
