package api

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/zeonos/rd/server/internal/store"
)

func TestHoursOpenFor(t *testing.T) {
	h, err := parseHours(`{"tz":"Europe/Copenhagen","days":["13:00-18:00","","","","14:00-02:00","",""]}`)
	if err != nil {
		t.Fatal(err)
	}
	cph, _ := time.LoadLocation("Europe/Copenhagen")
	at := func(s string) time.Time { x, _ := time.ParseInLocation("2006-01-02 15:04", s, cph); return x }
	cases := []struct {
		t    string
		open bool
		for_ time.Duration
	}{
		{"2027-01-11 12:59", false, 0}, // Monday before opening
		{"2027-01-11 13:30", true, 30 * time.Minute},
		{"2027-01-11 18:00", false, 0},
		{"2027-01-12 14:00", false, 0},             // Tuesday closed
		{"2027-01-15 23:00", true, 9 * time.Hour},  // Friday evening
		{"2027-01-16 01:00", true, 11 * time.Hour}, // past midnight into Saturday
		{"2027-01-16 02:00", false, 0},
	}
	for _, c := range cases {
		d, ok := h.openFor(at(c.t))
		if ok != c.open || d != c.for_ {
			t.Errorf("%s: open=%v for %v, want %v %v", c.t, ok, d, c.open, c.for_)
		}
	}
	if _, err := parseHours(`{"days":["9-17","","","","","",""]}`); err == nil {
		t.Error("bad range accepted")
	}
	if _, err := parseHours(`{"tz":"Mars/Base","days":["","","","","","",""]}`); err == nil {
		t.Error("bad zone accepted")
	}
}

func TestDeviceKind(t *testing.T) {
	for os, want := range map[string]string{"Windows Server 2022 Standard": "server", "Windows 11 Pro": "pc", "Linux / Ubuntu 24.04": "server", "": "pc"} {
		if got := deviceKind(&store.Device{OS: os}); got != want {
			t.Errorf("%q: %s", os, got)
		}
	}
	if deviceKind(&store.Device{OS: "Windows Server", Kind: "pc"}) != "pc" {
		t.Error("stored kind ignored")
	}
}

func TestOfflineAlertsOpeningHours(t *testing.T) {
	e := newEnv(t)
	e.srv.cfg.OfflineAlert = 10 * time.Minute
	ctx := context.Background()
	g, _ := e.st.EnsureGroupPath(ctx, "Club A")
	cph, _ := time.LoadLocation("Europe/Copenhagen")
	monday := time.Date(2027, 1, 11, 0, 0, 0, 0, cph)
	e.st.EnrollDevice(ctx, &store.Device{ID: "1", UUID: "u", Hostname: "pc1", OS: "Windows 11", GroupID: &g.ID})
	e.st.EnrollDevice(ctx, &store.Device{ID: "2", UUID: "v", Hostname: "srv", OS: "Windows Server 2022", GroupID: &g.ID})
	e.st.Heartbeat(ctx, "1", 0, monday.Add(-6*time.Hour))
	e.st.Heartbeat(ctx, "2", 0, monday.Add(-6*time.Hour))

	code, body := e.do("PUT", fmt.Sprintf("/api/admin/groups/%d/hours", g.ID), e.login(), map[string]any{
		"hours": map[string]any{"tz": "Europe/Copenhagen", "days": []string{"13:00-18:00", "", "", "", "", "", ""}}})
	if code != 204 {
		t.Fatalf("set hours: %d %s", code, body)
	}
	count := func(title string) int {
		time.Sleep(20 * time.Millisecond)
		e.mu.Lock()
		defer e.mu.Unlock()
		n := 0
		for _, x := range e.notes {
			if strings.HasPrefix(x, title) {
				n++
			}
		}
		return n
	}
	check := func(at time.Duration) { // the server stays online throughout
		e.st.Heartbeat(ctx, "2", 0, monday.Add(at))
		e.srv.checkOffline(ctx, monday.Add(at))
	}
	check(-5 * time.Hour) // first pass: state only
	check(1 * time.Hour)  // night: PC off, closed
	check(13*time.Hour + 5*time.Minute)
	if n := count("RD: device offline"); n != 0 {
		t.Fatalf("alerts while closed or just opened: %d", n)
	}
	check(13*time.Hour + 15*time.Minute)
	if n := count("RD: device offline"); n != 1 {
		t.Fatalf("PC off while open: %d alerts", n)
	}
	// closing: forgotten quietly, no back-online message
	check(19 * time.Hour)
	if n := count("RD: device back online"); n != 0 {
		t.Fatalf("back online at closing: %d", n)
	}
	// a server is always expected online
	e.srv.checkOffline(ctx, monday.Add(20*time.Hour))
	if n := count("RD: device offline"); n != 2 {
		t.Fatalf("server offline not reported: %d", n)
	}

	// marking the PC as a server makes it alert outside hours too
	code, body = e.do("PUT", "/api/admin/devices/1", e.login(), map[string]any{"kind": "server"})
	if code != 200 || !strings.Contains(body, `"kind":"server"`) || !strings.Contains(body, `"kind_set":"server"`) {
		t.Fatalf("set kind: %d %s", code, body)
	}
	e.srv.checkOffline(ctx, monday.Add(21*time.Hour))
	if n := count("RD: device offline"); n != 3 {
		t.Fatalf("kind server: %d", n)
	}
	code, body = e.do("GET", "/api/admin/groups", e.login(), nil)
	if code != 200 || !strings.Contains(body, `"13:00-18:00"`) {
		t.Fatalf("groups: %s", body)
	}
	if code, _ := e.do("PUT", "/api/admin/devices/1", e.login(), map[string]any{"kind": "laptop"}); code != 400 {
		t.Fatalf("bad kind: %d", code)
	}
}

func TestHealthSummary(t *testing.T) {
	now := time.Date(2027, 1, 15, 12, 0, 0, 0, time.UTC)
	inv := func(reboot bool, avOn bool, disk string, last string) string {
		b, _ := json.Marshal(map[string]any{
			"reboot_pending": reboot, "last_update": last,
			"antivirus":      map[string]any{"name": "Microsoft Defender", "enabled": avOn, "sig_age_days": 1},
			"physical_disks": []map[string]string{{"name": "Samsung SSD", "health": disk, "status": "OK"}},
		})
		return string(b)
	}
	if buildHealth(`{"disks":[]}`, nil, now) != nil {
		t.Fatal("old agent should give no health")
	}
	h := buildHealth(inv(false, true, "Healthy", now.Add(-5*24*time.Hour).Format(time.RFC3339)), nil, now)
	if h.Status != healthOK {
		t.Fatalf("healthy: %+v", h)
	}
	h = buildHealth(inv(true, true, "Healthy", now.Add(-40*24*time.Hour).Format(time.RFC3339)), nil, now)
	if h.Status != healthWarn || h.RebootSince == nil || !h.RebootSince.Equal(now) {
		t.Fatalf("old update: %+v", h)
	}
	later := now.Add(8 * 24 * time.Hour)
	h2 := buildHealth(inv(true, true, "Healthy", now.Add(-1*24*time.Hour).Format(time.RFC3339)), h, later)
	if h2.Status != healthBad || !h2.RebootSince.Equal(now) {
		t.Fatalf("long pending reboot: %+v", h2)
	}
	h3 := buildHealth(inv(false, false, "Unhealthy", ""), nil, now)
	bad := 0
	for _, c := range h3.Checks {
		if c.Status == healthBad {
			bad++
		}
	}
	if bad != 2 || h3.Status != healthBad {
		t.Fatalf("av off + bad disk: %+v", h3)
	}
}

func TestHealthAlert(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.st.EnrollDevice(ctx, &store.Device{ID: "1", UUID: "u", Hostname: "pc1"})
	d, _ := e.st.GetDevice(ctx, "1")
	good := `{"reboot_pending":false,"last_update":"` + e.now.Format(time.RFC3339) + `","antivirus":{"name":"Defender","enabled":true,"sig_age_days":0},"physical_disks":[{"name":"SSD","health":"Healthy"}]}`
	bad := strings.Replace(good, `"health":"Healthy"`, `"health":"Unhealthy"`, 1)
	e.srv.updateHealth(ctx, d, good, e.now)
	d, _ = e.st.GetDevice(ctx, "1")
	e.srv.updateHealth(ctx, d, bad, e.now)
	d, _ = e.st.GetDevice(ctx, "1")
	e.srv.updateHealth(ctx, d, bad, e.now) // still bad: no second alert
	time.Sleep(20 * time.Millisecond)
	e.mu.Lock()
	n := 0
	for _, x := range e.notes {
		if strings.HasPrefix(x, "RD: disks problem") {
			n++
		}
	}
	e.mu.Unlock()
	if n != 1 {
		t.Fatalf("disk alerts: %d (%v)", n, e.notes)
	}
	_, body := e.do("GET", "/api/admin/devices", e.login(), nil)
	if !strings.Contains(body, `"status":"bad"`) {
		t.Fatalf("health not in device list: %s", body)
	}
}
