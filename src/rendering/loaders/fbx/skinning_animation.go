/******************************************************************************/
/* skinning_animation.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package fbx

import (
	"sort"
	"strings"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/load_result"
)

const fbxKTimeTicksPerSecond = 46186158000.0

type fbxMeshOptions struct {
	Skin        *fbxSkinBinding
	MorphTarget map[int]matrix.Vec3
}

type fbxSkinBinding struct {
	Influences map[int][]fbxVertexInfluence
}

type fbxVertexInfluence struct {
	JointIndex int32
	Weight     matrix.Float
}

func fbxSkinBindings(index SceneIndex, nodeIndexByObjectID map[int64]int, converter fbxBasisConverter, unitScale matrix.Float, res *load_result.Result) map[int64]*fbxSkinBinding {
	bindings := make(map[int64]*fbxSkinBinding)
	jointIndexByNodeIndex := make(map[int]int)
	for _, deformerID := range sortedObjectIDs(index.Deformer) {
		skin := index.Deformer[deformerID]
		if !fbxObjectKind(skin, "Skin") {
			continue
		}
		geometryID, ok := fbxConnectedParentOfClass(index, skin.ID, "Geometry")
		if !ok {
			continue
		}
		binding := bindings[geometryID]
		if binding == nil {
			binding = &fbxSkinBinding{Influences: make(map[int][]fbxVertexInfluence)}
			bindings[geometryID] = binding
		}
		for _, connection := range index.Connections.ChildrenByParent[skin.ID] {
			if connection.Type != "OO" {
				continue
			}
			cluster := index.Deformer[connection.Child]
			if cluster == nil || !fbxObjectKind(cluster, "Cluster") {
				continue
			}
			jointNodeIndex, ok := fbxClusterJointNodeIndex(index, cluster.ID, nodeIndexByObjectID)
			if !ok {
				continue
			}
			jointIndex, ok := jointIndexByNodeIndex[jointNodeIndex]
			if !ok {
				jointIndex = len(res.Joints)
				jointIndexByNodeIndex[jointNodeIndex] = jointIndex
				res.Joints = append(res.Joints, load_result.Joint{
					Id:   int32(jointNodeIndex),
					Skin: fbxClusterInverseBind(cluster, converter, unitScale),
				})
			}
			indexes, weights := fbxClusterWeights(cluster)
			for i := 0; i < len(indexes) && i < len(weights); i++ {
				controlPoint := int(indexes[i])
				if controlPoint < 0 {
					continue
				}
				binding.Influences[controlPoint] = append(binding.Influences[controlPoint], fbxVertexInfluence{
					JointIndex: int32(jointIndex),
					Weight:     matrix.Float(weights[i]),
				})
			}
		}
	}
	return bindings
}

func applyFBXSkinning(vertex *rendering.Vertex, influences []fbxVertexInfluence) {
	if len(influences) == 0 {
		return
	}
	sort.SliceStable(influences, func(i, j int) bool {
		return influences[i].Weight > influences[j].Weight
	})
	if len(influences) > 4 {
		influences = influences[:4]
	}
	var sum matrix.Float
	for i := range influences {
		if influences[i].Weight > 0 {
			sum += influences[i].Weight
		}
	}
	if sum <= 0 {
		return
	}
	for i := range influences {
		weight := influences[i].Weight
		if weight < 0 {
			weight = 0
		}
		vertex.JointIds[i] = influences[i].JointIndex
		vertex.JointWeights[i] = weight / sum
	}
}

func fbxClusterWeights(cluster *Object) ([]int32, []float64) {
	indexes, _ := childInt32Array(cluster.Node, "Indexes")
	weights, _ := childFloat64Array(cluster.Node, "Weights")
	return indexes, weights
}

func fbxClusterJointNodeIndex(index SceneIndex, clusterID int64, nodeIndexByObjectID map[int64]int) (int, bool) {
	for _, connection := range index.Connections.ChildrenByParent[clusterID] {
		if connection.Type != "OO" {
			continue
		}
		if _, ok := index.Model[connection.Child]; !ok {
			continue
		}
		nodeIndex, ok := nodeIndexByObjectID[connection.Child]
		return nodeIndex, ok
	}
	return 0, false
}

func fbxClusterInverseBind(cluster *Object, converter fbxBasisConverter, unitScale matrix.Float) matrix.Mat4 {
	transform := fbxChildMat4(cluster.Node, "Transform", converter, unitScale)
	link := fbxChildMat4(cluster.Node, "TransformLink", converter, unitScale)
	link.Inverse()
	return matrix.Mat4Multiply(link, transform)
}

func fbxMorphTargets(index SceneIndex, converter fbxBasisConverter, unitScale matrix.Float) map[int64]map[int]matrix.Vec3 {
	targets := make(map[int64]map[int]matrix.Vec3)
	for _, deformerID := range sortedObjectIDs(index.Deformer) {
		blendShape := index.Deformer[deformerID]
		if !fbxObjectKind(blendShape, "BlendShape") {
			continue
		}
		geometryID, ok := fbxConnectedParentOfClass(index, blendShape.ID, "Geometry")
		if !ok {
			continue
		}
		if targets[geometryID] != nil {
			continue
		}
		for _, channelConnection := range index.Connections.ChildrenByParent[blendShape.ID] {
			if targets[geometryID] != nil {
				break
			}
			if channelConnection.Type != "OO" {
				continue
			}
			channel := index.Deformer[channelConnection.Child]
			if channel == nil || !fbxObjectKind(channel, "BlendShapeChannel") {
				continue
			}
			for _, shapeConnection := range index.Connections.ChildrenByParent[channel.ID] {
				if shapeConnection.Type != "OO" {
					continue
				}
				shape := index.Geometry[shapeConnection.Child]
				if shape == nil {
					continue
				}
				indexes, _ := childInt32Array(shape.Node, "Indexes")
				positions, err := readControlPointPositions(shape.Node)
				if err != nil {
					continue
				}
				if targets[geometryID] == nil {
					targets[geometryID] = make(map[int]matrix.Vec3)
				}
				for i := 0; i < len(indexes) && i < len(positions); i++ {
					controlPoint := int(indexes[i])
					if controlPoint < 0 {
						continue
					}
					targets[geometryID][controlPoint] = converter.ConvertPosition(positions[i].Scale(unitScale))
				}
				break
			}
		}
	}
	return targets
}

type fbxAnimationChannel struct {
	NodeIndex int
	PathType  load_result.AnimationPathType
	Axis      int
	Curve     *Object
}

type fbxAxisKey struct {
	time           float32
	value, in, out matrix.Float
}

type fbxAxisCurve struct {
	keys []fbxAxisKey
	mode load_result.AnimationInterpolation
}

func fbxAnimations(index SceneIndex, nodeIndexByObjectID map[int64]int, converter fbxBasisConverter, unitScale matrix.Float) []load_result.Animation {
	stackIDs := fbxObjectIDsByKind(index, "AnimationStack", "AnimStack")
	if len(stackIDs) == 0 {
		stackIDs = []int64{0}
	}
	out := make([]load_result.Animation, 0, len(stackIDs))
	for _, stackID := range stackIDs {
		stack := index.Animation[stackID]
		name := "FBX Animation"
		if stack != nil && stack.Name != "" {
			name = stack.Name
		}
		channels := fbxAnimationChannelsForStack(index, stackID, nodeIndexByObjectID)
		anim := fbxBuildAnimation(name, channels, index, nodeIndexByObjectID, converter, unitScale)
		if len(anim.Frames) > 0 {
			out = append(out, anim)
		}
	}
	return out
}

func fbxAnimationChannelsForStack(index SceneIndex, stackID int64, nodeIndexByObjectID map[int64]int) []fbxAnimationChannel {
	layerIDs := fbxAnimationLayerIDs(index, stackID)
	if len(layerIDs) == 0 {
		layerIDs = fbxObjectIDsByKind(index, "AnimationLayer", "AnimLayer")
	}
	layerSet := make(map[int64]bool, len(layerIDs))
	for _, id := range layerIDs {
		layerSet[id] = true
	}
	var channels []fbxAnimationChannel
	for _, curveNodeID := range sortedObjectIDs(index.Animation) {
		curveNode := index.Animation[curveNodeID]
		if !fbxObjectKind(curveNode, "AnimationCurveNode", "AnimCurveNode") {
			continue
		}
		if len(layerSet) > 0 && !fbxCurveNodeInLayers(index, curveNode.ID, layerSet) {
			continue
		}
		nodeIndex, pathType, ok := fbxCurveNodeTarget(index, curveNode.ID, nodeIndexByObjectID)
		if !ok {
			continue
		}
		for _, connection := range index.Connections.ChildrenByParent[curveNode.ID] {
			if connection.Type != "OP" {
				continue
			}
			curve := index.Animation[connection.Child]
			if curve == nil || !fbxObjectKind(curve, "AnimationCurve", "AnimCurve") {
				continue
			}
			axis, ok := fbxAnimationAxis(connection.Property)
			if !ok {
				continue
			}
			channels = append(channels, fbxAnimationChannel{
				NodeIndex: nodeIndex,
				PathType:  pathType,
				Axis:      axis,
				Curve:     curve,
			})
		}
	}
	return channels
}

func fbxBuildAnimation(name string, channels []fbxAnimationChannel, index SceneIndex, nodeIndexByObjectID map[int64]int, converter fbxBasisConverter, unitScale matrix.Float) load_result.Animation {
	type channelKey struct {
		NodeIndex int
		PathType  load_result.AnimationPathType
	}
	grouped := make(map[channelKey][3]fbxAxisCurve)
	for _, channel := range channels {
		key := channelKey{NodeIndex: channel.NodeIndex, PathType: channel.PathType}
		axes := grouped[key]
		scale := matrix.Float(1)
		if channel.PathType == load_result.AnimPathTranslation {
			scale = unitScale
		}
		axes[channel.Axis] = fbxReadAxis(channel.Curve, scale)
		grouped[key] = axes
	}
	framesByTime := make(map[float32]*load_result.AnimKeyFrame)
	for key, axes := range grouped {
		times := make(map[float32]struct{})
		mode := load_result.AnimInterpolateStep
		for _, axis := range axes {
			if len(axis.keys) > 0 && axis.mode != load_result.AnimInterpolateStep && mode != load_result.AnimInterpolateCubicSpline {
				mode = axis.mode
			}
			for _, k := range axis.keys {
				times[k.time] = struct{}{}
			}
		}
		defaults := fbxAnimationDefaultValues(index, nodeIndexByObjectID, key.NodeIndex, key.PathType, unitScale)
		for seconds := range times {
			frame := framesByTime[seconds]
			if frame == nil {
				frame = &load_result.AnimKeyFrame{Time: seconds}
				framesByTime[seconds] = frame
			}
			bone := load_result.AnimBone{NodeIndex: key.NodeIndex, PathType: key.PathType, Interpolation: mode}
			values := matrix.Vec3(defaults)
			var in, out matrix.Vec3
			for i, axis := range axes {
				if len(axis.keys) > 0 {
					s := axis.sample(seconds)
					values[i], in[i], out[i] = s.value, s.in, s.out
				}
			}
			switch key.PathType {
			case load_result.AnimPathTranslation:
				bone.Data = converter.ConvertPosition(values).AsAligned16()
			case load_result.AnimPathRotation:
				bone.Data = converter.ConvertRotation(values)
			case load_result.AnimPathScale:
				bone.Data = converter.ConvertScale(values).AsAligned16()
			default:
				continue
			}
			if mode == load_result.AnimInterpolateCubicSpline {
				bone.Tangents = &load_result.AnimTangents{
					In:  converter.animationDerivative(key.PathType, values, in),
					Out: converter.animationDerivative(key.PathType, values, out),
				}
			}
			frame.Bones = append(frame.Bones, bone)
		}
	}
	frames := make([]load_result.AnimKeyFrame, 0, len(framesByTime))
	for _, frame := range framesByTime {
		sort.Slice(frame.Bones, func(i, j int) bool {
			if frame.Bones[i].NodeIndex == frame.Bones[j].NodeIndex {
				return frame.Bones[i].PathType < frame.Bones[j].PathType
			}
			return frame.Bones[i].NodeIndex < frame.Bones[j].NodeIndex
		})
		frames = append(frames, *frame)
	}
	sort.Slice(frames, func(i, j int) bool { return frames[i].Time < frames[j].Time })
	for i := 0; i < len(frames)-1; i++ {
		frames[i].Time = frames[i+1].Time - frames[i].Time
	}
	if len(frames) > 0 {
		frames[len(frames)-1].Time = 0
	}
	return load_result.Animation{Name: name, Frames: frames}
}

func fbxAnimationLayerIDs(index SceneIndex, stackID int64) []int64 {
	if stackID == 0 {
		return nil
	}
	var ids []int64
	for _, connection := range index.Connections.ChildrenByParent[stackID] {
		if connection.Type != "OO" {
			continue
		}
		layer := index.Animation[connection.Child]
		if layer != nil && fbxObjectKind(layer, "AnimationLayer", "AnimLayer") {
			ids = append(ids, layer.ID)
		}
	}
	return ids
}

func fbxCurveNodeInLayers(index SceneIndex, curveNodeID int64, layers map[int64]bool) bool {
	for _, connection := range index.Connections.ParentsByChild[curveNodeID] {
		if connection.Type == "OO" && layers[connection.Parent] {
			return true
		}
	}
	return false
}

func fbxCurveNodeTarget(index SceneIndex, curveNodeID int64, nodeIndexByObjectID map[int64]int) (int, load_result.AnimationPathType, bool) {
	for _, connection := range index.Connections.ParentsByChild[curveNodeID] {
		if connection.Type != "OP" {
			continue
		}
		nodeIndex, ok := nodeIndexByObjectID[connection.Parent]
		if !ok {
			continue
		}
		pathType, ok := fbxAnimationPath(connection.Property)
		if ok {
			return nodeIndex, pathType, true
		}
	}
	return 0, load_result.AnimPathInvalid, false
}

func fbxReadAxis(curve *Object, scale matrix.Float) fbxAxisCurve {
	times, _ := childInt64Array(curve.Node, "KeyTime")
	values, _ := childFloat64Array(curve.Node, "KeyValueFloat")
	flags, _ := childInt32Array(curve.Node, "KeyAttrFlags")
	attrs, _ := childFloat64Array(curve.Node, "KeyAttrDataFloat")
	refs, _ := childInt32Array(curve.Node, "KeyAttrRefCount")
	count := min(len(times), len(values))
	keys := make([]fbxAxisKey, 0, count)
	for i := range count {
		seconds := fbxKTimeToSeconds(times[i])
		if len(keys) > 0 && seconds <= keys[len(keys)-1].time {
			continue
		}
		keys = append(keys, fbxAxisKey{time: seconds, value: matrix.Float(values[i]) * scale})
	}
	if len(flags) > 0 && flags[0]&2 != 0 {
		return fbxAxisCurve{keys, load_result.AnimInterpolateStep}
	}
	mode := load_result.AnimInterpolateLinear
	// FBX run-length encodes attribute records. Each record holds the
	// current outgoing slope and the next incoming slope, in units/second.
	record := 0
	var remaining int32
	for i := 0; i+1 < len(keys); i++ {
		a, b := &keys[i], &keys[i+1]
		slope := (b.value - a.value) / matrix.Float(b.time-a.time)
		a.out, b.in = slope, slope
		if record >= len(flags) {
			continue
		}
		if remaining <= 0 {
			remaining = 1
			if record < len(refs) {
				remaining = refs[record]
			}
		}
		flag := flags[record]
		// Automatic/TCB and weighted/velocity controls are not Hermite slopes.
		const unsupported = 0x100 | 0x200 | 0x03000000 | 0x30000000
		if flag&8 != 0 && flag&unsupported == 0 && 4*record+1 < len(attrs) && len(keys) == len(times) {
			mode = load_result.AnimInterpolateCubicSpline
			a.out = matrix.Float(attrs[4*record]) * scale
			b.in = matrix.Float(attrs[4*record+1]) * scale
		}
		remaining--
		if remaining <= 0 {
			record++
		}
	}
	return fbxAxisCurve{keys, mode}
}

// Split a scalar segment at an intervening key from another axis. Preserving
// its derivative at the split reproduces the original cubic on both sides.
func (c fbxAxisCurve) sample(seconds float32) fbxAxisKey {
	i := sort.Search(len(c.keys), func(i int) bool { return c.keys[i].time >= seconds })
	if i == len(c.keys) {
		return fbxAxisKey{value: c.keys[i-1].value}
	}
	b := &c.keys[i]
	if b.time == seconds {
		return *b
	}
	if i == 0 {
		return fbxAxisKey{value: b.value}
	}
	a := &c.keys[i-1]
	if c.mode == load_result.AnimInterpolateStep {
		return fbxAxisKey{value: a.value}
	}
	dt := matrix.Float(b.time - a.time)
	t := matrix.Float(seconds-a.time) / dt
	// Cubic polynomial coefficients in normalized segment time.
	d := b.value - a.value
	c1 := dt * a.out
	c2 := 3*d - dt*(2*a.out+b.in)
	c3 := dt*(a.out+b.in) - 2*d
	slope := (c1 + t*(2*c2+3*t*c3)) / dt
	return fbxAxisKey{value: a.value + t*(c1+t*(c2+t*c3)), in: slope, out: slope}
}

func (c fbxBasisConverter) animationDerivative(path load_result.AnimationPathType, value, slope matrix.Vec3) matrix.Vec4 {
	switch path {
	case load_result.AnimPathTranslation:
		return c.ConvertPosition(slope).AsAligned16()
	case load_result.AnimPathScale:
		return c.ConvertScale(slope).AsAligned16()
	}
	// Differentiate the Euler-to-quaternion product. Adding 180 degrees
	// advances a half-angle by pi/2, differentiating that axis's sin/cos.
	angles := c.ConvertPosition(value)
	var derivative matrix.Vec4
	for i, rate := range c.ConvertPosition(slope) {
		if rate != 0 {
			shifted := angles
			shifted[i] += 180
			term := matrix.Vec4(matrix.QuaternionFromEuler(shifted))
			derivative = derivative.Add(term.Scale(matrix.Deg2Rad(rate) / 2))
		}
	}
	return derivative
}

func fbxAnimationDefaultValues(index SceneIndex, nodeIndexByObjectID map[int64]int, nodeIndex int, pathType load_result.AnimationPathType, unitScale matrix.Float) [3]matrix.Float {
	var object *Object
	for objectID, candidate := range index.Model {
		if candidate == nil {
			continue
		}
		if nodeIndexByID, ok := nodeIndexByObjectID[objectID]; ok && nodeIndexByID == nodeIndex {
			object = candidate
			break
		}
	}
	if object == nil {
		switch pathType {
		case load_result.AnimPathScale:
			return [3]matrix.Float{1, 1, 1}
		default:
			return [3]matrix.Float{}
		}
	}
	property := "Lcl Translation"
	if pathType == load_result.AnimPathRotation {
		property = "Lcl Rotation"
	} else if pathType == load_result.AnimPathScale {
		property = "Lcl Scaling"
	}
	fallback := matrix.Vec3Zero()
	if pathType == load_result.AnimPathScale {
		fallback = matrix.Vec3One()
	}
	value := fbxPropertyVec3(object.Properties, property, fallback)
	if pathType == load_result.AnimPathTranslation {
		value = value.Scale(unitScale)
	}
	return [3]matrix.Float{value.X(), value.Y(), value.Z()}
}

func fbxKTimeToSeconds(value int64) float32 {
	return float32(float64(value) / fbxKTimeTicksPerSecond)
}

func fbxAnimationPath(property string) (load_result.AnimationPathType, bool) {
	switch strings.TrimSpace(property) {
	case "Lcl Translation", "T", "Translation":
		return load_result.AnimPathTranslation, true
	case "Lcl Rotation", "R", "Rotation":
		return load_result.AnimPathRotation, true
	case "Lcl Scaling", "S", "Scaling", "Scale":
		return load_result.AnimPathScale, true
	default:
		return load_result.AnimPathInvalid, false
	}
}

func fbxAnimationAxis(property string) (int, bool) {
	property = strings.TrimSpace(property)
	if i := strings.LastIndex(property, "|"); i >= 0 {
		property = property[i+1:]
	}
	switch strings.ToUpper(property) {
	case "X":
		return 0, true
	case "Y":
		return 1, true
	case "Z":
		return 2, true
	default:
		return 0, false
	}
}

func fbxConnectedParentOfClass(index SceneIndex, childID int64, class string) (int64, bool) {
	for _, connection := range index.Connections.ParentsByChild[childID] {
		if connection.Type != "OO" {
			continue
		}
		parent := index.Objects[connection.Parent]
		if parent != nil && (parent.Class == class || parent.NodeClass == class) {
			return parent.ID, true
		}
	}
	return 0, false
}

func fbxObjectKind(object *Object, kinds ...string) bool {
	if object == nil {
		return false
	}
	for _, kind := range kinds {
		if object.Class == kind || object.SubClass == kind || object.NodeClass == kind {
			return true
		}
	}
	return false
}

func fbxObjectIDsByKind(index SceneIndex, kinds ...string) []int64 {
	ids := make([]int64, 0)
	for id, object := range index.Animation {
		if fbxObjectKind(object, kinds...) {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

func fbxChildMat4(node *Node, name string, converter fbxBasisConverter, unitScale matrix.Float) matrix.Mat4 {
	raw, ok := childFloat64Array(node, name)
	if !ok || len(raw) < 16 {
		return matrix.Mat4Identity()
	}
	values := make([]matrix.Float, 16)
	for i := 0; i < 16; i++ {
		values[i] = matrix.Float(raw[i])
	}
	m := matrix.Mat4FromSlice(values)
	if converter.settings.IsKaijuCompatible() && unitScale == 1 {
		return m
	}
	position := converter.ConvertPosition(m.ExtractPosition().Scale(unitScale))
	scale := converter.ConvertScale(m.ExtractScale())
	rotation := converter.ConvertRotation(m.ExtractRotation().ToEuler())
	out := matrix.Mat4Identity()
	out.Scale(scale)
	out.MultiplyAssign(rotation.ToMat4())
	out.Translate(position)
	return out
}

func childInt64Array(node *Node, name string) ([]int64, bool) {
	child := childNode(node, name)
	if child == nil || len(child.Properties) == 0 {
		return nil, false
	}
	switch value := child.Properties[0].Value.(type) {
	case []int64:
		return value, true
	case []int32:
		out := make([]int64, len(value))
		for i := range value {
			out[i] = int64(value[i])
		}
		return out, true
	default:
		return nil, false
	}
}
