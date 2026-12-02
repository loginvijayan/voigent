// Package callback is the clinic's callback queue (K5): messages, emergencies,
// failures and anything the agent couldn't finish.
package callback

import (
	"slices"
	"sync"
	"time"
)

// Task is one item for staff to call back.
type Task struct {
	ID        int       `json:"id"`
	Phone     string    `json:"phone"`
	Reason    string    `json:"reason"`
	Text      string    `json:"text"`
	Urgent    bool      `json:"urgent"`
	Lang      string    `json:"lang"`
	CreatedAt time.Time `json:"created_at"`
	DoneAt    time.Time `json:"done_at,omitzero"`
	DoneBy    string    `json:"done_by,omitempty"`
}

// Queue is an in-memory queue (SQLite-backed in step 5).
type Queue struct {
	mu    sync.Mutex
	tasks []Task
	next  int
}

// Add records a task and returns it.
func (q *Queue) Add(t Task) Task {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.next++
	t.ID = q.next
	if t.CreatedAt.IsZero() {
		t.CreatedAt = time.Now()
	}
	q.tasks = append(q.tasks, t)
	return t
}

// Open returns undone tasks, urgent first, then oldest first.
func (q *Queue) Open() []Task {
	q.mu.Lock()
	defer q.mu.Unlock()
	var out []Task
	for _, t := range q.tasks {
		if t.DoneAt.IsZero() {
			out = append(out, t)
		}
	}
	slices.SortStableFunc(out, func(a, b Task) int {
		if a.Urgent != b.Urgent {
			if a.Urgent {
				return -1
			}
			return 1
		}
		return a.CreatedAt.Compare(b.CreatedAt)
	})
	return out
}

// Done marks a task done.
func (q *Queue) Done(id int, by string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	for i := range q.tasks {
		if q.tasks[i].ID == id && q.tasks[i].DoneAt.IsZero() {
			q.tasks[i].DoneAt, q.tasks[i].DoneBy = time.Now(), by
			return true
		}
	}
	return false
}
