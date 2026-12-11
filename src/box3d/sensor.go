// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import (
	"cmp"
	"slices"
)

type b3SensorQueryContext struct {
	world       *b3World
	taskContext *b3SensorTaskContext
	sensor      *b3Sensor
	sensorShape *b3Shape
	transform   Transform
}

func b3OverlapSensor(sensorShape *b3Shape, sensorTransform Transform, visitorShape *b3Shape, visitorTransform Transform) bool {
	shapeType := sensorShape.shapeType

	proxy := b3MakeShapeProxy(visitorShape)

	// Get the visitor shape in the frame of the sensor.
	relativeTransform := InvMulTransforms(sensorTransform, visitorTransform)

	var localPoints [MaxShapeCastPoints]Vec3
	count := MinInt(len(proxy.Points), MaxShapeCastPoints)
	for i := 0; i < count; i++ {
		localPoints[i] = TransformPoint(relativeTransform, proxy.Points[i])
	}

	localProxy := ShapeProxy{
		Points: localPoints[:count],
		Radius: proxy.Radius,
	}

	switch shapeType {
	case CapsuleShape:
		return OverlapCapsule(&sensorShape.capsule, TransformIdentity, &localProxy)
	case CompoundShape:
		return OverlapCompound(sensorShape.compound, TransformIdentity, &localProxy)
	case HeightShape:
		return OverlapHeightField(sensorShape.heightField, TransformIdentity, &localProxy)
	case HullShape:
		return OverlapHull(sensorShape.hull, TransformIdentity, &localProxy)
	case MeshShape:
		return OverlapMesh(&sensorShape.mesh, TransformIdentity, &localProxy)
	case SphereShape:
		return OverlapSphere(&sensorShape.sphere, TransformIdentity, &localProxy)
	default:
		b3Assert(false, "invalid shape type in b3OverlapSensor")
		return false
	}
}

func b3SensorQueryCallback(proxyId int, userData uint64, context any) bool {
	_ = proxyId

	shapeId := int(userData)

	queryContext := context.(*b3SensorQueryContext)
	sensorShape := queryContext.sensorShape
	sensorShapeId := sensorShape.id

	if shapeId == sensorShapeId {
		return true
	}

	world := queryContext.world
	otherShape := &world.shapes.data[shapeId]

	// Visitors must be convex.
	if !b3IsConvex(otherShape.shapeType) {
		return true
	}

	// Are sensor events enabled on the other shape?
	if (otherShape.flags & b3EnableSensorEvents) == 0 {
		return true
	}

	// Skip shapes on the same body.
	if otherShape.bodyId == sensorShape.bodyId {
		return true
	}

	// Check filter.
	if !b3ShouldShapesCollide(sensorShape.filter, otherShape.filter) {
		return true
	}

	// Custom user filter.
	if (sensorShape.flags&b3EnableCustomFiltering) != 0 || (otherShape.flags&b3EnableCustomFiltering) != 0 {
		customFilterFcn := queryContext.world.customFilterFcn
		if customFilterFcn != nil {
			idA := ShapeId{Index1: int32(sensorShapeId + 1), World0: world.worldId, Generation: sensorShape.generation}
			idB := ShapeId{Index1: int32(shapeId + 1), World0: world.worldId, Generation: otherShape.generation}
			if !customFilterFcn(idA, idB, queryContext.world.customFilterContext) {
				return true
			}
		}
	}

	otherTransform := ToRelativeTransform(b3GetBodyTransform(world, otherShape.bodyId), PosZero)

	if !b3OverlapSensor(sensorShape, queryContext.transform, otherShape, otherTransform) {
		return true
	}

	// Record the overlap.
	sensor := queryContext.sensor
	shapeRef := sensor.overlaps2.emplace()
	shapeRef.shapeId = shapeId
	shapeRef.generation = otherShape.generation

	return true
}

func b3SensorTask(startIndex, endIndex, workerIndex int, context any) {
	world := context.(*b3World)
	b3Assert(workerIndex < world.workerCount, "workerIndex < world.workerCount")
	taskContext := &world.sensorTaskContexts.data[workerIndex]

	b3Assert(startIndex < endIndex, "startIndex < endIndex")

	trees := &world.broadPhase.trees
	for sensorIndex := startIndex; sensorIndex < endIndex; sensorIndex++ {
		sensor := &world.sensors.data[sensorIndex]
		sensorShape := &world.shapes.data[sensor.shapeId]

		// Swap overlap arrays.
		sensor.overlaps1, sensor.overlaps2 = sensor.overlaps2, sensor.overlaps1
		sensor.overlaps2.clear()

		// Append sensor hits.
		sensor.overlaps2.appendSlice(sensor.hits.data)

		// Clear the hits.
		sensor.hits.clear()

		body := &world.bodies.data[sensorShape.bodyId]
		if body.setIndex == b3DisabledSet || (sensorShape.flags&b3EnableSensorEvents) == 0 {
			if sensor.overlaps1.count() != 0 {
				// This sensor is dropping all overlaps because it has been disabled.
				b3SetBit(&taskContext.eventBits, uint32(sensorIndex))
			}
			continue
		}

		transform := ToRelativeTransform(b3GetBodyTransformQuick(world, body), PosZero)

		queryContext := b3SensorQueryContext{
			world:       world,
			taskContext: taskContext,
			sensor:      sensor,
			sensorShape: sensorShape,
			transform:   transform,
		}

		b3Assert(sensorShape.sensorIndex == sensorIndex, "sensorShape.sensorIndex == sensorIndex")
		queryBounds := sensorShape.aabb

		// Query all trees.
		DynamicTreeQuery(&trees[0], queryBounds, sensorShape.filter.MaskBits, false, b3SensorQueryCallback, &queryContext)
		DynamicTreeQuery(&trees[1], queryBounds, sensorShape.filter.MaskBits, false, b3SensorQueryCallback, &queryContext)
		DynamicTreeQuery(&trees[2], queryBounds, sensorShape.filter.MaskBits, false, b3SensorQueryCallback, &queryContext)

		// Sort the overlaps to enable finding begin and end events.
		slices.SortFunc(sensor.overlaps2.data, func(a, b b3Visitor) int {
			return cmp.Compare(a.shapeId, b.shapeId)
		})

		// Remove duplicates from overlaps2 (sorted). Duplicates are possible due to the hit events appended earlier.
		uniqueCount := 0
		overlapCount := sensor.overlaps2.count()
		overlapData := sensor.overlaps2.data
		for i := 0; i < overlapCount; i++ {
			if uniqueCount == 0 || overlapData[i].shapeId != overlapData[uniqueCount-1].shapeId {
				overlapData[uniqueCount] = overlapData[i]
				uniqueCount += 1
			}
		}
		sensor.overlaps2.data = sensor.overlaps2.data[:uniqueCount]

		count1 := sensor.overlaps1.count()
		count2 := sensor.overlaps2.count()
		if count1 != count2 {
			b3SetBit(&taskContext.eventBits, uint32(sensorIndex))
		} else {
			for i := 0; i < count1; i++ {
				s1 := &sensor.overlaps1.data[i]
				s2 := &sensor.overlaps2.data[i]

				if s1.shapeId != s2.shapeId || s1.generation != s2.generation {
					b3SetBit(&taskContext.eventBits, uint32(sensorIndex))
					break
				}
			}
		}
	}
}

func b3BeginSensors(world *b3World) {
	sensorCount := world.sensors.count()
	if sensorCount == 0 {
		return
	}

	b3Assert(world.workerCount > 0, "world.workerCount > 0")

	for i := 0; i < world.workerCount; i++ {
		b3SetBitCountAndClear(&world.sensorTaskContexts.data[i].eventBits, uint32(sensorCount))
	}

	minRange := 16
	b3StageParallelFor(world, TaskSensors, b3SensorTask, sensorCount, minRange, world)
}

func b3EndSensors(world *b3World) {
	sensorCount := world.sensors.count()
	if sensorCount == 0 {
		return
	}

	bitSet := &world.sensorTaskContexts.data[0].eventBits
	for i := 1; i < world.workerCount; i++ {
		b3InPlaceUnion(bitSet, &world.sensorTaskContexts.data[i].eventBits)
	}

	// Iterate sensors bits and publish events.
	bits := bitSet.bits
	blockCount := bitSet.blockCount

	for k := uint32(0); k < blockCount; k++ {
		word := bits[k]
		for word != 0 {
			ctz := b3CTZ64(word)
			sensorIndex := int(64*k + ctz)

			sensor := &world.sensors.data[sensorIndex]
			sensorShape := &world.shapes.data[sensor.shapeId]
			sensorId := ShapeId{Index1: int32(sensor.shapeId + 1), World0: world.worldId, Generation: sensorShape.generation}

			count1 := sensor.overlaps1.count()
			count2 := sensor.overlaps2.count()
			refs1 := sensor.overlaps1.data
			refs2 := sensor.overlaps2.data

			index1 := 0
			index2 := 0
			for index1 < count1 && index2 < count2 {
				r1 := &refs1[index1]
				r2 := &refs2[index2]
				if r1.shapeId == r2.shapeId {
					if r1.generation < r2.generation {
						visitorId := ShapeId{Index1: int32(r1.shapeId + 1), World0: world.worldId, Generation: r1.generation}
						event := SensorEndTouchEvent{
							SensorShapeId:  sensorId,
							VisitorShapeId: visitorId,
						}
						world.sensorEndEvents[world.endEventArrayIndex].push(event)
						index1 += 1
					} else if r1.generation > r2.generation {
						visitorId := ShapeId{Index1: int32(r2.shapeId + 1), World0: world.worldId, Generation: r2.generation}
						event := SensorBeginTouchEvent{
							SensorShapeId:  sensorId,
							VisitorShapeId: visitorId,
						}
						world.sensorBeginEvents.push(event)
						index2 += 1
					} else {
						// Persisted.
						index1 += 1
						index2 += 1
					}
				} else if r1.shapeId < r2.shapeId {
					visitorId := ShapeId{Index1: int32(r1.shapeId + 1), World0: world.worldId, Generation: r1.generation}
					event := SensorEndTouchEvent{
						SensorShapeId:  sensorId,
						VisitorShapeId: visitorId,
					}
					world.sensorEndEvents[world.endEventArrayIndex].push(event)
					index1 += 1
				} else {
					visitorId := ShapeId{Index1: int32(r2.shapeId + 1), World0: world.worldId, Generation: r2.generation}
					event := SensorBeginTouchEvent{
						SensorShapeId:  sensorId,
						VisitorShapeId: visitorId,
					}
					world.sensorBeginEvents.push(event)
					index2 += 1
				}
			}

			for index1 < count1 {
				r1 := &refs1[index1]
				visitorId := ShapeId{Index1: int32(r1.shapeId + 1), World0: world.worldId, Generation: r1.generation}
				event := SensorEndTouchEvent{
					SensorShapeId:  sensorId,
					VisitorShapeId: visitorId,
				}
				world.sensorEndEvents[world.endEventArrayIndex].push(event)
				index1 += 1
			}

			for index2 < count2 {
				r2 := &refs2[index2]
				visitorId := ShapeId{Index1: int32(r2.shapeId + 1), World0: world.worldId, Generation: r2.generation}
				event := SensorBeginTouchEvent{
					SensorShapeId:  sensorId,
					VisitorShapeId: visitorId,
				}
				world.sensorBeginEvents.push(event)
				index2 += 1
			}

			// Clear the smallest set bit.
			word = word & (word - 1)
		}
	}
}

func b3DestroySensor(world *b3World, sensorShape *b3Shape) {
	sensor := &world.sensors.data[sensorShape.sensorIndex]
	for i := 0; i < sensor.overlaps2.count(); i++ {
		ref := &sensor.overlaps2.data[i]
		event := SensorEndTouchEvent{
			SensorShapeId: ShapeId{
				Index1:     int32(sensorShape.id + 1),
				World0:     world.worldId,
				Generation: sensorShape.generation,
			},
			VisitorShapeId: ShapeId{
				Index1:     int32(ref.shapeId + 1),
				World0:     world.worldId,
				Generation: ref.generation,
			},
		}
		world.sensorEndEvents[world.endEventArrayIndex].push(event)
	}

	// Destroy sensor.
	sensor.hits.destroy()
	sensor.overlaps1.destroy()
	sensor.overlaps2.destroy()

	movedIndex := world.sensors.removeSwap(sensorShape.sensorIndex)
	if movedIndex != NullIndex {
		movedSensor := &world.sensors.data[sensorShape.sensorIndex]
		otherSensorShape := &world.shapes.data[movedSensor.shapeId]
		otherSensorShape.sensorIndex = sensorShape.sensorIndex
	}
}
