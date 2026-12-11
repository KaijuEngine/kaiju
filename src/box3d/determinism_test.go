// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import (
	"encoding/binary"
	"fmt"
	"math"
	"testing"
)

// ---- shared/human.h & shared/human.c ----

type testBoneId int

const (
	bonePelvis testBoneId = iota
	boneSpine01
	boneSpine03
	boneNeck
	boneThighL
	boneCalfL
	boneThighR
	boneCalfR
	boneUpperArmL
	boneLowerArmL
	boneUpperArmR
	boneLowerArmR
	boneCount
)

const humanFilterJointCount = 9

type testBone struct {
	bodyId         BodyId
	jointId        JointId
	anchorId       BodyId
	anchorJointId  JointId
	localFrameA    Transform
	localFrameB    Transform
	referenceFrame Transform
	jointType      JointType
	swingLimit     float32
	twistLimit     Vec2
	jointFriction  float32
	parentIndex    int
}

type testHuman struct {
	bones            [boneCount]testBone
	filterJoints     [humanFilterJointCount]JointId
	filterJointCount int
	frictionTorque   float32
	isSpawned        bool
}

func createHuman(human *testHuman, worldId WorldId, position Pos, frictionTorque, hertz, dampingRatio float32, groupIndex int, userData any, colorize bool) {
	if human.isSpawned {
		panic("human already spawned")
	}

	for i := 0; i < int(boneCount); i++ {
		human.bones[i].bodyId = NullBodyId
		human.bones[i].anchorId = NullBodyId
		human.bones[i].jointId = NullJointId
		human.bones[i].jointFriction = 1.0
		human.bones[i].parentIndex = -1
	}

	for i := 0; i < humanFilterJointCount; i++ {
		human.filterJoints[i] = NullJointId
	}

	human.frictionTorque = frictionTorque

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.UserData = userData

	shapeDef := DefaultShapeDef()
	defaultDensity := shapeDef.Density

	shirtColor := ColorMediumTurquoise
	pantColor := ColorDodgerBlue
	skinColors := [4]HexColor{ColorNavajoWhite, ColorLightYellow, ColorPeru, ColorTan}
	skinColor := skinColors[groupIndex%4]

	pickColor := func(c HexColor) uint32 {
		if colorize {
			return uint32(c)
		}
		return 0
	}

	{
		bone := &human.bones[bonePelvis]
		bone.parentIndex = -1

		bodyDef.Name = "pelvis"
		bone.referenceFrame = Transform{P: Vec3{0.000000, 0.996219, -0.023868}, Q: Quat{V: Vec3{1.000000, 0.000000, 0.000000}, S: 0.000000}}
		bodyDef.Rotation = bone.referenceFrame.Q
		bodyDef.Position = OffsetPos(position, bone.referenceFrame.P)
		bone.bodyId = CreateBody(worldId, &bodyDef)

		shapeDef.Filter.GroupIndex = 0
		shapeDef.BaseMaterial.CustomColor = pickColor(pantColor)

		shapeDef.BaseMaterial.Friction = 0.6
		shapeDef.BaseMaterial.RollingResistance = 0.1
		capsule := Capsule{Center1: Vec3{0.040000, 0.000001, 0.000000}, Center2: Vec3{-0.040000, -0.000001, 0.000000}, Radius: 0.150000}
		CreateCapsuleShape(bone.bodyId, &shapeDef, &capsule)
	}

	{
		bone := &human.bones[boneSpine01]
		bone.parentIndex = int(bonePelvis)

		bodyDef.Name = "spine_01"
		bone.referenceFrame = Transform{P: Vec3{0.000000, 1.017288, -0.024882}, Q: Quat{V: Vec3{1.000000, 0.000000, 0.000000}, S: 0.000000}}
		bodyDef.Rotation = bone.referenceFrame.Q
		bodyDef.Position = OffsetPos(position, bone.referenceFrame.P)
		bone.bodyId = CreateBody(worldId, &bodyDef)

		shapeDef.Filter.GroupIndex = -groupIndex
		shapeDef.BaseMaterial.CustomColor = pickColor(shirtColor)

		shapeDef.BaseMaterial.Friction = 0.5
		shapeDef.BaseMaterial.RollingResistance = 0.1
		capsule := Capsule{Center1: Vec3{0.029876, -0.146581, 0.006260}, Center2: Vec3{-0.029876, -0.146574, 0.006260}, Radius: 0.145663}
		CreateCapsuleShape(bone.bodyId, &shapeDef, &capsule)

		bone.jointType = SphericalJoint
		bone.localFrameA = Transform{P: Vec3{0.000000, -0.021069, 0.001014}, Q: Quat{V: Vec3{-0.642737, 0.000000, 0.000000}, S: -0.766087}}
		bone.localFrameB = Transform{P: Vec3{0.0, 0.0, 0.0}, Q: Quat{V: Vec3{-0.707107, 0.000000, 0.000000}, S: -0.707107}}
		bone.swingLimit = 35.0 * DegToRad
		bone.twistLimit = Vec2{X: -17.5 * DegToRad, Y: 17.5 * DegToRad}
	}

	{
		bone := &human.bones[boneSpine03]
		bone.parentIndex = int(boneSpine01)

		bodyDef.Name = "spine_03"
		bone.referenceFrame = Transform{P: Vec3{0.000000, 1.267766, -0.022320}, Q: Quat{V: Vec3{1.000000, 0.000000, 0.000000}, S: 0.000000}}
		bodyDef.Rotation = bone.referenceFrame.Q
		bodyDef.Position = OffsetPos(position, bone.referenceFrame.P)
		bone.bodyId = CreateBody(worldId, &bodyDef)

		shapeDef.Filter.GroupIndex = 0
		shapeDef.BaseMaterial.CustomColor = pickColor(shirtColor)

		shapeDef.BaseMaterial.Friction = 0.5
		shapeDef.BaseMaterial.RollingResistance = 0.1
		capsule := Capsule{Center1: Vec3{0.063996, -0.117434, -0.040199}, Center2: Vec3{-0.063996, -0.117432, -0.040199}, Radius: 0.165004}
		CreateCapsuleShape(bone.bodyId, &shapeDef, &capsule)

		bone.jointType = SphericalJoint
		bone.localFrameA = Transform{P: Vec3{0.000000, -0.250478, -0.002562}, Q: Quat{V: Vec3{-0.642766, 0.000000, 0.000000}, S: -0.766063}}
		bone.localFrameB = Transform{P: Vec3{0.0, 0.0, 0.0}, Q: Quat{V: Vec3{-0.707107, 0.000000, 0.000000}, S: -0.707107}}
		bone.swingLimit = 35.0 * DegToRad
		bone.twistLimit = Vec2{X: -17.5 * DegToRad, Y: 17.5 * DegToRad}
	}

	{
		bone := &human.bones[boneNeck]
		bone.parentIndex = int(boneSpine03)

		bodyDef.Name = "neck_01"
		bone.referenceFrame = Transform{P: Vec3{0.000000, 1.498783, 0.024462}, Q: Quat{V: Vec3{0.987879, 0.000000, 0.000000}, S: 0.155228}}
		bodyDef.Rotation = bone.referenceFrame.Q
		bodyDef.Position = OffsetPos(position, bone.referenceFrame.P)
		bone.bodyId = CreateBody(worldId, &bodyDef)

		shapeDef.Filter.GroupIndex = 0
		shapeDef.BaseMaterial.CustomColor = pickColor(skinColor)

		shapeDef.BaseMaterial.Friction = 0.2
		shapeDef.BaseMaterial.RollingResistance = 0.05
		head := Capsule{Center1: Vec3{0.000000, -0.212340, 0.000000}, Center2: Vec3{0.000000, -0.087340, 0.000000}, Radius: 0.110000}
		CreateCapsuleShape(bone.bodyId, &shapeDef, &head)

		bone.jointType = SphericalJoint
		bone.localFrameA = Transform{P: Vec3{0.000000, -0.231017, -0.046781}, Q: Quat{V: Vec3{-0.516157, -0.000002, 0.000003}, S: -0.856494}}
		bone.localFrameB = Transform{P: Vec3{0.0, 0.0, 0.0}, Q: Quat{V: Vec3{-0.707108, -0.000002, 0.000002}, S: -0.707106}}
		bone.swingLimit = 30.0 * DegToRad
		bone.twistLimit = Vec2{X: -17.5 * DegToRad, Y: 17.5 * DegToRad}
	}

	{
		bone := &human.bones[boneThighL]
		bone.parentIndex = int(bonePelvis)

		bodyDef.Name = "thigh_l"
		bone.referenceFrame = Transform{P: Vec3{0.092175, 0.971562, -0.011177}, Q: Quat{V: Vec3{0.471412, 0.529510, -0.499888}, S: -0.497495}}
		bodyDef.Rotation = bone.referenceFrame.Q
		bodyDef.Position = OffsetPos(position, bone.referenceFrame.P)
		bone.bodyId = CreateBody(worldId, &bodyDef)

		shapeDef.Filter.GroupIndex = -groupIndex
		shapeDef.BaseMaterial.CustomColor = pickColor(pantColor)

		shapeDef.BaseMaterial.Friction = 0.6
		shapeDef.BaseMaterial.RollingResistance = 0.1
		capsule := Capsule{Center1: Vec3{-0.047269, 0.000001, 0.000000}, Center2: Vec3{-0.379769, 0.000005, 0.000000}, Radius: 0.091539}
		CreateCapsuleShape(bone.bodyId, &shapeDef, &capsule)

		bone.jointType = SphericalJoint
		bone.localFrameA = Transform{P: Vec3{0.092175, 0.024656, -0.012691}, Q: Quat{V: Vec3{-0.460186, -0.365368, -0.637662}, S: 0.498118}}
		bone.localFrameB = Transform{P: Vec3{0.0, 0.0, 0.0}, Q: Quat{V: Vec3{-0.499997, -0.500003, 0.500002}, S: 0.499998}}
		bone.swingLimit = 30.0 * DegToRad
		bone.twistLimit = Vec2{X: -10.0 * DegToRad, Y: 10.0 * DegToRad}
	}

	{
		bone := &human.bones[boneCalfL]
		bone.parentIndex = int(boneThighL)

		bodyDef.Name = "calf_l"
		bone.referenceFrame = Transform{P: Vec3{0.118720, 0.534541, -0.035362}, Q: Quat{V: Vec3{0.521188, 0.480597, -0.546380}, S: -0.445935}}
		bodyDef.Rotation = bone.referenceFrame.Q
		bodyDef.Position = OffsetPos(position, bone.referenceFrame.P)
		bone.bodyId = CreateBody(worldId, &bodyDef)

		shapeDef.Filter.GroupIndex = 0
		shapeDef.BaseMaterial.CustomColor = pickColor(pantColor)

		shapeDef.BaseMaterial.Friction = 0.1
		shapeDef.BaseMaterial.RollingResistance = 0.0
		shin := Capsule{Center1: Vec3{-0.445000, 0.000001, 0.000000}, Center2: Vec3{0.005000, -0.000001, 0.000000}, Radius: 0.080000}
		CreateCapsuleShape(bone.bodyId, &shapeDef, &shin)

		shapeDef.Density = 0.5 * defaultDensity
		foot := Capsule{Center1: Vec3{-0.456371, 0.129321, 0.000013}, Center2: Vec3{-0.359977, 0.014394, 0.000013}, Radius: 0.070000}
		CreateCapsuleShape(bone.bodyId, &shapeDef, &foot)
		shapeDef.Density = defaultDensity

		bone.jointType = RevoluteJoint
		bone.localFrameA = Transform{P: Vec3{-0.438494, -0.000175, 0.000000}, Q: Quat{V: Vec3{0.344866, -0.938652, 0.000002}, S: -0.000008}}
		bone.localFrameB = Transform{P: Vec3{0.0, 0.0, 0.0}, Q: Quat{V: Vec3{-0.008182, -0.999967, 0.000001}, S: -0.000007}}
		bone.twistLimit = Vec2{X: -30.0 * DegToRad, Y: 30.0 * DegToRad}
	}

	{
		bone := &human.bones[boneThighR]
		bone.parentIndex = int(bonePelvis)

		bodyDef.Name = "thigh_r"
		bone.referenceFrame = Transform{P: Vec3{-0.092175, 0.971562, -0.011177}, Q: Quat{V: Vec3{-0.497495, 0.499888, 0.529510}, S: -0.471412}}
		bodyDef.Rotation = bone.referenceFrame.Q
		bodyDef.Position = OffsetPos(position, bone.referenceFrame.P)
		bone.bodyId = CreateBody(worldId, &bodyDef)

		shapeDef.Filter.GroupIndex = -groupIndex
		shapeDef.BaseMaterial.CustomColor = pickColor(pantColor)

		shapeDef.BaseMaterial.Friction = 0.6
		shapeDef.BaseMaterial.RollingResistance = 0.1
		capsule := Capsule{Center1: Vec3{0.047269, -0.000001, 0.000000}, Center2: Vec3{0.379769, -0.000005, 0.000000}, Radius: 0.092587}
		CreateCapsuleShape(bone.bodyId, &shapeDef, &capsule)

		bone.jointType = SphericalJoint
		bone.localFrameA = Transform{P: Vec3{-0.092175, 0.024656, -0.012691}, Q: Quat{V: Vec3{0.380666, 0.491846, 0.488644}, S: -0.611889}}
		bone.localFrameB = Transform{P: Vec3{0.0, 0.0, 0.0}, Q: Quat{V: Vec3{-0.500002, 0.499998, -0.499998}, S: 0.500002}}
		bone.swingLimit = 30.0 * DegToRad
		bone.twistLimit = Vec2{X: -10.0 * DegToRad, Y: 10.0 * DegToRad}
	}

	{
		bone := &human.bones[boneCalfR]
		bone.parentIndex = int(boneThighR)

		bodyDef.Name = "calf_r"
		bone.referenceFrame = Transform{P: Vec3{-0.118720, 0.534541, -0.035362}, Q: Quat{V: Vec3{-0.445935, 0.546380, 0.480597}, S: -0.521188}}
		bodyDef.Rotation = bone.referenceFrame.Q
		bodyDef.Position = OffsetPos(position, bone.referenceFrame.P)
		bone.bodyId = CreateBody(worldId, &bodyDef)

		shapeDef.Filter.GroupIndex = 0
		shapeDef.BaseMaterial.CustomColor = pickColor(pantColor)

		shapeDef.BaseMaterial.Friction = 0.1
		shapeDef.BaseMaterial.RollingResistance = 0.0
		shin := Capsule{Center1: Vec3{0.445000, -0.000002, 0.000003}, Center2: Vec3{-0.005000, 0.000000, 0.000003}, Radius: 0.080000}
		CreateCapsuleShape(bone.bodyId, &shapeDef, &shin)

		shapeDef.Density = 0.5 * defaultDensity
		foot := Capsule{Center1: Vec3{0.369113, -0.006830, 0.000017}, Center2: Vec3{0.465507, -0.121757, 0.000017}, Radius: 0.070000}
		CreateCapsuleShape(bone.bodyId, &shapeDef, &foot)
		shapeDef.Density = defaultDensity

		bone.jointType = RevoluteJoint
		bone.localFrameA = Transform{P: Vec3{0.438494, 0.000175, 0.000000}, Q: Quat{V: Vec3{0.000007, 0.000005, -0.344860}, S: -0.938654}}
		bone.localFrameB = Transform{P: Vec3{0.0, 0.0, 0.0}, Q: Quat{V: Vec3{0.000006, 0.000005, 0.008188}, S: -0.999966}}
		bone.twistLimit = Vec2{X: -30.0 * DegToRad, Y: 30.0 * DegToRad}
	}

	{
		bone := &human.bones[boneUpperArmL]
		bone.parentIndex = int(boneSpine03)

		bodyDef.Name = "upperarm_l"
		bone.referenceFrame = Transform{P: Vec3{0.185817, 1.443630, 0.031306}, Q: Quat{V: Vec3{0.560220, -0.307179, 0.366233}, S: -0.676512}}
		bodyDef.Rotation = bone.referenceFrame.Q
		bodyDef.Position = OffsetPos(position, bone.referenceFrame.P)
		bone.bodyId = CreateBody(worldId, &bodyDef)

		shapeDef.Filter.GroupIndex = 0
		shapeDef.BaseMaterial.CustomColor = pickColor(shirtColor)

		shapeDef.BaseMaterial.Friction = 0.6
		shapeDef.BaseMaterial.RollingResistance = 0.1
		capsule := Capsule{Center1: Vec3{0.296038, 0.004386, -0.000794}, Center2: Vec3{-0.016086, 0.004384, -0.016127}, Radius: 0.065000}
		CreateCapsuleShape(bone.bodyId, &shapeDef, &capsule)

		bone.jointType = SphericalJoint
		bone.localFrameA = Transform{P: Vec3{0.185817, -0.175865, -0.053625}, Q: Quat{V: Vec3{-0.559466, -0.213784, -0.670199}, S: 0.438323}}
		bone.localFrameB = Transform{P: Vec3{0.0, 0.0, 0.0}, Q: Quat{V: Vec3{-0.500953, -0.502617, -0.509318}, S: -0.486844}}
		bone.swingLimit = 45.0 * DegToRad
		bone.twistLimit = Vec2{X: -20.0 * DegToRad, Y: 20.0 * DegToRad}
		bone.jointFriction = 0.8
	}

	{
		bone := &human.bones[boneLowerArmL]
		bone.parentIndex = int(boneUpperArmL)

		bodyDef.Name = "lowerarm_l"
		bone.referenceFrame = Transform{P: Vec3{0.347683, 1.193455, 0.029378}, Q: Quat{V: Vec3{0.406736, -0.493012, 0.089135}, S: -0.763911}}
		bodyDef.Rotation = bone.referenceFrame.Q
		bodyDef.Position = OffsetPos(position, bone.referenceFrame.P)
		bone.bodyId = CreateBody(worldId, &bodyDef)

		shapeDef.Filter.GroupIndex = 0
		shapeDef.BaseMaterial.CustomColor = pickColor(skinColor)

		shapeDef.BaseMaterial.Friction = 0.3
		shapeDef.BaseMaterial.RollingResistance = 0.1
		capsule := Capsule{Center1: Vec3{0.312329, -0.008256, -0.016454}, Center2: Vec3{0.033153, 0.008259, -0.002741}, Radius: 0.060000}
		CreateCapsuleShape(bone.bodyId, &shapeDef, &capsule)

		bone.jointType = RevoluteJoint
		bone.localFrameA = Transform{P: Vec3{0.297979, 0.000361, 0.000000}, Q: Quat{V: Vec3{0.916726, 0.399352, 0.000839}, S: -0.011456}}
		bone.localFrameB = Transform{P: Vec3{0.0, 0.0, 0.0}, Q: Quat{V: Vec3{0.999922, -0.003857, 0.004659}, S: -0.010908}}
		bone.twistLimit = Vec2{X: -35.0 * DegToRad, Y: 35.0 * DegToRad}
		bone.jointFriction = 0.06
	}

	{
		bone := &human.bones[boneUpperArmR]
		bone.parentIndex = int(boneSpine03)

		bodyDef.Name = "upperarm_r"
		bone.referenceFrame = Transform{P: Vec3{-0.185817, 1.443630, 0.031306}, Q: Quat{V: Vec3{0.676512, 0.366233, 0.307179}, S: 0.560220}}
		bodyDef.Rotation = bone.referenceFrame.Q
		bodyDef.Position = OffsetPos(position, bone.referenceFrame.P)
		bone.bodyId = CreateBody(worldId, &bodyDef)

		shapeDef.Filter.GroupIndex = 0
		shapeDef.BaseMaterial.CustomColor = pickColor(shirtColor)

		shapeDef.BaseMaterial.Friction = 0.6
		shapeDef.BaseMaterial.RollingResistance = 0.1
		capsule := Capsule{Center1: Vec3{-0.300237, -0.000001, -0.000319}, Center2: Vec3{0.011887, 0.000001, 0.015013}, Radius: 0.065000}
		CreateCapsuleShape(bone.bodyId, &shapeDef, &capsule)

		bone.jointType = SphericalJoint
		bone.localFrameA = Transform{P: Vec3{-0.185817, -0.175865, -0.053625}, Q: Quat{V: Vec3{0.213793, 0.559449, 0.438334}, S: -0.670204}}
		bone.localFrameB = Transform{P: Vec3{0.0, 0.0, 0.0}, Q: Quat{V: Vec3{-0.509319, 0.486843, 0.500954}, S: -0.502617}}
		bone.swingLimit = 45.0 * DegToRad
		bone.twistLimit = Vec2{X: -20.0 * DegToRad, Y: 20.0 * DegToRad}
		bone.jointFriction = 0.8
	}

	{
		bone := &human.bones[boneLowerArmR]
		bone.parentIndex = int(boneUpperArmR)

		bodyDef.Name = "lowerarm_r"
		bone.referenceFrame = Transform{P: Vec3{-0.347683, 1.193455, 0.029378}, Q: Quat{V: Vec3{0.763911, 0.089135, 0.493012}, S: 0.406736}}
		bodyDef.Rotation = bone.referenceFrame.Q
		bodyDef.Position = OffsetPos(position, bone.referenceFrame.P)
		bone.bodyId = CreateBody(worldId, &bodyDef)

		shapeDef.Filter.GroupIndex = 0
		shapeDef.BaseMaterial.CustomColor = pickColor(skinColor)

		shapeDef.BaseMaterial.Friction = 0.3
		shapeDef.BaseMaterial.RollingResistance = 0.1
		capsule := Capsule{Center1: Vec3{-0.312649, -0.000003, 0.016471}, Center2: Vec3{-0.032986, 0.000000, 0.002732}, Radius: 0.060000}
		CreateCapsuleShape(bone.bodyId, &shapeDef, &capsule)

		bone.jointType = RevoluteJoint
		bone.localFrameA = Transform{P: Vec3{-0.297979, -0.000361, 0.000000}, Q: Quat{V: Vec3{-0.405444, 0.914059, 0.010541}, S: 0.000852}}
		bone.localFrameB = Transform{P: Vec3{0.0, 0.0, 0.0}, Q: Quat{V: Vec3{-0.002794, 0.999936, 0.010042}, S: 0.004364}}
		bone.twistLimit = Vec2{X: -35.0 * DegToRad, Y: 35.0 * DegToRad}
		bone.jointFriction = 0.06
	}

	for i := 1; i < int(boneCount); i++ {
		bone := &human.bones[i]
		parent := &human.bones[bone.parentIndex]

		bodyIdA := parent.bodyId
		bodyIdB := bone.bodyId

		bone.localFrameA.Q = NormalizeQuat(bone.localFrameA.Q)
		bone.localFrameB.Q = NormalizeQuat(bone.localFrameB.Q)

		if bone.jointType == RevoluteJoint {
			jointDef := DefaultRevoluteJointDef()
			jointDef.Base.BodyIdA = bodyIdA
			jointDef.Base.BodyIdB = bodyIdB
			jointDef.Base.LocalFrameA = bone.localFrameA
			jointDef.Base.LocalFrameB = bone.localFrameB
			jointDef.EnableLimit = true
			jointDef.LowerAngle = bone.twistLimit.X
			jointDef.UpperAngle = bone.twistLimit.Y
			jointDef.EnableSpring = hertz > 0.0
			jointDef.Hertz = hertz
			jointDef.DampingRatio = dampingRatio
			jointDef.EnableMotor = true
			jointDef.MaxMotorTorque = bone.jointFriction * frictionTorque
			bone.jointId = CreateRevoluteJoint(worldId, &jointDef)
		} else if bone.jointType == SphericalJoint {
			jointDef := DefaultSphericalJointDef()
			jointDef.Base.BodyIdA = bodyIdA
			jointDef.Base.BodyIdB = bodyIdB
			jointDef.Base.LocalFrameA = bone.localFrameA
			jointDef.Base.LocalFrameB = bone.localFrameB
			jointDef.EnableConeLimit = true
			jointDef.ConeAngle = bone.swingLimit
			jointDef.EnableTwistLimit = true
			jointDef.LowerTwistAngle = bone.twistLimit.X
			jointDef.UpperTwistAngle = bone.twistLimit.Y
			jointDef.EnableSpring = hertz > 0.0
			jointDef.Hertz = hertz
			jointDef.DampingRatio = dampingRatio
			jointDef.EnableMotor = true
			jointDef.MaxMotorTorque = bone.jointFriction * frictionTorque
			bone.jointId = CreateSphericalJoint(worldId, &jointDef)
		}
	}

	// Disable some collisions
	human.filterJointCount = 0
	filterDef := DefaultFilterJointDef()
	filterDef.Base.BodyIdA = human.bones[boneThighL].bodyId
	filterDef.Base.BodyIdB = human.bones[boneThighR].bodyId
	human.filterJoints[human.filterJointCount] = CreateFilterJoint(worldId, &filterDef)
	human.filterJointCount++
	filterDef.Base.BodyIdA = human.bones[boneNeck].bodyId
	filterDef.Base.BodyIdB = human.bones[boneUpperArmL].bodyId
	human.filterJoints[human.filterJointCount] = CreateFilterJoint(worldId, &filterDef)
	human.filterJointCount++
	filterDef.Base.BodyIdA = human.bones[boneNeck].bodyId
	filterDef.Base.BodyIdB = human.bones[boneUpperArmR].bodyId
	human.filterJoints[human.filterJointCount] = CreateFilterJoint(worldId, &filterDef)
	human.filterJointCount++

	human.isSpawned = true
}

// ---- shared/determinism.h & shared/determinism.c ----

const (
	ragdollGroupSize     = 2
	ragdollGridCount     = 2
	ragdollGridSize      = float32(15.0)
	wavePileGrid         = 5
	wavePileLayers       = 4
	wavePileBodyCount    = 100
	querySpawnCount      = 50
	querySpawnCastRadius = float32(0.5)
)

type ragdollGroup struct {
	humans [ragdollGroupSize]testHuman
}

type fallingRagdollData struct {
	groups      [ragdollGridCount * ragdollGridCount]ragdollGroup
	gridMesh    *MeshData
	torusMesh   *MeshData
	columnCount int
	columnIndex int
	stepCount   int
	sleepStep   int
	hash        uint32
}

func createRagdollGroup(data *fallingRagdollData, worldId WorldId, rowIndex, columnIndex int) {
	groupIndex := rowIndex*ragdollGridCount + columnIndex

	span := float32(ragdollGridCount) * ragdollGridSize
	groupDistance := 1.0 * span / float32(ragdollGridCount)

	position := Pos{
		X: -0.5*span + float32(groupDistance*(float32(columnIndex)+0.5)),
		Y: 15.0,
		Z: -0.5*span + float32(groupDistance*(float32(rowIndex)+0.5)),
	}

	const frictionTorque float32 = 5.0
	const hertz float32 = 1.0
	const dampingRatio float32 = 0.7
	const colorize = false

	for i := 0; i < ragdollGroupSize; i++ {
		human := &data.groups[groupIndex].humans[i]
		createHuman(human, worldId, position, frictionTorque, hertz, dampingRatio, groupIndex, nil, colorize)
		position.X += 0.75
	}
}

func createFallingRagdolls(worldId WorldId) fallingRagdollData {
	var data fallingRagdollData

	const halfMeshGridRows = 4
	meshGridCellWidth := ragdollGridSize / (2.0 * float32(halfMeshGridRows))
	data.gridMesh = CreateGridMesh(2*halfMeshGridRows, 2*halfMeshGridRows, meshGridCellWidth, 0, true)
	data.torusMesh = CreateTorusMesh(16, 16, 0.25*ragdollGridSize, 1.0)

	span := ragdollGridSize * float32(ragdollGridCount)
	bodyDef := DefaultBodyDef()
	shapeDef := DefaultShapeDef()

	bodyDef.Position.X = -0.5*span + 0.5*ragdollGridSize
	for i := 0; i < ragdollGridCount; i++ {
		bodyDef.Position.Z = -0.5*span + 0.5*ragdollGridSize
		for j := 0; j < ragdollGridCount; j++ {
			body := CreateBody(worldId, &bodyDef)
			CreateMeshShape(body, &shapeDef, data.gridMesh, Vec3One)
			CreateMeshShape(body, &shapeDef, data.torusMesh, Vec3One)

			createRagdollGroup(&data, worldId, i, j)

			bodyDef.Position.Z += ragdollGridSize
		}

		bodyDef.Position.X += ragdollGridSize
	}

	return data
}

func updateFallingRagdolls(worldId WorldId, data *fallingRagdollData) bool {
	if data.hash == 0 {
		bodyEvents := WorldGetBodyEvents(worldId)

		if len(bodyEvents.MoveEvents) == 0 {
			awakeCount := WorldGetAwakeBodyCount(worldId)
			if awakeCount != 0 {
				panic(fmt.Sprintf("expected awakeCount == 0, got %d", awakeCount))
			}

			data.hash = HashInit
			for i := 0; i < ragdollGridCount; i++ {
				for j := 0; j < ragdollGridCount; j++ {
					for k := 0; k < ragdollGroupSize; k++ {
						groupIndex := i*ragdollGridCount + j
						human := &data.groups[groupIndex].humans[k]
						for b := 0; b < int(boneCount); b++ {
							bodyId := human.bones[b].bodyId
							xf := BodyGetTransform(bodyId)
							data.hash = testHashWorldTransform(data.hash, xf)
						}
					}
				}
			}

			data.sleepStep = data.stepCount
		}
	}

	data.stepCount++
	return data.hash != 0
}

func destroyFallingRagdolls(data *fallingRagdollData) {
	DestroyMesh(data.gridMesh)
	DestroyMesh(data.torusMesh)
	data.gridMesh = nil
	data.torusMesh = nil
}

type wavePileData struct {
	bodies      [wavePileBodyCount]BodyId
	heightField *HeightFieldData
	stepCount   int
	sleepStep   int
	hash        uint32
}

func createWavePile(worldId WorldId) wavePileData {
	var data wavePileData

	testRandomSeed = 52977

	const fieldCount = 21
	fieldScale := Vec3{1.0, 0.6, 1.0}
	data.heightField = CreateWave(fieldCount, fieldCount, fieldScale, 0.08, 0.06, false)

	{
		extent := fieldScale.X * float32(fieldCount-1)
		bodyDef := DefaultBodyDef()
		bodyDef.Position.X = -0.5 * extent
		bodyDef.Position.Z = -0.5 * extent
		groundId := CreateBody(worldId, &bodyDef)

		shapeDef := DefaultShapeDef()
		CreateHeightFieldShape(groundId, &shapeDef, data.heightField)
	}

	rock := CreateRock(0.55)
	box := MakeBoxHull(0.45, 0.3, 0.55)
	sphere := Sphere{Center: Vec3Zero, Radius: 0.5}
	capsule := Capsule{Center1: Vec3{0.0, -0.3, 0.0}, Center2: Vec3{0.0, 0.3, 0.0}, Radius: 0.35}

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody

	shapeDef := DefaultShapeDef()
	shapeDef.BaseMaterial.RollingResistance = 0.3

	const spacing float32 = 1.7
	index := 0
	for layer := 0; layer < wavePileLayers; layer++ {
		for i := 0; i < wavePileGrid; i++ {
			for j := 0; j < wavePileGrid; j++ {
				jitter := testRandomVec3Uniform(-0.3, 0.3)
				bodyDef.Position.X = float32(spacing*(float32(i)-0.5*float32(wavePileGrid-1))) + jitter.X
				bodyDef.Position.Y = 2.5 + float32(1.6*float32(layer)) + float32(0.3*jitter.Y)
				bodyDef.Position.Z = float32(spacing*(float32(j)-0.5*float32(wavePileGrid-1))) + jitter.Z
				bodyDef.Rotation = testRandomQuat()

				bodyId := CreateBody(worldId, &bodyDef)
				data.bodies[index] = bodyId

				switch index % 4 {
				case 0:
					CreateSphereShape(bodyId, &shapeDef, &sphere)
				case 1:
					CreateCapsuleShape(bodyId, &shapeDef, &capsule)
				case 2:
					CreateHullShape(bodyId, &shapeDef, &box.Base)
				default:
					CreateHullShape(bodyId, &shapeDef, rock)
				}

				index++
			}
		}
	}

	if index != wavePileBodyCount {
		panic("wavePile index mismatch")
	}

	DestroyHull(rock)
	return data
}

func updateWavePile(worldId WorldId, data *wavePileData) bool {
	if data.hash == 0 {
		if WorldGetAwakeBodyCount(worldId) == 0 {
			data.hash = HashInit
			for i := 0; i < wavePileBodyCount; i++ {
				xf := BodyGetTransform(data.bodies[i])
				data.hash = testHashWorldTransform(data.hash, xf)
			}
			data.sleepStep = data.stepCount
		}
	}

	data.stepCount++
	return data.hash != 0
}

func destroyWavePile(data *wavePileData) {
	DestroyHeightField(data.heightField)
	data.heightField = nil
}

type querySpawnData struct {
	bodies            [querySpawnCount]BodyId
	spawnCount        int
	queryHitCount     int
	queryHash         uint32
	stepCount         int
	sleepStep         int
	hash              uint32
	rayOrigin         Pos
	rayTranslation    Vec3
	rayPoint          Pos
	rayNormal         Vec3
	rayDidHit         bool
	overlapBounds     AABB
	overlapCount      int
	castFraction      float32
	lastSpawnPosition Pos
}

type querySpawnOverlapContext struct {
	data  *querySpawnData
	count int
}

func testHashInt32(hash uint32, v int32) uint32 {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], uint32(v))
	return Hash(hash, b[:])
}

func testHashFloat32(hash uint32, v float32) uint32 {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], math.Float32bits(v))
	return Hash(hash, b[:])
}

func querySpawnOverlapCallback(shapeId ShapeId, context any) bool {
	overlap := context.(*querySpawnOverlapContext)
	overlap.count++
	overlap.data.queryHitCount++
	overlap.data.queryHash = testHashInt32(overlap.data.queryHash, shapeId.Index1)
	return true
}

func querySpawnCastCallback(shapeId ShapeId, point Pos, normal Vec3, fraction float32, userMaterialId uint64, triangleIndex int, childIndex int, context any) float32 {
	_, _, _, _, _, _ = shapeId, point, normal, userMaterialId, triangleIndex, childIndex
	closest := context.(*float32)
	*closest = fraction
	return fraction
}

func querySpawnOnce(worldId WorldId, data *querySpawnData) {
	filter := DefaultQueryFilter()

	rayOrigin := testRandomPos(Vec3{-12.0, -12.0, -12.0}, Vec3{12.0, 12.0, 12.0})
	rayTranslation := MulSV(30.0, testRandomUnitVector())

	var spawnPosition Pos
	ray := WorldCastRayClosest(worldId, rayOrigin, rayTranslation, filter)
	if ray.Hit {
		data.queryHitCount++
		data.queryHash = testHashFloat32(data.queryHash, ray.Fraction)
		data.queryHash = testHashVec3(data.queryHash, ray.Normal)
		spawnPosition = OffsetPos(ray.Point, MulSV(1.2, ray.Normal))
	} else {
		spawnPosition = testRandomPos(Vec3{-6.0, -6.0, -6.0}, Vec3{6.0, 6.0, 6.0})
	}

	data.rayOrigin = rayOrigin
	data.rayTranslation = rayTranslation
	data.rayDidHit = ray.Hit
	if ray.Hit {
		data.rayPoint = ray.Point
		data.rayNormal = ray.Normal
	} else {
		data.rayPoint = OffsetPos(rayOrigin, rayTranslation)
		data.rayNormal = Vec3Zero
	}

	center := testRandomVec3Uniform(-10.0, 10.0)
	extent := testRandomFloatRange(1.0, 4.0)
	aabb := AABB{
		LowerBound: Vec3{center.X - extent, center.Y - extent, center.Z - extent},
		UpperBound: Vec3{center.X + extent, center.Y + extent, center.Z + extent},
	}

	overlap := querySpawnOverlapContext{data: data}
	WorldOverlapAABB(worldId, aabb, filter, querySpawnOverlapCallback, &overlap)

	data.overlapBounds = aabb
	data.overlapCount = overlap.count

	fraction := float32(1.0)
	proxyPoints := [1]Vec3{Vec3Zero}
	proxy := ShapeProxy{Points: proxyPoints[:], Radius: querySpawnCastRadius}
	WorldCastShape(worldId, rayOrigin, &proxy, rayTranslation, filter, querySpawnCastCallback, &fraction)
	if fraction < 1.0 {
		data.queryHitCount++
		data.queryHash = testHashFloat32(data.queryHash, fraction)
	}

	data.castFraction = fraction

	size := 0.3 + float32(0.2*fraction)

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.Position = spawnPosition
	bodyDef.Rotation = testRandomQuat()
	bodyDef.LinearVelocity = testRandomVec3Uniform(-0.2, 0.2)
	bodyDef.AngularVelocity = testRandomVec3Uniform(-0.5, 0.5)
	bodyDef.LinearDamping = 1.0
	bodyDef.AngularDamping = 1.0

	bodyId := CreateBody(worldId, &bodyDef)

	shapeDef := DefaultShapeDef()
	shapeDef.BaseMaterial.RollingResistance = 0.2

	switch (data.spawnCount + overlap.count) % 3 {
	case 0:
		sphere := Sphere{Center: Vec3Zero, Radius: size}
		CreateSphereShape(bodyId, &shapeDef, &sphere)
	case 1:
		capsule := Capsule{Center1: Vec3{0.0, -size, 0.0}, Center2: Vec3{0.0, size, 0.0}, Radius: 0.7 * size}
		CreateCapsuleShape(bodyId, &shapeDef, &capsule)
	default:
		box := MakeBoxHull(size, 0.7*size, 0.5*size)
		CreateHullShape(bodyId, &shapeDef, &box.Base)
	}

	data.bodies[data.spawnCount] = bodyId
	data.spawnCount++
	data.lastSpawnPosition = spawnPosition
}

func createQuerySpawn(worldId WorldId) querySpawnData {
	var data querySpawnData
	testRandomSeed = 71689
	WorldSetGravity(worldId, Vec3Zero)
	return data
}

func updateQuerySpawn(worldId WorldId, data *querySpawnData) bool {
	if data.spawnCount < querySpawnCount {
		querySpawnOnce(worldId, data)
	} else if data.hash == 0 && WorldGetAwakeBodyCount(worldId) == 0 {
		data.hash = HashInit
		for i := 0; i < querySpawnCount; i++ {
			xf := BodyGetTransform(data.bodies[i])
			data.hash = testHashWorldTransform(data.hash, xf)
		}
		data.sleepStep = data.stepCount
	}

	data.stepCount++
	return data.hash != 0
}

func destroyQuerySpawn(data *querySpawnData) {
	_ = data
}

// ---- shared/stability.h & shared/stability.c ----

const meshDropGridCount = 20

type meshDropData struct {
	mesh      *MeshData
	bodies    [meshDropGridCount * meshDropGridCount]BodyId
	stepCount int
	sleepStep int
	hash      uint32
}

func createMeshDrop(worldId WorldId, origin Pos) meshDropData {
	var data meshDropData

	{
		bodyDef := DefaultBodyDef()
		bodyDef.Position = origin
		groundId := CreateBody(worldId, &bodyDef)

		const gridCount = 40
		const cellWidth float32 = 1.0
		const rowHz float32 = 0.1
		const columnHz float32 = 0.2
		const groundAmplitude float32 = 0.5

		data.mesh = CreateWaveMesh(gridCount, gridCount, cellWidth, groundAmplitude, rowHz, columnHz)
		shapeDef := DefaultShapeDef()
		shapeDef.Filter.CategoryBits = 1
		CreateMeshShape(groundId, &shapeDef, data.mesh, Vec3One)
	}

	{
		box := MakeBoxHull(0.02, 0.2, 0.04)

		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody

		shapeDef := DefaultShapeDef()
		shapeDef.BaseMaterial.RollingResistance = 0.1

		// Don't allow shapes to collide with each other.
		shapeDef.Filter.CategoryBits = 2
		shapeDef.Filter.MaskBits = 1

		testRandomSeed = 3963634789

		const gridCount = meshDropGridCount

		for i := 0; i < gridCount; i++ {
			for j := 0; j < gridCount; j++ {
				linearVelocity := testRandomVec3Uniform(-1.0, 1.0)
				angularVelocity := testRandomVec3Uniform(-5.0, 5.0)

				bodyDef.Position = OffsetPos(origin, Vec3{
					float32(0.5 * (float32(i) - 0.5*float32(gridCount))),
					5.0,
					float32(0.5 * (float32(j) - 0.5*float32(gridCount))),
				})
				bodyDef.LinearVelocity = linearVelocity
				bodyDef.AngularVelocity = angularVelocity
				bodyId := CreateBody(worldId, &bodyDef)
				data.bodies[i*gridCount+j] = bodyId

				CreateHullShape(bodyId, &shapeDef, &box.Base)
			}
		}
	}

	return data
}

func updateMeshDrop(worldId WorldId, data *meshDropData) bool {
	if data.hash == 0 {
		if WorldGetAwakeBodyCount(worldId) == 0 {
			data.hash = HashInit
			const bodyCount = meshDropGridCount * meshDropGridCount
			for i := 0; i < bodyCount; i++ {
				xf := BodyGetTransform(data.bodies[i])
				data.hash = testHashWorldTransform(data.hash, xf)
			}
			data.sleepStep = data.stepCount
		}
	}

	data.stepCount++
	return data.hash != 0
}

func destroyMeshDrop(data *meshDropData) {
	DestroyMesh(data.mesh)
	data.mesh = nil
}

// ---- test/test_determinism.c ----

const (
	ragdollSleepStep    = 306
	ragdollHash         = uint32(0xACFD7F3B)
	wavePileSleepStep   = 300
	wavePileHash        = uint32(0x3155DA54)
	querySpawnSleepStep = 242
	querySpawnHash      = uint32(0xF3AD9BA6)
	querySpawnHitCount  = 59
	querySpawnQueryHash = uint32(0xE3271F3D)
	meshDropSleepStep   = 221
	meshDropHash        = uint32(0xD1421FCF)
)

type determinismResult struct {
	sleepStep     int
	hash          uint32
	queryHitCount int
	queryHash     uint32
	seeded        bool
}

func ensureRepeatable(t *testing.T, reference *determinismResult, result determinismResult) {
	t.Helper()
	if !reference.seeded {
		result.seeded = true
		*reference = result
		return
	}

	testEnsure(t, result.sleepStep == reference.sleepStep, fmt.Sprintf("sleepStep %d == %d", result.sleepStep, reference.sleepStep))
	testEnsure(t, result.hash == reference.hash, fmt.Sprintf("hash 0x%08X == 0x%08X", result.hash, reference.hash))
	testEnsure(t, result.queryHitCount == reference.queryHitCount, fmt.Sprintf("queryHitCount %d == %d", result.queryHitCount, reference.queryHitCount))
	testEnsure(t, result.queryHash == reference.queryHash, fmt.Sprintf("queryHash 0x%08X == 0x%08X", result.queryHash, reference.queryHash))
}

func singleMultithreadingTest(t *testing.T, workerCount int, reference *determinismResult) {
	t.Helper()
	worldDef := DefaultWorldDef()
	worldDef.WorkerCount = uint32(workerCount)

	worldId := CreateWorld(&worldDef)
	data := createFallingRagdolls(worldId)

	const timeStep float32 = 1.0 / 60.0
	const stepLimit = 500
	for i := 0; i < stepLimit; i++ {
		WorldStep(worldId, timeStep, 4)
		if updateFallingRagdolls(worldId, &data) {
			break
		}
	}

	DestroyWorld(worldId)

	if data.sleepStep != ragdollSleepStep || data.hash != ragdollHash {
		t.Logf("  workers=%d sleepStep=%d hash=0x%08X", workerCount, data.sleepStep, data.hash)
	}

	testEnsure(t, data.sleepStep == ragdollSleepStep, fmt.Sprintf("ragdoll sleepStep=%d expected=%d", data.sleepStep, ragdollSleepStep))
	testEnsure(t, data.hash == ragdollHash, fmt.Sprintf("ragdoll hash=0x%08X expected=0x%08X", data.hash, ragdollHash))
	ensureRepeatable(t, reference, determinismResult{sleepStep: data.sleepStep, hash: data.hash})

	destroyFallingRagdolls(&data)
}

func multithreadingTest(t *testing.T) {
	var reference determinismResult
	for workerCount := 1; workerCount < 6; workerCount++ {
		singleMultithreadingTest(t, workerCount, &reference)
	}
}

func crossPlatformTest(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	data := createFallingRagdolls(worldId)

	const timeStep float32 = 1.0 / 60.0
	done := false
	for !done {
		WorldStep(worldId, timeStep, 4)
		done = updateFallingRagdolls(worldId, &data)
	}

	if data.sleepStep != ragdollSleepStep || data.hash != ragdollHash {
		t.Logf("  cross-platform sleepStep=%d hash=0x%08X", data.sleepStep, data.hash)
	}

	testEnsure(t, data.sleepStep == ragdollSleepStep, fmt.Sprintf("cross-platform sleepStep=%d expected=%d", data.sleepStep, ragdollSleepStep))
	testEnsure(t, data.hash == ragdollHash, fmt.Sprintf("cross-platform hash=0x%08X expected=0x%08X", data.hash, ragdollHash))

	destroyFallingRagdolls(&data)
	DestroyWorld(worldId)
}

func singleWavePileTest(t *testing.T, workerCount int, reference *determinismResult) {
	t.Helper()
	worldDef := DefaultWorldDef()
	worldDef.WorkerCount = uint32(workerCount)

	worldId := CreateWorld(&worldDef)
	data := createWavePile(worldId)

	const timeStep float32 = 1.0 / 60.0
	done := false
	for i := 0; i < 500 && !done; i++ {
		WorldStep(worldId, timeStep, 4)
		done = updateWavePile(worldId, &data)
	}

	DestroyWorld(worldId)

	if data.sleepStep != wavePileSleepStep || data.hash != wavePileHash {
		t.Logf("  wave pile workers=%d sleepStep=%d hash=0x%08X", workerCount, data.sleepStep, data.hash)
	}

	testEnsure(t, done, "wave pile settled")
	testEnsure(t, data.sleepStep == wavePileSleepStep, fmt.Sprintf("wavePile sleepStep=%d expected=%d", data.sleepStep, wavePileSleepStep))
	testEnsure(t, data.hash == wavePileHash, fmt.Sprintf("wavePile hash=0x%08X expected=0x%08X", data.hash, wavePileHash))
	ensureRepeatable(t, reference, determinismResult{sleepStep: data.sleepStep, hash: data.hash})

	destroyWavePile(&data)
}

func wavePileTest(t *testing.T) {
	var reference determinismResult
	for workerCount := 1; workerCount <= 4; workerCount++ {
		singleWavePileTest(t, workerCount, &reference)
	}
}

func singleQuerySpawnTest(t *testing.T, workerCount int, reference *determinismResult) {
	t.Helper()
	worldDef := DefaultWorldDef()
	worldDef.WorkerCount = uint32(workerCount)

	worldId := CreateWorld(&worldDef)
	data := createQuerySpawn(worldId)

	const timeStep float32 = 1.0 / 60.0
	done := false
	for i := 0; i < 1000 && !done; i++ {
		WorldStep(worldId, timeStep, 4)
		done = updateQuerySpawn(worldId, &data)
	}

	DestroyWorld(worldId)

	if data.sleepStep != querySpawnSleepStep || data.hash != querySpawnHash || data.queryHitCount != querySpawnHitCount || data.queryHash != querySpawnQueryHash {
		t.Logf("  query spawn workers=%d sleepStep=%d hash=0x%08X hits=%d queryHash=0x%08X",
			workerCount, data.sleepStep, data.hash, data.queryHitCount, data.queryHash)
	}

	testEnsure(t, done, "query spawn settled")
	testEnsure(t, data.spawnCount == querySpawnCount, fmt.Sprintf("spawnCount=%d expected=%d", data.spawnCount, querySpawnCount))
	testEnsure(t, data.sleepStep == querySpawnSleepStep, fmt.Sprintf("querySpawn sleepStep=%d expected=%d", data.sleepStep, querySpawnSleepStep))
	testEnsure(t, data.hash == querySpawnHash, fmt.Sprintf("querySpawn hash=0x%08X expected=0x%08X", data.hash, querySpawnHash))
	testEnsure(t, data.queryHitCount == querySpawnHitCount, fmt.Sprintf("querySpawn hits=%d expected=%d", data.queryHitCount, querySpawnHitCount))
	testEnsure(t, data.queryHash == querySpawnQueryHash, fmt.Sprintf("querySpawn queryHash=0x%08X expected=0x%08X", data.queryHash, querySpawnQueryHash))
	ensureRepeatable(t, reference, determinismResult{
		sleepStep:     data.sleepStep,
		hash:          data.hash,
		queryHitCount: data.queryHitCount,
		queryHash:     data.queryHash,
	})

	destroyQuerySpawn(&data)
}

func querySpawnTest(t *testing.T) {
	var reference determinismResult
	for workerCount := 1; workerCount <= 4; workerCount++ {
		singleQuerySpawnTest(t, workerCount, &reference)
	}
}

func singleMeshDropTest(t *testing.T, workerCount int, reference *determinismResult) {
	t.Helper()
	worldDef := DefaultWorldDef()
	worldDef.WorkerCount = uint32(workerCount)

	worldId := CreateWorld(&worldDef)
	data := createMeshDrop(worldId, PosZero)

	const timeStep float32 = 1.0 / 60.0
	done := false
	for i := 0; i < 400 && !done; i++ {
		WorldStep(worldId, timeStep, 4)
		done = updateMeshDrop(worldId, &data)
	}

	DestroyWorld(worldId)

	if data.sleepStep != meshDropSleepStep || data.hash != meshDropHash {
		t.Logf("  mesh drop workers=%d sleepStep=%d hash=0x%08X", workerCount, data.sleepStep, data.hash)
	}

	testEnsure(t, done, "mesh drop settled")
	testEnsure(t, data.sleepStep == meshDropSleepStep, fmt.Sprintf("meshDrop sleepStep=%d expected=%d", data.sleepStep, meshDropSleepStep))
	testEnsure(t, data.hash == meshDropHash, fmt.Sprintf("meshDrop hash=0x%08X expected=0x%08X", data.hash, meshDropHash))
	ensureRepeatable(t, reference, determinismResult{sleepStep: data.sleepStep, hash: data.hash})

	destroyMeshDrop(&data)
}

func meshDropTest(t *testing.T) {
	var reference determinismResult
	workerCounts := [2]int{1, 4}
	for _, wc := range workerCounts {
		singleMeshDropTest(t, wc, &reference)
	}
}

func singleRollingMixTest(t *testing.T, workerCount int, reference *determinismResult) {
	t.Helper()
	worldDef := DefaultWorldDef()
	worldDef.WorkerCount = uint32(workerCount)
	worldId := CreateWorld(&worldDef)

	groundDef := DefaultBodyDef()
	groundId := CreateBody(worldId, &groundDef)
	groundBox := MakeBoxHull(40.0, 1.0, 40.0)
	groundShapeDef := DefaultShapeDef()
	CreateHullShape(groundId, &groundShapeDef, &groundBox.Base)

	const (
		rowCount    = 8
		columnCount = 8
		bodyCount   = rowCount * columnCount
	)

	var bodyIds [bodyCount]BodyId
	box := MakeBoxHull(0.4, 0.4, 0.4)
	sphere := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 0.4}
	capsule := Capsule{Center1: Vec3{-0.3, 0.0, 0.0}, Center2: Vec3{0.3, 0.0, 0.0}, Radius: 0.25}
	negZero := math.Float32frombits(0x80000000)

	seed := uint32(271828)
	for i := 0; i < bodyCount; i++ {
		row := i / columnCount
		column := i % columnCount

		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{2.0*float32(column) - 7.0, 1.45, 2.0*float32(row) - 7.0}
		bodyIds[i] = CreateBody(worldId, &bodyDef)

		seed = seed*1664525 + 1013904223
		shapeDef := DefaultShapeDef()
		shapeDef.Density = 1.0
		if (seed >> 28) < 5 {
			shapeDef.BaseMaterial.RollingResistance = 0.2
		} else {
			shapeDef.BaseMaterial.RollingResistance = 0.0
		}

		switch i % 3 {
		case 0:
			CreateSphereShape(bodyIds[i], &shapeDef, &sphere)
		case 1:
			CreateCapsuleShape(bodyIds[i], &shapeDef, &capsule)
		default:
			CreateHullShape(bodyIds[i], &shapeDef, &box.Base)
		}

		sign := float32(1.0)
		if (i & 1) != 0 {
			sign = -1.0
		}
		BodySetLinearVelocity(bodyIds[i], Vec3{negZero, -0.5, sign * 0.5})
		BodySetAngularVelocity(bodyIds[i], Vec3{sign * 3.0, negZero, -2.0 * sign})
	}

	hash := HashInit
	const stepCount = 120
	for step := 0; step < stepCount; step++ {
		WorldStep(worldId, 1.0/60.0, 4)

		for i := 0; i < bodyCount; i++ {
			xf := BodyGetTransform(bodyIds[i])
			hash = testHashWorldTransform(hash, xf)

			var contactData [4]ContactData
			contactCount := BodyGetContactData(bodyIds[i], contactData[:])
			for c := 0; c < contactCount; c++ {
				for m := 0; m < len(contactData[c].Manifolds); m++ {
					manifold := &contactData[c].Manifolds[m]
					hash = testHashVec3(hash, manifold.RollingImpulse)
					hash = testHashVec3(hash, manifold.FrictionImpulse)
					hash = testHashFloat32(hash, manifold.TwistImpulse)

					for p := 0; p < manifold.PointCount; p++ {
						hash = testHashFloat32(hash, manifold.Points[p].NormalImpulse)
						hash = testHashFloat32(hash, manifold.Points[p].TotalNormalImpulse)
					}
				}
			}
		}
	}

	DestroyWorld(worldId)

	ensureRepeatable(t, reference, determinismResult{sleepStep: stepCount, hash: hash})
}

func singleMeshMixTest(t *testing.T, workerCount int, reference *determinismResult) {
	t.Helper()
	worldDef := DefaultWorldDef()
	worldDef.WorkerCount = uint32(workerCount)
	worldId := CreateWorld(&worldDef)

	mesh := CreateWaveMesh(40, 40, 0.5, 0.3, 0.2, 0.3)
	{
		groundDef := DefaultBodyDef()
		groundDef.Position = Pos{-10.0, 0.0, -10.0}
		groundId := CreateBody(worldId, &groundDef)
		shapeDef := DefaultShapeDef()
		CreateMeshShape(groundId, &shapeDef, mesh, Vec3One)
	}

	const (
		rowCount    = 8
		columnCount = 8
		bodyCount   = rowCount * columnCount
	)

	var bodyIds [bodyCount]BodyId
	smallBox := MakeBoxHull(0.2, 0.2, 0.2)
	largeBox := MakeBoxHull(0.9, 0.3, 0.9)
	sphere := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 0.3}
	capsule := Capsule{Center1: Vec3{-0.5, 0.0, 0.0}, Center2: Vec3{0.5, 0.0, 0.0}, Radius: 0.2}
	negZero := math.Float32frombits(0x80000000)

	seed := uint32(314159)
	for i := 0; i < bodyCount; i++ {
		row := i / columnCount
		column := i % columnCount

		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{float32(2.2*float32(column)) - 7.7, 1.2, float32(2.2*float32(row)) - 7.7}
		bodyIds[i] = CreateBody(worldId, &bodyDef)

		seed = seed*1664525 + 1013904223
		shapeDef := DefaultShapeDef()
		shapeDef.Density = 1.0
		if (seed >> 28) < 5 {
			shapeDef.BaseMaterial.RollingResistance = 0.2
		} else {
			shapeDef.BaseMaterial.RollingResistance = 0.0
		}

		switch (seed >> 24) & 3 {
		case 0:
			CreateHullShape(bodyIds[i], &shapeDef, &largeBox.Base)
		case 1:
			CreateHullShape(bodyIds[i], &shapeDef, &smallBox.Base)
		case 2:
			CreateSphereShape(bodyIds[i], &shapeDef, &sphere)
		default:
			CreateCapsuleShape(bodyIds[i], &shapeDef, &capsule)
		}

		sign := float32(1.0)
		if (i & 1) != 0 {
			sign = -1.0
		}
		BodySetLinearVelocity(bodyIds[i], Vec3{negZero, -0.5, negZero})
		BodySetAngularVelocity(bodyIds[i], Vec3{negZero, sign * 0.5, negZero})
	}

	hash := HashInit
	const stepCount = 180
	for step := 0; step < stepCount; step++ {
		WorldStep(worldId, 1.0/60.0, 4)

		for i := 0; i < bodyCount; i++ {
			xf := BodyGetTransform(bodyIds[i])
			hash = testHashWorldTransform(hash, xf)

			v := BodyGetLinearVelocity(bodyIds[i])
			w := BodyGetAngularVelocity(bodyIds[i])
			hash = testHashVec3(hash, v)
			hash = testHashVec3(hash, w)

			var contactData [8]ContactData
			contactCount := BodyGetContactData(bodyIds[i], contactData[:])
			for c := 0; c < contactCount; c++ {
				for m := 0; m < len(contactData[c].Manifolds); m++ {
					manifold := &contactData[c].Manifolds[m]
					hash = testHashVec3(hash, manifold.RollingImpulse)
					hash = testHashVec3(hash, manifold.FrictionImpulse)
					hash = testHashFloat32(hash, manifold.TwistImpulse)

					for p := 0; p < manifold.PointCount; p++ {
						hash = testHashFloat32(hash, manifold.Points[p].NormalImpulse)
						hash = testHashFloat32(hash, manifold.Points[p].TotalNormalImpulse)
					}
				}
			}
		}
	}

	DestroyWorld(worldId)
	DestroyMesh(mesh)

	ensureRepeatable(t, reference, determinismResult{sleepStep: stepCount, hash: hash})
}

type determinismSceneFcn func(t *testing.T, workerCount int, reference *determinismResult)

func runSceneAtWidth(t *testing.T, scene determinismSceneFcn, width int, result *determinismResult) {
	t.Helper()
	b3SetSIMDWidth(width)
	scene(t, 1, result)
	b3SetSIMDWidth(0)
}

func simdWidthTest(t *testing.T) {
	b3SetSIMDWidth(0)
	nativeWidth := b3GetSIMDWidth()
	if nativeWidth == 4 {
		t.Logf("  subtest skipped: SIMDWidthTest, native SIMD width is 4")
		return
	}

	scenes := []determinismSceneFcn{
		singleMultithreadingTest,
		singleWavePileTest,
		singleQuerySpawnTest,
		singleMeshDropTest,
		singleRollingMixTest,
		singleMeshMixTest,
	}

	for _, scene := range scenes {
		var narrow, wide determinismResult
		runSceneAtWidth(t, scene, 4, &narrow)
		runSceneAtWidth(t, scene, nativeWidth, &wide)

		testEnsure(t, narrow.seeded && wide.seeded, "narrow and wide seeded")
		testEnsure(t, narrow.sleepStep == wide.sleepStep, "narrow.sleepStep == wide.sleepStep")
		testEnsure(t, narrow.hash == wide.hash, "narrow.hash == wide.hash")
		testEnsure(t, narrow.queryHitCount == wide.queryHitCount, "narrow.queryHitCount == wide.queryHitCount")
		testEnsure(t, narrow.queryHash == wide.queryHash, "narrow.queryHash == wide.queryHash")
	}
}

func TestDeterminism(t *testing.T) {
	t.Run("MultithreadingTest", multithreadingTest)
	t.Run("CrossPlatformTest", crossPlatformTest)
	t.Run("WavePileTest", wavePileTest)
	t.Run("QuerySpawnTest", querySpawnTest)
	t.Run("MeshDropTest", meshDropTest)
	t.Run("SIMDWidthTest", simdWidthTest)
}
