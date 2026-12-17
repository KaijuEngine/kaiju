package stage_workspace

import (
	"kaijuengine.com/engine/encoding/pod"
	physics "kaijuengine.com/engine_entity_data/engine_entity_data_physics"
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

var jointFieldHelp = map[string]string{
	"ConnectedEntityId":      "Choose another rigid body as endpoint B. Leave empty to attach the joint to the fixed world.",
	"LocalAnchorA":           "Set the attachment point in this entity's local coordinates. The entity transform moves and scales this point.",
	"TargetAnchorB":          "Set the attachment point in the connected entity's local coordinates, or in world coordinates if no entity is connected.",
	"FrameRotationA":         "Orient the joint axes relative to this entity using X, Y and Z angles in degrees.",
	"FrameRotationB":         "Orient the second joint frame in degrees relative to the connected entity, or to the world when unconnected.",
	"ConstraintHertz":        "Set the frequency in Hz for correcting joint constraint errors. Higher values tighten the constraint.",
	"ConstraintDampingRatio": "Control how quickly oscillations from joint error correction die out. A ratio of 1 is critical damping.",
	"ForceThreshold":         "Report a joint event when the reaction force reaches this threshold. Zero reports every awake joint of this configuration.",
	"TorqueThreshold":        "Report a joint event when the reaction torque reaches this threshold.",
	"CollideConnected":       "Allow the two bodies joined here to collide with each other, subject to their collision filters.",

	"Length":           "Set the desired distance between the two anchors, or the spring rest length when spring mode is on.",
	"EnableSpring":     "Use a spring to pull the joint toward its target. Hertz sets its response and Damping Ratio controls oscillation.",
	"LowerSpringForce": "Set the most negative force the distance spring can exert along the line between anchors.",
	"UpperSpringForce": "Set the largest positive force the distance spring can exert along the line between anchors.",
	"Hertz":            "Set the spring response frequency in cycles per second. Higher values return to the target faster.",
	"DampingRatio":     "Set how strongly the spring resists oscillation. Zero allows free oscillation and 1 gives critical damping.",
	"EnableLimit":      "Restrict travel to the lower and upper bounds configured on this joint.",
	"MinLength":        "Set the shortest allowed distance between anchors when limits are enabled.",
	"MaxLength":        "Set the longest allowed distance between anchors when limits are enabled.",
	"EnableMotor":      "Drive relative motion at the target velocity, up to the configured force or torque limit.",
	"MaxMotorForce":    "Cap the force the motor can apply to reach its target speed.",
	"MotorSpeed":       "Set the motor's target linear speed in units per second. Change the sign to reverse direction.",

	"LockLinearX":            "Prevent relative translation along the X axis of the joint frame.",
	"LockLinearY":            "Prevent relative translation along the Y axis of the joint frame.",
	"LockLinearZ":            "Prevent relative translation along the Z axis of the joint frame.",
	"LockAngularXY":          "Prevent relative tilt around the joint's X and Y axes while allowing rotation about Z.",
	"LinearVelocity":         "Set the relative velocity the joint tries to maintain along X, Y and Z in units per second.",
	"MaxVelocityForce":       "Limit the force available to match the requested linear velocity.",
	"AngularVelocityDegrees": "Set the target relative angular velocity about each axis in degrees per second.",
	"MaxVelocityTorque":      "Limit the torque available to match the requested angular velocity.",
	"LinearHertz":            "Set the spring frequency in Hz for correcting displacement between anchors.",
	"LinearDampingRatio":     "Damp the spring that corrects displacement. Higher ratios reduce translational oscillation.",
	"MaxSpringForce":         "Limit the force available to the spring that brings the anchors together.",
	"AngularHertz":           "Set the spring frequency in Hz for correcting rotation between the joint frames.",
	"AngularDampingRatio":    "Damp the spring that aligns the frames. Higher ratios reduce rotational oscillation.",
	"MaxSpringTorque":        "Limit the torque the spring can use to align the joint frames.",
	"MaxForce":               "Limit the force used by the mover to reach its target velocity.",
	"MaxTorque":              "Cap the torque used to keep the two joint axes parallel.",

	"Normal":                 "Set the initial world-space surface normal used to calculate suspension contact. Use a nonzero vector.",
	"RestLength":             "Set the suspension length at which the spring exerts no restoring force.",
	"MaxTensionForce":        "Cap how hard the spring can pull when stretched past its rest length.",
	"MaxCompressionForce":    "Cap how hard the spring can push when compressed below its rest length.",
	"TargetTranslation":      "Set the slider spring's target displacement along frame A's X axis.",
	"LowerTranslation":       "Set the lower travel limit along the slider axis relative to the anchor.",
	"UpperTranslation":       "Set the upper travel limit along the slider axis relative to the anchor.",
	"TargetAngleDegrees":     "Set the angle in degrees that the hinge spring tries to reach about the joint Z axis.",
	"LowerAngleDegrees":      "Set the minimum hinge angle in degrees when limits are enabled.",
	"UpperAngleDegrees":      "Set the maximum hinge angle in degrees when limits are enabled.",
	"MaxMotorTorque":         "Limit the torque the motor can apply to reach its angular speed.",
	"MotorSpeedDegrees":      "Set the hinge motor speed in degrees per second. Negative values reverse rotation.",
	"TargetRotationDegrees":  "Set the desired relative orientation of the two joint frames in degrees for the spring.",
	"EnableConeLimit":        "Restrict how far the joint can swing away from its reference axis.",
	"ConeAngleDegrees":       "Set the maximum swing angle in degrees from the reference axis.",
	"EnableTwistLimit":       "Restrict the rotation around the joint's twist axis to the specified angle range.",
	"LowerTwistAngleDegrees": "Set the minimum permitted twist angle in degrees.",
	"UpperTwistAngleDegrees": "Set the maximum permitted twist angle in degrees.",
	"MotorVelocityDegrees":   "Set the motor's target angular velocity on each axis in degrees per second.",

	"Radius":                 "Set the tire radius used to calculate contact with the ground.",
	"HalfWidth":              "Set half the tire width used to calculate the contact radius as the wheel tilts.",
	"MaxSuspensionLength":    "Set how far the suspension can extend before the tire loses contact.",
	"SuspensionHertz":        "Set suspension spring frequency in Hz. Higher values make the suspension stiffer.",
	"SuspensionDampingRatio": "Control how quickly vertical suspension oscillations settle after movement.",
	"BumpDampingRatio":       "Set the damping ratio used while the suspension is compressing.",
	"MaxSuspensionForce":     "Cap the supporting force the suspension can exert along the contact normal.",
	"BumpStopHertz":          "Set the spring frequency in Hz of the stop that resists bottoming out.",
	"BumpStopDampingRatio":   "Damp the suspension stop to reduce rebound at full compression.",
	"LateralFriction":        "Set grip across the tire. Higher values resist sideways sliding.",
	"RollingFriction":        "Set grip along the rolling direction, limiting the available traction.",
	"RollingResistance":      "Set resistance to free rolling. Higher values slow the tire more quickly.",
	"BrakeForce":             "Set the braking force that opposes rolling motion.",
	"TireForceHeight":        "Offset the friction force application point from the tire contact along the surface normal.",

	"EnableSuspensionSpring":     "Enable spring and damping forces along the wheel's suspension axis.",
	"EnableSuspensionLimit":      "Restrict suspension travel to the lower and upper displacements below.",
	"LowerSuspensionLimit":       "Set the minimum allowed displacement along the suspension axis.",
	"UpperSuspensionLimit":       "Set the maximum allowed displacement along the suspension axis.",
	"EnableSpinMotor":            "Drive the wheel around its axle at the requested spin speed.",
	"MaxSpinTorque":              "Limit the torque available to turn the wheel around its axle.",
	"SpinSpeedDegrees":           "Set the target wheel spin rate in degrees per second. Change the sign to reverse direction.",
	"EnableSteering":             "Enable the steering spring that turns the wheel toward its target steering angle.",
	"SteeringHertz":              "Set the steering response frequency in Hz. Higher values turn toward the target faster.",
	"SteeringDampingRatio":       "Damp oscillations around the target steering angle.",
	"TargetSteeringAngleDegrees": "Set the steering angle the wheel tries to reach, in degrees from its reference direction.",
	"MaxSteeringTorque":          "Limit the torque available to turn the wheel toward the target steering angle.",
	"EnableSteeringLimit":        "Restrict steering to the configured range of angles.",
	"LowerSteeringLimitDegrees":  "Set the minimum steering angle in degrees.",
	"UpperSteeringLimitDegrees":  "Set the maximum steering angle in degrees.",
}
