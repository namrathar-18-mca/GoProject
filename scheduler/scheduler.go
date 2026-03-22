// Package scheduler — the central Scheduler that owns workers and the queue.
package scheduler

import (
	"container/heap"
	"fmt"
	"log"
	"math"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"task-scheduler/models"
	"time"
)

// -----------------------------------------------------------------------
// Supporting types returned by the API
// -----------------------------------------------------------------------

// Stats is a summary of task counts by state.
type Stats struct {
	TotalSubmitted int  `json:"total_submitted"`
	TotalPending   int  `json:"total_pending"`
	TotalRunning   int  `json:"total_running"`
	TotalCompleted int  `json:"total_completed"`
	TotalFailed    int  `json:"total_failed"`
	TotalRetried   int  `json:"total_retried"`
	QueueDepth     int  `json:"queue_depth"`
	Paused         bool `json:"paused"`
}

// WorkerInfo is the API view of a single worker.
type WorkerInfo struct {
	ID            int          `json:"id"`
	Status        WorkerStatus `json:"status"`
	CurrentTaskID string       `json:"current_task_id,omitempty"`
}

// StatusMetric captures task volume by status.
type StatusMetric struct {
	Status string `json:"status"`
	Count  int    `json:"count"`
}

// PriorityMetric captures task volume and performance by priority.
type PriorityMetric struct {
	Priority            int     `json:"priority"`
	PriorityName        string  `json:"priority_name"`
	Count               int     `json:"count"`
	AvgExecutionSeconds float64 `json:"avg_execution_seconds"`
}

// WorkerPerformance captures workload and reliability by worker.
type WorkerPerformance struct {
	WorkerID            int     `json:"worker_id"`
	Status              string  `json:"status"`
	CurrentTaskID       string  `json:"current_task_id,omitempty"`
	Handled             int     `json:"handled"`
	Completed           int     `json:"completed"`
	Failed              int     `json:"failed"`
	SuccessRate         float64 `json:"success_rate"`
	AvgExecutionSeconds float64 `json:"avg_execution_seconds"`
	UtilizationScore    float64 `json:"utilization_score"`
}

// EntityCount is used for top customers/products style cards.
type EntityCount struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}

// TimelineBucket aggregates activity by minute.
type TimelineBucket struct {
	Minute    string `json:"minute"`
	Submitted int    `json:"submitted"`
	Completed int    `json:"completed"`
	Failed    int    `json:"failed"`
}

// AnalyticsOverview is a richer operational summary for admin dashboards.
type AnalyticsOverview struct {
	GeneratedAt            time.Time           `json:"generated_at"`
	WindowMinutes          int                 `json:"window_minutes"`
	Totals                 Stats               `json:"totals"`
	WorkerCount            int                 `json:"worker_count"`
	SuccessRate            float64             `json:"success_rate"`
	FailureRate            float64             `json:"failure_rate"`
	RetryRate              float64             `json:"retry_rate"`
	BacklogPressure        float64             `json:"backlog_pressure"`
	OldestPendingAgeSecond float64             `json:"oldest_pending_age_seconds"`
	AvgQueueWaitSeconds    float64             `json:"avg_queue_wait_seconds"`
	AvgExecutionSeconds    float64             `json:"avg_execution_seconds"`
	P95ExecutionSeconds    float64             `json:"p95_execution_seconds"`
	AvgCycleSeconds        float64             `json:"avg_cycle_seconds"`
	StatusDistribution     []StatusMetric      `json:"status_distribution"`
	PriorityDistribution   []PriorityMetric    `json:"priority_distribution"`
	WorkerPerformance      []WorkerPerformance `json:"worker_performance"`
	TopCustomers           []EntityCount       `json:"top_customers"`
	TopProducts            []EntityCount       `json:"top_products"`
	Timeline               []TimelineBucket    `json:"timeline"`
}

// -----------------------------------------------------------------------
// Scheduler
// -----------------------------------------------------------------------

// Scheduler orchestrates task submission, prioritisation, and dispatch.
//
// Architecture:
//   - A max-heap priority queue holds pending tasks.
//   - N Worker goroutines execute tasks concurrently.
//   - A single dispatch goroutine matches idle workers with the
//     highest-priority pending task every 100 ms.
//   - Completed tasks are reported back via doneCh.
type Scheduler struct {
	mu      sync.RWMutex
	tasks   map[string]*models.Task // all known tasks (keyed by ID)
	queue   *PriorityQueue          // pending tasks, highest priority first
	workers []*Worker
	paused  bool

	persistPath string
	persistMu   sync.Mutex

	addTaskCh chan *models.Task // Submit() → dispatch loop
	doneCh    chan *models.Task // worker → dispatch loop (results)
	stopCh    chan struct{}     // shutdown signal

	totalSubmitted int64 // atomic counter (safe without mu)
	totalCompleted int64 // atomic counter
	totalFailed    int64 // atomic counter
	totalRetried   int64 // atomic counter
}

// NewScheduler creates a Scheduler with workerCount concurrent workers.
func NewScheduler(workerCount int) *Scheduler {
	s := &Scheduler{
		tasks:     make(map[string]*models.Task),
		queue:     NewPriorityQueue(),
		addTaskCh: make(chan *models.Task, 200),
		doneCh:    make(chan *models.Task, 200),
		stopCh:    make(chan struct{}),
	}

	s.workers = make([]*Worker, workerCount)
	for i := range s.workers {
		s.workers[i] = NewWorker(i+1, s.doneCh)
	}
	return s
}

// Start launches all workers and the dispatch goroutine.
func (s *Scheduler) Start() {
	for _, w := range s.workers {
		w.Start()
	}
	go s.dispatchLoop()
	log.Printf("[Scheduler] Started with %d workers\n", len(s.workers))
}

// Stop gracefully shuts down the scheduler and all workers.
func (s *Scheduler) Stop() {
	if err := s.persistToDisk(); err != nil {
		log.Printf("[Scheduler] Persist on stop failed: %v\n", err)
	}
	close(s.stopCh)
	for _, w := range s.workers {
		w.Stop()
	}
	log.Println("[Scheduler] Stopped")
}

// -----------------------------------------------------------------------
// Public API — called by HTTP handlers
// -----------------------------------------------------------------------

// Submit validates and enqueues a new task.
// The task is assigned a unique ID and its Status is set to Pending.
func (s *Scheduler) Submit(task *models.Task) {
	if task.MaxRetries < 0 {
		task.MaxRetries = 0
	}
	if task.MaxRetries > 5 {
		task.MaxRetries = 5
	}
	if task.Attempt <= 0 {
		task.Attempt = 1
	}

	task.ID = generateID()
	task.Status = models.StatusPending
	task.PriorityName = task.Priority.String()
	task.CreatedAt = time.Now()
	task.Progress = 0
	task.WorkerID = 0
	task.StartedAt = nil
	task.CompletedAt = nil
	task.Result = ""
	task.ErrorMsg = ""

	s.mu.Lock()
	s.tasks[task.ID] = task
	s.mu.Unlock()

	atomic.AddInt64(&s.totalSubmitted, 1)
	if err := s.persistToDisk(); err != nil {
		log.Printf("[Scheduler] Persist submit failed: %v\n", err)
	}
	s.addTaskCh <- task
	log.Printf("[Scheduler] Submitted '%s' [ID=%s, Priority=%s]\n",
		task.Name, task.ID, task.Priority.String())
}

// GetTask returns a single task by ID (nil, false if not found).
func (s *Scheduler) GetTask(id string) (*models.Task, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	task, ok := s.tasks[id]
	return task, ok
}

// GetAllTasks returns a snapshot of every known task.
func (s *Scheduler) GetAllTasks() []*models.Task {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := make([]*models.Task, 0, len(s.tasks))
	for _, t := range s.tasks {
		list = append(list, t)
	}
	return list
}

// DeleteTask removes a Pending or Completed/Failed task.
// Returns an error if the task is currently Running.
func (s *Scheduler) DeleteTask(id string) error {
	s.mu.Lock()

	task, ok := s.tasks[id]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("task %q not found", id)
	}
	if task.Status == models.StatusRunning {
		s.mu.Unlock()
		return fmt.Errorf("task %q is currently running and cannot be deleted", id)
	}
	delete(s.tasks, id)
	s.mu.Unlock()

	if err := s.persistToDisk(); err != nil {
		log.Printf("[Scheduler] Persist delete failed: %v\n", err)
	}
	return nil
}

// AssignTask pins a pending task to a specific worker.
func (s *Scheduler) AssignTask(id string, workerID int, assignedBy string) error {
	if workerID <= 0 || workerID > len(s.workers) {
		return fmt.Errorf("worker %d not found", workerID)
	}

	s.mu.Lock()

	task, ok := s.tasks[id]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("task %q not found", id)
	}
	if task.Status != models.StatusPending {
		s.mu.Unlock()
		return fmt.Errorf("task %q is %s; only pending tasks can be assigned", id, task.Status)
	}

	task.PreferredWorkerID = workerID
	task.AssignedBy = assignedBy
	s.mu.Unlock()

	if err := s.persistToDisk(); err != nil {
		log.Printf("[Scheduler] Persist assign failed: %v\n", err)
	}
	return nil
}

// RetryTask clones an existing task and re-submits it as a fresh task.
func (s *Scheduler) RetryTask(id string) (*models.Task, error) {
	s.mu.RLock()
	src, ok := s.tasks[id]
	if !ok {
		s.mu.RUnlock()
		return nil, fmt.Errorf("task %q not found", id)
	}
	if src.Status == models.StatusRunning {
		s.mu.RUnlock()
		return nil, fmt.Errorf("task %q is currently running", id)
	}
	retryTask := &models.Task{
		Name:        src.Name,
		Description: src.Description,
		Tags:        append([]string(nil), src.Tags...),
		Priority:    src.Priority,
		Duration:    src.Duration,
		MaxRetries:  src.MaxRetries,
		RetriedFrom: src.ID,
	}
	s.mu.RUnlock()

	s.Submit(retryTask)
	return retryTask, nil
}

// CloneTask creates a duplicate of a task definition and queues it.
func (s *Scheduler) CloneTask(id string) (*models.Task, error) {
	s.mu.RLock()
	src, ok := s.tasks[id]
	if !ok {
		s.mu.RUnlock()
		return nil, fmt.Errorf("task %q not found", id)
	}
	clone := &models.Task{
		Name:        fmt.Sprintf("%s (clone)", src.Name),
		Description: src.Description,
		Tags:        append([]string(nil), src.Tags...),
		Priority:    src.Priority,
		Duration:    src.Duration,
		MaxRetries:  src.MaxRetries,
	}
	s.mu.RUnlock()

	s.Submit(clone)
	return clone, nil
}

// Pause temporarily halts dispatching from queue to workers.
func (s *Scheduler) Pause() {
	s.mu.Lock()
	s.paused = true
	s.mu.Unlock()
	if err := s.persistToDisk(); err != nil {
		log.Printf("[Scheduler] Persist pause failed: %v\n", err)
	}
}

// Resume re-enables dispatching and immediately fills idle workers.
func (s *Scheduler) Resume() {
	s.mu.Lock()
	s.paused = false
	s.mu.Unlock()
	if err := s.persistToDisk(); err != nil {
		log.Printf("[Scheduler] Persist resume failed: %v\n", err)
	}
	s.tryDispatch()
}

// IsPaused returns whether dispatching is currently paused.
func (s *Scheduler) IsPaused() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.paused
}

// GetStats returns live counts of tasks grouped by status.
func (s *Scheduler) GetStats() Stats {
	s.mu.RLock()
	defer s.mu.RUnlock()

	stats := Stats{
		TotalSubmitted: int(atomic.LoadInt64(&s.totalSubmitted)),
		TotalCompleted: int(atomic.LoadInt64(&s.totalCompleted)),
		TotalFailed:    int(atomic.LoadInt64(&s.totalFailed)),
		TotalRetried:   int(atomic.LoadInt64(&s.totalRetried)),
		QueueDepth:     s.queue.Len(),
		Paused:         s.paused,
	}
	for _, t := range s.tasks {
		switch t.Status {
		case models.StatusPending:
			stats.TotalPending++
		case models.StatusRunning:
			stats.TotalRunning++
		}
	}
	return stats
}

// GetWorkers returns a status snapshot of every worker.
func (s *Scheduler) GetWorkers() []WorkerInfo {
	infos := make([]WorkerInfo, len(s.workers))
	for i, w := range s.workers {
		status, taskID := w.GetInfo()
		infos[i] = WorkerInfo{ID: w.ID, Status: status, CurrentTaskID: taskID}
	}
	return infos
}

// SetTaskPriority updates priority for a pending task and reorders the queue.
func (s *Scheduler) SetTaskPriority(id string, priority models.Priority, changedBy string) (*models.Task, error) {
	if priority < models.Low || priority > models.Critical {
		return nil, fmt.Errorf("priority must be between 1 and 4")
	}

	s.mu.Lock()

	task, ok := s.tasks[id]
	if !ok {
		s.mu.Unlock()
		return nil, fmt.Errorf("task %q not found", id)
	}
	if task.Status != models.StatusPending {
		s.mu.Unlock()
		return nil, fmt.Errorf("task %q is %s; only pending tasks can be reprioritized", id, task.Status)
	}

	task.Priority = priority
	task.PriorityName = priority.String()
	if changedBy != "" {
		task.AssignedBy = changedBy
	}
	heap.Init(s.queue)
	s.mu.Unlock()

	if err := s.persistToDisk(); err != nil {
		log.Printf("[Scheduler] Persist reprioritize failed: %v\n", err)
	}
	return task, nil
}

// BulkAssignPending assigns up to limit pending tasks to one worker.
func (s *Scheduler) BulkAssignPending(workerID int, limit int, assignedBy string) ([]*models.Task, error) {
	if workerID <= 0 || workerID > len(s.workers) {
		return nil, fmt.Errorf("worker %d not found", workerID)
	}
	if limit <= 0 {
		limit = 1
	}
	if limit > 100 {
		limit = 100
	}

	s.mu.Lock()

	pending := make([]*models.Task, 0, len(s.tasks))
	for _, task := range s.tasks {
		if task.Status != models.StatusPending {
			continue
		}
		pending = append(pending, task)
	}

	sort.Slice(pending, func(i, j int) bool {
		if pending[i].Priority == pending[j].Priority {
			return pending[i].CreatedAt.Before(pending[j].CreatedAt)
		}
		return pending[i].Priority > pending[j].Priority
	})

	assigned := make([]*models.Task, 0, minInt(limit, len(pending)))
	for i := 0; i < len(pending) && len(assigned) < limit; i++ {
		task := pending[i]
		task.PreferredWorkerID = workerID
		task.AssignedBy = assignedBy
		assigned = append(assigned, task)
	}
	s.mu.Unlock()

	if err := s.persistToDisk(); err != nil {
		log.Printf("[Scheduler] Persist bulk assign failed: %v\n", err)
	}

	return assigned, nil
}

// AnalyticsOverview returns advanced runtime analytics for operations dashboards.
func (s *Scheduler) AnalyticsOverview(windowMinutes int) AnalyticsOverview {
	if windowMinutes <= 0 {
		windowMinutes = 30
	}

	stats := s.GetStats()
	workers := s.GetWorkers()
	now := time.Now()
	windowStart := now.Add(-time.Duration(windowMinutes) * time.Minute)

	s.mu.RLock()
	tasks := make([]*models.Task, 0, len(s.tasks))
	for _, t := range s.tasks {
		tasks = append(tasks, t)
	}
	s.mu.RUnlock()

	statusCount := map[string]int{
		string(models.StatusPending):   0,
		string(models.StatusRunning):   0,
		string(models.StatusCompleted): 0,
		string(models.StatusFailed):    0,
	}

	priorityCount := map[int]int{1: 0, 2: 0, 3: 0, 4: 0}
	priorityExecSum := map[int]float64{1: 0, 2: 0, 3: 0, 4: 0}
	priorityExecN := map[int]int{1: 0, 2: 0, 3: 0, 4: 0}

	workerHandled := map[int]int{}
	workerCompleted := map[int]int{}
	workerFailed := map[int]int{}
	workerExecSum := map[int]float64{}
	workerExecN := map[int]int{}

	customerCount := map[string]int{}
	productCount := map[string]int{}
	timeline := map[string]*TimelineBucket{}

	var queueWaitSum float64
	var queueWaitN int
	var execDurations []float64
	var cycleSum float64
	var cycleN int
	var oldestPendingAge float64

	for _, t := range tasks {
		statusCount[string(t.Status)]++
		priorityKey := int(t.Priority)
		if priorityKey < 1 || priorityKey > 4 {
			priorityKey = 1
		}
		priorityCount[priorityKey]++

		if t.CustomerEmail != "" {
			customerCount[strings.ToLower(strings.TrimSpace(t.CustomerEmail))]++
		}
		if t.ProductName != "" {
			productCount[strings.TrimSpace(t.ProductName)]++
		}

		if t.Status == models.StatusPending {
			age := now.Sub(t.CreatedAt).Seconds()
			if age > oldestPendingAge {
				oldestPendingAge = age
			}
		}

		if !t.CreatedAt.IsZero() && t.CreatedAt.After(windowStart) {
			bucket := bucketForMinute(timeline, t.CreatedAt)
			bucket.Submitted++
		}

		if t.StartedAt != nil {
			wait := t.StartedAt.Sub(t.CreatedAt).Seconds()
			if wait >= 0 {
				queueWaitSum += wait
				queueWaitN++
			}
		}

		if t.StartedAt != nil && t.CompletedAt != nil {
			exec := t.CompletedAt.Sub(*t.StartedAt).Seconds()
			if exec >= 0 {
				execDurations = append(execDurations, exec)
				priorityExecSum[priorityKey] += exec
				priorityExecN[priorityKey]++
				if t.WorkerID > 0 {
					workerExecSum[t.WorkerID] += exec
					workerExecN[t.WorkerID]++
				}
			}

			cycle := t.CompletedAt.Sub(t.CreatedAt).Seconds()
			if cycle >= 0 {
				cycleSum += cycle
				cycleN++
			}
		}

		if t.WorkerID > 0 {
			workerHandled[t.WorkerID]++
			if t.Status == models.StatusCompleted {
				workerCompleted[t.WorkerID]++
			}
			if t.Status == models.StatusFailed {
				workerFailed[t.WorkerID]++
			}
		}

		if t.CompletedAt != nil && t.CompletedAt.After(windowStart) {
			bucket := bucketForMinute(timeline, *t.CompletedAt)
			if t.Status == models.StatusCompleted {
				bucket.Completed++
			} else if t.Status == models.StatusFailed {
				bucket.Failed++
			}
		}
	}

	statusDistribution := []StatusMetric{
		{Status: string(models.StatusPending), Count: statusCount[string(models.StatusPending)]},
		{Status: string(models.StatusRunning), Count: statusCount[string(models.StatusRunning)]},
		{Status: string(models.StatusCompleted), Count: statusCount[string(models.StatusCompleted)]},
		{Status: string(models.StatusFailed), Count: statusCount[string(models.StatusFailed)]},
	}

	priorityDistribution := make([]PriorityMetric, 0, 4)
	for p := 1; p <= 4; p++ {
		avg := 0.0
		if priorityExecN[p] > 0 {
			avg = priorityExecSum[p] / float64(priorityExecN[p])
		}
		priorityDistribution = append(priorityDistribution, PriorityMetric{
			Priority:            p,
			PriorityName:        models.Priority(p).String(),
			Count:               priorityCount[p],
			AvgExecutionSeconds: round2(avg),
		})
	}

	workerPerformance := make([]WorkerPerformance, 0, len(workers))
	for _, w := range workers {
		handled := workerHandled[w.ID]
		completed := workerCompleted[w.ID]
		failed := workerFailed[w.ID]
		avgExec := 0.0
		if workerExecN[w.ID] > 0 {
			avgExec = workerExecSum[w.ID] / float64(workerExecN[w.ID])
		}
		successRate := 0.0
		if handled > 0 {
			successRate = (float64(completed) / float64(handled)) * 100
		}
		utilization := 0.0
		if stats.TotalSubmitted > 0 {
			utilization = (float64(handled) / float64(stats.TotalSubmitted)) * 100
		}
		workerPerformance = append(workerPerformance, WorkerPerformance{
			WorkerID:            w.ID,
			Status:              string(w.Status),
			CurrentTaskID:       w.CurrentTaskID,
			Handled:             handled,
			Completed:           completed,
			Failed:              failed,
			SuccessRate:         round2(successRate),
			AvgExecutionSeconds: round2(avgExec),
			UtilizationScore:    round2(utilization),
		})
	}

	avgWait := 0.0
	if queueWaitN > 0 {
		avgWait = queueWaitSum / float64(queueWaitN)
	}

	avgExec := 0.0
	if len(execDurations) > 0 {
		totalExec := 0.0
		for _, v := range execDurations {
			totalExec += v
		}
		avgExec = totalExec / float64(len(execDurations))
	}

	avgCycle := 0.0
	if cycleN > 0 {
		avgCycle = cycleSum / float64(cycleN)
	}

	sort.Float64s(execDurations)
	p95Exec := percentile(execDurations, 95)

	completedFailed := stats.TotalCompleted + stats.TotalFailed
	successRate := 0.0
	failureRate := 0.0
	if completedFailed > 0 {
		successRate = (float64(stats.TotalCompleted) / float64(completedFailed)) * 100
		failureRate = (float64(stats.TotalFailed) / float64(completedFailed)) * 100
	}

	retryRate := 0.0
	if stats.TotalSubmitted > 0 {
		retryRate = (float64(stats.TotalRetried) / float64(stats.TotalSubmitted)) * 100
	}

	backlogPressure := 0.0
	if len(workers) > 0 {
		backlogPressure = float64(stats.TotalPending) / float64(len(workers))
	}

	return AnalyticsOverview{
		GeneratedAt:            now,
		WindowMinutes:          windowMinutes,
		Totals:                 stats,
		WorkerCount:            len(workers),
		SuccessRate:            round2(successRate),
		FailureRate:            round2(failureRate),
		RetryRate:              round2(retryRate),
		BacklogPressure:        round2(backlogPressure),
		OldestPendingAgeSecond: round2(oldestPendingAge),
		AvgQueueWaitSeconds:    round2(avgWait),
		AvgExecutionSeconds:    round2(avgExec),
		P95ExecutionSeconds:    round2(p95Exec),
		AvgCycleSeconds:        round2(avgCycle),
		StatusDistribution:     statusDistribution,
		PriorityDistribution:   priorityDistribution,
		WorkerPerformance:      workerPerformance,
		TopCustomers:           topCounts(customerCount, 6),
		TopProducts:            topCounts(productCount, 6),
		Timeline:               orderedTimeline(windowStart, now, timeline),
	}
}

// AnalyticsInsights derives operational recommendations from live analytics.
func (s *Scheduler) AnalyticsInsights() []string {
	overview := s.AnalyticsOverview(30)
	insights := make([]string, 0, 6)

	if overview.BacklogPressure > 3 {
		insights = append(insights, "Backlog pressure is high; consider adding workers or reducing task duration.")
	}
	if overview.FailureRate >= 20 {
		insights = append(insights, "Failure rate is elevated; inspect failing tasks and reduce risky retries.")
	}
	if overview.AvgQueueWaitSeconds > 20 {
		insights = append(insights, "Average queue wait is high; reprioritize pending critical orders.")
	}
	if overview.Totals.Paused {
		insights = append(insights, "Scheduler is paused; no new tasks are being dispatched.")
	}
	if len(overview.TopProducts) > 0 {
		insights = append(insights, fmt.Sprintf("Top active product right now: %s", overview.TopProducts[0].Label))
	}
	if len(insights) == 0 {
		insights = append(insights, "System health is stable with no immediate bottlenecks detected.")
	}

	return insights
}

// -----------------------------------------------------------------------
// Internal dispatch loop
// -----------------------------------------------------------------------

// dispatchLoop is the heart of the scheduler.
// It runs in a dedicated goroutine and is the ONLY goroutine that
// reads/writes the priority queue, which avoids queue-level locking.
func (s *Scheduler) dispatchLoop() {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		// New task submitted by the API
		case task := <-s.addTaskCh:
			s.mu.Lock()
			heap.Push(s.queue, task)
			s.mu.Unlock()
			s.tryDispatch() // try to assign immediately

		// Worker finished a task
		case completed := <-s.doneCh:
			if completed.Status == models.StatusCompleted {
				atomic.AddInt64(&s.totalCompleted, 1)
			} else if !s.retryIfEligible(completed) {
				atomic.AddInt64(&s.totalFailed, 1)
			}
			if err := s.persistToDisk(); err != nil {
				log.Printf("[Scheduler] Persist completion failed: %v\n", err)
			}
			s.tryDispatch() // a worker just became idle — assign next task

		// Periodic sweep to catch any idle worker / queued task combos
		case <-ticker.C:
			s.tryDispatch()

		// Shutdown
		case <-s.stopCh:
			return
		}
	}
}

// tryDispatch scans workers for idle slots and pops the highest-priority
// pending tasks from the queue to fill them.
func (s *Scheduler) tryDispatch() {
	if s.IsPaused() {
		return
	}

	for _, worker := range s.workers {
		if !worker.IsIdle() {
			continue
		}

		task := s.popDispatchableTask(worker.ID)
		if task == nil {
			continue
		}

		worker.Assign(task) // marks worker busy + sends task to goroutine
	}
}

// popDispatchableTask returns the highest-priority task that can be handled by
// this worker, while preserving the queue.
func (s *Scheduler) popDispatchableTask(workerID int) *models.Task {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.queue.Len() == 0 {
		return nil
	}

	skipped := make([]*models.Task, 0, s.queue.Len())
	var selected *models.Task

	for s.queue.Len() > 0 {
		t := heap.Pop(s.queue).(*models.Task)
		if t.PreferredWorkerID == 0 || t.PreferredWorkerID == workerID {
			selected = t
			break
		}
		skipped = append(skipped, t)
	}

	for _, t := range skipped {
		heap.Push(s.queue, t)
	}

	return selected
}

// retryIfEligible re-queues a failed task when retry budget remains.
// Returns true when the task was re-queued instead of marked failed.
func (s *Scheduler) retryIfEligible(task *models.Task) bool {
	if task.Status != models.StatusFailed || task.Attempt > task.MaxRetries {
		return false
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	failedAttempt := task.Attempt
	task.Attempt = failedAttempt + 1
	task.Status = models.StatusPending
	task.Progress = 0
	task.WorkerID = 0
	task.StartedAt = nil
	task.CompletedAt = nil
	task.Result = ""
	task.ErrorMsg = ""

	if task.Priority < models.Critical {
		task.Priority++
		task.PriorityName = task.Priority.String()
	}

	heap.Push(s.queue, task)
	atomic.AddInt64(&s.totalRetried, 1)
	log.Printf("[Scheduler] Auto-retry queued for %s (attempt %d/%d)\n", task.ID, task.Attempt, task.MaxRetries+1)
	return true
}

// -----------------------------------------------------------------------
// Helpers
// -----------------------------------------------------------------------

// generateID produces a unique task identifier using a nanosecond timestamp.
var idCounter int64

func generateID() string {
	n := atomic.AddInt64(&idCounter, 1)
	return fmt.Sprintf("task-%04d", n)
}

func minInt(a int, b int) int {
	if a < b {
		return a
	}
	return b
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	if p <= 0 {
		return sorted[0]
	}
	if p >= 100 {
		return sorted[len(sorted)-1]
	}
	rank := (p / 100.0) * float64(len(sorted)-1)
	lo := int(math.Floor(rank))
	hi := int(math.Ceil(rank))
	if lo == hi {
		return sorted[lo]
	}
	weight := rank - float64(lo)
	return sorted[lo]*(1-weight) + sorted[hi]*weight
}

func bucketForMinute(index map[string]*TimelineBucket, at time.Time) *TimelineBucket {
	key := at.Truncate(time.Minute).Format(time.RFC3339)
	bucket, ok := index[key]
	if ok {
		return bucket
	}
	bucket = &TimelineBucket{Minute: key}
	index[key] = bucket
	return bucket
}

func orderedTimeline(start time.Time, end time.Time, data map[string]*TimelineBucket) []TimelineBucket {
	if end.Before(start) {
		return nil
	}
	out := make([]TimelineBucket, 0)
	for t := start.Truncate(time.Minute); !t.After(end); t = t.Add(time.Minute) {
		key := t.Format(time.RFC3339)
		if bucket, ok := data[key]; ok {
			out = append(out, *bucket)
			continue
		}
		out = append(out, TimelineBucket{Minute: key})
	}
	return out
}

func topCounts(source map[string]int, limit int) []EntityCount {
	items := make([]EntityCount, 0, len(source))
	for label, count := range source {
		if strings.TrimSpace(label) == "" {
			continue
		}
		items = append(items, EntityCount{Label: label, Count: count})
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].Count == items[j].Count {
			return items[i].Label < items[j].Label
		}
		return items[i].Count > items[j].Count
	})

	if limit > 0 && len(items) > limit {
		return items[:limit]
	}
	return items
}
