// Package scheduler implements the core scheduling engine.
// This file provides a max-heap priority queue for Task objects.
package scheduler

import (
	"container/heap" // Go standard-library heap operations
	"task-scheduler/models"
)

// -----------------------------------------------------------------------
// PriorityQueue — implements heap.Interface
// -----------------------------------------------------------------------
// heap.Interface requires: Len, Less, Swap (sort.Interface) + Push, Pop.
// We store *models.Task pointers so mutations are reflected everywhere.
type PriorityQueue []*models.Task

// Len returns the number of tasks in the queue.
func (pq PriorityQueue) Len() int { return len(pq) }

// Less defines ordering: higher Priority number comes first.
// Tasks with equal priority are ordered by creation time (FIFO).
func (pq PriorityQueue) Less(i, j int) bool {
	if pq[i].Priority != pq[j].Priority {
		return pq[i].Priority > pq[j].Priority // max-heap: higher priority first
	}
	return pq[i].CreatedAt.Before(pq[j].CreatedAt) // FIFO tie-break
}

// Swap exchanges two elements — required by sort.Interface.
func (pq PriorityQueue) Swap(i, j int) {
	pq[i], pq[j] = pq[j], pq[i]
}

// Push appends a new element (called by heap.Push).
func (pq *PriorityQueue) Push(x interface{}) {
	task := x.(*models.Task)
	*pq = append(*pq, task)
}

// Pop removes and returns the last element (called by heap.Pop).
// heap.Pop re-arranges the heap so that the highest-priority element
// is moved to position [n-1] before this function is called.
func (pq *PriorityQueue) Pop() interface{} {
	old := *pq
	n := len(old)
	task := old[n-1]
	old[n-1] = nil // avoid memory leak
	*pq = old[:n-1]
	return task
}

// -----------------------------------------------------------------------
// Convenience wrappers
// -----------------------------------------------------------------------

// NewPriorityQueue allocates and initialises an empty priority queue.
func NewPriorityQueue() *PriorityQueue {
	pq := &PriorityQueue{}
	heap.Init(pq)
	return pq
}

// Enqueue adds a task and re-heapifies in O(log n).
func (pq *PriorityQueue) Enqueue(task *models.Task) {
	heap.Push(pq, task)
}

// Dequeue removes and returns the highest-priority task in O(log n).
// Returns nil when the queue is empty.
func (pq *PriorityQueue) Dequeue() *models.Task {
	if pq.Len() == 0 {
		return nil
	}
	return heap.Pop(pq).(*models.Task)
}
