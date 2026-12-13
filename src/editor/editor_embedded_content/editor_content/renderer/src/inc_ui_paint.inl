// CSS paint constants, pushed by the ordered UI pass with each run of
// instances (see rendering/ui_nodes.go). An instance's model and scissor are
// in the content space of its scroll node: nodeOffset moves them into the
// view, where nodeClip clips them. A scroll changes only these constants.
// axes are the run's oblique clip planes, in the view.
layout(push_constant) uniform UIPaint {
	vec4 nodeOffset; // xy only
	vec4 nodeClip;   // min x, min y, max x, max y
	vec4 axes[6];
} uiPaint;

// uiPaintModel returns model with its translation moved into the view.
// Moving the translation, rather than the transformed position, keeps the
// math of an unscrolled node exactly what it was before nodes existed.
mat4 uiPaintModel(mat4 model) {
	model[3].xy += uiPaint.nodeOffset.xy;
	return model;
}

// uiPaintScissor returns scissor moved into the view and cut to the node.
vec4 uiPaintScissor(vec4 scissor) {
	vec2 offset = uiPaint.nodeOffset.xy;
	return vec4(max(scissor.xy + offset, uiPaint.nodeClip.xy),
		min(scissor.zw + offset, uiPaint.nodeClip.zw));
}

// uiPaintClipped reports whether point, in the view, is outside one of the
// clip axes. Unused axes are zero and clip nothing.
bool uiPaintClipped(vec2 point) {
	for (int i = 0; i < 6; i++) {
		vec4 axis = uiPaint.axes[i];
		if (abs(dot(axis.xy, point) + axis.z) > axis.w) {
			return true;
		}
	}
	return false;
}
