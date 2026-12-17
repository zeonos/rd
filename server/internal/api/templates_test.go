package api

import "testing"

func TestTemplatesLoad(t *testing.T) {
	ts, err := loadTemplates()
	if err != nil {
		t.Fatal(err)
	}
	if len(ts) < 8 {
		t.Fatalf("got %d templates", len(ts))
	}
	for _, x := range ts {
		if x.Name == "" || x.Description == "" || x.Body == "" {
			t.Errorf("%s: missing name, description or body", x.Key)
		}
		if x.Body[0] == '#' && len(x.Body) > 7 && x.Body[:7] == "# name:" {
			t.Errorf("%s: header left in body", x.Key)
		}
	}
	if ts[0].Params[0].Name != "DAYS" || ts[0].Params[0].Default != "2" {
		t.Errorf("params not parsed: %+v", ts[0].Params)
	}
}
