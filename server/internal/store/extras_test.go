package store

import (
	"context"
	"testing"
	"time"
)

func TestExtras(t *testing.T) {
	for name, s := range stores(t) {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			g, err := s.EnsureGroupPath(ctx, "Club X")
			if err != nil {
				t.Fatal(err)
			}
			if err := s.EnrollDevice(ctx, &Device{ID: "x1", UUID: "ux1", GroupID: &g.ID}); err != nil {
				t.Fatal(err)
			}
			if err := s.SetDeviceKind(ctx, "x1", "server"); err != nil {
				t.Fatal(err)
			}
			if err := s.SetDeviceHealth(ctx, "x1", `{"status":"ok"}`); err != nil {
				t.Fatal(err)
			}
			if err := s.SetDeviceKind(ctx, "nope", "pc"); err != ErrNotFound {
				t.Fatalf("missing device: %v", err)
			}
			d, _ := s.GetDevice(ctx, "x1")
			if d.Kind != "server" || d.Health != `{"status":"ok"}` {
				t.Fatalf("device: %+v", d)
			}
			if err := s.SetGroupHours(ctx, g.ID, `{"days":["8:00-16:00","","","","","",""]}`); err != nil {
				t.Fatal(err)
			}
			gs, _ := s.ListGroups(ctx)
			found := false
			for _, x := range gs {
				if x.ID == g.ID && x.Hours != "" {
					found = true
				}
			}
			if !found {
				t.Fatal("hours not stored")
			}
			now := time.Now()
			old := &Job{Kind: "fs", Name: "list", CreatedBy: "t", NotBefore: now, Deadline: now.Add(time.Minute)}
			if err := s.CreateJob(ctx, old, []string{"x1"}); err != nil {
				t.Fatal(err)
			}
			n, err := s.PruneJobs(ctx, "fs", time.Now().Add(time.Hour))
			if err != nil || n != 1 {
				t.Fatalf("prune: %d %v", n, err)
			}
		})
	}
}
