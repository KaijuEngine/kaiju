// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT
//
// Shared internal simulation structs for Phase 3 & 4 (world, bodies, shapes,
// sensors, broad-phase, contacts, islands, constraint graph, solver sets,
// solver, contact solver, joints, recording).

package box3d

import "sync/atomic"

// ---- Solver set types (physics_world.h) ----

const (
	b3StaticSet        = 0
	b3DisabledSet      = 1
	b3AwakeSet         = 2
	b3FirstSleepingSet = 3

	b3DebugPointCapacity = 64
	b3DebugLineCapacity  = 64

	b3OverflowIndex     = GraphColorCount - 1
	b3DynamicColorCount = GraphColorCount - 4

	b3StepTaskCapacity = MaxWorkers + 2
)

// ---- Body flags & structs (body.h) ----

const (
	b3FixedRotation          uint32 = 0x00000001
	b3IsFast                 uint32 = 0x00000002
	b3IsBullet               uint32 = 0x00000004
	b3IsSpeedCapped          uint32 = 0x00000008
	b3HadTimeOfImpact        uint32 = 0x00000010
	b3AllowFastRotation      uint32 = 0x00000020
	b3EnlargeBulletBounds    uint32 = 0x00000040
	b3DynamicFlag            uint32 = 0x00000080
	b3EnableSleep            uint32 = 0x00000100
	b3EnableContactRecycling uint32 = 0x00000200
	b3DirtyMass              uint32 = 0x00000400
	b3EnableGyroscopicTorque uint32 = 0x00000800
	b3BodyTransientFlags     uint32 = b3IsSpeedCapped | b3HadTimeOfImpact
)

type b3Body struct {
	userData       any
	setIndex       int
	localIndex     int
	headContactKey int
	contactCount   int
	headShapeId    int
	shapeCount     int
	headChainId    int
	headJointKey   int
	jointCount     int
	islandId       int
	islandIndex    int
	sleepThreshold float32
	sleepTime      float32
	sleepVelocity  float32
	safetyFactor   float32
	mass           float32
	bodyMoveIndex  int
	id             int
	flags          uint32
	nameId         uint32
	bodyType       BodyType
	generation     uint16
}

type b3BodyState struct {
	linearVelocity  Vec3    // offset 0
	pad0            float32 // offset 12 (matches C17 64-byte SIMD layout)
	angularVelocity Vec3    // offset 16
	pad1            float32 // offset 28
	deltaPosition   Vec3    // offset 32
	flags           uint32  // offset 44
	deltaRotation   Quat    // offset 48 (total 64 bytes)
}

var b3IdentityBodyState = b3BodyState{
	deltaRotation: QuatIdentity,
}

type b3BodySim struct {
	transform       WorldTransform
	center          Pos
	flags           uint32
	minExtent       float32
	maxExtent       Vec3
	rotation0       Quat
	center0         Pos
	localCenter     Vec3
	force           Vec3
	torque          Vec3
	invMass         float32
	inertia         Matrix3
	invInertiaLocal Matrix3
	invInertiaWorld Matrix3
	linearDamping   float32
	angularDamping  float32
	gravityScale    float32
	bodyId          int
}

func b3EncodeBodySimIndex(body *b3Body) int {
	if body.setIndex == b3AwakeSet {
		return body.localIndex
	}
	if body.setIndex == b3StaticSet {
		return -(body.localIndex + 2)
	}
	return NullIndex
}

func b3IsStaticSimIndex(encodedBodySimIndex int) bool {
	return encodedBodySimIndex < NullIndex
}

func b3DecodeAwakeIndex(encodedBodySimIndex int) int {
	if encodedBodySimIndex >= 0 {
		return encodedBodySimIndex
	}
	return NullIndex
}

func b3SleepBodySimIndex(encodedBodySimIndex int) int {
	if encodedBodySimIndex >= 0 {
		return NullIndex
	}
	return encodedBodySimIndex
}

func b3MakeRelativeSweep(bodySim *b3BodySim, base Pos) Sweep {
	return Sweep{
		C1:          SubPos(bodySim.center0, base),
		C2:          SubPos(bodySim.center, base),
		Q1:          bodySim.rotation0,
		Q2:          bodySim.transform.Q,
		LocalCenter: bodySim.localCenter,
	}
}

// ---- Shape flags & struct (shape.h) ----

const (
	b3EnableSensorEvents    uint8 = 0x01
	b3EnableContactEvents   uint8 = 0x02
	b3EnableCustomFiltering uint8 = 0x04
	b3EnableHitEvents       uint8 = 0x08
	b3EnablePreSolveEvents  uint8 = 0x10
	b3EnableSpeculative     uint8 = 0x40
)

type b3Shape struct {
	id             int
	bodyId         int
	prevShapeId    int
	nextShapeId    int
	sensorIndex    int
	proxyKey       int
	shapeType      ShapeType
	density        float32
	explosionScale float32
	aabbMargin     float32
	aabb           AABB
	localCentroid  Vec3
	materialCount  int
	material       SurfaceMaterial
	materials      []SurfaceMaterial
	filter         Filter
	userData       any
	userShape      any
	nameId         uint32
	generation     uint16
	flags          uint8

	// Tagged geometry payload.
	capsule     Capsule
	sphere      Sphere
	hull        *HullData
	mesh        Mesh
	heightField *HeightFieldData
	compound    *CompoundData
}

func b3GetShapeMaterials(shape *b3Shape) []SurfaceMaterial {
	if shape.materials != nil {
		return shape.materials
	}
	return []SurfaceMaterial{shape.material}
}

func b3ShouldShapesCollide(filterA, filterB Filter) bool {
	if filterA.GroupIndex == filterB.GroupIndex && filterA.GroupIndex != 0 {
		return filterA.GroupIndex > 0
	}
	return (filterA.MaskBits&filterB.CategoryBits) != 0 && (filterA.CategoryBits&filterB.MaskBits) != 0
}

func b3ShouldQueryCollide(shapeFilter *Filter, queryFilter *QueryFilter) bool {
	return (shapeFilter.CategoryBits&queryFilter.MaskBits) != 0 &&
		(shapeFilter.MaskBits&queryFilter.CategoryBits) != 0
}

func b3IsConvex(t ShapeType) bool {
	return t == SphereShape || t == CapsuleShape || t == HullShape
}

// ---- Sensor structs (sensor.h) ----

type b3SensorHit struct {
	sensorId  int
	visitorId int
}

type b3Visitor struct {
	shapeId    int
	generation uint16
}

type b3Sensor struct {
	hits      b3Array[b3Visitor]
	overlaps1 b3Array[b3Visitor]
	overlaps2 b3Array[b3Visitor]
	shapeId   int
}

type b3SensorTaskContext struct {
	eventBits b3BitSet
}

// ---- Broad-phase structs (broad_phase.h) ----

func b3ProxyType(key int) BodyType          { return BodyType(key & 3) }
func b3ProxyId(key int) int                 { return key >> 2 }
func b3ProxyKey(id int, t BodyType) int     { return (id << 2) | int(t) }

type b3BroadPhase struct {
	trees         [BodyTypeCount]DynamicTree
	movedSiblings []int
	crossContext  *b3CrossContext
	pairSet       b3HashSet
}

const b3CrossSeedCount = 64

type b3NodePair struct {
	a TreeNode
	b TreeNode
}

type b3CrossContext struct {
	world            *b3World
	seeds            [2 * b3CrossSeedCount]b3NodePair
	staticSeedCount  int
	crossMoveCount   int
	dynamicMoveCount int
	checkCompounds   bool
}

// ---- Contact flags & structs (contact.h) ----

const (
	b3ContactTouchingFlag        uint32 = 0x00000001
	b3ContactHitEventFlag        uint32 = 0x00000002
	b3ContactEnableContactEvents uint32 = 0x00000004
	b3ContactStaticFlag          uint32 = 0x00000008
	b3ContactRecycleFlag         uint32 = 0x00000010

	b3SimTouchingFlag          uint32 = 0x00010000
	b3SimDisjoint              uint32 = 0x00020000
	b3SimStartedTouching       uint32 = 0x00040000
	b3SimStoppedTouching       uint32 = 0x00080000
	b3SimEnableHitEvent        uint32 = 0x00100000
	b3SimEnablePreSolveEvents  uint32 = 0x00200000
	b3SimMeshContact           uint32 = 0x00400000
	b3RelativeTransformValid   uint32 = 0x00800000
	b3EnableSpeculativePoints  uint32 = 0x01000000
)

type b3ContactEdge struct {
	bodyId  int
	prevKey int
	nextKey int
}

type b3ConvexContact struct {
	cache b3ContactCache
}

type b3Contact struct {
	setIndex           int
	colorIndex         int
	localIndex         int
	edges              [2]b3ContactEdge
	shapeIdA           int
	shapeIdB           int
	childIndex         int
	islandId           int
	islandIndex        int
	contactId          int
	encodedBodySimA    int
	encodedBodySimB    int
	flags              uint32
	manifolds          []Manifold
	manifoldCount      int
	cachedRotationA    Quat
	cachedRotationB    Quat
	cachedRelativePose Transform
	friction           float32
	convexContact      b3ConvexContact
	meshContact        b3MeshContact
	restitution        float32
	rollingResistance  float32
	tangentVelocity    Vec3
	generation         uint32
}

type b3ContactSpec struct {
	contactId     int
	manifoldStart int
	manifoldCount uint16
}

// ---- Island structs (island.h) ----

type b3ContactLink struct {
	contactId int
	bodyIdA   int
	bodyIdB   int
}

type b3JointLink struct {
	jointId int
	bodyIdA int
	bodyIdB int
}

type b3Island struct {
	setIndex              int
	localIndex            int
	islandId              int
	constraintRemoveCount int
	bodies                b3Array[int]
	contacts              b3Array[b3ContactLink]
	joints                b3Array[b3JointLink]
}

type b3IslandSim struct {
	islandId int
}

// ---- Constraint graph & solver sets (constraint_graph.h, solver_set.h) ----

type b3GraphColor struct {
	bodySet                 b3BitSet
	jointSims               b3Array[b3JointSim]
	convexContacts          b3Array[int]
	contacts                b3Array[b3ContactSpec]
	wideConstraints         []b3ConvexConstraintWideW4
	wideConstraintsW8       []b3ConvexConstraintWideW8
	wideConstraintCount     int
	wideMeshConstraints     []b3ContactConstraintWideW4
	wideMeshManifolds       []b3ContactManifoldWideW4
	wideMeshConstraintsW8   []b3ContactConstraintWideW8
	wideMeshManifoldsW8     []b3ContactManifoldWideW8
	wideMeshManifoldStarts  []int
	wideMeshConstraintCount int
	manifoldConstraints     []b3ManifoldConstraint
	contactConstraints      []b3ContactConstraint
}

type b3ConstraintGraph struct {
	colors [GraphColorCount]b3GraphColor
}

type b3SolverSet struct {
	bodySims       b3Array[b3BodySim]
	bodyStates     b3Array[b3BodyState]
	jointSims      b3Array[b3JointSim]
	contactIndices b3Array[int]
	islandSims     b3Array[b3IslandSim]
	setIndex       int
}

// ---- Parallel-for & Solver structs (parallel_for.h, solver.h, contact_solver.h) ----

type b3ParallelForCallback func(startIndex, endIndex, workerIndex int, context any)

type b3ParallelForShared struct {
	nextBlock  atomic.Int32
	blockCount int
	blockSize  int
	itemCount  int
	callback   b3ParallelForCallback
	context    any
}

type b3ParallelForTask struct {
	shared      *b3ParallelForShared
	workerIndex int
}

type b3StepPhase int

const (
	b3StepIdle b3StepPhase = iota
	b3StepBegin
	b3StepCrossPairs
	b3StepSelfPairs
	b3StepCollide
	b3StepSolve
	b3StepFinalize
	b3StepBullets
	b3StepSensors
)

type b3StepTask struct {
	fcn         TaskCallback
	context     any
	stepContext *b3StepContext
	taskIndex   int
}

type b3WorkerContext struct {
	context     *b3StepContext
	workerIndex int
}

type b3SolverStageType int

const (
	b3StagePrepareJoints b3SolverStageType = iota
	b3StagePrepareWideContacts
	b3StagePrepareContacts
	b3StageIntegrateVelocities
	b3StageWarmStart
	b3StageSolve
	b3StageIntegratePositions
	b3StageRelax
	b3StageRestitution
	b3StageStoreWideImpulses
	b3StageStoreImpulses
)

type b3SolverBlockType uint8

const (
	b3BodyBlock b3SolverBlockType = iota
	b3JointBlock
	b3WideContactBlock
	b3ContactBlock
	b3GraphJointBlock
	b3GraphWideContactBlock
	b3GraphContactBlock
)

type b3SolverBlock struct {
	startIndex int
	count      uint16
	blockType  b3SolverBlockType
	colorIndex uint8
}

type b3SyncBlock struct {
	block     b3SolverBlock
	syncIndex atomic.Int32
}

type b3SolverStage struct {
	blocks          []b3SyncBlock
	stageType       b3SolverStageType
	blockCount      int
	colorIndex      uint8
	completionCount atomic.Int32
}

type b3Softness struct {
	biasRate     float32
	massScale    float32
	impulseScale float32
}

func b3MakeSoft(hertz, zeta, h float32) b3Softness {
	if hertz == 0.0 {
		return b3Softness{}
	}
	omega := 2.0 * PI * hertz
	hOmega := float32(h * omega)
	a1 := float32(2.0*zeta) + hOmega
	a2 := float32(hOmega * a1)
	a3 := float32(1.0) / (1.0 + a2)
	return b3Softness{
		biasRate:     omega / a1,
		massScale:    a2 * a3,
		impulseScale: a3,
	}
}

type b3WidePrepareSpan struct {
	start    int
	count    int
	contacts []int
}

type b3MeshPrepareSpan struct {
	start    int
	count    int
	contacts []b3ContactSpec
	order    []int
}

type b3JointPrepareSpan struct {
	start  int
	count  int
	joints []b3JointSim
}

type b3StepContext struct {
	phase            b3StepPhase
	pairsUpdated     bool
	treeStaged       bool
	treeLaunched     bool
	solveSkipped     bool
	joinTree         bool
	signalSemaphores bool

	batchTaskBase  int
	batchTaskCount int
	taskCount      int
	enqueueCount   int

	tasks          [b3StepTaskCapacity]Task
	stepTasks      [b3StepTaskCapacity]b3StepTask
	parallelFor    b3ParallelForShared
	parallelTasks  [MaxWorkers]b3ParallelForTask
	workerContexts [MaxWorkers]b3WorkerContext

	batchSemaphore *b3Semaphore
	treeSemaphore  *b3Semaphore

	stepTicks       uint64
	pairTicks       uint64
	collideTicks    uint64
	solveTicks      uint64
	constraintTicks uint64
	transformTicks  uint64
	bulletTicks     uint64
	sensorTicks     uint64

	awakeBodyCount      int
	collideContactCount int

	bodyBlocks    []b3SyncBlock
	convexBlocks  []b3SyncBlock
	meshBlocks    []b3SyncBlock
	jointBlocks   []b3SyncBlock
	graphBlocks   []b3SyncBlock
	meshLaneOrder []int

	dt     float32
	invDt  float32
	h      float32
	invH   float32

	subStepCount      int
	contactSoftness   b3Softness
	staticSoftness    b3Softness
	maxLinearVelocity float32

	world  *b3World
	graph  *b3ConstraintGraph
	states []b3BodyState
	sims   []b3BodySim

	enlargedShapes     []int
	enlargedShapeCount int
	bulletBodies       []int
	bulletBodyCount    atomic.Int32
	anyRestitution     atomic.Int32

	awakeContactIndices []int

	wideConstraints        []b3ConvexConstraintWideW4
	wideConstraintsW8      []b3ConvexConstraintWideW8
	widePrepareSpans       [GraphColorCount + 1]b3WidePrepareSpan
	wideContactCount       int
	wideMeshConstraints    []b3ContactConstraintWideW4
	wideMeshManifolds      []b3ContactManifoldWideW4
	wideMeshConstraintsW8  []b3ContactConstraintWideW8
	wideMeshManifoldsW8    []b3ContactManifoldWideW8
	wideMeshManifoldStarts []int
	meshPrepareSpans       [GraphColorCount + 1]b3MeshPrepareSpan
	jointPrepareSpans      [GraphColorCount + 1]b3JointPrepareSpan

	activeColorCount   int
	workerCount        int
	stages             []b3SolverStage
	stageCount         int
	orchestratorIndex  int
	enableWarmStarting bool

	atomicSyncBits      atomic.Uint32
	orchestratorClaimed atomic.Int32
	pendingCount        atomic.Int32
	treePending         atomic.Int32
}

// ---- Contact solver structs (contact_solver.h, contact_solver_wide.inl) ----

type b3PushParams struct {
	invH                float32
	contactSpeed        float32
	dynamicBiasRate     float32
	dynamicMassScale    float32
	dynamicImpulseScale float32
	staticBiasRate      float32
	staticMassScale     float32
	staticImpulseScale  float32
}

type b3ManifoldConstraintPoint struct {
	rA, rB             Vec3
	baseSeparation     float32
	relativeVelocity   float32
	normalImpulse      float32
	totalNormalImpulse float32
	restitutionImpulse float32
	normalMass         float32
	leverArm           float32
}

type b3ManifoldConstraint struct {
	points           [MaxManifoldPoints]b3ManifoldConstraintPoint
	pointCount       int
	normal           Vec3
	tangent1         Vec3
	tangent2         Vec3
	centerA, centerB Vec3
	twistMass        float32
	twistImpulse     float32
	tangentMass      b3Matrix2
	frictionImpulse  Vec2
	rollingImpulse   Vec3
	tangentVelocity1 float32
	tangentVelocity2 float32
}

type b3ContactConstraint struct {
	constraints       []b3ManifoldConstraint
	contact           *b3Contact
	indexA            int
	indexB            int
	invMassA          float32
	invMassB          float32
	invIA             Matrix3
	invIB             Matrix3
	softness          b3Softness
	rollingMass       Matrix3
	friction          float32
	restitution       float32
	rollingResistance float32
	manifoldCount     int
}

type b3Vec2W4 struct {
	X, Y b3FloatW4
}

type b3QuatW4 struct {
	V b3Vec3W4
	S b3FloatW4
}

type b3SymMatrix2W4 struct {
	CXX, CXY, CYY b3FloatW4
}

type b3SymMatrix3W4 struct {
	CXX, CXY, CXZ, CYY, CYZ, CZZ b3FloatW4
}

type b3Matrix3W4 struct {
	CX, CY, CZ b3Vec3W4
}

type b3ContactConstraintPointWideW4 struct {
	anchorAs            b3Vec3W4  // offset 0 (48)
	anchorBs            b3Vec3W4  // offset 48 (48)
	baseSeparations     b3FloatW4 // offset 96 (16)
	normalImpulses      b3FloatW4 // offset 112 (16)
	totalNormalImpulses b3FloatW4 // offset 128 (16)
	normalMasses        b3FloatW4 // offset 144 (16)
	leverArms           b3FloatW4 // offset 160 (16)
	relativeVelocities  b3FloatW4 // offset 176 (16)
	restitutionImpulses b3FloatW4 // offset 192 (16) -> total 208
}

type b3ContactManifoldWideW4 struct {
	normal           b3Vec3W4                                          // offset 0 (48)
	tangent1         b3Vec3W4                                          // offset 48 (48)
	tangent2         b3Vec3W4                                          // offset 96 (48)
	centerA, centerB b3Vec3W4                                          // offset 144, 192 (48, 48)
	twistMass        b3FloatW4                                         // offset 240 (16)
	twistImpulse     b3FloatW4                                         // offset 256 (16)
	tangentMass      b3SymMatrix2W4                                    // offset 272 (48)
	frictionImpulse  b3Vec2W4                                          // offset 320 (32)
	rollingImpulse   b3Vec3W4                                          // offset 352 (48)
	rollingMask      b3FloatW4                                         // offset 400 (16)
	tangentVelocity1 b3FloatW4                                         // offset 416 (16)
	tangentVelocity2 b3FloatW4                                         // offset 432 (16)
	points           [MaxManifoldPoints]b3ContactConstraintPointWideW4 // offset 448 (4 * 208 = 832)
	pointCount       int32                                             // offset 1280 (4)
	_pad             [3]int32                                          // offset 1284 (12) -> total 1296
}

type b3ContactConstraintWideW4 struct {
	indexA            [b3SIMDWidth4]int32      // offset 0 (16)
	indexB            [b3SIMDWidth4]int32      // offset 16 (16)
	invMassA          b3FloatW4                // offset 32 (16)
	invMassB          b3FloatW4                // offset 48 (16)
	invIA             b3SymMatrix3W4           // offset 64 (96)
	invIB             b3SymMatrix3W4           // offset 160 (96)
	rollingMass       b3SymMatrix3W4           // offset 256 (96)
	friction          b3FloatW4                // offset 352 (16)
	rollingResistance b3FloatW4                // offset 368 (16)
	restitution       b3FloatW4                // offset 384 (16)
	manifoldCount     int32                    // offset 400 (4)
	_pad              int32                    // offset 404 (4)
	contacts          [b3SIMDWidth4]*b3Contact // offset 408
}

type b3ConvexConstraintWideW4 struct {
	base     b3ContactConstraintWideW4
	manifold b3ContactManifoldWideW4
}

type b3BodyStateW4 struct {
	v  b3Vec3W4 // offset 0 (48)
	w  b3Vec3W4 // offset 48 (48)
	dp b3Vec3W4 // offset 96 (48)
	dq b3QuatW4 // offset 144 (64) -> total 208
}

// ---- 8-wide contact solver structs (B3_SIMD_WIDTH = 8, AVX2) ----

type b3Vec2W8 struct {
	X, Y b3FloatW8
}

type b3QuatW8 struct {
	V b3Vec3W8
	S b3FloatW8
}

type b3SymMatrix2W8 struct {
	CXX, CXY, CYY b3FloatW8
}

type b3SymMatrix3W8 struct {
	CXX, CXY, CXZ, CYY, CYZ, CZZ b3FloatW8
}

type b3Matrix3W8 struct {
	CX, CY, CZ b3Vec3W8
}

type b3ContactConstraintPointWideW8 struct {
	anchorAs            b3Vec3W8  // offset 0 (96)
	anchorBs            b3Vec3W8  // offset 96 (96)
	baseSeparations     b3FloatW8 // offset 192 (32)
	normalImpulses      b3FloatW8 // offset 224 (32)
	totalNormalImpulses b3FloatW8 // offset 256 (32)
	normalMasses        b3FloatW8 // offset 288 (32)
	leverArms           b3FloatW8 // offset 320 (32)
	relativeVelocities  b3FloatW8 // offset 352 (32)
	restitutionImpulses b3FloatW8 // offset 384 (32) -> total 416
}

type b3ContactManifoldWideW8 struct {
	normal           b3Vec3W8                                          // offset 0 (96)
	tangent1         b3Vec3W8                                          // offset 96 (96)
	tangent2         b3Vec3W8                                          // offset 192 (96)
	centerA, centerB b3Vec3W8                                          // offset 288, 384 (96, 96)
	twistMass        b3FloatW8                                         // offset 480 (32)
	twistImpulse     b3FloatW8                                         // offset 512 (32)
	tangentMass      b3SymMatrix2W8                                    // offset 544 (96)
	frictionImpulse  b3Vec2W8                                          // offset 640 (64)
	rollingImpulse   b3Vec3W8                                          // offset 704 (96)
	rollingMask      b3FloatW8                                         // offset 800 (32)
	tangentVelocity1 b3FloatW8                                         // offset 832 (32)
	tangentVelocity2 b3FloatW8                                         // offset 864 (32)
	points           [MaxManifoldPoints]b3ContactConstraintPointWideW8 // offset 896 (4 * 416 = 1664)
	pointCount       int32                                             // offset 2560 (4)
	_pad             [7]int32                                          // offset 2564 (28) -> total 2592
}

type b3ContactConstraintWideW8 struct {
	indexA            [b3SIMDWidth8]int32      // offset 0 (32)
	indexB            [b3SIMDWidth8]int32      // offset 32 (32)
	invMassA          b3FloatW8                // offset 64 (32)
	invMassB          b3FloatW8                // offset 96 (32)
	invIA             b3SymMatrix3W8           // offset 128 (192)
	invIB             b3SymMatrix3W8           // offset 320 (192)
	rollingMass       b3SymMatrix3W8           // offset 512 (192)
	friction          b3FloatW8                // offset 704 (32)
	rollingResistance b3FloatW8                // offset 736 (32)
	restitution       b3FloatW8                // offset 768 (32)
	manifoldCount     int32                    // offset 800 (4)
	_pad              int32                    // offset 804 (4)
	contacts          [b3SIMDWidth8]*b3Contact // offset 808
}

type b3ConvexConstraintWideW8 struct {
	base     b3ContactConstraintWideW8
	manifold b3ContactManifoldWideW8
}

type b3BodyStateW8 struct {
	v  b3Vec3W8 // offset 0 (96)
	w  b3Vec3W8 // offset 96 (96)
	dp b3Vec3W8 // offset 192 (96)
	dq b3QuatW8 // offset 288 (128) -> total 416
}

// ---- Joint structs (joint.h) ----

type b3JointEdge struct {
	bodyId  int
	prevKey int
	nextKey int
}

type b3Joint struct {
	userData         any
	setIndex         int
	colorIndex       int
	localIndex       int
	edges            [2]b3JointEdge
	jointId          int
	islandId         int
	islandIndex      int
	drawScale        float32
	jointType        JointType
	generation       uint16
	collideConnected bool
}

type b3DistanceJoint struct {
	length           float32
	hertz            float32
	dampingRatio     float32
	lowerSpringForce float32
	upperSpringForce float32
	minLength        float32
	maxLength        float32
	maxMotorForce    float32
	motorSpeed       float32
	impulse          float32
	lowerImpulse     float32
	upperImpulse     float32
	motorImpulse     float32
	indexA           int
	indexB           int
	anchorA          Vec3
	anchorB          Vec3
	deltaCenter      Vec3
	distanceSoftness b3Softness
	axialMass        float32
	enableSpring     bool
	enableLimit      bool
	enableMotor      bool
}

type b3MotorJoint struct {
	linearVelocity        Vec3
	angularVelocity       Vec3
	maxVelocityForce      float32
	maxVelocityTorque     float32
	linearHertz           float32
	linearDampingRatio    float32
	maxSpringForce        float32
	angularHertz          float32
	angularDampingRatio   float32
	maxSpringTorque       float32
	linearVelocityImpulse Vec3
	angularVelocityImpulse Vec3
	linearSpringImpulse   Vec3
	angularSpringImpulse  Vec3
	linearSpring          b3Softness
	angularSpring         b3Softness
	indexA                int
	indexB                int
	frameA                Transform
	frameB                Transform
	deltaCenter           Vec3
	angularMass           Matrix3
}

type b3MoverJoint struct {
	linearVelocity Vec3
	maxForce       float32
	axisX          Vec3
	axisZ          Vec3
	impulse        Vec2
	indexA         int
	indexB         int
	linearMass     float32
}

type b3PogoJoint struct {
	normal              Vec3
	restLength          float32
	hertz               float32
	dampingRatio        float32
	maxTensionForce     float32
	maxCompressionForce float32
	impulse             float32
	indexA              int
	indexB              int
	frameA              Transform
	frameB              Transform
	deltaCenter         Vec3
	linearMass          float32
	velocity            float32
}

type b3TireJoint struct {
	localNormal        Vec3
	radius             float32
	halfWidth          float32
	maxLength          float32
	restLength         float32
	hertz              float32
	dampingRatio       float32
	bumpDampingRatio   float32
	maxSuspensionForce float32
	stopHertz          float32
	stopDampingRatio   float32
	lateralFriction    float32
	rollingFriction    float32
	rollingResistance  float32
	brakeForce         float32
	forceHeight        float32
	suspensionImpulse  float32
	stopImpulse        float32
	lateralImpulse     float32
	rollingImpulse     float32
	indexA             int
	indexB             int
	originA            Vec3
	mountB             Vec3
	axis               Vec3
	deltaCenter        Vec3
	normal             Vec3
	lateralAxis        Vec3
	rollingAxis        Vec3
	anchorA            Vec3
	anchorB            Vec3
	frictionAnchorB    Vec3
	normalMass         float32
	lateralMass        float32
	rollingMass        float32
	cosine             float32
	contactRadius      float32
	springSoftness     b3Softness
	bumpSoftness       b3Softness
	stopSoftness       b3Softness
	saturated          bool
}

type b3MotionLockJoint struct {
	frameA         Transform
	frameB         Transform
	separation     Vec3
	linearImpulse  Vec3
	angularImpulse Vec2
	perpAxisX      Vec3
	perpAxisY      Vec3
	indexA         int
	indexB         int
	lockLinear     [3]bool
	lockRotationXY bool
	diagonal       bool
}

type b3ParallelJoint struct {
	hertz        float32
	dampingRatio float32
	maxTorque    float32
	perpImpulse  Vec2
	perpAxisX    Vec3
	perpAxisY    Vec3
	quatA        Quat
	quatB        Quat
	indexA       int
	indexB       int
	softness     b3Softness
}

type b3PrismaticJoint struct {
	perpImpulse       Vec2
	angularImpulse    Vec3
	springImpulse     float32
	motorImpulse      float32
	lowerImpulse      float32
	upperImpulse      float32
	hertz             float32
	dampingRatio      float32
	maxMotorForce     float32
	motorSpeed        float32
	targetTranslation float32
	lowerTranslation  float32
	upperTranslation  float32
	indexA            int
	indexB            int
	frameA            Transform
	frameB            Transform
	jointAxis         Vec3
	perpAxisY         Vec3
	perpAxisZ         Vec3
	deltaCenter       Vec3
	deltaAngle        float32
	rotationMass      Matrix3
	springSoftness    b3Softness
	enableSpring      bool
	enableLimit       bool
	enableMotor       bool
}

type b3RevoluteJoint struct {
	linearImpulse  Vec3
	perpImpulse    Vec2
	springImpulse  float32
	motorImpulse   float32
	lowerImpulse   float32
	upperImpulse   float32
	hertz          float32
	dampingRatio   float32
	maxMotorTorque float32
	motorSpeed     float32
	targetAngle    float32
	lowerAngle     float32
	upperAngle     float32
	indexA         int
	indexB         int
	frameA         Transform
	frameB         Transform
	rotationAxisZ  Vec3
	perpAxisX      Vec3
	perpAxisY      Vec3
	deltaCenter    Vec3
	deltaAngle     float32
	axialMass      float32
	springSoftness b3Softness
	enableSpring   bool
	enableMotor    bool
	enableLimit    bool
}

type b3SphericalJoint struct {
	linearImpulse     Vec3
	springImpulse     Vec3
	motorImpulse      Vec3
	lowerTwistImpulse float32
	upperTwistImpulse float32
	swingImpulse      float32
	hertz             float32
	dampingRatio      float32
	maxMotorTorque    float32
	motorVelocity     Vec3
	lowerTwistAngle   float32
	upperTwistAngle   float32
	coneAngle         float32
	targetRotation    Quat
	indexA            int
	indexB            int
	frameA            Transform
	frameB            Transform
	deltaCenter       Vec3
	swingAxis         Vec3
	twistJacobian     Vec3
	rotationMass      Matrix3
	swingMass         float32
	twistMass         float32
	springSoftness    b3Softness
	enableSpring      bool
	enableMotor       bool
	enableConeLimit   bool
	enableTwistLimit  bool
}

type b3WeldJoint struct {
	linearHertz         float32
	linearDampingRatio  float32
	angularHertz        float32
	angularDampingRatio float32
	linearSpring        b3Softness
	angularSpring       b3Softness
	linearImpulse       Vec3
	angularImpulse      Vec3
	indexA              int
	indexB              int
	frameA              Transform
	frameB              Transform
	deltaCenter         Vec3
	angularMass         Matrix3
}

type b3WheelJoint struct {
	linearImpulse           Vec2
	angularImpulse          Vec2
	spinImpulse             float32
	maxSpinTorque           float32
	spinSpeed               float32
	suspensionSpringImpulse float32
	lowerSuspensionImpulse  float32
	upperSuspensionImpulse  float32
	lowerSuspensionLimit    float32
	upperSuspensionLimit    float32
	suspensionHertz         float32
	suspensionDampingRatio  float32
	steeringSpringImpulse   float32
	lowerSteeringImpulse    float32
	upperSteeringImpulse    float32
	lowerSteeringLimit      float32
	upperSteeringLimit      float32
	targetSteeringAngle     float32
	maxSteeringTorque       float32
	steeringHertz           float32
	steeringDampingRatio    float32
	indexA                  int
	indexB                  int
	frameA                  Transform
	frameB                  Transform
	deltaCenter             Vec3
	spinMass                float32
	suspensionMass          float32
	steeringMass            float32
	suspensionSoftness      b3Softness
	steeringSoftness        b3Softness
	enableSpinMotor         bool
	enableSuspensionSpring  bool
	enableSuspensionLimit   bool
	enableSteering          bool
	enableSteeringLimit     bool
	enableSteeringMotor     bool
}

type b3JointSim struct {
	jointId                int
	bodyIdA                int
	bodyIdB                int
	jointType              JointType
	localFrameA            Transform
	localFrameB            Transform
	invMassA               float32
	invMassB               float32
	invIA                  Matrix3
	invIB                  Matrix3
	constraintHertz        float32
	constraintDampingRatio float32
	constraintSoftness     b3Softness
	forceThreshold         float32
	torqueThreshold        float32
	fixedRotation          bool

	distanceJoint   b3DistanceJoint
	motorJoint      b3MotorJoint
	moverJoint      b3MoverJoint
	motionLockJoint b3MotionLockJoint
	parallelJoint   b3ParallelJoint
	pogoJoint       b3PogoJoint
	revoluteJoint   b3RevoluteJoint
	sphericalJoint  b3SphericalJoint
	prismaticJoint  b3PrismaticJoint
	tireJoint       b3TireJoint
	weldJoint       b3WeldJoint
	wheelJoint      b3WheelJoint
}

// ---- Debug draw scratch & TaskContext & World (physics_world.h) ----

type b3DebugPoint struct {
	p     Pos
	label int
	value float32
	color HexColor
}

type b3DebugLine struct {
	p1, p2 Pos
	label  int
	color  HexColor
}

type b3TaskContext struct {
	sensorHits           b3Array[b3SensorHit]
	pairKeys             b3Array[uint64]
	contactStateBitSet   b3BitSet
	jointStateBitSet     b3BitSet
	hitEventBitSet       b3BitSet
	hasHitEvents         bool
	awakeIslandBitSet    b3BitSet
	splitSleepTime       float32
	splitIslandId        int
	satCallCount         int
	satCacheHitCount     int
	distanceIterations   int
	pushBackIterations   int
	rootIterations       int
	recycledContactCount int
	points               [b3DebugPointCapacity]b3DebugPoint
	pointCount           int
	lines                [b3DebugLineCapacity]b3DebugLine
	lineCount            int
	manifoldCounts       [MaxManifolds]int
}

type b3World struct {
	stack                      b3Stack
	broadPhase                 b3BroadPhase
	constraintGraph            b3ConstraintGraph
	manifoldAllocatorMutex     *b3Mutex
	bodyIdPool                 b3IdPool
	bodies                     b3Array[b3Body]
	solverSetIdPool            b3IdPool
	fixedSets                  [b3FirstSleepingSet]b3SolverSet
	sleepingSets               b3Array[b3SolverSet]
	jointIdPool                b3IdPool
	joints                     b3Array[b3Joint]
	contactIdPool              b3IdPool
	contacts                   b3Array[b3Contact]
	islandIdPool               b3IdPool
	islands                    b3Array[b3Island]
	shapeIdPool                b3IdPool
	shapes                     b3Array[b3Shape]
	fatAABBs                   b3Array[AABB]
	compoundShapeCount         int
	hullDatabase               *b3HullMap
	names                      b3NameCache
	sensors                    b3Array[b3Sensor]
	taskContexts               b3Array[b3TaskContext]
	sensorTaskContexts         b3Array[b3SensorTaskContext]
	bodyMoveEvents             b3Array[BodyMoveEvent]
	sensorBeginEvents          b3Array[SensorBeginTouchEvent]
	contactBeginEvents         b3Array[ContactBeginTouchEvent]
	sensorEndEvents            [2]b3Array[SensorEndTouchEvent]
	contactEndEvents           [2]b3Array[ContactEndTouchEvent]
	endEventArrayIndex         int
	contactHitEvents           b3Array[ContactHitEvent]
	jointEvents                b3Array[JointEvent]
	debugBodySet               b3BitSet
	debugJointSet              b3BitSet
	debugContactSet            b3BitSet
	debugIslandSet             b3BitSet
	createDebugShape           CreateDebugShapeCallback
	destroyDebugShape          DestroyDebugShapeCallback
	userDebugShapeContext      any
	stepIndex                  uint64
	splitIslandId              int
	gravity                    Vec3
	hitEventThreshold          float32
	restitutionThreshold       float32
	restitutionIterations      int
	enableRestitutionPropagation bool
	maxLinearSpeed             float32
	isotropicInertiaTolerance  float32
	contactSpeed               float32
	contactHertz               float32
	contactDampingRatio        float32
	contactRecycleDistance     float32
	frictionCallback           FrictionCallback
	restitutionCallback        RestitutionCallback
	generation                 uint16
	profile                    Profile
	satCallCount               int
	satCacheHitCount           int
	manifoldCounts             [MaxManifolds]int
	maxCapacity                Capacity
	preSolveFcn                PreSolveFcn
	preSolveContext            any
	customFilterFcn            CustomFilterFcn
	customFilterContext        any
	workerCount                int
	simdWidth                  int
	enqueueTaskFcn             EnqueueTaskCallback
	finishTaskFcn              FinishTaskCallback
	userTaskContext            any
	stepContext                *b3StepContext
	scheduler                  *b3Scheduler
	useScheduler               bool
	userData                   any
	recording                  *Recording
	invH                       float32
	invDt                      float32
	worldId                    uint16
	enableSleep                bool
	locked                     bool
	enableWarmStarting         bool
	enableContinuous           bool
	enableSpeculative          bool
	inUse                      bool
}

func b3GetSolverSet(world *b3World, setIndex int) *b3SolverSet {
	if setIndex < b3FirstSleepingSet {
		b3Assert(0 <= setIndex, "0 <= setIndex")
		return &world.fixedSets[setIndex]
	}
	return &world.sleepingSets.data[setIndex-b3FirstSleepingSet]
}

func b3GetFixedSolverSet(world *b3World, setIndex int) *b3SolverSet {
	b3Assert(0 <= setIndex && setIndex < b3FirstSleepingSet, "valid fixed setIndex")
	return &world.fixedSets[setIndex]
}

func b3GetSolverSetCount(world *b3World) int {
	return b3FirstSleepingSet + world.sleepingSets.count()
}

func b3AllocateManifolds(_ *b3World, count int) []Manifold {
	if count == 0 {
		return nil
	}
	b3Assert(count <= MaxManifolds, "count <= MaxManifolds")
	return make([]Manifold, count)
}

func b3FreeManifolds(_ *b3World, _ []Manifold, _ int) {
}

// Recording is the opaque user-owned recording buffer (implemented in recording.go).
type Recording struct {
	buffer            b3RecBuffer
	recordStart       int
	lock              *b3Mutex
	registry          b3GeometryRegistry
	tags              []b3RecTag
	tagMap            map[uint64]int
	accumulatedBounds AABB
	haveBounds        bool
}

type b3RecBuffer struct {
	data      []byte
	countOnly bool
	size      int
}

type b3GeometryKind int

const (
	b3GeometryHull b3GeometryKind = iota
	b3GeometryMesh
	b3GeometryHeightField
	b3GeometryCompound
)

type b3GeometryEntry struct {
	contentHash uint64
	id          uint32
	kind        b3GeometryKind
	byteCount   int
	bytes       []byte
	hashNext    int
}

type b3GeometryRegistry struct {
	entries  []b3GeometryEntry
	dedupMap map[uint64]int
}

type b3RecTag struct {
	key       uint64
	id        uint64
	queryName string
}
