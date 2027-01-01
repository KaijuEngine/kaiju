package stage_workspace

import (
	"kaijuengine.com/engine/encoding/pod"
	physics "kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	"kaijuengine.com/localization"
)

// Joint types share the same frame, solver and motor fields. Scope this
// vocabulary to registered Box3D joints so it never leaks into game scripts.
var jointComponents = func() map[string]bool {
	keys := make(map[string]bool)
	for _, binding := range physics.JointBindings() {
		keys[pod.QualifiedNameForLayout(binding)] = true
	}
	return keys
}()

func jointFieldHelp(m *localization.Messages, field string) string {
	switch field {
	case "ConnectedEntityId":
		return m.Label("editor.stage.help.joint.ConnectedEntityId", "Choose another rigid body as endpoint B. Leave empty to attach the joint to the fixed world.")
	case "LocalAnchorA":
		return m.Label("editor.stage.help.joint.LocalAnchorA", "Set the attachment point in this entity's local coordinates. The entity transform moves and scales this point.")
	case "TargetAnchorB":
		return m.Label("editor.stage.help.joint.TargetAnchorB", "Set the attachment point in the connected entity's local coordinates, or in world coordinates if no entity is connected.")
	case "FrameRotationA":
		return m.Label("editor.stage.help.joint.FrameRotationA", "Orient the joint axes relative to this entity using X, Y and Z angles in degrees.")
	case "FrameRotationB":
		return m.Label("editor.stage.help.joint.FrameRotationB", "Orient the second joint frame in degrees relative to the connected entity, or to the world when unconnected.")
	case "ConstraintHertz":
		return m.Label("editor.stage.help.joint.ConstraintHertz", "Set the frequency in Hz for correcting joint constraint errors. Higher values tighten the constraint.")
	case "ConstraintDampingRatio":
		return m.Label("editor.stage.help.joint.ConstraintDampingRatio", "Control how quickly oscillations from joint error correction die out. A ratio of 1 is critical damping.")
	case "ForceThreshold":
		return m.Label("editor.stage.help.joint.ForceThreshold", "Report a joint event when the reaction force reaches this threshold. Zero reports every awake joint of this configuration.")
	case "TorqueThreshold":
		return m.Label("editor.stage.help.joint.TorqueThreshold", "Report a joint event when the reaction torque reaches this threshold.")
	case "CollideConnected":
		return m.Label("editor.stage.help.joint.CollideConnected", "Allow the two bodies joined here to collide with each other, subject to their collision filters.")
	case "Length":
		return m.Label("editor.stage.help.joint.Length", "Set the desired distance between the two anchors, or the spring rest length when spring mode is on.")
	case "EnableSpring":
		return m.Label("editor.stage.help.joint.EnableSpring", "Use a spring to pull the joint toward its target. Hertz sets its response and Damping Ratio controls oscillation.")
	case "LowerSpringForce":
		return m.Label("editor.stage.help.joint.LowerSpringForce", "Set the most negative force the distance spring can exert along the line between anchors.")
	case "UpperSpringForce":
		return m.Label("editor.stage.help.joint.UpperSpringForce", "Set the largest positive force the distance spring can exert along the line between anchors.")
	case "Hertz":
		return m.Label("editor.stage.help.joint.Hertz", "Set the spring response frequency in cycles per second. Higher values return to the target faster.")
	case "DampingRatio":
		return m.Label("editor.stage.help.joint.DampingRatio", "Set how strongly the spring resists oscillation. Zero allows free oscillation and 1 gives critical damping.")
	case "EnableLimit":
		return m.Label("editor.stage.help.joint.EnableLimit", "Restrict travel to the lower and upper bounds configured on this joint.")
	case "MinLength":
		return m.Label("editor.stage.help.joint.MinLength", "Set the shortest allowed distance between anchors when limits are enabled.")
	case "MaxLength":
		return m.Label("editor.stage.help.joint.MaxLength", "Set the longest allowed distance between anchors when limits are enabled.")
	case "EnableMotor":
		return m.Label("editor.stage.help.joint.EnableMotor", "Drive relative motion at the target velocity, up to the configured force or torque limit.")
	case "MaxMotorForce":
		return m.Label("editor.stage.help.joint.MaxMotorForce", "Cap the force the motor can apply to reach its target speed.")
	case "MotorSpeed":
		return m.Label("editor.stage.help.joint.MotorSpeed", "Set the motor's target linear speed in units per second. Change the sign to reverse direction.")
	case "LockLinearX":
		return m.Label("editor.stage.help.joint.LockLinearX", "Prevent relative translation along the X axis of the joint frame.")
	case "LockLinearY":
		return m.Label("editor.stage.help.joint.LockLinearY", "Prevent relative translation along the Y axis of the joint frame.")
	case "LockLinearZ":
		return m.Label("editor.stage.help.joint.LockLinearZ", "Prevent relative translation along the Z axis of the joint frame.")
	case "LockAngularXY":
		return m.Label("editor.stage.help.joint.LockAngularXY", "Prevent relative tilt around the joint's X and Y axes while allowing rotation about Z.")
	case "LinearVelocity":
		return m.Label("editor.stage.help.joint.LinearVelocity", "Set the relative velocity the joint tries to maintain along X, Y and Z in units per second.")
	case "MaxVelocityForce":
		return m.Label("editor.stage.help.joint.MaxVelocityForce", "Limit the force available to match the requested linear velocity.")
	case "AngularVelocityDegrees":
		return m.Label("editor.stage.help.joint.AngularVelocityDegrees", "Set the target relative angular velocity about each axis in degrees per second.")
	case "MaxVelocityTorque":
		return m.Label("editor.stage.help.joint.MaxVelocityTorque", "Limit the torque available to match the requested angular velocity.")
	case "LinearHertz":
		return m.Label("editor.stage.help.joint.LinearHertz", "Set the spring frequency in Hz for correcting displacement between anchors.")
	case "LinearDampingRatio":
		return m.Label("editor.stage.help.joint.LinearDampingRatio", "Damp the spring that corrects displacement. Higher ratios reduce translational oscillation.")
	case "MaxSpringForce":
		return m.Label("editor.stage.help.joint.MaxSpringForce", "Limit the force available to the spring that brings the anchors together.")
	case "AngularHertz":
		return m.Label("editor.stage.help.joint.AngularHertz", "Set the spring frequency in Hz for correcting rotation between the joint frames.")
	case "AngularDampingRatio":
		return m.Label("editor.stage.help.joint.AngularDampingRatio", "Damp the spring that aligns the frames. Higher ratios reduce rotational oscillation.")
	case "MaxSpringTorque":
		return m.Label("editor.stage.help.joint.MaxSpringTorque", "Limit the torque the spring can use to align the joint frames.")
	case "MaxForce":
		return m.Label("editor.stage.help.joint.MaxForce", "Limit the force used by the mover to reach its target velocity.")
	case "MaxTorque":
		return m.Label("editor.stage.help.joint.MaxTorque", "Cap the torque used to keep the two joint axes parallel.")
	case "Normal":
		return m.Label("editor.stage.help.joint.Normal", "Set the initial world-space surface normal used to calculate suspension contact. Use a nonzero vector.")
	case "RestLength":
		return m.Label("editor.stage.help.joint.RestLength", "Set the suspension length at which the spring exerts no restoring force.")
	case "MaxTensionForce":
		return m.Label("editor.stage.help.joint.MaxTensionForce", "Cap how hard the spring can pull when stretched past its rest length.")
	case "MaxCompressionForce":
		return m.Label("editor.stage.help.joint.MaxCompressionForce", "Cap how hard the spring can push when compressed below its rest length.")
	case "TargetTranslation":
		return m.Label("editor.stage.help.joint.TargetTranslation", "Set the slider spring's target displacement along frame A's X axis.")
	case "LowerTranslation":
		return m.Label("editor.stage.help.joint.LowerTranslation", "Set the lower travel limit along the slider axis relative to the anchor.")
	case "UpperTranslation":
		return m.Label("editor.stage.help.joint.UpperTranslation", "Set the upper travel limit along the slider axis relative to the anchor.")
	case "TargetAngleDegrees":
		return m.Label("editor.stage.help.joint.TargetAngleDegrees", "Set the angle in degrees that the hinge spring tries to reach about the joint Z axis.")
	case "LowerAngleDegrees":
		return m.Label("editor.stage.help.joint.LowerAngleDegrees", "Set the minimum hinge angle in degrees when limits are enabled.")
	case "UpperAngleDegrees":
		return m.Label("editor.stage.help.joint.UpperAngleDegrees", "Set the maximum hinge angle in degrees when limits are enabled.")
	case "MaxMotorTorque":
		return m.Label("editor.stage.help.joint.MaxMotorTorque", "Limit the torque the motor can apply to reach its angular speed.")
	case "MotorSpeedDegrees":
		return m.Label("editor.stage.help.joint.MotorSpeedDegrees", "Set the hinge motor speed in degrees per second. Negative values reverse rotation.")
	case "TargetRotationDegrees":
		return m.Label("editor.stage.help.joint.TargetRotationDegrees", "Set the desired relative orientation of the two joint frames in degrees for the spring.")
	case "EnableConeLimit":
		return m.Label("editor.stage.help.joint.EnableConeLimit", "Restrict how far the joint can swing away from its reference axis.")
	case "ConeAngleDegrees":
		return m.Label("editor.stage.help.joint.ConeAngleDegrees", "Set the maximum swing angle in degrees from the reference axis.")
	case "EnableTwistLimit":
		return m.Label("editor.stage.help.joint.EnableTwistLimit", "Restrict the rotation around the joint's twist axis to the specified angle range.")
	case "LowerTwistAngleDegrees":
		return m.Label("editor.stage.help.joint.LowerTwistAngleDegrees", "Set the minimum permitted twist angle in degrees.")
	case "UpperTwistAngleDegrees":
		return m.Label("editor.stage.help.joint.UpperTwistAngleDegrees", "Set the maximum permitted twist angle in degrees.")
	case "MotorVelocityDegrees":
		return m.Label("editor.stage.help.joint.MotorVelocityDegrees", "Set the motor's target angular velocity on each axis in degrees per second.")
	case "Radius":
		return m.Label("editor.stage.help.joint.Radius", "Set the tire radius used to calculate contact with the ground.")
	case "HalfWidth":
		return m.Label("editor.stage.help.joint.HalfWidth", "Set half the tire width used to calculate the contact radius as the wheel tilts.")
	case "MaxSuspensionLength":
		return m.Label("editor.stage.help.joint.MaxSuspensionLength", "Set how far the suspension can extend before the tire loses contact.")
	case "SuspensionHertz":
		return m.Label("editor.stage.help.joint.SuspensionHertz", "Set suspension spring frequency in Hz. Higher values make the suspension stiffer.")
	case "SuspensionDampingRatio":
		return m.Label("editor.stage.help.joint.SuspensionDampingRatio", "Control how quickly vertical suspension oscillations settle after movement.")
	case "BumpDampingRatio":
		return m.Label("editor.stage.help.joint.BumpDampingRatio", "Set the damping ratio used while the suspension is compressing.")
	case "MaxSuspensionForce":
		return m.Label("editor.stage.help.joint.MaxSuspensionForce", "Cap the supporting force the suspension can exert along the contact normal.")
	case "BumpStopHertz":
		return m.Label("editor.stage.help.joint.BumpStopHertz", "Set the spring frequency in Hz of the stop that resists bottoming out.")
	case "BumpStopDampingRatio":
		return m.Label("editor.stage.help.joint.BumpStopDampingRatio", "Damp the suspension stop to reduce rebound at full compression.")
	case "LateralFriction":
		return m.Label("editor.stage.help.joint.LateralFriction", "Set grip across the tire. Higher values resist sideways sliding.")
	case "RollingFriction":
		return m.Label("editor.stage.help.joint.RollingFriction", "Set grip along the rolling direction, limiting the available traction.")
	case "RollingResistance":
		return m.Label("editor.stage.help.joint.RollingResistance", "Set resistance to free rolling. Higher values slow the tire more quickly.")
	case "BrakeForce":
		return m.Label("editor.stage.help.joint.BrakeForce", "Set the braking force that opposes rolling motion.")
	case "TireForceHeight":
		return m.Label("editor.stage.help.joint.TireForceHeight", "Offset the friction force application point from the tire contact along the surface normal.")
	case "EnableSuspensionSpring":
		return m.Label("editor.stage.help.joint.EnableSuspensionSpring", "Enable spring and damping forces along the wheel's suspension axis.")
	case "EnableSuspensionLimit":
		return m.Label("editor.stage.help.joint.EnableSuspensionLimit", "Restrict suspension travel to the lower and upper displacements below.")
	case "LowerSuspensionLimit":
		return m.Label("editor.stage.help.joint.LowerSuspensionLimit", "Set the minimum allowed displacement along the suspension axis.")
	case "UpperSuspensionLimit":
		return m.Label("editor.stage.help.joint.UpperSuspensionLimit", "Set the maximum allowed displacement along the suspension axis.")
	case "EnableSpinMotor":
		return m.Label("editor.stage.help.joint.EnableSpinMotor", "Drive the wheel around its axle at the requested spin speed.")
	case "MaxSpinTorque":
		return m.Label("editor.stage.help.joint.MaxSpinTorque", "Limit the torque available to turn the wheel around its axle.")
	case "SpinSpeedDegrees":
		return m.Label("editor.stage.help.joint.SpinSpeedDegrees", "Set the target wheel spin rate in degrees per second. Change the sign to reverse direction.")
	case "EnableSteering":
		return m.Label("editor.stage.help.joint.EnableSteering", "Enable the steering spring that turns the wheel toward its target steering angle.")
	case "SteeringHertz":
		return m.Label("editor.stage.help.joint.SteeringHertz", "Set the steering response frequency in Hz. Higher values turn toward the target faster.")
	case "SteeringDampingRatio":
		return m.Label("editor.stage.help.joint.SteeringDampingRatio", "Damp oscillations around the target steering angle.")
	case "TargetSteeringAngleDegrees":
		return m.Label("editor.stage.help.joint.TargetSteeringAngleDegrees", "Set the steering angle the wheel tries to reach, in degrees from its reference direction.")
	case "MaxSteeringTorque":
		return m.Label("editor.stage.help.joint.MaxSteeringTorque", "Limit the torque available to turn the wheel toward the target steering angle.")
	case "EnableSteeringLimit":
		return m.Label("editor.stage.help.joint.EnableSteeringLimit", "Restrict steering to the configured range of angles.")
	case "LowerSteeringLimitDegrees":
		return m.Label("editor.stage.help.joint.LowerSteeringLimitDegrees", "Set the minimum steering angle in degrees.")
	case "UpperSteeringLimitDegrees":
		return m.Label("editor.stage.help.joint.UpperSteeringLimitDegrees", "Set the maximum steering angle in degrees.")
	}
	return ""
}
