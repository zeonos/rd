package api

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/zeonos/rd/server/internal/store"
)

// Health checks, worked out from each inventory the agent sends.
const (
	healthOK   = "ok"
	healthWarn = "warn"
	healthBad  = "bad"

	updateWarnDays = 35 // Patch Tuesday is monthly; a missed month is a warning
	updateBadDays  = 60
	rebootWarn     = 3 * 24 * time.Hour
	rebootBad      = 7 * 24 * time.Hour
	sigWarnDays    = 3
	sigBadDays     = 7
)

// HealthCheck is one line of the health panel.
type HealthCheck struct {
	Key    string `json:"key"` // av | disk | updates | reboot
	Label  string `json:"label"`
	Status string `json:"status"` // ok | warn | bad
	Detail string `json:"detail"`
}

// HealthSummary is stored per device and shown in the console.
type HealthSummary struct {
	Status      string        `json:"status"` // worst of the checks
	Checks      []HealthCheck `json:"checks"`
	RebootSince *time.Time    `json:"reboot_since,omitempty"`
	LastUpdate  *time.Time    `json:"last_update,omitempty"`
	At          time.Time     `json:"at"`
}

func worse(a, b string) string {
	rank := map[string]int{healthOK: 0, healthWarn: 1, healthBad: 2}
	if rank[b] > rank[a] {
		return b
	}
	return a
}

// buildHealth works out the health summary from an inventory. prev is the
// summary from the previous inventory (nil if none), used to tell how long
// a reboot has been pending. It returns nil for agents too old to report.
func buildHealth(inventory string, prev *HealthSummary, now time.Time) *HealthSummary {
	var inv struct {
		RebootPending bool   `json:"reboot_pending"`
		LastUpdate    string `json:"last_update"`
		Antivirus     *struct {
			Name       string `json:"name"`
			Enabled    bool   `json:"enabled"`
			SigAgeDays int    `json:"sig_age_days"`
		} `json:"antivirus"`
		PhysicalDisks *[]struct {
			Name   string `json:"name"`
			Health string `json:"health"`
			Status string `json:"status"`
		} `json:"physical_disks"`
		SmartFailure bool `json:"smart_failure"`
	}
	if json.Unmarshal([]byte(inventory), &inv) != nil || inv.PhysicalDisks == nil {
		return nil
	}
	h := &HealthSummary{Status: healthOK, At: now}

	// Antivirus
	av := HealthCheck{Key: "av", Label: "Antivirus", Status: healthOK}
	switch a := inv.Antivirus; {
	case a == nil:
		av.Status, av.Detail = healthBad, "No antivirus found"
	case !a.Enabled:
		av.Status, av.Detail = healthBad, a.Name+" is turned off"
	case a.SigAgeDays >= sigBadDays:
		av.Status, av.Detail = healthBad, fmt.Sprintf("%s: definitions %d days old", a.Name, a.SigAgeDays)
	case a.SigAgeDays >= sigWarnDays:
		av.Status, av.Detail = healthWarn, fmt.Sprintf("%s: definitions %d days old", a.Name, a.SigAgeDays)
	default:
		av.Detail = a.Name + " is on and up to date"
	}
	h.Checks = append(h.Checks, av)

	// Disks
	dk := HealthCheck{Key: "disk", Label: "Disks", Status: healthOK, Detail: "All disks healthy"}
	var bad []string
	for _, d := range *inv.PhysicalDisks {
		switch strings.ToLower(d.Health) {
		case "", "healthy":
		case "warning":
			dk.Status = worse(dk.Status, healthWarn)
			bad = append(bad, d.Name+": "+d.Health+" ("+d.Status+")")
		default:
			dk.Status = healthBad
			bad = append(bad, d.Name+": "+d.Health+" ("+d.Status+")")
		}
	}
	if inv.SmartFailure {
		dk.Status = healthBad
		bad = append(bad, "SMART predicts a disk failure")
	}
	if len(bad) > 0 {
		dk.Detail = strings.Join(bad, "; ")
	} else if len(*inv.PhysicalDisks) == 0 {
		dk.Detail = "No disk health reported"
	}
	h.Checks = append(h.Checks, dk)

	// Windows Update
	up := HealthCheck{Key: "updates", Label: "Windows Update", Status: healthOK}
	if t, err := time.Parse(time.RFC3339, inv.LastUpdate); err == nil {
		h.LastUpdate = &t
		days := int(now.Sub(t).Hours() / 24)
		up.Detail = fmt.Sprintf("Last update %d days ago", days)
		if days == 0 {
			up.Detail = "Updated today"
		}
		switch {
		case days >= updateBadDays:
			up.Status = healthBad
		case days >= updateWarnDays:
			up.Status = healthWarn
		}
	} else {
		up.Status, up.Detail = healthWarn, "No installed update found"
	}
	h.Checks = append(h.Checks, up)

	// Pending reboot
	rb := HealthCheck{Key: "reboot", Label: "Restart", Status: healthOK, Detail: "No restart pending"}
	if inv.RebootPending {
		since := now
		if prev != nil && prev.RebootSince != nil {
			since = *prev.RebootSince
		}
		h.RebootSince = &since
		d := now.Sub(since)
		rb.Detail = "Restart pending since " + since.Local().Format("02 Jan")
		switch {
		case d >= rebootBad:
			rb.Status = healthBad
		case d >= rebootWarn:
			rb.Status = healthWarn
		default:
			rb.Detail = "Restart pending (new)"
		}
	}
	h.Checks = append(h.Checks, rb)

	for _, c := range h.Checks {
		h.Status = worse(h.Status, c.Status)
	}
	return h
}

func parseHealth(raw string) *HealthSummary {
	if raw == "" {
		return nil
	}
	var h HealthSummary
	if json.Unmarshal([]byte(raw), &h) != nil {
		return nil
	}
	return &h
}

func healthSummary(d *store.Device) *HealthSummary { return parseHealth(d.Health) }

// updateHealth stores the new health summary and alerts for each check
// that has just gone red.
func (s *Server) updateHealth(ctx context.Context, d *store.Device, inventory string, now time.Time) {
	prev := parseHealth(d.Health)
	h := buildHealth(inventory, prev, now)
	if h == nil {
		return
	}
	b, _ := json.Marshal(h)
	if err := s.store.SetDeviceHealth(ctx, d.ID, string(b)); err != nil {
		s.cfg.Logger.Error("store health", "id", d.ID, "err", err)
		return
	}
	was := map[string]string{}
	if prev != nil {
		for _, c := range prev.Checks {
			was[c.Key] = c.Status
		}
	}
	name := strings.ToUpper(d.Alias)
	if name == "" {
		name = strings.ToUpper(d.Hostname)
	}
	if name == "" {
		name = d.ID
	}
	for _, c := range h.Checks {
		if c.Status == healthBad && was[c.Key] != healthBad {
			s.notify("RD: "+strings.ToLower(c.Label)+" problem on "+name,
				fmt.Sprintf("%s (%s, %s): %s", name, groupName(d), d.ID, c.Detail))
		}
	}
}
