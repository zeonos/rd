package store

import (
	"context"
	"time"
)

// ExtrasStore is part of Store: device kind and health, opening hours per
// location, and pruning of short-lived jobs.
type ExtrasStore interface {
	SetDeviceKind(ctx context.Context, id, kind string) error
	SetDeviceHealth(ctx context.Context, id, health string) error
	SetGroupHours(ctx context.Context, id int64, hours string) error
	// PruneJobs deletes jobs of a kind created before the given time, with their runs.
	PruneJobs(ctx context.Context, kind string, before time.Time) (int, error)
}
