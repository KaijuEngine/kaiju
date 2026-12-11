// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

func b3RunStepTask(taskContext any) {
	task := taskContext.(*b3StepTask)
	stepContext := task.stepContext

	task.fcn(task.context)

	index := task.taskIndex
	if stepContext.tasks[index].Deferred {
		if stepContext.treePending.Add(-1) == 0 && stepContext.signalSemaphores {
			b3SignalSemaphore(stepContext.treeSemaphore)
		}
	} else {
		if stepContext.pendingCount.Add(-1) == 0 && stepContext.signalSemaphores {
			b3SignalSemaphore(stepContext.batchSemaphore)
		}
	}
}

func b3ResetTaskBatch(stepContext *b3StepContext) {
	stepContext.batchTaskBase = 1
	stepContext.batchTaskCount = 0
	stepContext.joinTree = false
}

func b3AddTask(stepContext *b3StepContext, taskType TaskType, fcn TaskCallback, context any) {
	index := stepContext.batchTaskBase + stepContext.batchTaskCount
	b3Assert(1 <= index && index < b3StepTaskCapacity, "1 <= index && index < b3StepTaskCapacity")

	stepTask := &stepContext.stepTasks[index]
	stepTask.fcn = fcn
	stepTask.context = context
	stepTask.stepContext = stepContext
	stepTask.taskIndex = index

	stepContext.tasks[index] = Task{
		Fcn:      b3RunStepTask,
		Context:  stepTask,
		Type:     taskType,
		Deferred: false,
	}

	stepContext.batchTaskCount += 1
	stepContext.taskCount += 1
}

func b3StageDeferredTask(stepContext *b3StepContext, taskType TaskType, fcn TaskCallback, context any) {
	b3Assert(!stepContext.treeStaged, "stepContext.treeStaged == false")

	stepTask := &stepContext.stepTasks[0]
	stepTask.fcn = fcn
	stepTask.context = context
	stepTask.stepContext = stepContext
	stepTask.taskIndex = 0

	stepContext.tasks[0] = Task{
		Fcn:      b3RunStepTask,
		Context:  stepTask,
		Type:     taskType,
		Deferred: true,
	}

	stepContext.treeStaged = true
	stepContext.taskCount += 1
	stepContext.treePending.Store(1)
}

func b3ParallelForTrampoline(taskContext any) {
	task := taskContext.(*b3ParallelForTask)
	shared := task.shared
	workerIndex := task.workerIndex
	context := shared.context
	callback := shared.callback

	blockCount := shared.blockCount
	blockSize := shared.blockSize
	itemCount := shared.itemCount

	for {
		blockIndex := int(shared.nextBlock.Add(1) - 1)
		if blockIndex >= blockCount {
			break
		}

		start := blockIndex * blockSize
		end := start + blockSize
		if end > itemCount {
			end = itemCount
		}

		callback(start, end, workerIndex, context)
	}
}

func b3StageParallelFor(world *b3World, taskType TaskType, callback b3ParallelForCallback, itemCount int, minRange int, context any) {
	if itemCount <= 0 {
		return
	}

	b3Assert(minRange > 0, "minRange > 0")

	workerCount := world.workerCount
	b3Assert(0 < workerCount && workerCount <= MaxWorkers, "0 < workerCount && workerCount <= MaxWorkers")

	blocksPerWorker := 32
	maxBlockCount := blocksPerWorker * workerCount

	var blockSize int
	var blockCount int
	if itemCount <= minRange*maxBlockCount {
		blockSize = minRange
		blockCount = (itemCount + blockSize - 1) / blockSize
	} else {
		blockSize = (itemCount + maxBlockCount - 1) / maxBlockCount
		blockCount = (itemCount + blockSize - 1) / blockSize
	}
	b3Assert(blockCount >= 1, "blockCount >= 1")
	b3Assert(blockSize*blockCount >= itemCount, "blockSize*blockCount >= itemCount")

	taskCount := workerCount
	if blockCount < taskCount {
		taskCount = blockCount
	}

	stepContext := world.stepContext
	shared := &stepContext.parallelFor
	shared.blockCount = blockCount
	shared.blockSize = blockSize
	shared.itemCount = itemCount
	shared.callback = callback
	shared.context = context
	shared.nextBlock.Store(0)

	for i := 0; i < taskCount; i++ {
		task := &stepContext.parallelTasks[i]
		task.shared = shared
		task.workerIndex = i
		b3AddTask(stepContext, taskType, b3ParallelForTrampoline, task)
	}
}
