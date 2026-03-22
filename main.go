// Distributed Task Scheduler — entry point
//
// Start the server:
//
//	go run main.go
//
// Then open http://localhost:8082 in your browser.
package main

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"task-scheduler/handlers"
	"task-scheduler/scheduler"

	"github.com/gorilla/mux"
)

func main() {
	// ----------------------------------------------------------------
	// 1. Create the scheduler with 3 concurrent workers.
	//    Increase this number to handle more parallel tasks.
	// ----------------------------------------------------------------
	sched := scheduler.NewScheduler(3)
	if err := sched.EnablePersistence(filepath.Join("data", "scheduler_snapshot.json")); err != nil {
		log.Printf("[Scheduler] Persistence load failed: %v\n", err)
	}
	sched.Start()
	defer sched.Stop()

	// ----------------------------------------------------------------
	// 2. Wire up HTTP handlers
	// ----------------------------------------------------------------
	loginStore, err := handlers.NewLoginStore(filepath.Join("data", "login.json"))
	if err != nil {
		log.Fatalf("Login store init failed: %v\n", err)
	}

	adminEmail := strings.TrimSpace(os.Getenv("ADMIN_EMAIL"))
	if adminEmail == "" {
		adminEmail = "namratha.r@mca.christuniversity.in"
	}
	adminPassword := os.Getenv("ADMIN_PASSWORD")
	if strings.TrimSpace(adminPassword) == "" {
		adminPassword = "Namratha"
	}
	if err := loginStore.EnsureAdmin(adminEmail, adminPassword); err != nil {
		log.Fatalf("Admin bootstrap failed: %v\n", err)
	}

	h := handlers.NewTaskHandler(sched)
	oh := handlers.NewOrderHandler(sched)
	authh := handlers.NewAuthHandler(loginStore)
	ah := handlers.NewAdminHandler(sched, loginStore)

	r := mux.NewRouter()

	// Apply CORS + JSON content-type middleware to every request
	r.Use(corsMiddleware)

	// REST API routes (prefix /api)
	api := r.PathPrefix("/api").Subrouter()
	api.HandleFunc("/auth/signup", authh.Signup).Methods(http.MethodPost, http.MethodOptions)
	api.HandleFunc("/auth/login", authh.Login).Methods(http.MethodPost, http.MethodOptions)

	api.HandleFunc("/orders", oh.CreateOrder).Methods(http.MethodPost, http.MethodOptions)
	api.HandleFunc("/orders", oh.GetOrdersByCustomer).Methods(http.MethodGet, http.MethodOptions)
	api.HandleFunc("/orders/{id}", oh.GetOrder).Methods(http.MethodGet, http.MethodOptions)

	api.HandleFunc("/tasks", h.CreateTask).Methods(http.MethodPost, http.MethodOptions)
	api.HandleFunc("/tasks", h.GetAllTasks).Methods(http.MethodGet, http.MethodOptions)
	api.HandleFunc("/tasks/{id}", h.GetTask).Methods(http.MethodGet, http.MethodOptions)
	api.HandleFunc("/tasks/{id}", h.DeleteTask).Methods(http.MethodDelete, http.MethodOptions)
	api.HandleFunc("/tasks/{id}/retry", h.RetryTask).Methods(http.MethodPost, http.MethodOptions)
	api.HandleFunc("/tasks/{id}/clone", h.CloneTask).Methods(http.MethodPost, http.MethodOptions)
	api.HandleFunc("/stats", h.GetStats).Methods(http.MethodGet, http.MethodOptions)
	api.HandleFunc("/workers", h.GetWorkers).Methods(http.MethodGet, http.MethodOptions)
	api.HandleFunc("/scheduler/pause", h.PauseScheduler).Methods(http.MethodPost, http.MethodOptions)
	api.HandleFunc("/scheduler/resume", h.ResumeScheduler).Methods(http.MethodPost, http.MethodOptions)

	api.HandleFunc("/admin/login", ah.Login).Methods(http.MethodPost, http.MethodOptions)
	api.HandleFunc("/admin/requests", ah.ListRequests).Methods(http.MethodGet, http.MethodOptions)
	api.HandleFunc("/admin/workers", ah.GetWorkers).Methods(http.MethodGet, http.MethodOptions)
	api.HandleFunc("/admin/stats", ah.GetStats).Methods(http.MethodGet, http.MethodOptions)
	api.HandleFunc("/admin/analytics", ah.GetAnalytics).Methods(http.MethodGet, http.MethodOptions)
	api.HandleFunc("/admin/insights", ah.GetInsights).Methods(http.MethodGet, http.MethodOptions)
	api.HandleFunc("/admin/tasks/{id}/assign", ah.AssignRequest).Methods(http.MethodPost, http.MethodOptions)
	api.HandleFunc("/admin/tasks/{id}/priority", ah.ReprioritizeTask).Methods(http.MethodPost, http.MethodOptions)
	api.HandleFunc("/admin/tasks/bulk-assign", ah.BulkAssign).Methods(http.MethodPost, http.MethodOptions)
	api.HandleFunc("/admin/scheduler/pause", ah.PauseScheduler).Methods(http.MethodPost, http.MethodOptions)
	api.HandleFunc("/admin/scheduler/resume", ah.ResumeScheduler).Methods(http.MethodPost, http.MethodOptions)

	// Dedicated user/admin pages.
	r.HandleFunc("/", servePage("./frontend/index.html"))
	r.HandleFunc("/admin", servePage("./frontend/admin.html"))
	r.HandleFunc("/admin/login", servePage("./frontend/index.html"))

	// Static fallback.
	r.PathPrefix("/").Handler(http.FileServer(http.Dir("./frontend")))

	// ----------------------------------------------------------------
	// 3. Start the HTTP server
	// ----------------------------------------------------------------
	preferredPort := 8082
	if portText := strings.TrimSpace(os.Getenv("PORT")); portText != "" {
		if p, err := strconv.Atoi(portText); err == nil && p > 0 && p <= 65535 {
			preferredPort = p
		}
	}

	portFallbackEnabled := strings.EqualFold(strings.TrimSpace(os.Getenv("ALLOW_PORT_FALLBACK")), "1") || strings.EqualFold(strings.TrimSpace(os.Getenv("ALLOW_PORT_FALLBACK")), "true")
	fallbackAttempts := 1
	if portFallbackEnabled {
		fallbackAttempts = 25
	}

	listener, boundPort, err := listenWithFallback(preferredPort, fallbackAttempts)
	if err != nil {
		if !portFallbackEnabled {
			log.Fatalf("Server failed: %v\nHint: port %d is already in use. Stop other task-scheduler instances or set ALLOW_PORT_FALLBACK=1.", err, preferredPort)
		}
		log.Fatalf("Server failed: %v\n", err)
	}

	addr := fmt.Sprintf(":%d", boundPort)
	fmt.Printf("\n  Distributed Task Scheduler\n")
	fmt.Printf("  Server  : http://localhost%s\n", addr)
	fmt.Printf("  Workers : 3\n\n")
	if boundPort != preferredPort {
		fmt.Printf("  Note    : Preferred port %d was busy, started on %d\n\n", preferredPort, boundPort)
	}

	if err := http.Serve(listener, r); err != nil {
		log.Fatalf("Server failed: %v\n", err)
	}
}

func listenWithFallback(startPort int, attempts int) (net.Listener, int, error) {
	if attempts < 1 {
		attempts = 1
	}

	var lastErr error
	for i := 0; i < attempts; i++ {
		port := startPort + i
		addr := fmt.Sprintf(":%d", port)

		listener, err := net.Listen("tcp", addr)
		if err == nil {
			return listener, port, nil
		}

		lastErr = err
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "address already in use") || strings.Contains(msg, "only one usage") {
			continue
		}

		return nil, 0, err
	}

	return nil, 0, fmt.Errorf("could not bind any port from %d to %d: %w", startPort, startPort+attempts-1, lastErr)
}

// corsMiddleware adds permissive CORS headers and handles pre-flight OPTIONS.
// In production, restrict Access-Control-Allow-Origin to known domains.
func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func servePage(path string) http.HandlerFunc {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}

	return func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, abs)
	}
}
