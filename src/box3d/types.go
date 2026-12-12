// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import "math"

// Default category and mask bits.
const (
	DefaultCategoryBits uint64 = math.MaxUint64
	DefaultMaskBits     uint64 = math.MaxUint64
)

// TaskType identifies the stage of a simulation step in the pull task model.
type TaskType int

const (
	TaskPairs TaskType = iota
	TaskCollide
	TaskTreeRebuild
	TaskIslandSplit
	TaskSolver
	TaskFinalize
	TaskContinuous
	TaskSensors
	TaskTypeCount
)

// GetTaskTypeName returns the diagnostic name for a TaskType.
func GetTaskTypeName(t TaskType) string {
	switch t {
	case TaskPairs:
		return "pairs"
	case TaskCollide:
		return "collide"
	case TaskTreeRebuild:
		return "tree"
	case TaskIslandSplit:
		return "split"
	case TaskSolver:
		return "solve"
	case TaskFinalize:
		return "finalize"
	case TaskContinuous:
		return "continuous"
	case TaskSensors:
		return "sensors"
	default:
		return ""
	}
}

// Task callbacks.
type TaskCallback func(taskContext any)
type EnqueueTaskCallback func(task TaskCallback, taskContext any, userContext any, taskType TaskType) any
type FinishTaskCallback func(userTask any, userContext any)

// Task is a single unit of work in the pull model.
type Task struct {
	Fcn      TaskCallback
	Context  any
	Type     TaskType
	Deferred bool
}

// TaskBatch is a batch of tasks returned by WorldBeginStep / WorldContinueStep.
type TaskBatch struct {
	Tasks     []Task
	JoinTasks []Task
}

// Debug shape callbacks.
type CreateDebugShapeCallback func(debugShape *DebugShape, userContext any) any
type DestroyDebugShapeCallback func(userShape any, userContext any)

// Material mixing callbacks.
type FrictionCallback func(frictionA float32, userMaterialIdA uint64, frictionB float32, userMaterialIdB uint64) float32
type RestitutionCallback func(restitutionA float32, userMaterialIdA uint64, restitutionB float32, userMaterialIdB uint64) float32

// Contact filtering and pre-solve callbacks.
type CustomFilterFcn func(shapeIdA ShapeId, shapeIdB ShapeId, context any) bool
type PreSolveFcn func(shapeIdA ShapeId, shapeIdB ShapeId, point Pos, normal Vec3, context any) bool

// Spatial query callbacks.
type OverlapResultFcn func(shapeId ShapeId, context any) bool
type CastResultFcn func(shapeId ShapeId, point Pos, normal Vec3, fraction float32, userMaterialId uint64, triangleIndex int, childIndex int, context any) float32

// Capacity provides optional initial world capacities.
type Capacity struct {
	StaticShapeCount  int
	DynamicShapeCount int
	StaticBodyCount   int
	DynamicBodyCount  int
	ContactCount      int
}

// WorldDef defines parameters for creating a simulation world.
type WorldDef struct {
	Gravity                      Vec3
	RestitutionThreshold         float32
	RestitutionIterations        int
	EnableRestitutionPropagation bool
	HitEventThreshold            float32
	ContactHertz                 float32
	ContactDampingRatio          float32
	ContactSpeed                 float32
	MaximumLinearSpeed           float32
	IsotropicInertiaTolerance    float32
	FrictionCallback             FrictionCallback
	RestitutionCallback          RestitutionCallback
	EnableSleep                  bool
	EnableContinuous             bool
	WorkerCount                  uint32
	EnqueueTask                  EnqueueTaskCallback
	FinishTask                   FinishTaskCallback
	UserTaskContext              any
	UserData                     any
	CreateDebugShape             CreateDebugShapeCallback
	DestroyDebugShape            DestroyDebugShapeCallback
	UserDebugShapeContext        any
	Capacity                     Capacity
	internalValue                int
}

// DefaultWorldDef returns the default WorldDef.
func DefaultWorldDef() WorldDef {
	lengthUnits := GetLengthUnitsPerMeter()
	return WorldDef{
		Gravity:                      Vec3{X: 0.0, Y: -10.0, Z: 0.0},
		HitEventThreshold:            1.0 * lengthUnits,
		RestitutionThreshold:         1.0 * lengthUnits,
		RestitutionIterations:        2,
		EnableRestitutionPropagation: false,
		ContactSpeed:                 3.0 * lengthUnits,
		ContactHertz:                 30.0,
		ContactDampingRatio:          10.0,
		MaximumLinearSpeed:           400.0 * lengthUnits,
		IsotropicInertiaTolerance:    0.2,
		EnableSleep:                  true,
		EnableContinuous:             true,
		internalValue:                b3SecretCookie,
	}
}

// BodyType enumerates body simulation modes.
type BodyType int

const (
	StaticBody    BodyType = 0
	KinematicBody BodyType = 1
	DynamicBody   BodyType = 2
	BodyTypeCount BodyType = 3
)

// BodyDef defines parameters for creating a rigid body.
type BodyDef struct {
	Type                   BodyType
	Position               Pos
	Rotation               Quat
	LinearVelocity         Vec3
	AngularVelocity        Vec3
	LinearDamping          float32
	AngularDamping         float32
	GravityScale           float32
	SleepThreshold         float32
	SafetyFactor           float32
	Name                   string
	UserData               any
	FixedRotation          bool
	EnableSleep            bool
	IsAwake                bool
	IsBullet               bool
	IsEnabled              bool
	AllowFastRotation      bool
	EnableContactRecycling bool
	internalValue          int
}

// DefaultBodyDef returns the default BodyDef.
func DefaultBodyDef() BodyDef {
	return BodyDef{
		Type:                   StaticBody,
		Rotation:               QuatIdentity,
		SleepThreshold:         0.05 * GetLengthUnitsPerMeter(),
		SafetyFactor:           0.5,
		GravityScale:           1.0,
		EnableSleep:            true,
		IsAwake:                true,
		IsEnabled:              true,
		EnableContactRecycling: true,
		internalValue:          b3SecretCookie,
	}
}

// Filter controls collision filtering between shapes.
type Filter struct {
	CategoryBits uint64
	MaskBits     uint64
	GroupIndex   int
}

// DefaultFilter returns the default Filter.
func DefaultFilter() Filter {
	return Filter{
		CategoryBits: DefaultCategoryBits,
		MaskBits:     DefaultMaskBits,
		GroupIndex:   0,
	}
}

// SurfaceMaterial defines surface properties for shapes or mesh triangles.
type SurfaceMaterial struct {
	Friction          float32
	Restitution       float32
	RollingResistance float32
	TangentVelocity   Vec3
	UserMaterialId    uint64
	CustomColor       uint32
	Padding           uint32
}

// DefaultSurfaceMaterial returns the default SurfaceMaterial.
func DefaultSurfaceMaterial() SurfaceMaterial {
	return SurfaceMaterial{
		Friction: 0.6,
	}
}

// ShapeType enumerates shape primitive types.
type ShapeType int

const (
	CapsuleShape ShapeType = iota
	CompoundShape
	HeightShape
	HullShape
	MeshShape
	SphereShape
	ShapeTypeCount
)

// ShapeDef defines parameters for creating a shape.
type ShapeDef struct {
	Name                     string
	UserData                 any
	Materials                []SurfaceMaterial
	BaseMaterial             SurfaceMaterial
	Density                  float32
	ExplosionScale           float32
	Filter                   Filter
	EnableCustomFiltering    bool
	IsSensor                 bool
	EnableSensorEvents       bool
	EnableContactEvents      bool
	EnableHitEvents          bool
	EnablePreSolveEvents     bool
	InvokeContactCreation    bool
	UpdateBodyMass           bool
	EnableSpeculativeContact bool
	internalValue            int
}

// DefaultShapeDef returns the default ShapeDef.
func DefaultShapeDef() ShapeDef {
	lengthUnits := GetLengthUnitsPerMeter()
	return ShapeDef{
		BaseMaterial:             DefaultSurfaceMaterial(),
		Density:                  1000.0 / (lengthUnits * lengthUnits * lengthUnits),
		ExplosionScale:           1.0,
		Filter:                   DefaultFilter(),
		UpdateBodyMass:           true,
		InvokeContactCreation:    true,
		EnableSpeculativeContact: true,
		internalValue:            b3SecretCookie,
	}
}

// Profile holds per-stage timing in milliseconds.
type Profile struct {
	Step                float32
	Pairs               float32
	Collide             float32
	Solve               float32
	SolverSetup         float32
	Constraints         float32
	PrepareConstraints  float32
	IntegrateVelocities float32
	WarmStart           float32
	SolveImpulses       float32
	IntegratePositions  float32
	RelaxImpulses       float32
	Restitution         float32
	StoreImpulses       float32
	SplitIslands        float32
	Transforms          float32
	SensorHits          float32
	JointEvents         float32
	HitEvents           float32
	Refit               float32
	Bullets             float32
	SleepIslands        float32
	Sensors             float32
}

// Counters holds simulation diagnostic counts.
type Counters struct {
	ByteCount            int64
	BodyCount            int
	ShapeCount           int
	ContactCount         int
	JointCount           int
	IslandCount          int
	StackUsed            int
	ArenaCapacity        int
	StaticTreeHeight     int
	TreeHeight           int
	SATCallCount         int
	SATCacheHitCount     int
	TaskCount            int
	EnqueueCount         int
	ColorCounts          [GraphColorCount]int
	ManifoldCounts       [MaxManifolds]int
	AwakeContactCount    int
	RecycledContactCount int
	DistanceIterations   int
	PushBackIterations   int
	RootIterations       int
}

// JointType enumerates all Box3D joint types.
type JointType int

const (
	ParallelJoint JointType = iota
	DistanceJoint
	FilterJoint
	MotorJoint
	PrismaticJoint
	RevoluteJoint
	SphericalJoint
	WeldJoint
	WheelJoint
	MoverJoint
	PogoJoint
	MotionLockJoint
	TireJoint
)

// JointDef is the base joint definition shared by all joint types.
type JointDef struct {
	UserData               any
	BodyIdA                BodyId
	BodyIdB                BodyId
	LocalFrameA            Transform
	LocalFrameB            Transform
	ForceThreshold         float32
	TorqueThreshold        float32
	ConstraintHertz        float32
	ConstraintDampingRatio float32
	DrawScale              float32
	CollideConnected       bool
	internalValue          int
}

// DistanceJointDef defines a distance joint.
type DistanceJointDef struct {
	Base             JointDef
	Length           float32
	EnableSpring     bool
	LowerSpringForce float32
	UpperSpringForce float32
	Hertz            float32
	DampingRatio     float32
	EnableLimit      bool
	MinLength        float32
	MaxLength        float32
	EnableMotor      bool
	MaxMotorForce    float32
	MotorSpeed       float32
}

// MotorJointDef defines a motor joint.
type MotorJointDef struct {
	Base                JointDef
	LinearVelocity      Vec3
	MaxVelocityForce    float32
	AngularVelocity     Vec3
	MaxVelocityTorque   float32
	LinearHertz         float32
	LinearDampingRatio  float32
	MaxSpringForce      float32
	AngularHertz        float32
	AngularDampingRatio float32
	MaxSpringTorque     float32
}

// MoverJointDef defines a mover joint.
type MoverJointDef struct {
	Base           JointDef
	LinearVelocity Vec3
	MaxForce       float32
}

// PogoJointDef defines a pogo joint.
type PogoJointDef struct {
	Base                JointDef
	Normal              Vec3
	Hertz               float32
	DampingRatio        float32
	RestLength          float32
	MaxTensionForce     float32
	MaxCompressionForce float32
	Impulse             float32
	Velocity            float32
}

// FilterJointDef defines a filter joint.
type FilterJointDef struct {
	Base JointDef
}

// ParallelJointDef defines a parallel joint.
type ParallelJointDef struct {
	Base         JointDef
	Hertz        float32
	DampingRatio float32
	MaxTorque    float32
}

// MotionLockJointDef defines a motion lock joint.
type MotionLockJointDef struct {
	Base          JointDef
	LockLinearX   bool
	LockLinearY   bool
	LockLinearZ   bool
	LockAngularXY bool
}

// PrismaticJointDef defines a prismatic joint.
type PrismaticJointDef struct {
	Base              JointDef
	EnableSpring      bool
	Hertz             float32
	DampingRatio      float32
	TargetTranslation float32
	EnableLimit       bool
	LowerTranslation  float32
	UpperTranslation  float32
	EnableMotor       bool
	MaxMotorForce     float32
	MotorSpeed        float32
}

// RevoluteJointDef defines a revolute joint.
type RevoluteJointDef struct {
	Base           JointDef
	TargetAngle    float32
	EnableSpring   bool
	Hertz          float32
	DampingRatio   float32
	EnableLimit    bool
	LowerAngle     float32
	UpperAngle     float32
	EnableMotor    bool
	MaxMotorTorque float32
	MotorSpeed     float32
}

// SphericalJointDef defines a spherical joint.
type SphericalJointDef struct {
	Base             JointDef
	EnableSpring     bool
	Hertz            float32
	DampingRatio     float32
	TargetRotation   Quat
	EnableConeLimit  bool
	ConeAngle        float32
	EnableTwistLimit bool
	LowerTwistAngle  float32
	UpperTwistAngle  float32
	EnableMotor      bool
	MaxMotorTorque   float32
	MotorVelocity    Vec3
}

// TireJointDef defines a tire joint.
type TireJointDef struct {
	Base                   JointDef
	Normal                 Vec3
	Radius                 float32
	HalfWidth              float32
	MaxSuspensionLength    float32
	RestLength             float32
	SuspensionHertz        float32
	SuspensionDampingRatio float32
	BumpDampingRatio       float32
	MaxSuspensionForce     float32
	BumpStopHertz          float32
	BumpStopDampingRatio   float32
	LateralFriction        float32
	RollingFriction        float32
	RollingResistance      float32
	BrakeForce             float32
	TireForceHeight        float32
	SuspensionImpulse      float32
	StopImpulse            float32
	LateralImpulse         float32
	RollingImpulse         float32
}

// WeldJointDef defines a weld joint.
type WeldJointDef struct {
	Base                JointDef
	LinearHertz         float32
	AngularHertz        float32
	LinearDampingRatio  float32
	AngularDampingRatio float32
}

// WheelJointDef defines a wheel joint.
type WheelJointDef struct {
	Base                   JointDef
	EnableSuspensionSpring bool
	SuspensionHertz        float32
	SuspensionDampingRatio float32
	EnableSuspensionLimit  bool
	LowerSuspensionLimit   float32
	UpperSuspensionLimit   float32
	EnableSpinMotor        bool
	MaxSpinTorque          float32
	SpinSpeed              float32
	EnableSteering         bool
	SteeringHertz          float32
	SteeringDampingRatio   float32
	TargetSteeringAngle    float32
	MaxSteeringTorque      float32
	EnableSteeringLimit    bool
	LowerSteeringLimit     float32
	UpperSteeringLimit     float32
}

// ExplosionDef configures WorldExplode.
type ExplosionDef struct {
	MaskBits       uint64
	Position       Pos
	Radius         float32
	Falloff        float32
	ImpulsePerArea float32
}

// Event types.
type SensorBeginTouchEvent struct {
	SensorShapeId  ShapeId
	VisitorShapeId ShapeId
}

type SensorEndTouchEvent struct {
	SensorShapeId  ShapeId
	VisitorShapeId ShapeId
}

type SensorEvents struct {
	BeginEvents []SensorBeginTouchEvent
	EndEvents   []SensorEndTouchEvent
}

type ContactBeginTouchEvent struct {
	ShapeIdA  ShapeId
	ShapeIdB  ShapeId
	ContactId ContactId
}

type ContactEndTouchEvent struct {
	ShapeIdA  ShapeId
	ShapeIdB  ShapeId
	ContactId ContactId
}

type ContactHitEvent struct {
	ShapeIdA        ShapeId
	ShapeIdB        ShapeId
	ContactId       ContactId
	Point           Pos
	Normal          Vec3
	ApproachSpeed   float32
	UserMaterialIdA uint64
	UserMaterialIdB uint64
}

type ContactEvents struct {
	BeginEvents []ContactBeginTouchEvent
	EndEvents   []ContactEndTouchEvent
	HitEvents   []ContactHitEvent
}

type BodyMoveEvent struct {
	UserData   any
	Transform  WorldTransform
	BodyId     BodyId
	FellAsleep bool
}

type BodyEvents struct {
	MoveEvents []BodyMoveEvent
}

type JointEvent struct {
	JointId  JointId
	UserData any
}

type JointEvents struct {
	JointEvents []JointEvent
}

type ContactData struct {
	ContactId ContactId
	ShapeIdA  ShapeId
	ShapeIdB  ShapeId
	Manifolds []Manifold
}

// Query types.
type QueryFilter struct {
	CategoryBits uint64
	MaskBits     uint64
	Id           uint64
	Name         string
}

// DefaultQueryFilter returns the default QueryFilter.
func DefaultQueryFilter() QueryFilter {
	return QueryFilter{
		CategoryBits: DefaultCategoryBits,
		MaskBits:     DefaultMaskBits,
	}
}

type RayCastInput struct {
	Origin      Vec3
	Translation Vec3
	MaxFraction float32
}

type RayResult struct {
	ShapeId        ShapeId
	Point          Pos
	Normal         Vec3
	UserMaterialId uint64
	Fraction       float32
	TriangleIndex  int
	ChildIndex     int
	NodeVisits     int
	LeafVisits     int
	Hit            bool
}

type ShapeProxy struct {
	Points []Vec3
	Radius float32
}

type ShapeCastInput struct {
	Proxy       ShapeProxy
	Translation Vec3
	MaxFraction float32
	CanEncroach bool
}

type BoxCastInput struct {
	Box         AABB
	Translation Vec3
	MaxFraction float32
}

type CastOutput struct {
	Normal        Vec3
	Point         Vec3
	Fraction      float32
	Iterations    int
	TriangleIndex int
	ChildIndex    int
	MaterialIndex int
	Hit           bool
}

type WorldCastOutput = CastOutput

type BodyCastResult struct {
	ShapeId        ShapeId
	Point          Pos
	Normal         Vec3
	Fraction       float32
	TriangleIndex  int
	UserMaterialId uint64
	Iterations     int
	Hit            bool
}

type SimplexCache struct {
	Metric float32
	Count  uint16
	IndexA [4]uint8
	IndexB [4]uint8
}

var EmptyDistanceCache = SimplexCache{}

type ShapeCastPairInput struct {
	ProxyA       ShapeProxy
	ProxyB       ShapeProxy
	Transform    Transform
	TranslationB Vec3
	MaxFraction  float32
	CanEncroach  bool
}

type DistanceInput struct {
	ProxyA    ShapeProxy
	ProxyB    ShapeProxy
	Transform Transform
	UseRadii  bool
}

type DistanceOutput struct {
	PointA       Vec3
	PointB       Vec3
	Normal       Vec3
	Distance     float32
	Iterations   int
	SimplexCount int
}

type SimplexVertex struct {
	WA     Vec3
	WB     Vec3
	W      Vec3
	A      float32
	IndexA int
	IndexB int
}

type Simplex struct {
	Vertices [4]SimplexVertex
	Count    int
}

type Sweep struct {
	LocalCenter Vec3
	C1          Vec3
	C2          Vec3
	Q1          Quat
	Q2          Quat
}

type TOIInput struct {
	ProxyA      ShapeProxy
	ProxyB      ShapeProxy
	SweepA      Sweep
	SweepB      Sweep
	MaxFraction float32
}

type TOIState int

const (
	TOIStateUnknown TOIState = iota
	TOIStateFailed
	TOIStateOverlapped
	TOIStateHit
	TOIStateSeparated
)

type TOIOutput struct {
	State              TOIState
	Point              Vec3
	Normal             Vec3
	Fraction           float32
	Distance           float32
	DistanceIterations int
	PushBackIterations int
	RootIterations     int
	UsedFallback       bool
}

// Dynamic tree types.
const DynamicTreeVersion uint64 = 0x1D6F4C2A73B80E91

type TreeNode struct {
	AABB      AABB
	FlagIndex uint32
	Height    int32 // For leaves, stores shapeIndex (same union slot as C).
}

type TreeProxy struct {
	UserData     uint64
	CategoryBits uint64
	Node         int32
	Next         int32
}

type DynamicTree struct {
	Version         uint64
	Nodes           []TreeNode
	Parents         []int32
	Proxies         []TreeProxy
	NodeEnd         int32
	NodeCapacity    int32
	PairFreeList    int32
	ProxyCount      int32
	ProxyCapacity   int32
	ProxyFreeList   int32
	SwapNodes       []TreeNode
	LeafIndices     []int32
	LeafNodes       []TreeNode
	LeafBoxes       []AABB
	LeafCenters     []Vec3
	BinIndices      []int32
	RebuildCapacity int32
	DFSOrdered      bool
}

type TreeStats struct {
	NodeVisits int
	LeafVisits int
}

type TreeQueryCallbackFcn func(proxyId int, userData uint64, context any) bool
type TreeQueryClosestCallbackFcn func(distanceSqrMin float32, proxyId int, userData uint64, context any) float32
type TreeBoxCastCallbackFcn func(input *BoxCastInput, proxyId int, userData uint64, context any) float32
type TreeRayCastCallbackFcn func(input *RayCastInput, proxyId int, userData uint64, context any) float32

// Character mover types.
type PlaneResult struct {
	Plane         Plane
	Point         Vec3
	TriangleIndex int
	ChildIndex    int
	MaterialIndex int
}

type CollisionPlane struct {
	Plane        Plane
	PushLimit    float32
	Push         float32
	ClipVelocity bool
}

type PlaneSolverResult struct {
	Delta          Vec3
	IterationCount int
}

type BodyPlaneResult struct {
	ShapeId ShapeId
	Result  PlaneResult
}

type BodyTOIResult struct {
	Point    Pos
	Normal   Vec3
	Fraction float32
	ShapeId  ShapeId
}

type PlaneResultFcn func(shapeId ShapeId, planes []PlaneResult, context any) bool
type MoverFilterFcn func(shapeId ShapeId, context any) bool

// Geometry types.
type MassData struct {
	Mass    float32
	Center  Vec3
	Inertia Matrix3
}

type Sphere struct {
	Center Vec3
	Radius float32
}

type Capsule struct {
	Center1 Vec3
	Center2 Vec3
	Radius  float32
}

// Hull types.
const HullVersion uint64 = 0x6B1E39D4A87C25F3

type HullVertex struct {
	Edge uint8
}

type HullHalfEdge struct {
	Next   uint8
	Twin   uint8
	Origin uint8
	Face   uint8
}

type HullFace struct {
	Edge uint8
}

type HullData struct {
	Version        uint64
	Hash           uint64
	AABB           AABB
	SurfaceArea    float32
	Volume         float32
	InnerRadius    float32
	Center         Vec3
	CentralInertia Matrix3
	VertexCount    int32
	EdgeCount      int32
	FaceCount      int32
	ByteCount      int32

	Vertices    []HullVertex
	Points      []Vec3
	Edges       []HullHalfEdge
	Planes      []Plane
	Faces       []HullFace
	SoaVertices []float32 // 3 * paddedVertexCount (X, Y, Z)
	SoaNormals  []float32 // 3 * paddedFaceCount (X, Y, Z)
	EdgeCosines []float32 // edgeCount / 2
}

func GetHullVertices(hull *HullData) []HullVertex     { return hull.Vertices }
func GetHullPoints(hull *HullData) []Vec3             { return hull.Points }
func GetHullEdges(hull *HullData) []HullHalfEdge      { return hull.Edges }
func GetHullPlanes(hull *HullData) []Plane            { return hull.Planes }
func GetHullFaces(hull *HullData) []HullFace          { return hull.Faces }
func GetHullSoaVertices(hull *HullData) []float32     { return hull.SoaVertices }
func GetHullSoaNormals(hull *HullData) []float32      { return hull.SoaNormals }
func GetHullEdgeCosines(hull *HullData) []float32     { return hull.EdgeCosines }

// BoxHull is a stack-friendly box convex hull.
type BoxHull struct {
	Base        HullData
	BoxVertices [8]HullVertex
	BoxPoints   [8]Vec3
	BoxEdges    [24]HullHalfEdge
	BoxPlanes   [6]Plane
	BoxFaces    [6]HullFace
	VX          [8]float32
	VY          [8]float32
	VZ          [8]float32
	NX          [8]float32
	NY          [8]float32
	NZ          [8]float32
	EdgeCosines [12]float32
}

// Mesh types.
const MeshVersion uint64 = 0x24AA0BF74682501D
const BoundaryEdgeAngle int8 = -128

type MeshDef struct {
	Vertices         []Vec3
	Indices          []int32
	MaterialIndices  []uint8
	WeldTolerance    float32
	WeldVertices     bool
	UseMedianSplit   bool
	IdentifyEdges    bool
	ClockWiseWinding bool
}

type MeshEdgeFlags uint8

const (
	ConcaveEdge1        MeshEdgeFlags = 0x01
	ConcaveEdge2        MeshEdgeFlags = 0x02
	ConcaveEdge3        MeshEdgeFlags = 0x04
	InverseConcaveEdge1 MeshEdgeFlags = 0x10
	InverseConcaveEdge2 MeshEdgeFlags = 0x20
	InverseConcaveEdge3 MeshEdgeFlags = 0x40
	AllConcaveEdges     MeshEdgeFlags = ConcaveEdge1 | ConcaveEdge2 | ConcaveEdge3
	FlatEdge1           MeshEdgeFlags = ConcaveEdge1 | InverseConcaveEdge1
	FlatEdge2           MeshEdgeFlags = ConcaveEdge2 | InverseConcaveEdge2
	FlatEdge3           MeshEdgeFlags = ConcaveEdge3 | InverseConcaveEdge3
	AllFlatEdges        MeshEdgeFlags = FlatEdge1 | FlatEdge2 | FlatEdge3
)

type MeshTriangle struct {
	Index1 int32
	Index2 int32
	Index3 int32
}

type MeshVertexFlags uint8

const (
	FlatVertex    MeshVertexFlags = 0x01
	ConcaveVertex MeshVertexFlags = 0x02
)

// MeshNode is a BVH node in a triangle mesh.
// Data encodes the 2-bit axis/type in bits 0..1 (3 == leaf) and childOffset/triangleCount in bits 2..31.
type MeshNode struct {
	LowerBound     Vec3
	Data           uint32
	UpperBound     Vec3
	TriangleOffset uint32
}

func (n MeshNode) isLeaf() bool          { return (n.Data & 3) == 3 }
func (n MeshNode) axis() uint32          { return n.Data & 3 }
func (n MeshNode) childOffset() uint32   { return n.Data >> 2 }
func (n MeshNode) triangleCount() uint32 { return n.Data >> 2 }

func b3PackMeshInternalNode(axis, childOffset uint32) uint32 {
	return (axis & 3) | (childOffset << 2)
}

func b3PackMeshLeafNode(triangleCount uint32) uint32 {
	return 3 | (triangleCount << 2)
}

type b3MeshVertexRing struct {
	Start uint32
	Count uint16
	Flags uint16
}

type b3MeshRingEntry struct {
	EdgeAngle int8
	Padding   [3]byte
	Normal    Vec3
}

type MeshData struct {
	Version         uint64
	Hash            uint64
	ByteCount       int32
	Bounds          AABB
	SurfaceArea     float32
	TreeHeight      int32
	DegenerateCount int32
	NodeCount       int32
	VertexCount     int32
	TriangleCount   int32
	MaterialCount   int32

	Nodes           []MeshNode
	Vertices        []Vec3
	Triangles       []MeshTriangle
	MaterialIndices []uint8
	Flags           []uint8
	EdgeAngles      []int8
	VertexFlags     []uint8
	VertexRing      []byte // or structured ring data stored directly
	VertexRingHdrs  []b3MeshVertexRing
	VertexRingData  []int8
}

func GetMeshNodes(mesh *MeshData) []MeshNode            { return mesh.Nodes }
func GetMeshVertices(mesh *MeshData) []Vec3             { return mesh.Vertices }
func GetMeshTriangles(mesh *MeshData) []MeshTriangle    { return mesh.Triangles }
func GetMeshMaterialIndices(mesh *MeshData) []uint8     { return mesh.MaterialIndices }
func GetMeshFlags(mesh *MeshData) []uint8               { return mesh.Flags }
func GetMeshEdgeAngles(mesh *MeshData) []int8           { return mesh.EdgeAngles }
func GetMeshVertexFlags(mesh *MeshData) []uint8         { return mesh.VertexFlags }

type Mesh struct {
	Data  *MeshData
	Scale Vec3
}

type MeshQueryFcn func(a, b, c Vec3, triangleIndex int, context any) bool

// Height field types.
const (
	HeightFieldHole    uint8  = 0xFF
	HeightFieldVersion uint64 = 0x5A69A297D7ACE1CD
)

type HeightFieldDef struct {
	Heights             []float32
	MaterialIndices     []uint8
	Scale               Vec3
	CountX              int
	CountZ              int
	GlobalMinimumHeight float32
	GlobalMaximumHeight float32
	ClockwiseWinding    bool
}

type HeightFieldData struct {
	Version     uint64
	Hash        uint64
	ByteCount   int
	AABB        AABB
	MinHeight   float32
	MaxHeight   float32
	HeightScale float32
	Scale       Vec3
	ColumnCount int32
	RowCount    int32
	Clockwise   uint8

	CompressedHeights []uint16
	MaterialIndices   []uint8
	Flags             []uint8
	VertexFlags       []uint64
}

func GetHeightFieldCompressedHeights(hf *HeightFieldData) []uint16 { return hf.CompressedHeights }
func GetHeightFieldMaterialIndices(hf *HeightFieldData) []uint8    { return hf.MaterialIndices }
func GetHeightFieldFlags(hf *HeightFieldData) []uint8              { return hf.Flags }

// Compound types.
const CompoundVersion uint64 = 0x9E4B17D3A25C68F1 ^ MeshVersion ^ HullVersion

type CompoundCapsuleDef struct {
	Capsule  Capsule
	Material SurfaceMaterial
}

type CompoundHullDef struct {
	Hull      *HullData
	Transform Transform
	Material  SurfaceMaterial
}

type CompoundMeshDef struct {
	MeshData  *MeshData
	Transform Transform
	Scale     Vec3
	Materials []SurfaceMaterial
}

type CompoundSphereDef struct {
	Sphere   Sphere
	Material SurfaceMaterial
}

type CompoundDef struct {
	Capsules []CompoundCapsuleDef
	Hulls    []CompoundHullDef
	Meshes   []CompoundMeshDef
	Spheres  []CompoundSphereDef
}

type CompoundCapsule struct {
	Capsule       Capsule
	MaterialIndex uint16
}

type CompoundHull struct {
	Hull          *HullData
	Transform     Transform
	MaterialIndex uint16
}

type CompoundMesh struct {
	MeshData        *MeshData
	Transform       Transform
	Scale           Vec3
	MaterialIndices []uint16
}

type CompoundSphere struct {
	Sphere        Sphere
	MaterialIndex uint16
}

type ChildShape struct {
	Capsule         Capsule
	Hull            *HullData
	Mesh            Mesh
	Sphere          Sphere
	Transform       Transform
	MaterialIndices []uint16
	Type            ShapeType
}

type CompoundQueryFcn func(compound *CompoundData, childIndex int, context any) bool

type CompoundData struct {
	Version         uint64
	ByteCount       int
	Bounds          AABB
	TreeHeight      int
	NodeCount       int
	MaterialCount   int
	CapsuleCount    int
	HullCount       int
	SharedHullCount int
	MeshCount       int
	SharedMeshCount int
	SphereCount     int

	Nodes        []TreeNode
	Materials    []SurfaceMaterial
	Capsules     []CompoundCapsule
	Hulls        []CompoundHull
	SharedHulls  []*HullData
	Meshes       []CompoundMesh
	SharedMeshes []*MeshData
	Spheres      []CompoundSphere
	Serialized   []byte // raw bytes for ValidateCompound / recording parity
}

// Manifold types.
type ManifoldPoint struct {
	AnchorA            Vec3
	AnchorB            Vec3
	Separation         float32
	NormalImpulse      float32
	TotalNormalImpulse float32
	NormalVelocity     float32
	BaseSeparation     float32
	FeatureId          uint32
	TriangleIndex      int
	Persisted          bool
	TriangleFeature    uint8
	MeshFlags          uint8
}

type Manifold struct {
	Points          [MaxManifoldPoints]ManifoldPoint
	Normal          Vec3
	TwistImpulse    float32
	FrictionImpulse Vec3
	RollingImpulse  Vec3
	PointCount      int
}

type SeparatingFeature uint8

const (
	InvalidAxis SeparatingFeature = iota
	BacksideAxis
	FaceAxisA
	FaceAxisB
	EdgePairAxis
	ClosestPointsAxis
	ManualFaceAxisA
	ManualFaceAxisB
	ManualEdgePairAxis
)

type TriangleFeature uint8

const (
	FeatureNone TriangleFeature = iota
	FeatureTriangleFace
	FeatureHullFace
	FeatureEdge1
	FeatureEdge2
	FeatureEdge3
	FeatureVertex1
	FeatureVertex2
	FeatureVertex3
)

type MeshContactFlags uint8

const (
	MeshContactHullFace MeshContactFlags = 0x01
	MeshContactSnapped  MeshContactFlags = 0x02
	MeshContactDeep     MeshContactFlags = 0x04
)

type SATCache struct {
	Separation float32
	Type       uint8
	IndexA     uint8
	IndexB     uint8
	Hit        uint8
}

type FeaturePair struct {
	Owner1 uint8
	Index1 uint8
	Owner2 uint8
	Index2 uint8
}

type LocalManifoldPoint struct {
	Point           Vec3
	Separation      float32
	Pair            FeaturePair
	TriangleIndex   int
	TriangleFeature uint8
	MeshFlags       uint8
}

type LocalManifold struct {
	Normal         Vec3
	TriangleNormal Vec3
	Points         []LocalManifoldPoint
	PointCount     int
	TriangleIndex  int
	Feature        TriangleFeature
}

type Point2D struct {
	P             Vec2
	Separation    float32
	OriginalIndex int
}

type Hull2DFlags int

const (
	Hull2DKeepCollinear Hull2DFlags = 0x01
	Hull2DExactMerge    Hull2DFlags = 0x02
	Hull2DIndexOrder    Hull2DFlags = 0x04
)

// Debug draw types.
type HexColor uint32

const (
	ColorAliceBlue            HexColor = 0xF0F8FF
	ColorAntiqueWhite         HexColor = 0xFAEBD7
	ColorAqua                 HexColor = 0x00FFFF
	ColorAquamarine           HexColor = 0x7FFFD4
	ColorAzure                HexColor = 0xF0FFFF
	ColorBeige                HexColor = 0xF5F5DC
	ColorBisque               HexColor = 0xFFE4C4
	ColorBlack                HexColor = 0x000000
	ColorBlanchedAlmond       HexColor = 0xFFEBCD
	ColorBlue                 HexColor = 0x0000FF
	ColorBlueViolet           HexColor = 0x8A2BE2
	ColorBrown                HexColor = 0xA52A2A
	ColorBurlywood            HexColor = 0xDEB887
	ColorCadetBlue            HexColor = 0x5F9EA0
	ColorChartreuse           HexColor = 0x7FFF00
	ColorChocolate            HexColor = 0xD2691E
	ColorCoral                HexColor = 0xFF7F50
	ColorCornflowerBlue       HexColor = 0x6495ED
	ColorCornsilk             HexColor = 0xFFF8DC
	ColorCrimson              HexColor = 0xDC143C
	ColorCyan                 HexColor = 0x00FFFF
	ColorDarkBlue             HexColor = 0x00008B
	ColorDarkCyan             HexColor = 0x008B8B
	ColorDarkGoldenRod        HexColor = 0xB8860B
	ColorDarkGray             HexColor = 0xA9A9A9
	ColorDarkGreen            HexColor = 0x006400
	ColorDarkKhaki            HexColor = 0xBDB76B
	ColorDarkMagenta          HexColor = 0x8B008B
	ColorDarkOliveGreen       HexColor = 0x556B2F
	ColorDarkOrange           HexColor = 0xFF8C00
	ColorDarkOrchid           HexColor = 0x9932CC
	ColorDarkRed              HexColor = 0x8B0000
	ColorDarkSalmon           HexColor = 0xE9967A
	ColorDarkSeaGreen         HexColor = 0x8FBC8F
	ColorDarkSlateBlue        HexColor = 0x483D8B
	ColorDarkSlateGray        HexColor = 0x2F4F4F
	ColorDarkTurquoise        HexColor = 0x00CED1
	ColorDarkViolet           HexColor = 0x9400D3
	ColorDeepPink             HexColor = 0xFF1493
	ColorDeepSkyBlue          HexColor = 0x00BFFF
	ColorDimGray              HexColor = 0x696969
	ColorDodgerBlue           HexColor = 0x1E90FF
	ColorFireBrick            HexColor = 0xB22222
	ColorFloralWhite          HexColor = 0xFFFAF0
	ColorForestGreen          HexColor = 0x228B22
	ColorFuchsia              HexColor = 0xFF00FF
	ColorGainsboro            HexColor = 0xDCDCDC
	ColorGhostWhite           HexColor = 0xF8F8FF
	ColorGold                 HexColor = 0xFFD700
	ColorGoldenRod            HexColor = 0xDAA520
	ColorGray                 HexColor = 0x808080
	ColorGreen                HexColor = 0x008000
	ColorGreenYellow          HexColor = 0xADFF2F
	ColorHoneyDew             HexColor = 0xF0FFF0
	ColorHotPink              HexColor = 0xFF69B4
	ColorIndianRed            HexColor = 0xCD5C5C
	ColorIndigo               HexColor = 0x4B0082
	ColorIvory                HexColor = 0xFFFFF0
	ColorKhaki                HexColor = 0xF0E68C
	ColorLavender             HexColor = 0xE6E6FA
	ColorLavenderBlush        HexColor = 0xFFF0F5
	ColorLawnGreen            HexColor = 0x7CFC00
	ColorLemonChiffon         HexColor = 0xFFFACD
	ColorLightBlue            HexColor = 0xADD8E6
	ColorLightCoral           HexColor = 0xF08080
	ColorLightCyan            HexColor = 0xE0FFFF
	ColorLightGoldenRodYellow HexColor = 0xFAFAD2
	ColorLightGray            HexColor = 0xD3D3D3
	ColorLightGreen           HexColor = 0x90EE90
	ColorLightPink            HexColor = 0xFFB6C1
	ColorLightSalmon          HexColor = 0xFFA07A
	ColorLightSeaGreen        HexColor = 0x20B2AA
	ColorLightSkyBlue         HexColor = 0x87CEFA
	ColorLightSlateGray       HexColor = 0x778899
	ColorLightSteelBlue       HexColor = 0xB0C4DE
	ColorLightYellow          HexColor = 0xFFFFE0
	ColorLime                 HexColor = 0x00FF00
	ColorLimeGreen            HexColor = 0x32CD32
	ColorLinen                HexColor = 0xFAF0E6
	ColorMagenta              HexColor = 0xFF00FF
	ColorMaroon               HexColor = 0x800000
	ColorMediumAquaMarine     HexColor = 0x66CDAA
	ColorMediumBlue           HexColor = 0x0000CD
	ColorMediumOrchid         HexColor = 0xBA55D3
	ColorMediumPurple         HexColor = 0x9370DB
	ColorMediumSeaGreen       HexColor = 0x3CB371
	ColorMediumSlateBlue      HexColor = 0x7B68EE
	ColorMediumSpringGreen    HexColor = 0x00FA9A
	ColorMediumTurquoise      HexColor = 0x48D1CC
	ColorMediumVioletRed      HexColor = 0xC71585
	ColorMidnightBlue         HexColor = 0x191970
	ColorMintCream            HexColor = 0xF5FFFA
	ColorMistyRose            HexColor = 0xFFE4E1
	ColorMoccasin             HexColor = 0xFFE4B5
	ColorNavajoWhite          HexColor = 0xFFDEAD
	ColorNavy                 HexColor = 0x000080
	ColorOldLace              HexColor = 0xFDF5E6
	ColorOlive                HexColor = 0x808000
	ColorOliveDrab            HexColor = 0x6B8E23
	ColorOrange               HexColor = 0xFFA500
	ColorOrangeRed            HexColor = 0xFF4500
	ColorOrchid               HexColor = 0xDA70D6
	ColorPaleGoldenRod        HexColor = 0xEEE8AA
	ColorPaleGreen            HexColor = 0x98FB98
	ColorPaleTurquoise        HexColor = 0xAFEEEE
	ColorPaleVioletRed        HexColor = 0xDB7093
	ColorPapayaWhip           HexColor = 0xFFEFD5
	ColorPeachPuff            HexColor = 0xFFDAB9
	ColorPeru                 HexColor = 0xCD853F
	ColorPink                 HexColor = 0xFFC0CB
	ColorPlum                 HexColor = 0xDDA0DD
	ColorPowderBlue           HexColor = 0xB0E0E6
	ColorPurple               HexColor = 0x800080
	ColorRebeccaPurple        HexColor = 0x663399
	ColorRed                  HexColor = 0xFF0000
	ColorRosyBrown            HexColor = 0xBC8F8F
	ColorRoyalBlue            HexColor = 0x4169E1
	ColorSaddleBrown          HexColor = 0x8B4513
	ColorSalmon               HexColor = 0xFA8072
	ColorSandyBrown           HexColor = 0xF4A460
	ColorSeaGreen             HexColor = 0x2E8B57
	ColorSeaShell             HexColor = 0xFFF5EE
	ColorSienna               HexColor = 0xA0522D
	ColorSilver               HexColor = 0xC0C0C0
	ColorSkyBlue              HexColor = 0x87CEEB
	ColorSlateBlue            HexColor = 0x6A5ACD
	ColorSlateGray            HexColor = 0x708090
	ColorSnow                 HexColor = 0xFFFAFA
	ColorSpringGreen          HexColor = 0x00FF7F
	ColorSteelBlue            HexColor = 0x4682B4
	ColorTan                  HexColor = 0xD2B48C
	ColorTeal                 HexColor = 0x008080
	ColorThistle              HexColor = 0xD8BFD8
	ColorTomato               HexColor = 0xFF6347
	ColorTurquoise            HexColor = 0x40E0D0
	ColorViolet               HexColor = 0xEE82EE
	ColorWheat                HexColor = 0xF5DEB3
	ColorWhite                HexColor = 0xFFFFFF
	ColorWhiteSmoke           HexColor = 0xF5F5F5
	ColorYellow               HexColor = 0xFFFF00
	ColorYellowGreen          HexColor = 0x9ACD32

	ColorBox2DRed    HexColor = 0xDC3132
	ColorBox2DBlue   HexColor = 0x30AEBF
	ColorBox2DGreen  HexColor = 0x8CC924
	ColorBox2DYellow HexColor = 0xFFEE8C
)

type DebugMaterial uint32

const (
	DebugMaterialDefault DebugMaterial = iota
	DebugMaterialMatte
	DebugMaterialSoft
	DebugMaterialDead
	DebugMaterialGlossy
	DebugMaterialMetallic
)

func MakeDebugColor(rgb HexColor, material DebugMaterial) uint32 {
	return (uint32(rgb) & 0x00FFFFFF) | (uint32(material) << 24)
}

type DebugShape struct {
	ShapeId     ShapeId
	Type        ShapeType
	Capsule     *Capsule
	Compound    *CompoundData
	HeightField *HeightFieldData
	Hull        *HullData
	Mesh        *Mesh
	Sphere      *Sphere
}

type DebugDraw struct {
	DrawShapeFcn        func(userShape any, transform WorldTransform, color HexColor, context any)
	DrawSegmentFcn      func(p1 Pos, p2 Pos, color HexColor, context any)
	DrawTransformFcn    func(transform WorldTransform, context any)
	DrawPointFcn        func(p Pos, size float32, color HexColor, context any)
	DrawSphereFcn       func(p Pos, radius float32, color HexColor, alpha float32, context any)
	DrawCapsuleFcn      func(p1 Pos, p2 Pos, radius float32, color HexColor, alpha float32, context any)
	DrawBoundsFcn       func(aabb AABB, color HexColor, context any)
	DrawBoxFcn          func(extents Vec3, transform WorldTransform, color HexColor, context any)
	DrawStringFcn       func(p Pos, s string, color HexColor, context any)
	DrawingBounds       AABB
	ForceScale          float32
	JointScale          float32
	DrawShapes          bool
	DrawJoints          bool
	DrawJointExtras     bool
	DrawBounds          bool
	DrawMass            bool
	DrawSleep           bool
	DrawBodyNames       bool
	DrawContacts        bool
	DrawAnchorA         bool
	DrawGraphColors     bool
	DrawContactFeatures bool
	DrawContactNormals  bool
	DrawContactForces   bool
	DrawIslands         bool
	Context             any
}

// DefaultDebugDraw returns a DebugDraw with safe no-op callbacks and default bounds.
func DefaultDebugDraw() DebugDraw {
	h := 100.0 * GetLengthUnitsPerMeter()
	return DebugDraw{
		DrawShapeFcn:     func(any, WorldTransform, HexColor, any) {},
		DrawSegmentFcn:   func(Pos, Pos, HexColor, any) {},
		DrawTransformFcn: func(WorldTransform, any) {},
		DrawPointFcn:     func(Pos, float32, HexColor, any) {},
		DrawSphereFcn:    func(Pos, float32, HexColor, float32, any) {},
		DrawCapsuleFcn:   func(Pos, Pos, float32, HexColor, float32, any) {},
		DrawBoundsFcn:    func(AABB, HexColor, any) {},
		DrawBoxFcn:       func(Vec3, WorldTransform, HexColor, any) {},
		DrawStringFcn:    func(Pos, string, HexColor, any) {},
		DrawingBounds: AABB{
			LowerBound: Vec3{X: -h, Y: -h, Z: -h},
			UpperBound: Vec3{X: h, Y: h, Z: h},
		},
		JointScale: 1.0,
		ForceScale: 0.001,
	}
}
