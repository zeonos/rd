package store

import (
	"context"
	"time"
)

func (p *Postgres) SetDeviceKind(ctx context.Context, id, kind string) error {
	return affected(p.pool.Exec(ctx, `UPDATE devices SET kind=$2 WHERE id=$1`, id, kind))
}

func (p *Postgres) SetDeviceHealth(ctx context.Context, id, health string) error {
	return affected(p.pool.Exec(ctx, `UPDATE devices SET health=$2 WHERE id=$1`, id, health))
}

func (p *Postgres) SetGroupHours(ctx context.Context, id int64, hours string) error {
	return affected(p.pool.Exec(ctx, `UPDATE device_groups SET hours=$2 WHERE id=$1`, id, hours))
}

func (p *Postgres) PruneJobs(ctx context.Context, kind string, before time.Time) (int, error) {
	tag, err := p.pool.Exec(ctx, `DELETE FROM jobs WHERE kind=$1 AND created_at < $2`, kind, before)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}
