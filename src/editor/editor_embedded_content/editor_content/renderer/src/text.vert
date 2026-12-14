#version 450

#include "inc_vertex.inl"

layout(location = LOCATION_START) in vec4 uvs;
layout(location = LOCATION_START+1) in vec4 fgColor;
layout(location = LOCATION_START+2) in vec4 bgColor;
layout(location = LOCATION_START+3) in vec4 scissor;
layout(location = LOCATION_START+4) in vec2 pxRange;

layout(location = 0) out vec4 fragColor;
layout(location = 1) out vec4 fragBGColor;
layout(location = 2) out vec2 fragTexCoord;
layout(location = 3) out vec2 fragPxRange;
layout(location = 4) out vec2 fragTexRange;

#ifdef CSS_PAINT
layout(location=5) out vec2 paintPoint;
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
	// vPos.x = round(vPos.x);
	// vPos.y = round(vPos.y);
	#ifdef CSS_PAINT
	paintPoint = vPos.xy;
#endif
	gl_Position = uiProjection * uiView * vPos;
	vec2 uv = UV0;
	uv *= uvs.zw;
	uv.y += (1.0 - uvs.w) - uvs.y;
	uv.x += uvs.x;
	fragTexCoord = uv;
	fragColor = Color * fgColor;
	fragBGColor = bgColor;
	fragPxRange = pxRange;
	fragTexRange = uvs.zw;

	gl_ClipDistance[0] = vPos.x - clip.x;
	gl_ClipDistance[1] = vPos.y - clip.y;
	gl_ClipDistance[2] = clip.z - vPos.x;
	gl_ClipDistance[3] = clip.w - vPos.y;
}