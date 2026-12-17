package store

import (
	"context"
	"time"
)

func (m *Memory) SetDeviceKind(ctx context.Context, id, kind string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.devices[id]
	if !ok {
		return ErrNotFound
	}
	d.Kind = kind
	return nil
}

func (m *Memory) SetDeviceHealth(ctx context.Context, id, health string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.devices[id]
	if !ok {
		return ErrNotFound
	}
	d.Health = health
	return nil
}

func (m *Memory) SetGroupHours(ctx context.Context, id int64, hours string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	g, ok := m.groups[id]
	if !ok {
		return ErrNotFound
	}
	g.Hours = hours
	return nil
}

func (m *Memory) PruneJobs(ctx context.Context, kind string, before time.Time) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for id, j := range m.j().jobs {
		if j.Kind == kind && j.CreatedAt.Before(before) {
			delete(m.j().jobs, id)
			delete(m.j().runs, id)
			n++
		}
	}
	return n, nil
}
