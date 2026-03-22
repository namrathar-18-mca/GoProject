# Distributed Task Scheduler with Priority-Based Concurrent Execution

> **MCA Project** — Backend: Go | Frontend: HTML/CSS/JS (Vanilla)

---

## Project Overview

This application demonstrates a **distributed task scheduler** that:
- Accepts tasks via a REST API
- Ranks them by **priority** (Critical → High → Medium → Low)
- Dispatches them concurrently to a **worker pool** of Go goroutines
- Supports **auto-retry budgets** and manual retry/clone actions
- Supports **pause/resume dispatch control** for operational safety
- Exposes a role-based **multi-page ecommerce UI** for customers + backend admin
- Supports **light/dark UI themes** across customer and admin pages
- Provides **advanced analytics APIs** for backend operations intelligence

---

## Core Concepts Demonstrated

| Concept | Implementation |
|---|---|
| **Concurrency** | Multiple `Worker` goroutines run tasks simultaneously |
| **Priority Queue** | Max-heap (`container/heap`) ensures highest-priority tasks run first |
| **Synchronisation** | `sync.RWMutex`, `sync/atomic`, buffered channels |
| **REST API** | `gorilla/mux` router with JSON request/response |
| **Worker Pool Pattern** | Fixed pool of workers share a job channel |
| **Multi-page frontend** | Login gateway + shop + product + cart + orders + admin pages |

---

## File Structure

```
project/
├── main.go                    Entry point — HTTP server + routing
├── go.mod                     Go module definition
├── models/
│   └── task.go                Task struct, Priority & Status enums
├── scheduler/
│   ├── priority_queue.go      Max-heap implementing heap.Interface
│   ├── worker.go              Goroutine-based concurrent task executor
│   └── scheduler.go          Orchestrates queue + workers + dispatch loop
├── handlers/
│   ├── task_handler.go        Task APIs (create, list, delete, retry, clone)
│   ├── order_handler.go       Customer order APIs
│   └── admin_handler.go       Backend auth + admin operations
└── frontend/
  ├── index.html             Login/signup gateway (role-based redirect)
  ├── shop.html              Product listing page
  ├── product.html           Product detail page
  ├── cart.html              Checkout + invoice page
  ├── orders.html            Customer order tracking page
  ├── admin-login.html       Admin login page
  ├── admin.html             Admin operations dashboard
  ├── app.js                 Shared frontend logic
  └── styles.css             Shared stylesheet
```

---

## How to Run

### Prerequisites
- Go 1.21 or later → https://golang.org/dl/

### Steps

```bash
# Navigate to the project folder
cd "d:\3rd trimester\GO\project"

# Download dependencies
go mod tidy

# Run the server
go run main.go
```

Open your browser at **http://localhost:8082**

### Portals

- **Login gateway**: `http://localhost:8082/`
- **Customer storefront**: `http://localhost:8082/shop.html`
- **Customer cart**: `http://localhost:8082/cart.html`
- **Customer orders**: `http://localhost:8082/orders.html`
- **Backend admin login**: `http://localhost:8082/admin/login`
- **Backend admin console**: `http://localhost:8082/admin`

Default admin credentials:

- Email: `namratha.r@mca.christuniversity.in`
- Password: `Namratha`

> Note: credentials are currently hardcoded for demo purposes.

Role behavior:

- Login with admin credentials routes to backend admin pages.
- Login/signup with any other user credentials routes to customer frontend pages.

Product data source:

- Customer catalog is fetched from `https://dummyjson.com/products`.

Persistence:

- Scheduler state is auto-saved to `data/scheduler_snapshot.json`.
- On restart, previous tasks/orders and aggregate counters are restored automatically.

---

## REST API Reference

| Method | Endpoint | Description |
|--------|----------|-------------|
| `POST` | `/api/tasks` | Submit a new task |
| `GET` | `/api/tasks` | List all tasks |
| `GET` | `/api/tasks/{id}` | Get one task by ID |
| `DELETE` | `/api/tasks/{id}` | Delete a pending/done task |
| `POST` | `/api/tasks/{id}/retry` | Submit a retry copy of a task |
| `POST` | `/api/tasks/{id}/clone` | Clone and queue a task template |
| `GET` | `/api/stats` | Aggregate counts by status |
| `GET` | `/api/workers` | Current worker pool status |
| `POST` | `/api/scheduler/pause` | Pause queue dispatching |
| `POST` | `/api/scheduler/resume` | Resume queue dispatching |

### Customer Order APIs

| Method | Endpoint | Description |
|--------|----------|-------------|
| `POST` | `/api/orders` | Create an ecommerce order request |
| `GET` | `/api/orders?email=...` | List orders for a customer email |
| `GET` | `/api/orders/{id}` | Get one order status |

### Admin APIs (Bearer token required)

| Method | Endpoint | Description |
|--------|----------|-------------|
| `POST` | `/api/admin/login` | Authenticate admin and get token |
| `GET` | `/api/admin/requests` | View all incoming requests |
| `GET` | `/api/admin/workers` | View worker pool status |
| `GET` | `/api/admin/stats` | View scheduler metrics |
| `GET` | `/api/admin/analytics?window_minutes=45` | Advanced analytics overview |
| `GET` | `/api/admin/insights` | Auto-generated operational insights |
| `POST` | `/api/admin/tasks/{id}/assign` | Assign request to specific worker |
| `POST` | `/api/admin/tasks/{id}/priority` | Change priority of a pending request |
| `POST` | `/api/admin/tasks/bulk-assign` | Assign multiple pending tasks to one worker |
| `POST` | `/api/admin/scheduler/pause` | Pause dispatching |
| `POST` | `/api/admin/scheduler/resume` | Resume dispatching |

### POST /api/tasks — Request Body

```json
{
  "name":        "Generate Report",
  "description": "Monthly sales report",
  "tags":        ["report", "month-end"],
  "priority":    4,
  "duration":    10,
  "max_retries": 2
}
```

| Field | Type | Values |
|---|---|---|
| `name` | string | Required |
| `description` | string | Optional |
| `tags` | string[] | Optional, up to 6 tags |
| `priority` | int | 1=Low, 2=Medium, 3=High, 4=Critical |
| `duration` | int | Simulated execution time in seconds (1–60) |
| `max_retries` | int | Optional, 0–5 |

---

## Architecture Diagram

```
  HTTP Client (Browser)
        │
        ▼
  ┌─────────────────────┐
  │   gorilla/mux        │  ← Route matching
  │   HTTP Server :8082  │
  └────────┬────────────┘
           │ JSON
           ▼
  ┌─────────────────────┐
  │   TaskHandler        │  ← Input validation
  └────────┬────────────┘
           │ Submit(task)
           ▼
  ┌─────────────────────┐       ┌──────────────────────┐
  │   Scheduler          │       │  Priority Queue       │
  │                      │◄─────►│  (container/heap)    │
  │  dispatch goroutine  │       │  Critical (4) first   │
  └────────┬────────────┘       └──────────────────────┘
           │ Assign(task)
      ┌────┴────────────────────────┐
      ▼            ▼               ▼
  [Worker 1]   [Worker 2]      [Worker 3]
  goroutine    goroutine       goroutine
      │            │               │
      └────────────┴───────────────┘
               doneCh (results)
               back to Scheduler
```

---

## Key Go Features Used

### 1. Goroutines (`scheduler/worker.go`)
Each worker runs in its own goroutine, enabling true concurrent execution:
```go
go func() {
    for task := range w.taskCh {
        w.executeTask(task)
    }
}()
```

### 2. Channels for Communication
- `addTaskCh` — sends submitted tasks to the dispatch loop
- `doneCh` — workers report finished tasks back to the scheduler
- `quitCh` — signals workers to shut down

### 3. Max-Heap Priority Queue (`scheduler/priority_queue.go`)
```
Queue state:         After dequeue:
[ Critical(4) ]  →   task is dispatched first
[ High(3)     ]
[ Medium(2)   ]
[ Low(1)      ]
```

### 4. Mutex for Thread Safety (`sync.RWMutex`)
Multiple goroutines read the task map; only one writes at a time.

---

## Sample API Test (PowerShell)

```powershell
# Submit a Critical task
Invoke-RestMethod -Method POST -Uri "http://localhost:8082/api/tasks" `
  -ContentType "application/json" `
  -Body '{"name":"Critical DB Backup","priority":4,"duration":8}'

# List all tasks
Invoke-RestMethod "http://localhost:8082/api/tasks"

# Get stats
Invoke-RestMethod "http://localhost:8082/api/stats"
```

---

## MCA Viva Questions

1. What is a priority queue and how is a max-heap used here?
2. How do goroutines differ from OS threads?
3. What is the role of channels in Go concurrency?
4. How does `sync.RWMutex` prevent data races?
5. What is the Worker Pool pattern and why is it used?
6. Explain the difference between buffered and unbuffered channels.
7. What does `atomic.AddInt64` do and when is it preferred over a mutex?
8. How would you persist tasks to a database (e.g. MySQL)?
9. How could you scale this system to multiple machines?
10. What does `defer` do in Go and why is it used with locks?
#   G o P r o j e c t  
 