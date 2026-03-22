package scheduler

import (
	"task-scheduler/models"
	"testing"
	"time"
)

func TestSchedulerConcurrentSubmit(t *testing.T) {
	s := NewScheduler(0)

	const goroutines = 10
	const tasksPerGoroutine = 10
	done := make(chan struct{}, goroutines)

	for i := 0; i < goroutines; i++ {
		go func(worker int) {
			for j := 0; j < tasksPerGoroutine; j++ {
				s.Submit(&models.Task{
					Name:       "concurrent",
					Priority:   models.Medium,
					Duration:   1,
					MaxRetries: 0,
				})
			}
			done <- struct{}{}
		}(i)
	}

	for i := 0; i < goroutines; i++ {
		<-done
	}

	stats := s.GetStats()
	expected := goroutines * tasksPerGoroutine
	if stats.TotalSubmitted != expected {
		t.Fatalf("TotalSubmitted = %d, want %d", stats.TotalSubmitted, expected)
	}

	all := s.GetAllTasks()
	if len(all) != expected {
		t.Fatalf("GetAllTasks len = %d, want %d", len(all), expected)
	}
}

func TestSchedulerProcessesQueueConcurrently(t *testing.T) {
	s := NewScheduler(3)
	s.Start()
	defer s.Stop()

	const total = 15
	for i := 0; i < total; i++ {
		s.Submit(&models.Task{
			Name:       "process",
			Priority:   models.Medium,
			Duration:   1,
			MaxRetries: 0,
		})
	}

	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		stats := s.GetStats()
		if stats.TotalCompleted+stats.TotalFailed >= total && stats.TotalPending == 0 && stats.TotalRunning == 0 {
			return
		}
		time.Sleep(120 * time.Millisecond)
	}

	stats := s.GetStats()
	t.Fatalf("timeout waiting for processing; completed=%d failed=%d pending=%d running=%d", stats.TotalCompleted, stats.TotalFailed, stats.TotalPending, stats.TotalRunning)
}
