// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT
//
// Pure-Go port of src/scheduler.c.

package box3d

import "sync/atomic"

const (
	b3SchedulerFree     int32 = 0
	b3SchedulerPending  int32 = 1
	b3SchedulerClaimed  int32 = 2
	b3SchedulerComplete int32 = 3
)

type b3SchedulerTask struct {
	callback    TaskCallback
	taskContext any
	status      atomic.Int32
}

type b3SchedulerWorkerContext struct {
	scheduler   *b3Scheduler
	threadIndex int
}

type b3Scheduler struct {
	threads        [MaxWorkers]*b3Thread
	workerContexts [MaxWorkers]b3SchedulerWorkerContext
	workerCount    int
	threadCount    int
	tasks          [MaxTasks]b3SchedulerTask
	nextSlot       atomic.Int32
	taskSemaphore  *b3Semaphore
	shutdown       atomic.Int32
}

func b3SchedulerExecuteOne(scheduler *b3Scheduler) bool {
	taskCount := int(scheduler.nextSlot.Load())
	for t := 0; t < taskCount; t++ {
		task := &scheduler.tasks[t]
		if task.status.Load() != b3SchedulerPending {
			continue
		}
		if !task.status.CompareAndSwap(b3SchedulerPending, b3SchedulerClaimed) {
			continue
		}
		task.callback(task.taskContext)
		task.status.Store(b3SchedulerComplete)
		return true
	}
	return false
}

func b3SchedulerWorkerMain(ctx any) {
	workerContext := ctx.(*b3SchedulerWorkerContext)
	scheduler := workerContext.scheduler
	for {
		b3WaitSemaphore(scheduler.taskSemaphore)
		if scheduler.shutdown.Load() != 0 {
			break
		}
		for b3SchedulerExecuteOne(scheduler) {
		}
	}
}

func b3CreateScheduler(workerCount int) *b3Scheduler {
	b3Assert(0 < workerCount && workerCount <= MaxWorkers, "valid workerCount")
	scheduler := &b3Scheduler{
		workerCount:   workerCount,
		threadCount:   workerCount - 1,
		taskSemaphore: b3CreateSemaphore(0),
	}
	for i := 0; i < scheduler.threadCount; i++ {
		scheduler.workerContexts[i] = b3SchedulerWorkerContext{
			scheduler:   scheduler,
			threadIndex: i + 1,
		}
		scheduler.threads[i] = b3CreateThread(b3SchedulerWorkerMain, &scheduler.workerContexts[i], "box3d_worker")
	}
	return scheduler
}

func b3DestroyScheduler(scheduler *b3Scheduler) {
	if scheduler == nil {
		return
	}
	scheduler.shutdown.Store(1)
	for i := 0; i < scheduler.threadCount; i++ {
		b3SignalSemaphore(scheduler.taskSemaphore)
	}
	for i := 0; i < scheduler.threadCount; i++ {
		b3JoinThread(scheduler.threads[i])
		scheduler.threads[i] = nil
	}
	b3DestroySemaphore(scheduler.taskSemaphore)
}

func b3ResetScheduler(scheduler *b3Scheduler) {
	scheduler.nextSlot.Store(0)
}

func b3SchedulerEnqueueTask(task TaskCallback, taskContext any, userContext any, _ TaskType) any {
	scheduler := userContext.(*b3Scheduler)
	slot := int(scheduler.nextSlot.Add(1) - 1)
	b3Assert(slot < MaxTasks, "slot < MaxTasks")
	schedulerTask := &scheduler.tasks[slot]
	schedulerTask.callback = task
	schedulerTask.taskContext = taskContext
	schedulerTask.status.Store(b3SchedulerPending)
	b3SignalSemaphore(scheduler.taskSemaphore)
	return schedulerTask
}

func b3SchedulerFinishTask(userTask any, userContext any) {
	if userTask == nil {
		return
	}
	scheduler := userContext.(*b3Scheduler)
	waitTask := userTask.(*b3SchedulerTask)
	for waitTask.status.Load() != b3SchedulerComplete {
		if !b3SchedulerExecuteOne(scheduler) {
			Yield()
		}
	}
}
