package api

import (
	"embed"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/zeonos/rd/server/internal/store"
)

// Built-in script templates. Each file in templates/ starts with "# key:
// value" lines (name, description, run_as, timeout, param NAME=default
// description); the rest is the script.
//
//go:embed templates/*.ps1
var templateFS embed.FS

type scriptTemplate struct {
	Key string `json:"key"`
	store.Script
}

func loadTemplates() ([]scriptTemplate, error) {
	entries, err := templateFS.ReadDir("templates")
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	out := make([]scriptTemplate, 0, len(entries))
	for _, e := range entries {
		b, err := templateFS.ReadFile("templates/" + e.Name())
		if err != nil {
			return nil, err
		}
		t := scriptTemplate{Key: strings.TrimSuffix(e.Name(), ".ps1")}
		t.Shell, t.RunAs, t.TimeoutSec = "powershell", "system", 300
		t.Params = []store.ScriptParam{}
		lines := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
		i := 0
		for ; i < len(lines); i++ {
			l := lines[i]
			if !strings.HasPrefix(l, "# ") {
				break
			}
			k, v, ok := strings.Cut(strings.TrimPrefix(l, "# "), ":")
			if !ok {
				break
			}
			v = strings.TrimSpace(v)
			switch k {
			case "name":
				t.Name = v
			case "description":
				t.Description = v
			case "run_as":
				t.RunAs = v
			case "timeout":
				t.TimeoutSec, _ = strconv.Atoi(v)
			case "param":
				nv, desc, _ := strings.Cut(v, " ")
				n, def, _ := strings.Cut(nv, "=")
				t.Params = append(t.Params, store.ScriptParam{Name: n, Default: def, Description: strings.TrimSpace(desc)})
			default:
				i = len(lines) // not a header line: whole file is the body
			}
		}
		t.Body = strings.TrimLeft(strings.Join(lines[i:], "\n"), "\n")
		if err := validateScript(&t.Script); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

func (s *Server) adminScriptTemplates(w http.ResponseWriter, r *http.Request) {
	t, err := loadTemplates()
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}
