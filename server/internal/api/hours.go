package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
	_ "time/tzdata" // opening hours use IANA zones; the image may have no zoneinfo

	"github.com/zeonos/rd/server/internal/store"
)

// Hours are a location's opening hours. PCs in the location are expected
// online only inside them, so offline alerts for PCs are sent only then.
// Days runs Monday..Sunday; each entry is "HH:MM-HH:MM" or "" (closed).
type Hours struct {
	TZ   string    `json:"tz"`
	Days [7]string `json:"days"`
}

const defaultTZ = "Europe/Copenhagen"

func parseHours(raw string) (*Hours, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var h Hours
	if err := json.Unmarshal([]byte(raw), &h); err != nil {
		return nil, err
	}
	if h.TZ == "" {
		h.TZ = defaultTZ
	}
	if _, err := time.LoadLocation(h.TZ); err != nil {
		return nil, fmt.Errorf("unknown time zone %q", h.TZ)
	}
	for i, d := range h.Days {
		d = strings.TrimSpace(d)
		h.Days[i] = d
		if d == "" {
			continue
		}
		if _, _, err := dayRange(d); err != nil {
			return nil, err
		}
	}
	return &h, nil
}

// dayRange parses "HH:MM-HH:MM" into minutes after midnight. An end at or
// before the start runs past midnight.
func dayRange(s string) (int, int, error) {
	a, b, ok := strings.Cut(s, "-")
	if !ok {
		return 0, 0, fmt.Errorf("opening hours %q: use HH:MM-HH:MM", s)
	}
	from, err1 := clockMinutes(a)
	to, err2 := clockMinutes(b)
	if err1 != nil || err2 != nil {
		return 0, 0, fmt.Errorf("opening hours %q: use HH:MM-HH:MM", s)
	}
	if to <= from {
		to += 24 * 60
	}
	return from, to, nil
}

func clockMinutes(s string) (int, error) {
	t, err := time.Parse("15:04", strings.TrimSpace(s))
	if err != nil {
		// allow "8:00"
		t, err = time.Parse("3:04", strings.TrimSpace(s))
		if err != nil {
			return 0, err
		}
	}
	return t.Hour()*60 + t.Minute(), nil
}

// openFor reports how long the location has been open at t (0, false when
// closed). Ranges from the previous day that run past midnight count.
func (h *Hours) openFor(t time.Time) (time.Duration, bool) {
	loc, err := time.LoadLocation(h.TZ)
	if err != nil {
		loc = time.Local
	}
	t = t.In(loc)
	// Monday = 0
	today := (int(t.Weekday()) + 6) % 7
	mins := t.Hour()*60 + t.Minute()
	secs := time.Duration(t.Second()) * time.Second
	for back := 0; back <= 1; back++ {
		d := h.Days[(today-back+7)%7]
		if d == "" {
			continue
		}
		from, to, err := dayRange(d)
		if err != nil {
			continue
		}
		m := mins + back*24*60
		if m >= from && m < to {
			return time.Duration(m-from)*time.Minute + secs, true
		}
	}
	return 0, false
}

// hoursFor returns the opening hours that apply to a group: its own, or
// the nearest parent's.
func hoursFor(groups map[int64]*store.Group, gid *int64) *Hours {
	seen := map[int64]bool{}
	for gid != nil && !seen[*gid] {
		seen[*gid] = true
		g, ok := groups[*gid]
		if !ok {
			return nil
		}
		if h, err := parseHours(g.Hours); err == nil && h != nil {
			return h
		}
		gid = g.ParentID
	}
	return nil
}

// deviceKind is the stored kind, or "server" for Windows Server and Linux
// machines and "pc" for everything else.
func deviceKind(d *store.Device) string {
	switch d.Kind {
	case "server", "pc":
		return d.Kind
	}
	os := strings.ToLower(d.OS)
	if strings.Contains(os, "server") || strings.Contains(os, "linux") {
		return "server"
	}
	return "pc"
}

func (s *Server) adminSetGroupHours(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "Bad group id")
		return
	}
	var req struct {
		Hours *Hours `json:"hours"` // null = clear (inherit from the parent location)
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Bad request")
		return
	}
	raw := ""
	if req.Hours != nil {
		b, _ := json.Marshal(req.Hours)
		if _, err := parseHours(string(b)); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		raw = string(b)
	}
	if err := s.store.SetGroupHours(r.Context(), id, raw); err != nil {
		if err == store.ErrNotFound {
			writeError(w, http.StatusNotFound, "Location not found")
			return
		}
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
