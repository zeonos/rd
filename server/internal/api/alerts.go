package api

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/zeonos/rd/server/internal/store"
)

// checkOffline notifies once when a device has been silent for OfflineAlert
// and once when it comes back. State is kept in memory: after a restart,
// devices already offline are not reported again.
//
// PCs in a location with opening hours are only expected online while it is
// open (from OfflineAlert after opening), so a club PC that is off at night
// or at the weekend raises nothing. Servers are always expected online.
func (s *Server) checkOffline(ctx context.Context, now time.Time) {
	if s.cfg.OfflineAlert <= 0 {
		return
	}
	devices, err := s.store.ListDevices(ctx)
	if err != nil {
		s.cfg.Logger.Error("offline check", "err", err)
		return
	}
	groupList, err := s.store.ListGroups(ctx)
	if err != nil {
		s.cfg.Logger.Error("offline check", "err", err)
		return
	}
	groups := make(map[int64]*store.Group, len(groupList))
	for i := range groupList {
		groups[groupList[i].ID] = &groupList[i]
	}
	first := s.offline == nil
	if first {
		s.offline = map[string]bool{}
	}
	seen := map[string]bool{}
	for i := range devices {
		d := &devices[i]
		seen[d.ID] = true
		if d.LastSeen == nil {
			continue // never came online
		}
		name := strings.ToUpper(d.Alias)
		if name == "" {
			name = strings.ToUpper(d.Hostname)
		}
		if name == "" {
			name = d.ID
		}
		expected := s.expectedOnline(d, groups, now)
		down := now.Sub(*d.LastSeen) >= s.cfg.OfflineAlert
		switch {
		case down && expected && !s.offline[d.ID]:
			s.offline[d.ID] = true
			if !first {
				s.notify("RD: device offline", fmt.Sprintf("%s (%s, %s) has been offline since %s",
					name, groupName(d), d.ID, d.LastSeen.Local().Format("15:04 02 Jan")))
			}
		case down && !expected && s.offline[d.ID]:
			// closing time: forget it quietly, so it is reported again only
			// if it is still off once the location has opened again
			delete(s.offline, d.ID)
		case !down && s.offline[d.ID]:
			delete(s.offline, d.ID)
			s.notify("RD: device back online", fmt.Sprintf("%s (%s, %s) is online again", name, groupName(d), d.ID))
		}
	}
	for id := range s.offline {
		if !seen[id] {
			delete(s.offline, id)
		}
	}
}

// expectedOnline reports whether a device should be online now.
func (s *Server) expectedOnline(d *store.Device, groups map[int64]*store.Group, now time.Time) bool {
	if deviceKind(d) == "server" {
		return true
	}
	h := hoursFor(groups, d.GroupID)
	if h == nil {
		return true
	}
	open, ok := h.openFor(now)
	return ok && open >= s.cfg.OfflineAlert
}
