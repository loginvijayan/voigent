package booking

import (
	"context"
	"sync"
	"time"
)

// MemStore is an in-memory Store for development and tests.
type MemStore struct {
	mu   sync.RWMutex
	byID map[string]Appointment
}

// NewMemStore returns an empty store.
func NewMemStore() *MemStore { return &MemStore{byID: map[string]Appointment{}} }

func (m *MemStore) ListActive(_ context.Context, businessID string, from, to time.Time) ([]Appointment, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []Appointment
	for _, a := range m.byID {
		if a.BusinessID == businessID && a.Active() && a.Start.Before(to) && a.End.After(from) {
			out = append(out, a)
		}
	}
	return out, nil
}

func (m *MemStore) Get(_ context.Context, businessID, id string) (Appointment, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	a, ok := m.byID[id]
	if !ok || a.BusinessID != businessID {
		return Appointment{}, ErrNotFound
	}
	return a, nil
}

func (m *MemStore) Save(_ context.Context, a Appointment) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.byID[a.ID] = a
	return nil
}

func (m *MemStore) ListByCustomer(_ context.Context, businessID, phone string) ([]Appointment, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []Appointment
	for _, a := range m.byID {
		if a.BusinessID == businessID && a.CustomerPhone == phone {
			out = append(out, a)
		}
	}
	return out, nil
}
