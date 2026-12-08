// Package queue implements synchronous, in-memory, and database-backed job
// queues with a small worker.
package queue

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"iqroframework/system/log"
	"iqroframework/system/orm"
)

// Job is a unit of background work.
type Job interface {
	Name() string
	Handle(ctx context.Context) error
}

// Serializable jobs can persist their payload for database queues.
type Serializable interface {
	MarshalJob() ([]byte, error)
}

// Factory rebuilds a job from its persisted payload.
type Factory func(payload []byte) (Job, error)

// Registry maps job names to factories used by database queues.
type Registry struct {
	mu        sync.RWMutex
	factories map[string]Factory
}

// NewRegistry creates an empty job registry.
func NewRegistry() *Registry {
	return &Registry{factories: map[string]Factory{}}
}

// Register adds a job factory.
func (r *Registry) Register(name string, factory Factory) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.factories[name] = factory
}

// Factory looks up a job factory.
func (r *Registry) Factory(name string) (Factory, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	factory, ok := r.factories[name]
	return factory, ok
}

// Message is a popped job.
type Message struct {
	ID       int64
	Job      Job
	Attempts int
	queue    Queue
}

// Queue is the storage contract.
type Queue interface {
	Push(ctx context.Context, job Job) error
	Pop(ctx context.Context) (*Message, error)
	Ack(ctx context.Context, message *Message) error
	Fail(ctx context.Context, message *Message, cause error) error
	Size(ctx context.Context) (int, error)
}

// Manager dispatches jobs and runs the worker.
type Manager struct {
	driver   string
	queue    Queue
	registry *Registry
	logger   *log.Logger
	maxTries int
}

// NewManager creates a queue manager for the configured driver.
func NewManager(driver string, db *orm.DB, registry *Registry, logger *log.Logger) (*Manager, error) {
	manager := &Manager{driver: driver, registry: registry, logger: logger, maxTries: 3}
	switch driver {
	case "sync", "":
		manager.queue = &SyncQueue{}
	case "array", "memory":
		manager.queue = NewMemoryQueue()
	case "database":
		if db == nil {
			return nil, errors.New("database queue requires a database connection")
		}
		manager.queue = &DatabaseQueue{db: db, registry: registry, maxTries: 3}
	default:
		return nil, fmt.Errorf("unsupported queue connection %q", driver)
	}
	return manager, nil
}

// Driver returns the configured driver name.
func (m *Manager) Driver() string { return m.driver }

// Dispatch pushes a job onto the queue.
func (m *Manager) Dispatch(ctx context.Context, job Job) error {
	return m.queue.Push(ctx, job)
}

// Size returns the number of pending jobs.
func (m *Manager) Size(ctx context.Context) (int, error) { return m.queue.Size(ctx) }

// RunOnce processes a single job. It reports whether work was available.
func (m *Manager) RunOnce(ctx context.Context) (bool, error) {
	message, err := m.queue.Pop(ctx)
	if err != nil {
		return false, err
	}
	if message == nil {
		return false, nil
	}
	return true, m.process(ctx, message)
}

func (m *Manager) process(ctx context.Context, message *Message) error {
	if message.Job == nil {
		_ = m.queue.Fail(ctx, message, errors.New("unknown job"))
		return nil
	}
	if err := message.Job.Handle(ctx); err != nil {
		if m.logger != nil {
			m.logger.Error("job failed", map[string]any{"job": message.Job.Name(), "error": err.Error()})
		}
		return m.queue.Fail(ctx, message, err)
	}
	return m.queue.Ack(ctx, message)
}

// Work processes jobs until the context is cancelled.
func (m *Manager) Work(ctx context.Context, sleep time.Duration) error {
	if sleep <= 0 {
		sleep = time.Second
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		worked, err := m.RunOnce(ctx)
		if err != nil && m.logger != nil {
			m.logger.Error("queue error", map[string]any{"error": err.Error()})
		}
		if !worked {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(sleep):
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Sync queue
// -----------------------------------------------------------------------------

// SyncQueue executes jobs immediately in the request goroutine.
type SyncQueue struct{}

func (q *SyncQueue) Push(ctx context.Context, job Job) error { return job.Handle(ctx) }
func (q *SyncQueue) Pop(ctx context.Context) (*Message, error) {
	return nil, nil
}
func (q *SyncQueue) Ack(ctx context.Context, message *Message) error { return nil }
func (q *SyncQueue) Fail(ctx context.Context, message *Message, cause error) error {
	return nil
}
func (q *SyncQueue) Size(ctx context.Context) (int, error) { return 0, nil }

// -----------------------------------------------------------------------------
// Memory queue
// -----------------------------------------------------------------------------

// MemoryQueue keeps jobs in process memory.
type MemoryQueue struct {
	mu    sync.Mutex
	items []*Message
	next  int64
}

// NewMemoryQueue creates an empty memory queue.
func NewMemoryQueue() *MemoryQueue { return &MemoryQueue{} }

func (q *MemoryQueue) Push(ctx context.Context, job Job) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.next++
	q.items = append(q.items, &Message{ID: q.next, Job: job})
	return nil
}

func (q *MemoryQueue) Pop(ctx context.Context) (*Message, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.items) == 0 {
		return nil, nil
	}
	message := q.items[0]
	q.items = q.items[1:]
	message.queue = q
	return message, nil
}

func (q *MemoryQueue) Ack(ctx context.Context, message *Message) error { return nil }

func (q *MemoryQueue) Fail(ctx context.Context, message *Message, cause error) error {
	message.Attempts++
	if message.Attempts < 3 {
		q.mu.Lock()
		q.items = append(q.items, message)
		q.mu.Unlock()
	}
	return nil
}

func (q *MemoryQueue) Size(ctx context.Context) (int, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.items), nil
}

// -----------------------------------------------------------------------------
// Database queue
// -----------------------------------------------------------------------------

// DatabaseQueue stores jobs in the "jobs" table.
type DatabaseQueue struct {
	db       *orm.DB
	registry *Registry
	maxTries int
}

func (q *DatabaseQueue) Push(ctx context.Context, job Job) error {
	var payload []byte
	if serializable, ok := job.(Serializable); ok {
		data, err := serializable.MarshalJob()
		if err != nil {
			return err
		}
		payload = data
	}
	_, err := q.db.Table("jobs").Insert(map[string]any{
		"queue":        "default",
		"job":          job.Name(),
		"payload":      string(payload),
		"attempts":     0,
		"available_at": time.Now().UTC(),
		"created_at":   time.Now().UTC(),
	})
	return err
}

func (q *DatabaseQueue) Pop(ctx context.Context) (*Message, error) {
	record, err := q.db.Table("jobs").
		Where("queue", "default").
		Where("available_at", "<=", time.Now().UTC()).
		WhereNull("reserved_at").
		OrderBy("id", "asc").
		First()
	if err != nil || record == nil {
		return nil, err
	}
	id := record.Int("id")
	affected, err := q.db.Table("jobs").
		Where("id", id).
		WhereNull("reserved_at").
		Update(map[string]any{"reserved_at": time.Now().UTC(), "attempts": record.Int("attempts") + 1})
	if err != nil || affected == 0 {
		return nil, err
	}
	name := record.String("job")
	factory, ok := q.registry.Factory(name)
	if !ok {
		return &Message{ID: id, Attempts: int(record.Int("attempts")), queue: q}, nil
	}
	job, err := factory([]byte(record.String("payload")))
	if err != nil {
		return nil, err
	}
	return &Message{ID: id, Job: job, Attempts: int(record.Int("attempts")), queue: q}, nil
}

func (q *DatabaseQueue) Ack(ctx context.Context, message *Message) error {
	_, err := q.db.Table("jobs").Where("id", message.ID).Delete()
	return err
}

func (q *DatabaseQueue) Fail(ctx context.Context, message *Message, cause error) error {
	if message.Attempts >= q.maxTries {
		return q.Ack(ctx, message)
	}
	backoff := time.Duration(message.Attempts*message.Attempts) * time.Minute
	if backoff > 10*time.Minute {
		backoff = 10 * time.Minute
	}
	_, err := q.db.Table("jobs").Where("id", message.ID).Update(map[string]any{
		"reserved_at":  nil,
		"available_at": time.Now().UTC().Add(backoff),
		"last_error":   errorString(cause),
	})
	return err
}

func (q *DatabaseQueue) Size(ctx context.Context) (int, error) {
	count, err := q.db.Table("jobs").WhereNull("reserved_at").Count()
	return int(count), err
}

var _ = sql.ErrNoRows
var _ = json.Marshal

func errorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
