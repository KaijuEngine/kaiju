// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
)

const (
	fallingHingeSleepStep = 248
	fallingHingeHash      = uint32(0xF4CAB37C)
	stepMaxBatchTasks     = MaxWorkers + 2
)

type fallingHingeData struct {
	bodyIds   []BodyId
	stepCount int
	sleepStep int
	hash      uint32
}

func createFallingHinges(worldId WorldId) fallingHingeData {
	{
		bodyDef := DefaultBodyDef()
		bodyDef.Position = Pos{0.0, -1.0, 0.0}
		groundId := CreateBody(worldId, &bodyDef)

		box := MakeBoxHull(40.0, 1.0, 40.0)
		shapeDef := DefaultShapeDef()
		CreateHullShape(groundId, &shapeDef, &box.Base)
	}

	const columnCount = 4
	const rowCount = 20
	bodyCount := rowCount * columnCount
	bodyIds := make([]BodyId, bodyCount)

	const h float32 = 0.25
	box := MakeBoxHull(h, h, h)
	shapeDef := DefaultShapeDef()

	jointDef := DefaultRevoluteJointDef()
	jointDef.EnableLimit = true
	jointDef.LowerAngle = -0.1 * PI
	jointDef.UpperAngle = 0.2 * PI
	jointDef.EnableSpring = true
	jointDef.Hertz = 1.0
	jointDef.DampingRatio = 1.0
	jointDef.EnableMotor = true
	jointDef.MaxMotorTorque = 0.25
	jointDef.Base.LocalFrameA.P = Vec3{-h, h, 0.0}
	jointDef.Base.LocalFrameB.P = Vec3{-h, -h, 0.0}
	jointDef.Base.ConstraintHertz = 60.0
	jointDef.Base.ConstraintDampingRatio = 0.0
	jointDef.Base.DrawScale = 0.5

	bodyIndex := 0
	offset := 0.4 * h
	dx := 10.0 * h
	xBase := -0.5 * dx * float32(columnCount-1.0)

	for j := 0; j < columnCount; j++ {
		x := xBase + float32(float32(j)*dx)

		prevBodyId := NullBodyId

		for i := 0; i < rowCount; i++ {
			bodyDef := DefaultBodyDef()
			bodyDef.Type = DynamicBody
			bodyDef.Position.X = x + float32(offset*float32(i))
			bodyDef.Position.Y = h + float32(2.0*h*float32(i))

			angle := float32(0.1)
			if (i & 1) == 0 {
				angle = -0.1
			}
			bodyDef.Rotation = MakeQuatFromAxisAngle(Vec3AxisZ, angle)

			bodyId := CreateBody(worldId, &bodyDef)

			if (i & 1) == 0 {
				prevBodyId = bodyId
			} else {
				jointDef.Base.BodyIdA = prevBodyId
				jointDef.Base.BodyIdB = bodyId
				CreateRevoluteJoint(worldId, &jointDef)
				prevBodyId = NullBodyId
			}

			CreateHullShape(bodyId, &shapeDef, &box.Base)
			bodyIds[bodyIndex] = bodyId
			bodyIndex++
		}
	}

	return fallingHingeData{
		bodyIds:   bodyIds,
		sleepStep: -1,
	}
}

func updateFallingHinges(worldId WorldId, data *fallingHingeData) bool {
	if data.hash == 0 {
		bodyEvents := WorldGetBodyEvents(worldId)

		if len(bodyEvents.MoveEvents) == 0 {
			if WorldGetAwakeBodyCount(worldId) != 0 {
				panic("expected awakeCount == 0")
			}

			data.hash = HashInit
			for i := 0; i < len(data.bodyIds); i++ {
				xf := BodyGetTransform(data.bodyIds[i])
				data.hash = testHashWorldTransform(data.hash, xf)
			}

			data.sleepStep = data.stepCount
		}
	}

	data.stepCount++
	return data.hash != 0
}

type stepTaskOrder int

const (
	stepOrderForward stepTaskOrder = iota
	stepOrderReverse
)

type stepSerialHost struct {
	order                  stepTaskOrder
	honorDeferred          bool
	batchCount             int
	deferredBatch          int
	joinBatch              int
	deferredOnlyBatchCount int
	maxBatchSize           int
	taskCount              int
	heldTask               *Task
}

func runSerialBatch(host *stepSerialHost, batch TaskBatch) {
	count := len(batch.Tasks)
	if count > host.maxBatchSize {
		host.maxBatchSize = count
	}

	deferredCount := 0
	for k := 0; k < count; k++ {
		i := k
		if host.order != stepOrderForward {
			i = count - 1 - k
		}
		task := &batch.Tasks[i]
		if task.Deferred {
			deferredCount++
			host.deferredBatch = host.batchCount
			if host.honorDeferred {
				taskCopy := *task
				host.heldTask = &taskCopy
				continue
			}
		}

		task.Fcn(task.Context)
	}

	if deferredCount == count {
		host.deferredOnlyBatchCount++
	}

	if len(batch.JoinTasks) > 0 {
		host.joinBatch = host.batchCount
		if host.heldTask != nil {
			host.heldTask.Fcn(host.heldTask.Context)
			host.heldTask = nil
		}
	}

	host.batchCount++
}

func serialPhasedStep(t *testing.T, host *stepSerialHost, worldId WorldId, timeStep float32, subStepCount int) {
	t.Helper()
	host.batchCount = 0
	host.taskCount = 0
	host.deferredBatch = -1
	host.joinBatch = -1
	host.heldTask = nil

	batch := WorldBeginStep(worldId, timeStep, subStepCount)
	for len(batch.Tasks) > 0 {
		testEnsure(t, len(batch.Tasks) <= stepMaxBatchTasks, "batch.count <= MAX_BATCH_TASKS")
		testEnsure(t, len(batch.JoinTasks) == 0 || len(batch.JoinTasks) == 1, "joinCount == 0 or 1")
		for i := 0; i < len(batch.Tasks); i++ {
			typ := batch.Tasks[i].Type
			testEnsure(t, 0 <= typ && typ < TaskTypeCount, "valid task type")
			testEnsure(t, !batch.Tasks[i].Deferred || typ == TaskTreeRebuild, "deferred only on tree rebuild")
		}
		host.taskCount += len(batch.Tasks)
		runSerialBatch(host, batch)
		batch = WorldContinueStep(worldId)
	}

	testEnsure(t, host.heldTask == nil, "host.heldTask == nil")
	testEnsure(t, WorldGetCounters(worldId).TaskCount == host.taskCount, "taskCount matches")
	testEnsure(t, WorldGetCounters(worldId).EnqueueCount == 0, "enqueueCount == 0")
	testEnsure(t, (host.deferredBatch == -1) == (host.joinBatch == -1), "deferredBatch and joinBatch paired")
	testEnsure(t, host.deferredBatch < host.joinBatch || host.deferredBatch == -1, "deferredBatch < joinBatch")
}

const (
	stepPoolSlotCapacity = 1 << 18
)

type stepPoolSlot struct {
	fcn     TaskCallback
	context any
	counter *atomic.Int32
}

type stepPool struct {
	slots       []stepPoolSlot
	published   atomic.Int32
	claimed     atomic.Int32
	quit        atomic.Int32
	threadCount int
	wg          sync.WaitGroup
}

func (p *stepPool) runOne() bool {
	claimed := p.claimed.Load()
	published := p.published.Load()
	if claimed >= published {
		return false
	}

	if !p.claimed.CompareAndSwap(claimed, claimed+1) {
		return true
	}

	slot := &p.slots[claimed]
	slot.fcn(slot.context)
	if slot.counter != nil {
		slot.counter.Add(-1)
	}

	return true
}

func (p *stepPool) workerMain() {
	defer p.wg.Done()
	for p.quit.Load() == 0 {
		if !p.runOne() {
			runtime.Gosched()
		}
	}
}

func (p *stepPool) push(fcn TaskCallback, context any, counter *atomic.Int32) {
	index := int(p.published.Load())
	if index >= stepPoolSlotCapacity {
		panic("pool slot capacity exceeded")
	}
	p.slots[index] = stepPoolSlot{fcn: fcn, context: context, counter: counter}
	p.published.Store(int32(index + 1))
}

func (p *stepPool) helpUntilZero(counter *atomic.Int32) {
	for counter.Load() > 0 {
		if !p.runOne() {
			runtime.Gosched()
		}
	}
}

func createStepPool(threadCount int) *stepPool {
	p := &stepPool{
		slots:       make([]stepPoolSlot, stepPoolSlotCapacity),
		threadCount: threadCount,
	}
	for i := 0; i < threadCount; i++ {
		p.wg.Add(1)
		go p.workerMain()
	}
	return p
}

func destroyStepPool(p *stepPool) {
	p.quit.Store(1)
	p.wg.Wait()
	p.slots = nil
}

func pooledPhasedStep(pool *stepPool, worldId WorldId, timeStep float32, subStepCount int) {
	var batchCounter atomic.Int32
	var treeCounter atomic.Int32
	treeCounter.Store(0)

	batch := WorldBeginStep(worldId, timeStep, subStepCount)
	for len(batch.Tasks) > 0 {
		nonDeferred := 0
		for i := 0; i < len(batch.Tasks); i++ {
			if !batch.Tasks[i].Deferred {
				nonDeferred++
			}
		}

		batchCounter.Store(int32(nonDeferred))

		for i := 0; i < len(batch.Tasks); i++ {
			task := &batch.Tasks[i]
			if task.Deferred {
				treeCounter.Store(1)
				pool.push(task.Fcn, task.Context, &treeCounter)
			} else {
				pool.push(task.Fcn, task.Context, &batchCounter)
			}
		}

		pool.helpUntilZero(&batchCounter)

		if len(batch.JoinTasks) > 0 {
			pool.helpUntilZero(&treeCounter)
		}

		batch = WorldContinueStep(worldId)
	}

	if treeCounter.Load() != 0 {
		panic("treeCounter != 0")
	}
}

var stepEnqueueOnlyCount int

func stepEnqueueOnlyTask(task TaskCallback, taskContext any, userContext any, taskType TaskType) any {
	_ = taskType
	stepEnqueueOnlyCount++
	pool := userContext.(*stepPool)
	pool.push(task, taskContext, nil)
	return pool
}

type stepHostKind int

const (
	stepSyncHost stepHostKind = iota
	stepSerialHostKind
	stepPooledHost
)

type stepHostConfig struct {
	kind          stepHostKind
	order         stepTaskOrder
	honorDeferred bool
	workerCount   int
	threadCount   int
}

func runFallingHinges(t *testing.T, config stepHostConfig) {
	t.Helper()
	worldDef := DefaultWorldDef()
	worldDef.WorkerCount = uint32(config.workerCount)
	worldId := CreateWorld(&worldDef)

	var pool *stepPool
	if config.kind == stepPooledHost {
		pool = createStepPool(config.threadCount - 1)
	}

	serialHost := stepSerialHost{order: config.order, honorDeferred: config.honorDeferred}

	data := createFallingHinges(worldId)

	const timeStep float32 = 1.0 / 60.0
	const stepLimit = 1000
	for i := 0; i < stepLimit; i++ {
		const subStepCount = 4
		switch config.kind {
		case stepSerialHostKind:
			serialPhasedStep(t, &serialHost, worldId, timeStep, subStepCount)
		case stepPooledHost:
			pooledPhasedStep(pool, worldId, timeStep, subStepCount)
		default:
			WorldStep(worldId, timeStep, subStepCount)
		}

		if updateFallingHinges(worldId, &data) {
			break
		}
	}

	if config.kind != stepSyncHost {
		testEnsure(t, b3GetWorldFromId(worldId).scheduler == nil, "scheduler == nil")
	}

	testEnsure(t, serialHost.maxBatchSize <= config.workerCount+2, "maxBatchSize <= workerCount + 2")

	DestroyWorld(worldId)

	if config.kind == stepPooledHost {
		destroyStepPool(pool)
	}

	if data.sleepStep != fallingHingeSleepStep || data.hash != fallingHingeHash {
		t.Logf("  host=%d order=%d deferred=%v workers=%d threads=%d sleepStep=%d hash=0x%08X",
			config.kind, config.order, config.honorDeferred, config.workerCount, config.threadCount, data.sleepStep, data.hash)
	}

	testEnsure(t, data.sleepStep == fallingHingeSleepStep, "sleepStep matches")
	testEnsure(t, data.hash == fallingHingeHash, "hash matches")
}

func serialPullTest(t *testing.T) {
	workerCounts := []int{1, 4, 8}
	for _, wc := range workerCounts {
		runFallingHinges(t, stepHostConfig{kind: stepSerialHostKind, order: stepOrderForward, workerCount: wc})
	}
}

func reverseOrderTest(t *testing.T) {
	workerCounts := []int{4, 8}
	for _, wc := range workerCounts {
		runFallingHinges(t, stepHostConfig{kind: stepSerialHostKind, order: stepOrderReverse, workerCount: wc})
	}
}

func deferredJoinTest(t *testing.T) {
	workerCounts := []int{1, 4}
	for _, wc := range workerCounts {
		runFallingHinges(t, stepHostConfig{
			kind:          stepSerialHostKind,
			order:         stepOrderForward,
			honorDeferred: true,
			workerCount:   wc,
		})
		runFallingHinges(t, stepHostConfig{
			kind:          stepSerialHostKind,
			order:         stepOrderReverse,
			honorDeferred: true,
			workerCount:   wc,
		})
	}
}

func pooledPullTest(t *testing.T) {
	pairs := [][2]int{{1, 1}, {2, 2}, {4, 4}, {8, 8}, {8, 2}, {2, 8}}
	for _, p := range pairs {
		runFallingHinges(t, stepHostConfig{kind: stepPooledHost, workerCount: p[0], threadCount: p[1]})
	}
}

func enqueueOnlyTest(t *testing.T) {
	workerCounts := []int{2, 4}
	for _, wc := range workerCounts {
		pool := createStepPool(3)

		worldDef := DefaultWorldDef()
		worldDef.WorkerCount = uint32(wc)
		worldDef.EnqueueTask = stepEnqueueOnlyTask
		worldDef.FinishTask = nil
		worldDef.UserTaskContext = pool
		worldId := CreateWorld(&worldDef)

		data := createFallingHinges(worldId)

		const timeStep float32 = 1.0 / 60.0
		for step := 0; step < 1000; step++ {
			stepEnqueueOnlyCount = 0
			WorldStep(worldId, timeStep, 4)
			counters := WorldGetCounters(worldId)
			testEnsure(t, counters.EnqueueCount == stepEnqueueOnlyCount, "enqueueCount matches")
			testEnsure(t, counters.EnqueueCount <= counters.TaskCount, "enqueueCount <= taskCount")

			if updateFallingHinges(worldId, &data) {
				break
			}
		}

		testEnsure(t, b3GetWorldFromId(worldId).scheduler == nil, "scheduler == nil")

		DestroyWorld(worldId)
		destroyStepPool(pool)

		testEnsure(t, data.sleepStep == fallingHingeSleepStep, "sleepStep matches")
		testEnsure(t, data.hash == fallingHingeHash, "hash matches")
	}
}

func alternateTest(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldDef.WorkerCount = 4
	worldId := CreateWorld(&worldDef)

	data := createFallingHinges(worldId)
	host := stepSerialHost{order: stepOrderReverse, honorDeferred: true}

	const timeStep float32 = 1.0 / 60.0
	for i := 0; i < 1000; i++ {
		if (i & 1) == 0 {
			WorldStep(worldId, timeStep, 4)
		} else {
			serialPhasedStep(t, &host, worldId, timeStep, 4)
		}

		if updateFallingHinges(worldId, &data) {
			break
		}
	}

	DestroyWorld(worldId)

	testEnsure(t, data.sleepStep == fallingHingeSleepStep, "sleepStep matches")
	testEnsure(t, data.hash == fallingHingeHash, "hash matches")
}

func emptyWorldTest(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldDef.WorkerCount = 4
	worldId := CreateWorld(&worldDef)

	host := stepSerialHost{order: stepOrderForward}
	serialPhasedStep(t, &host, worldId, 1.0/60.0, 4)
	testEnsure(t, host.batchCount == 0, "batchCount == 0")
	testEnsure(t, host.deferredBatch == -1, "deferredBatch == -1")

	WorldStep(worldId, 1.0/60.0, 4)
	serialPhasedStep(t, &host, worldId, 0.0, 4)
	testEnsure(t, host.batchCount == 0, "batchCount == 0 after zero step")

	DestroyWorld(worldId)
}

func createStepBall(worldId WorldId, position Pos) BodyId {
	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.Position = position
	bodyId := CreateBody(worldId, &bodyDef)

	shapeDef := DefaultShapeDef()
	sphere := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 0.5}
	CreateSphereShape(bodyId, &shapeDef, &sphere)
	return bodyId
}

func joinPlacementTest(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldDef.WorkerCount = 4

	{
		worldId := CreateWorld(&worldDef)
		bodyId := createStepBall(worldId, Pos{0.0, 4.0, 0.0})

		host := stepSerialHost{order: stepOrderForward, honorDeferred: true}
		serialPhasedStep(t, &host, worldId, 0.0, 4)
		testEnsure(t, host.batchCount > 0, "batchCount > 0")
		testEnsure(t, host.deferredBatch == -1, "deferredBatch == -1")
		testEnsure(t, host.deferredOnlyBatchCount == 0, "deferredOnlyBatchCount == 0")

		p := BodyGetPosition(bodyId)
		testEnsure(t, p.X == 0.0 && p.Y == 4.0, "p == (0, 4)")

		DestroyWorld(worldId)
	}

	{
		worldId := CreateWorld(&worldDef)
		bodyId := createStepBall(worldId, Pos{0.0, 4.0, 0.0})
		BodySetLinearVelocity(bodyId, Vec3{10.0, 0.0, 0.0})

		host := stepSerialHost{order: stepOrderForward, honorDeferred: true}
		for i := 0; i < 4; i++ {
			serialPhasedStep(t, &host, worldId, 1.0/60.0, 4)
			testEnsure(t, host.deferredBatch == -1, "deferredBatch == -1")
		}

		testEnsure(t, host.deferredOnlyBatchCount == 0, "deferredOnlyBatchCount == 0")

		DestroyWorld(worldId)
	}

	{
		worldId := CreateWorld(&worldDef)

		groundDef := DefaultBodyDef()
		groundId := CreateBody(worldId, &groundDef)
		groundShapeDef := DefaultShapeDef()
		groundBox := MakeBoxHull(20.0, 1.0, 20.0)
		CreateHullShape(groundId, &groundShapeDef, &groundBox.Base)

		for i := 0; i < 8; i++ {
			createStepBall(worldId, Pos{-4.0 + 1.0*float32(i), 0.5, 0.0})
		}

		host := stepSerialHost{order: stepOrderForward, honorDeferred: true}
		serialPhasedStep(t, &host, worldId, 0.0, 4)
		serialPhasedStep(t, &host, worldId, 0.0, 4)

		for i := 0; i < 4; i++ {
			serialPhasedStep(t, &host, worldId, 1.0/60.0, 4)
			if host.deferredBatch >= 0 {
				testEnsure(t, host.joinBatch > host.deferredBatch, "joinBatch > deferredBatch")
			}
		}

		DestroyWorld(worldId)
	}
}

func splitBatchTest(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldDef.WorkerCount = 4
	worldDef.Gravity = Vec3Zero
	worldId := CreateWorld(&worldDef)

	bodyA := createStepBall(worldId, Pos{0.0, 0.0, 0.0})
	bodyB := createStepBall(worldId, Pos{2.0, 0.0, 0.0})
	ballId := createStepBall(worldId, Pos{0.0, 20.0, 0.0})
	BodySetLinearVelocity(ballId, Vec3{10.0, 0.0, 0.0})

	jointDef := DefaultRevoluteJointDef()
	jointDef.Base.BodyIdA = bodyA
	jointDef.Base.BodyIdB = bodyB
	jointDef.Base.LocalFrameA.P = Vec3{1.0, 0.0, 0.0}
	jointDef.Base.LocalFrameB.P = Vec3{-1.0, 0.0, 0.0}
	jointId := CreateRevoluteJoint(worldId, &jointDef)

	host := stepSerialHost{order: stepOrderForward, honorDeferred: true}
	serialPhasedStep(t, &host, worldId, 1.0/60.0, 4)

	DestroyJoint(jointId, true)

	stepCount := 0
	for BodyIsAwake(bodyA) && stepCount < 120 {
		serialPhasedStep(t, &host, worldId, 1.0/60.0, 4)
		stepCount++
	}

	testEnsure(t, host.maxBatchSize == int(worldDef.WorkerCount)+2, "maxBatchSize == workerCount + 2")
	testEnsure(t, BodyIsAwake(bodyA) == false, "bodyA asleep")
	testEnsure(t, BodyIsAwake(ballId), "ballId awake")

	DestroyWorld(worldId)
}

func createMixedScene(workerCount int) WorldId {
	worldDef := DefaultWorldDef()
	worldDef.WorkerCount = uint32(workerCount)
	worldId := CreateWorld(&worldDef)

	groundDef := DefaultBodyDef()
	groundId := CreateBody(worldId, &groundDef)
	groundShapeDef := DefaultShapeDef()
	groundBox := MakeBoxHull(40.0, 1.0, 40.0)
	CreateHullShape(groundId, &groundShapeDef, &groundBox.Base)

	sensorDef := DefaultShapeDef()
	sensorDef.IsSensor = true
	sensorDef.EnableSensorEvents = true
	sensorBox := MakeOffsetBoxHull(4.0, 2.0, 4.0, Vec3{10.0, 2.0, 0.0})
	CreateHullShape(groundId, &sensorDef, &sensorBox.Base)

	box := MakeBoxHull(0.5, 0.5, 0.5)
	boxDef := DefaultShapeDef()
	boxDef.EnableSensorEvents = true
	boxDef.EnableHitEvents = true

	for row := 0; row < 10; row++ {
		for col := 0; col < 10-row; col++ {
			bodyDef := DefaultBodyDef()
			bodyDef.Type = DynamicBody
			bodyDef.Position = Pos{-5.0 + float32(float32(col)*1.05) + float32(float32(row)*0.525), 0.5 + float32(row)*1.0, 0.0}
			bodyId := CreateBody(worldId, &bodyDef)
			CreateHullShape(bodyId, &boxDef, &box.Base)
		}
	}

	prevId := groundId
	for i := 0; i < 6; i++ {
		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{12.0 + float32(i)*1.0, 8.0, 0.0}
		linkId := CreateBody(worldId, &bodyDef)
		link := MakeBoxHull(0.5, 0.125, 0.125)
		CreateHullShape(linkId, &boxDef, &link.Base)

		jointDef := DefaultRevoluteJointDef()
		jointDef.Base.BodyIdA = prevId
		jointDef.Base.BodyIdB = linkId
		if prevId.Index1 == groundId.Index1 {
			jointDef.Base.LocalFrameA.P = Vec3{11.5, 8.0, 0.0}
		} else {
			jointDef.Base.LocalFrameA.P = Vec3{0.5, 0.0, 0.0}
		}
		jointDef.Base.LocalFrameB.P = Vec3{-0.5, 0.0, 0.0}
		CreateRevoluteJoint(worldId, &jointDef)
		prevId = linkId
	}

	for i := 0; i < 4; i++ {
		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.IsBullet = true
		bodyDef.Position = Pos{-30.0, 1.0 + 2.0*float32(i), 0.0}
		bodyDef.LinearVelocity = Vec3{200.0, 0.0, 0.0}
		bulletId := CreateBody(worldId, &bodyDef)
		bulletDef := DefaultShapeDef()
		bulletDef.EnableSensorEvents = true
		sphere := Sphere{Center: Vec3{0.0, 0.0, 0.0}, Radius: 0.1}
		CreateSphereShape(bulletId, &bulletDef, &sphere)
	}

	return worldId
}

func stepStateHash(worldId WorldId) uint64 {
	return b3HashWorldState(b3GetWorldFromId(worldId))
}

func mixedSceneTest(t *testing.T) {
	workerCounts := []int{1, 4, 8}
	for _, workerCount := range workerCounts {
		syncId := createMixedScene(workerCount)
		serialId := createMixedScene(workerCount)
		pooledId := createMixedScene(workerCount)

		pool := createStepPool(3)
		host := stepSerialHost{order: stepOrderReverse, honorDeferred: true}

		sensorBeginTotal := 0
		hitTotal := 0
		maxBatchCount := 0
		const timeStep float32 = 1.0 / 60.0
		for i := 0; i < 400; i++ {
			WorldStep(syncId, timeStep, 4)
			serialPhasedStep(t, &host, serialId, timeStep, 4)
			pooledPhasedStep(pool, pooledId, timeStep, 4)

			syncHash := stepStateHash(syncId)
			testEnsure(t, stepStateHash(serialId) == syncHash, "serialHash == syncHash")
			testEnsure(t, stepStateHash(pooledId) == syncHash, "pooledHash == syncHash")

			syncSensors := WorldGetSensorEvents(syncId)
			serialSensors := WorldGetSensorEvents(serialId)
			testEnsure(t, len(syncSensors.BeginEvents) == len(serialSensors.BeginEvents), "sensor beginCount")
			testEnsure(t, len(syncSensors.EndEvents) == len(serialSensors.EndEvents), "sensor endCount")

			syncContacts := WorldGetContactEvents(syncId)
			serialContacts := WorldGetContactEvents(serialId)
			testEnsure(t, len(syncContacts.BeginEvents) == len(serialContacts.BeginEvents), "contact beginCount")
			testEnsure(t, len(syncContacts.HitEvents) == len(serialContacts.HitEvents), "contact hitCount")

			syncBodies := WorldGetBodyEvents(syncId)
			serialBodies := WorldGetBodyEvents(serialId)
			testEnsure(t, len(syncBodies.MoveEvents) == len(serialBodies.MoveEvents), "body moveCount")

			sensorBeginTotal += len(serialSensors.BeginEvents)
			hitTotal += len(serialContacts.HitEvents)
			if host.batchCount > maxBatchCount {
				maxBatchCount = host.batchCount
			}
		}

		testEnsure(t, sensorBeginTotal > 0, "sensorBeginTotal > 0")
		testEnsure(t, hitTotal > 0, "hitTotal > 0")
		testEnsure(t, maxBatchCount == 7, "maxBatchCount == 7")
		testEnsure(t, WorldGetAwakeBodyCount(serialId) < 55+6+4, "some bodies fell asleep")

		testEnsure(t, WorldGetAwakeBodyCount(syncId) == WorldGetAwakeBodyCount(serialId), "awakeBodyCount matches")
		testEnsure(t, WorldGetCounters(serialId).TaskCount > 0, "taskCount > 0")

		destroyStepPool(pool)
		DestroyWorld(syncId)
		DestroyWorld(serialId)
		DestroyWorld(pooledId)
	}
}

func phasedRecordingTest(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldDef.WorkerCount = 1
	worldId := CreateWorld(&worldDef)

	recording := CreateRecording(0)
	WorldStartRecording(worldId, recording)

	data := createFallingHinges(worldId)

	host := stepSerialHost{order: stepOrderReverse, honorDeferred: true}
	for i := 0; i < 120; i++ {
		serialPhasedStep(t, &host, worldId, 1.0/60.0, 4)
		updateFallingHinges(worldId, &data)
	}

	WorldStopRecording(worldId)
	DestroyWorld(worldId)

	bytes := RecordingGetData(recording)
	testEnsure(t, ValidateReplay(bytes, 1), "ValidateReplay 1 worker")
	testEnsure(t, ValidateReplay(bytes, 4), "ValidateReplay 4 workers")

	DestroyRecording(recording)
}

func TestStep(t *testing.T) {
	t.Run("SerialPullTest", serialPullTest)
	t.Run("ReverseOrderTest", reverseOrderTest)
	t.Run("DeferredJoinTest", deferredJoinTest)
	t.Run("PooledPullTest", pooledPullTest)
	t.Run("EnqueueOnlyTest", enqueueOnlyTest)
	t.Run("AlternateTest", alternateTest)
	t.Run("EmptyWorldTest", emptyWorldTest)
	t.Run("JoinPlacementTest", joinPlacementTest)
	t.Run("SplitBatchTest", splitBatchTest)
	t.Run("MixedSceneTest", mixedSceneTest)
	t.Run("PhasedRecordingTest", phasedRecordingTest)
}
