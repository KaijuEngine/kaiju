# Box3D physics

Kaiju embeds Adventure's cgo-free Go port of Box3D. Game code imports `kaijuengine.com/box3d`. Existing Graviton projects need to replace their physics bindings in the editor and rebuild their stage archives. Mesh assets and their saved bounding volumes retain their existing formats.

## Runtime

Call `host.StartPhysics()` in a game. The host advances its world at 60 Hz, with up to five fixed ticks per update and four Box3D solver substeps per tick. Gravity defaults to 9.81 units per second squared along negative Y. The stage's fixed-step and catch-up settings control elapsed game time. Native Box3D calls accept radians.

For an entity-owned body, pass a native definition to `AddEntity` and attach shapes to the returned body ID. The entity supplies the initial world pose. Kaiju writes dynamic poses back to the entity and syncs static and kinematic bodies from their entities. Entity teardown removes its body and attached joints. Host teardown releases the world.

```go
host.StartPhysics()
physics := host.Physics()
def := box3d.DefaultBodyDef()
def.Type = box3d.DynamicBody
entry := physics.AddEntity(entity, def)
if entry != nil {
    shape := box3d.DefaultShapeDef()
    box3d.CreateSphereShape(entry.Body, &shape, &box3d.Sphere{Radius: 0.5})
}
```

Pass `physics.World()` to native queries such as `WorldCastRayClosest` or `WorldCastShape`. `physics.FindHit(result)` resolves a ray hit to its owning entity. For shape callbacks, use `physics.FindBody(box3d.ShapeGetBody(shapeID))`. Authored native joint IDs are available through `entity.NamedData(engine.PhysicsJointNamedData)`. Check native IDs for validity if retaining them across removal. A physics world belongs to its stage. Use `physics.Destroy()` to stop it.

## Bodies and terrain in the editor

Add `Box3DBodyEntityData` to the entity and choose static, kinematic, or dynamic. Density and collider geometry determine mass. Friction, restitution, and the sensor flag apply to the shape. Box extents are half sizes. Capsule height measures the distance between its hemisphere centers. Cylinder and cone colliders use 16-sided hulls. Mesh colliders read the indexed geometry from the selected mesh asset.

Terrain requires terrain data on the same entity and creates a static body. Physics uses the rendered grid's origin, spacing, and triangle diagonal. Sculpting and height undo rebuild the compressed collider before the next physics update. Texture painting affects the weight map independently.

## Joints in the editor

Add a joint binding on the source body's entity. Set `ConnectedEntityId` to another body, or leave it empty to connect to the world's fixed body. `LocalAnchorA` and `FrameRotationA` are relative to the source entity. `TargetAnchorB` and `FrameRotationB` are relative to the target entity, or in world space for a world anchor. Editor rotations, angles, and angular speeds use degrees.

| Binding | Use |
| --- | --- |
| `Box3DDistanceJoint` | Hold a distance or configure a spring, length range, or linear motor. |
| `Box3DSphericalJoint` | Keep two points together, with optional swing and twist limits. |
| `Box3DRevoluteJoint` | Hinge around the frames' local Z axes, with angular limits and a motor. |
| `Box3DPrismaticJoint` | Slide along an axis with translation limits and a motor. |
| `Box3DWeldJoint` | Hold the relative position and orientation. |
| `Box3DParallelJoint` | Align the joint axes. |
| `Box3DMotionLockJoint` | Lock selected degrees of freedom. |
| `Box3DFilterJoint` | Control collision between the endpoints. |
| `Box3DMotorJoint` | Drive relative linear and angular motion. |
| `Box3DMoverJoint` | Drive a target linear velocity with a force limit. |
| `Box3DPogoJoint` | Apply suspension along a contact normal. |
| `Box3DTireJoint` | Configure tire contact, suspension, friction, and braking. |
| `Box3DWheelJoint` | Configure wheel suspension, spin, and steering. |

The inspector exposes each native joint's tuning fields. Force and torque thresholds produce native joint events. Game code can consume those events and destroy a joint when it should break.

The Create menu can connect a selection as a distance chain, rope, or hinge chain. A rope uses a distance joint with a maximum length, spring and limits enabled, and zero spring hertz so it can go slack. A spherical joint provides the former point connection. Runnable examples for the chain, rope, bridge, hinge pendulum, and world anchor are available from `samples.ConstraintSampleStages()`.
