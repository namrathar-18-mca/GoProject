package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"task-scheduler/models"
	"task-scheduler/scheduler"

	"github.com/gorilla/mux"
)

// AdminHandler provides authentication and operation endpoints for backend users.
type AdminHandler struct {
	sched *scheduler.Scheduler
	auth  *LoginStore

	mu      sync.RWMutex
	session map[string]string
}

// NewAdminHandler creates an admin handler backed by LoginStore credentials.
func NewAdminHandler(s *scheduler.Scheduler, auth *LoginStore) *AdminHandler {
	return &AdminHandler{
		sched:   s,
		auth:    auth,
		session: make(map[string]string),
	}
}

type adminLoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type assignRequest struct {
	WorkerID int `json:"worker_id"`
}

type reprioritizeRequest struct {
	Priority models.Priority `json:"priority"`
}

type bulkAssignRequest struct {
	WorkerID int `json:"worker_id"`
	Limit    int `json:"limit"`
}

// Login handles POST /api/admin/login.
func (h *AdminHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req adminLoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	identity, err := h.auth.Authenticate(req.Email, req.Password)
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			respondError(w, http.StatusUnauthorized, "invalid credentials")
			return
		}
		respondError(w, http.StatusInternalServerError, "login store unavailable")
		return
	}

	if identity.Role != RoleAdmin {
		respondError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	token, err := h.newToken()
	if err != nil {
		respondError(w, http.StatusInternalServerError, "failed to create session")
		return
	}

	h.mu.Lock()
	h.session[token] = identity.Email
	h.mu.Unlock()

	respondJSON(w, http.StatusOK, map[string]string{
		"token": token,
		"email": identity.Email,
	})
}

// ListRequests handles GET /api/admin/requests.
func (h *AdminHandler) ListRequests(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.authenticatedAdmin(r); !ok {
		respondError(w, http.StatusUnauthorized, "admin auth required")
		return
	}

	tasks := h.sched.GetAllTasks()
	sort.Slice(tasks, func(i, j int) bool {
		return tasks[i].CreatedAt.After(tasks[j].CreatedAt)
	})
	respondJSON(w, http.StatusOK, tasks)
}

// GetWorkers handles GET /api/admin/workers.
func (h *AdminHandler) GetWorkers(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.authenticatedAdmin(r); !ok {
		respondError(w, http.StatusUnauthorized, "admin auth required")
		return
	}
	respondJSON(w, http.StatusOK, h.sched.GetWorkers())
}

// GetStats handles GET /api/admin/stats.
func (h *AdminHandler) GetStats(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.authenticatedAdmin(r); !ok {
		respondError(w, http.StatusUnauthorized, "admin auth required")
		return
	}
	respondJSON(w, http.StatusOK, h.sched.GetStats())
}

// AssignRequest handles POST /api/admin/tasks/{id}/assign.
func (h *AdminHandler) AssignRequest(w http.ResponseWriter, r *http.Request) {
	email, ok := h.authenticatedAdmin(r)
	if !ok {
		respondError(w, http.StatusUnauthorized, "admin auth required")
		return
	}

	id := mux.Vars(r)["id"]
	var req assignRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	if err := h.sched.AssignTask(id, req.WorkerID, email); err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}

	task, _ := h.sched.GetTask(id)
	respondJSON(w, http.StatusOK, task)
}

// PauseScheduler handles POST /api/admin/scheduler/pause.
func (h *AdminHandler) PauseScheduler(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.authenticatedAdmin(r); !ok {
		respondError(w, http.StatusUnauthorized, "admin auth required")
		return
	}
	h.sched.Pause()
	respondJSON(w, http.StatusOK, map[string]bool{"paused": true})
}

// ResumeScheduler handles POST /api/admin/scheduler/resume.
func (h *AdminHandler) ResumeScheduler(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.authenticatedAdmin(r); !ok {
		respondError(w, http.StatusUnauthorized, "admin auth required")
		return
	}
	h.sched.Resume()
	respondJSON(w, http.StatusOK, map[string]bool{"paused": false})
}

// ReprioritizeTask handles POST /api/admin/tasks/{id}/priority.
func (h *AdminHandler) ReprioritizeTask(w http.ResponseWriter, r *http.Request) {
	email, ok := h.authenticatedAdmin(r)
	if !ok {
		respondError(w, http.StatusUnauthorized, "admin auth required")
		return
	}

	id := mux.Vars(r)["id"]
	var req reprioritizeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	task, err := h.sched.SetTaskPriority(id, req.Priority, email)
	if err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}

	respondJSON(w, http.StatusOK, task)
}

// BulkAssign handles POST /api/admin/tasks/bulk-assign.
func (h *AdminHandler) BulkAssign(w http.ResponseWriter, r *http.Request) {
	email, ok := h.authenticatedAdmin(r)
	if !ok {
		respondError(w, http.StatusUnauthorized, "admin auth required")
		return
	}

	var req bulkAssignRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	assigned, err := h.sched.BulkAssignPending(req.WorkerID, req.Limit, email)
	if err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}

	respondJSON(w, http.StatusOK, map[string]any{
		"assigned_count": len(assigned),
		"tasks":          assigned,
	})
}

// GetAnalytics handles GET /api/admin/analytics.
func (h *AdminHandler) GetAnalytics(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.authenticatedAdmin(r); !ok {
		respondError(w, http.StatusUnauthorized, "admin auth required")
		return
	}

	windowMinutes := 30
	if raw := strings.TrimSpace(r.URL.Query().Get("window_minutes")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			windowMinutes = parsed
		}
	}

	respondJSON(w, http.StatusOK, h.sched.AnalyticsOverview(windowMinutes))
}

// GetInsights handles GET /api/admin/insights.
func (h *AdminHandler) GetInsights(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.authenticatedAdmin(r); !ok {
		respondError(w, http.StatusUnauthorized, "admin auth required")
		return
	}

	respondJSON(w, http.StatusOK, map[string]any{
		"insights": h.sched.AnalyticsInsights(),
	})
}

func (h *AdminHandler) authenticatedAdmin(r *http.Request) (string, bool) {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if auth == "" || !strings.HasPrefix(auth, "Bearer ") {
		return "", false
	}
	token := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
	if token == "" {
		return "", false
	}

	h.mu.RLock()
	email, ok := h.session[token]
	h.mu.RUnlock()
	return email, ok
}

func (h *AdminHandler) newToken() (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
