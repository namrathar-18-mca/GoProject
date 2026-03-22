// Package models defines the core data structures used in the task scheduler.
package models

import "time"

// Priority represents the urgency level of a task.
// Higher numeric value = higher priority.
type Priority int

const (
	Low      Priority = 1 // Lowest priority
	Medium   Priority = 2 // Medium priority
	High     Priority = 3 // High priority
	Critical Priority = 4 // Highest priority — processed first
)

// String returns a human-readable name for the priority.
func (p Priority) String() string {
	switch p {
	case Low:
		return "Low"
	case Medium:
		return "Medium"
	case High:
		return "High"
	case Critical:
		return "Critical"
	default:
		return "Unknown"
	}
}

// TaskStatus represents the current lifecycle state of a task.
type TaskStatus string

const (
	StatusPending   TaskStatus = "Pending"   // Waiting in the priority queue
	StatusRunning   TaskStatus = "Running"   // Being executed by a worker
	StatusCompleted TaskStatus = "Completed" // Finished successfully
	StatusFailed    TaskStatus = "Failed"    // Finished with an error
)

// Task is the unit of work managed by the scheduler.
// JSON tags allow it to be serialized for the REST API.
type Task struct {
	ID                string     `json:"id"`
	Name              string     `json:"name"`
	Description       string     `json:"description"`
	CustomerName      string     `json:"customer_name,omitempty"`
	CustomerEmail     string     `json:"customer_email,omitempty"`
	ProductName       string     `json:"product_name,omitempty"`
	Quantity          int        `json:"quantity,omitempty"`
	Tags              []string   `json:"tags,omitempty"`
	Priority          Priority   `json:"priority"`      // numeric: 1–4
	PriorityName      string     `json:"priority_name"` // human-readable
	Status            TaskStatus `json:"status"`
	WorkerID          int        `json:"worker_id"` // which worker executed it
	PreferredWorkerID int        `json:"preferred_worker_id,omitempty"`
	AssignedBy        string     `json:"assigned_by,omitempty"`
	Duration          int        `json:"duration"` // simulated work time in seconds
	Progress          int        `json:"progress"` // 0–100 percent
	Attempt           int        `json:"attempt"`
	MaxRetries        int        `json:"max_retries"`
	RetriedFrom       string     `json:"retried_from,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	StartedAt         *time.Time `json:"started_at,omitempty"`
	CompletedAt       *time.Time `json:"completed_at,omitempty"`
	Result            string     `json:"result,omitempty"`
	ErrorMsg          string     `json:"error,omitempty"`
}
