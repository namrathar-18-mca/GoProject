package scheduler

import (
	"container/heap"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"task-scheduler/models"
	"time"
)

// schedulerSnapshot is the persisted JSON shape for restoring scheduler state.
type schedulerSnapshot struct {
	Version        int            `json:"version"`
	SavedAt        time.Time      `json:"saved_at"`
	LastID         int64          `json:"last_id"`
	Paused         bool           `json:"paused"`
	TotalSubmitted int            `json:"total_submitted"`
	TotalCompleted int            `json:"total_completed"`
	TotalFailed    int            `json:"total_failed"`
	TotalRetried   int            `json:"total_retried"`
	Tasks          []*models.Task `json:"tasks"`
}

// EnablePersistence loads existing scheduler state from JSON and enables auto-save.
func (s *Scheduler) EnablePersistence(filePath string) error {
	cleanPath := strings.TrimSpace(filePath)
	if cleanPath == "" {
		return nil
	}

	s.persistMu.Lock()
	s.persistPath = cleanPath
	s.persistMu.Unlock()

	return s.loadFromDisk()
}

func (s *Scheduler) loadFromDisk() error {
	s.persistMu.Lock()
	path := s.persistPath
	s.persistMu.Unlock()

	if strings.TrimSpace(path) == "" {
		return nil
	}

	payload, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read persistence file: %w", err)
	}

	var snapshot schedulerSnapshot
	if err := json.Unmarshal(payload, &snapshot); err != nil {
		return fmt.Errorf("decode persistence file: %w", err)
	}

	s.applySnapshot(snapshot)
	return nil
}

func (s *Scheduler) applySnapshot(snapshot schedulerSnapshot) {
	tasksMap := make(map[string]*models.Task, len(snapshot.Tasks))
	pendingQueue := NewPriorityQueue()

	maxID := snapshot.LastID
	derivedCompleted := 0
	derivedFailed := 0

	for _, saved := range snapshot.Tasks {
		if saved == nil || strings.TrimSpace(saved.ID) == "" {
			continue
		}

		taskCopy := *saved
		if saved.Tags != nil {
			taskCopy.Tags = append([]string(nil), saved.Tags...)
		}

		if taskCopy.Priority < models.Low || taskCopy.Priority > models.Critical {
			taskCopy.Priority = models.Medium
		}
		taskCopy.PriorityName = taskCopy.Priority.String()
		if taskCopy.Attempt <= 0 {
			taskCopy.Attempt = 1
		}

		// Running tasks cannot be resumed directly after restart.
		if taskCopy.Status == models.StatusRunning {
			taskCopy.Status = models.StatusPending
			taskCopy.Progress = 0
			taskCopy.WorkerID = 0
			taskCopy.StartedAt = nil
			taskCopy.CompletedAt = nil
			taskCopy.Result = ""
			taskCopy.ErrorMsg = ""
		}

		taskRef := taskCopy
		tasksMap[taskRef.ID] = &taskRef

		if taskRef.Status == models.StatusPending {
			heap.Push(pendingQueue, &taskRef)
		}
		if taskRef.Status == models.StatusCompleted {
			derivedCompleted++
		}
		if taskRef.Status == models.StatusFailed {
			derivedFailed++
		}

		if n, ok := parseTaskCounter(taskRef.ID); ok && n > maxID {
			maxID = n
		}
	}

	derivedSubmitted := len(tasksMap)
	totalSubmitted := snapshot.TotalSubmitted
	if totalSubmitted < derivedSubmitted {
		totalSubmitted = derivedSubmitted
	}
	totalCompleted := snapshot.TotalCompleted
	if totalCompleted < derivedCompleted {
		totalCompleted = derivedCompleted
	}
	totalFailed := snapshot.TotalFailed
	if totalFailed < derivedFailed {
		totalFailed = derivedFailed
	}
	totalRetried := snapshot.TotalRetried
	if totalRetried < 0 {
		totalRetried = 0
	}

	s.mu.Lock()
	s.tasks = tasksMap
	s.queue = pendingQueue
	s.paused = snapshot.Paused
	s.mu.Unlock()

	atomic.StoreInt64(&s.totalSubmitted, int64(totalSubmitted))
	atomic.StoreInt64(&s.totalCompleted, int64(totalCompleted))
	atomic.StoreInt64(&s.totalFailed, int64(totalFailed))
	atomic.StoreInt64(&s.totalRetried, int64(totalRetried))
	if maxID < 0 {
		maxID = 0
	}
	atomic.StoreInt64(&idCounter, maxID)
}

func (s *Scheduler) snapshotForPersistence() schedulerSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()

	tasks := make([]*models.Task, 0, len(s.tasks))
	for _, task := range s.tasks {
		taskCopy := *task
		if task.Tags != nil {
			taskCopy.Tags = append([]string(nil), task.Tags...)
		}
		tasks = append(tasks, &taskCopy)
	}

	sort.Slice(tasks, func(i, j int) bool {
		if tasks[i].CreatedAt.Equal(tasks[j].CreatedAt) {
			return tasks[i].ID < tasks[j].ID
		}
		return tasks[i].CreatedAt.Before(tasks[j].CreatedAt)
	})

	return schedulerSnapshot{
		Version:        1,
		SavedAt:        time.Now().UTC(),
		LastID:         atomic.LoadInt64(&idCounter),
		Paused:         s.paused,
		TotalSubmitted: int(atomic.LoadInt64(&s.totalSubmitted)),
		TotalCompleted: int(atomic.LoadInt64(&s.totalCompleted)),
		TotalFailed:    int(atomic.LoadInt64(&s.totalFailed)),
		TotalRetried:   int(atomic.LoadInt64(&s.totalRetried)),
		Tasks:          tasks,
	}
}

func (s *Scheduler) persistToDisk() error {
	snapshot := s.snapshotForPersistence()
	payload, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return fmt.Errorf("encode persistence snapshot: %w", err)
	}

	s.persistMu.Lock()
	defer s.persistMu.Unlock()

	path := strings.TrimSpace(s.persistPath)
	if path == "" {
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("prepare persistence directory: %w", err)
	}

	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, payload, 0o644); err != nil {
		return fmt.Errorf("write persistence temp file: %w", err)
	}

	_ = os.Remove(path)
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("replace persistence file: %w", err)
	}

	return nil
}

func parseTaskCounter(taskID string) (int64, bool) {
	if !strings.HasPrefix(taskID, "task-") {
		return 0, false
	}

	n, err := strconv.ParseInt(strings.TrimPrefix(taskID, "task-"), 10, 64)
	if err != nil || n < 0 {
		return 0, false
	}

	return n, true
}
