// Package handlers contains HTTP request handlers for the Task Scheduler API.
package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"task-scheduler/models"
	"task-scheduler/scheduler"

	"github.com/gorilla/mux"
)

// TaskHandler holds a reference to the scheduler and handles HTTP requests.
type TaskHandler struct {
	sched *scheduler.Scheduler
}

// NewTaskHandler wires a Scheduler to a new TaskHandler.
func NewTaskHandler(s *scheduler.Scheduler) *TaskHandler {
	return &TaskHandler{sched: s}
}

// -----------------------------------------------------------------------
// POST /api/tasks — submit a new task
// -----------------------------------------------------------------------

// createTaskRequest is the JSON body accepted by CreateTask.
type createTaskRequest struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Tags        []string        `json:"tags"`
	Priority    models.Priority `json:"priority"` // 1=Low 2=Medium 3=High 4=Critical
	Duration    int             `json:"duration"` // simulated execution seconds
	MaxRetries  int             `json:"max_retries"`
}

// CreateTask handles POST /api/tasks.
func (h *TaskHandler) CreateTask(w http.ResponseWriter, r *http.Request) {
	var req createTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	// Input validation
	if req.Name == "" {
		respondError(w, http.StatusBadRequest, "field 'name' is required")
		return
	}
	if req.Priority < models.Low || req.Priority > models.Critical {
		respondError(w, http.StatusBadRequest, "priority must be 1 (Low), 2 (Medium), 3 (High) or 4 (Critical)")
		return
	}
	if req.Duration <= 0 || req.Duration > 60 {
		req.Duration = 5 // sensible default: 5 seconds
	}
	if req.MaxRetries < 0 {
		req.MaxRetries = 0
	}
	if req.MaxRetries > 5 {
		req.MaxRetries = 5
	}

	task := &models.Task{
		Name:        req.Name,
		Description: req.Description,
		Tags:        normalizeTags(req.Tags),
		Priority:    req.Priority,
		Duration:    req.Duration,
		MaxRetries:  req.MaxRetries,
	}

	h.sched.Submit(task)
	respondJSON(w, http.StatusCreated, task)
}

// -----------------------------------------------------------------------
// GET /api/tasks — list every task
// -----------------------------------------------------------------------

// GetAllTasks handles GET /api/tasks.
func (h *TaskHandler) GetAllTasks(w http.ResponseWriter, r *http.Request) {
	tasks := h.sched.GetAllTasks()
	respondJSON(w, http.StatusOK, tasks)
}

// -----------------------------------------------------------------------
// GET /api/tasks/{id} — get one task
// -----------------------------------------------------------------------

// GetTask handles GET /api/tasks/{id}.
func (h *TaskHandler) GetTask(w http.ResponseWriter, r *http.Request) {
	id := mux.Vars(r)["id"]
	task, ok := h.sched.GetTask(id)
	if !ok {
		respondError(w, http.StatusNotFound, "task not found")
		return
	}
	respondJSON(w, http.StatusOK, task)
}

// -----------------------------------------------------------------------
// DELETE /api/tasks/{id} — remove a pending/done task
// -----------------------------------------------------------------------

// DeleteTask handles DELETE /api/tasks/{id}.
func (h *TaskHandler) DeleteTask(w http.ResponseWriter, r *http.Request) {
	id := mux.Vars(r)["id"]
	if err := h.sched.DeleteTask(id); err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RetryTask handles POST /api/tasks/{id}/retry.
func (h *TaskHandler) RetryTask(w http.ResponseWriter, r *http.Request) {
	id := mux.Vars(r)["id"]
	task, err := h.sched.RetryTask(id)
	if err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	respondJSON(w, http.StatusCreated, task)
}

// CloneTask handles POST /api/tasks/{id}/clone.
func (h *TaskHandler) CloneTask(w http.ResponseWriter, r *http.Request) {
	id := mux.Vars(r)["id"]
	task, err := h.sched.CloneTask(id)
	if err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	respondJSON(w, http.StatusCreated, task)
}

// -----------------------------------------------------------------------
// GET /api/stats — aggregate counts
// -----------------------------------------------------------------------

// GetStats handles GET /api/stats.
func (h *TaskHandler) GetStats(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, http.StatusOK, h.sched.GetStats())
}

// -----------------------------------------------------------------------
// GET /api/workers — worker pool status
// -----------------------------------------------------------------------

// GetWorkers handles GET /api/workers.
func (h *TaskHandler) GetWorkers(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, http.StatusOK, h.sched.GetWorkers())
}

// PauseScheduler handles POST /api/scheduler/pause.
func (h *TaskHandler) PauseScheduler(w http.ResponseWriter, r *http.Request) {
	h.sched.Pause()
	respondJSON(w, http.StatusOK, map[string]any{"paused": true})
}

// ResumeScheduler handles POST /api/scheduler/resume.
func (h *TaskHandler) ResumeScheduler(w http.ResponseWriter, r *http.Request) {
	h.sched.Resume()
	respondJSON(w, http.StatusOK, map[string]any{"paused": false})
}

// -----------------------------------------------------------------------
// Helpers
// -----------------------------------------------------------------------

func respondJSON(w http.ResponseWriter, status int, body interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}

func respondError(w http.ResponseWriter, status int, msg string) {
	respondJSON(w, status, map[string]string{"error": msg})
}

func normalizeTags(tags []string) []string {
	if len(tags) == 0 {
		return nil
	}

	out := make([]string, 0, len(tags))
	seen := make(map[string]struct{})
	for _, tag := range tags {
		t := strings.TrimSpace(tag)
		if t == "" || len(t) > 18 {
			continue
		}
		key := strings.ToLower(t)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, t)
		if len(out) == 6 {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
