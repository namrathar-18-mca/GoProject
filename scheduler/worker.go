// Package scheduler — Worker implementation.
// Each Worker runs in its own goroutine and processes tasks concurrently.
package scheduler

import (
	"fmt"
	"log"
	"math/rand"
	"sync"
	"task-scheduler/models"
	"time"
)

// WorkerStatus describes what a worker is currently doing.
type WorkerStatus string

const (
	WorkerIdle    WorkerStatus = "Idle"
	WorkerBusy    WorkerStatus = "Busy"
	WorkerStopped WorkerStatus = "Stopped"
)

// Worker represents one concurrent task executor.
// Multiple Workers run simultaneously — this is the concurrency in the system.
type Worker struct {
	ID int

	// mu guards status and currentTaskID so the scheduler goroutine and
	// the worker goroutine can read/write them safely.
	mu            sync.RWMutex
	status        WorkerStatus
	currentTaskID string

	taskCh chan *models.Task // buffered(1): scheduler sends task here
	quitCh chan struct{}     // scheduler signals shutdown
	doneCh chan *models.Task // worker reports finished task to scheduler
}

// NewWorker creates a Worker with the given ID.
// doneCh is shared across all workers — they publish completed tasks to it.
func NewWorker(id int, doneCh chan *models.Task) *Worker {
	return &Worker{
		ID:     id,
		status: WorkerIdle,
		taskCh: make(chan *models.Task, 1),
		quitCh: make(chan struct{}),
		doneCh: doneCh,
	}
}

// ---- Thread-safe accessors -----------------------------------------------

// IsIdle reports whether the worker is available for a new task.
func (w *Worker) IsIdle() bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.status == WorkerIdle
}

// GetInfo returns a snapshot of the worker's status and current task.
func (w *Worker) GetInfo() (WorkerStatus, string) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.status, w.currentTaskID
}

func (w *Worker) setBusy(taskID string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.status = WorkerBusy
	w.currentTaskID = taskID
}

func (w *Worker) setIdle() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.status = WorkerIdle
	w.currentTaskID = ""
}

// ---- Lifecycle -----------------------------------------------------------

// Start launches the worker's goroutine.
// The worker blocks on its taskCh waiting for the scheduler to send work.
func (w *Worker) Start() {
	go func() {
		log.Printf("[Worker %d] Started — ready for tasks\n", w.ID)
		for {
			select {
			case task := <-w.taskCh:
				w.executeTask(task)
			case <-w.quitCh:
				w.mu.Lock()
				w.status = WorkerStopped
				w.mu.Unlock()
				log.Printf("[Worker %d] Stopped\n", w.ID)
				return
			}
		}
	}()
}

// Stop signals the worker to finish and exit its goroutine.
func (w *Worker) Stop() {
	close(w.quitCh)
}

// Assign marks the worker busy and sends the task to its goroutine.
// Only the scheduler's dispatch goroutine calls this function.
func (w *Worker) Assign(task *models.Task) {
	w.setBusy(task.ID)
	w.taskCh <- task // non-blocking because channel is buffered(1)
}

// ---- Task execution ------------------------------------------------------

// executeTask simulates processing a task with incremental progress updates.
// It intentionally fails ~10 % of tasks to demonstrate error handling.
func (w *Worker) executeTask(task *models.Task) {
	// Mark the task as running
	now := time.Now()
	task.StartedAt = &now
	task.Status = models.StatusRunning
	task.WorkerID = w.ID
	task.Progress = 0

	log.Printf("[Worker %d] Starting '%s' [Priority=%s, Duration=%ds]\n",
		w.ID, task.Name, task.Priority.String(), task.Duration)

	// Simulate work in 10 equal steps so the frontend can show progress
	const steps = 10
	stepDuration := time.Duration(float64(task.Duration)/float64(steps)*1000) * time.Millisecond

	for step := 1; step <= steps; step++ {
		time.Sleep(stepDuration)
		task.Progress = step * 10
	}

	// Simulate a ~10 % failure rate (for demonstration)
	if rand.Intn(10) == 0 {
		completedAt := time.Now()
		task.CompletedAt = &completedAt
		task.Status = models.StatusFailed
		task.ErrorMsg = fmt.Sprintf("Simulated failure on Worker %d (attempt %d/%d)", w.ID, task.Attempt, task.MaxRetries+1)
		log.Printf("[Worker %d] Task '%s' FAILED\n", w.ID, task.Name)
	} else {
		completedAt := time.Now()
		task.CompletedAt = &completedAt
		task.Status = models.StatusCompleted
		task.Progress = 100
		task.Result = fmt.Sprintf("Processed successfully by Worker %d", w.ID)
		task.ErrorMsg = ""
		log.Printf("[Worker %d] Task '%s' COMPLETED\n", w.ID, task.Name)
	}

	w.setIdle()
	w.doneCh <- task // notify the scheduler
}
