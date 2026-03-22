package unit5

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// ConcurrentSquares demonstrates WaitGroup + goroutines + mutex.
func ConcurrentSquares(values []int) []int {
	out := make([]int, len(values))
	var wg sync.WaitGroup
	var mu sync.Mutex

	for i, v := range values {
		wg.Add(1)
		go func(idx, value int) {
			defer wg.Done()
			square := value * value
			mu.Lock()
			out[idx] = square
			mu.Unlock()
		}(i, v)
	}

	wg.Wait()
	return out
}

// CountWithMutex demonstrates race-free increments with a mutex.
func CountWithMutex(workers, increments int) int {
	if workers <= 0 || increments <= 0 {
		return 0
	}

	var total int
	var mu sync.Mutex
	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < increments; j++ {
				mu.Lock()
				total++
				mu.Unlock()
			}
		}()
	}

	wg.Wait()
	return total
}

// CountWithAtomic demonstrates race-free increments using atomic operations.
func CountWithAtomic(workers, increments int) int64 {
	if workers <= 0 || increments <= 0 {
		return 0
	}

	var total int64
	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < increments; j++ {
				atomic.AddInt64(&total, 1)
			}
		}()
	}

	wg.Wait()
	return total
}

// GenerateNumbers returns a directional receive-only channel.
func GenerateNumbers(limit int) <-chan int {
	out := make(chan int)
	go func() {
		defer close(out)
		for i := 1; i <= limit; i++ {
			out <- i
		}
	}()
	return out
}

// DoubleNumbers demonstrates directional channels + range.
func DoubleNumbers(in <-chan int) <-chan int {
	out := make(chan int)
	go func() {
		defer close(out)
		for v := range in {
			out <- v * 2
		}
	}()
	return out
}

// Collect demonstrates ranging over a channel.
func Collect(in <-chan int) []int {
	results := make([]int, 0)
	for v := range in {
		results = append(results, v)
	}
	return results
}

// FirstResult demonstrates select with timeout across concurrent workers.
func FirstResult(timeout time.Duration, workers ...func() int) (int, error) {
	if len(workers) == 0 {
		return 0, fmt.Errorf("no workers provided")
	}

	resultCh := make(chan int, len(workers))
	for _, worker := range workers {
		w := worker
		go func() {
			resultCh <- w()
		}()
	}

	select {
	case v := <-resultCh:
		return v, nil
	case <-time.After(timeout):
		return 0, fmt.Errorf("timed out waiting for result")
	}
}
