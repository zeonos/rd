package api

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/zeonos/rd/server/internal/store"
)

func TestFileBrowser(t *testing.T) {
	e := newEnv(t)
	e.srv.cfg.DataDir = t.TempDir()
	tok := e.login()
	ctx := context.Background()
	e.st.EnrollDevice(ctx, &store.Device{ID: "7", UUID: "u7"})
	pub, priv, _ := ed25519.GenerateKey(nil)
	e.do("POST", "/api/sysinfo", "", map[string]any{"id": "7", "uuid": "u7", "hostname": "pc7", "rd_pk": base64.StdEncoding.EncodeToString(pub)})

	raw := func(method, path, token string, body []byte, hdr map[string]string) (int, string) {
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.RemoteAddr = "198.51.100.7:5555"
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		e.srv.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	poll := func() ([]JobPayload, int) {
		ts := strconv.FormatInt(e.now.Unix(), 10)
		sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte("rd-poll\n7\n"+ts)))
		_, body := e.do("POST", "/api/agent/poll", "", map[string]any{"id": "7", "ts": ts, "sig": sig})
		var p struct {
			Jobs      []signedJob `json:"jobs"`
			PollAfter int         `json:"poll_after"`
		}
		json.Unmarshal([]byte(body), &p)
		var out []JobPayload
		for _, j := range p.Jobs {
			var x JobPayload
			json.Unmarshal([]byte(j.Payload), &x)
			out = append(out, x)
		}
		return out, p.PollAfter
	}
	result := func(job int64, output string) {
		ts := strconv.FormatInt(e.now.Unix(), 10)
		sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(ResultMessage("7", ts, job, "success", 0, output))))
		if code, body := e.do("POST", "/api/agent/result", "", map[string]any{"id": "7", "ts": ts, "job_id": job, "status": "success", "exit_code": 0, "output": output, "sig": sig}); code != 200 {
			t.Fatalf("result: %d %s", code, body)
		}
	}

	// offline device
	if code, _ := e.do("POST", "/api/admin/devices/7/files", tok, map[string]any{"op": "list", "path": `C:\`}); code != 409 {
		t.Fatalf("offline: %d", code)
	}
	e.st.Heartbeat(ctx, "7", 0, e.now)
	if _, after := poll(); after != agentPollPeriod {
		t.Fatalf("normal poll period: %d", after)
	}

	// list
	code, body := e.do("POST", "/api/admin/devices/7/files", tok, map[string]any{"op": "list", "path": `C:\`})
	if code != 200 {
		t.Fatalf("list: %d %s", code, body)
	}
	listJob := int64(decode(t, body)["job"].(float64))
	jobs, after := poll()
	if len(jobs) != 1 || jobs[0].Kind != "fs" || !strings.Contains(jobs[0].Body, `"op":"list"`) || after != fastPoll {
		t.Fatalf("poll: %+v after %d", jobs, after)
	}
	result(listJob, `{"entries":[]}`)
	_, body = e.do("GET", fmt.Sprintf("/api/admin/devices/7/files/%d", listJob), tok, nil)
	if !strings.Contains(body, `"status":"success"`) {
		t.Fatalf("job state: %s", body)
	}
	if _, body = e.do("GET", "/api/admin/jobs", tok, nil); strings.Contains(body, "Browse") {
		t.Fatalf("file jobs in job history: %s", body)
	}

	// download: the agent posts the file, the console fetches it
	code, body = e.do("POST", "/api/admin/devices/7/files", tok, map[string]any{"op": "get", "path": `C:\logs\app.log`})
	getJob := int64(decode(t, body)["job"].(float64))
	poll()
	content := []byte("log line\n")
	sum := sha256.Sum256(content)
	hexsum := hex.EncodeToString(sum[:])
	ts := strconv.FormatInt(e.now.Unix(), 10)
	hdr := map[string]string{"X-RD-ID": "7", "X-RD-Job": strconv.FormatInt(getJob, 10), "X-RD-TS": ts, "X-RD-SHA256": hexsum,
		"X-RD-Sig": base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(FileMessage("7", getJob, hexsum, ts))))}
	if code, body := raw("POST", "/api/agent/file", "", []byte("tampered"), hdr); code != 400 {
		t.Fatalf("wrong hash accepted: %d %s", code, body)
	}
	if code, body := raw("POST", "/api/agent/file", "", content, hdr); code != 200 {
		t.Fatalf("agent file: %d %s", code, body)
	}
	result(getJob, `{"size":9}`)
	_, body = e.do("GET", fmt.Sprintf("/api/admin/devices/7/files/%d", getJob), tok, nil)
	if !strings.Contains(body, fmt.Sprintf(`"download":"/api/admin/files/%d"`, getJob)) {
		t.Fatalf("no download link: %s", body)
	}
	if code, body := raw("GET", fmt.Sprintf("/api/admin/files/%d", getJob), tok, nil, nil); code != 200 || body != string(content) {
		t.Fatalf("download: %d %q", code, body)
	}
	if code, _ := raw("GET", fmt.Sprintf("/api/admin/files/%d", getJob), "", nil, nil); code != 401 {
		t.Fatalf("download without login: %d", code)
	}

	// upload: console posts the file, the job carries token and hash
	code, body = raw("POST", "/api/admin/uploads?name=a.txt", tok, []byte("hello"), nil)
	if code != 200 {
		t.Fatalf("upload: %d %s", code, body)
	}
	up := decode(t, body)
	code, body = e.do("POST", "/api/admin/devices/7/files", tok, map[string]any{"op": "put", "path": `C:\Temp\a.txt`, "token": up["token"]})
	if code != 200 {
		t.Fatalf("put: %d %s", code, body)
	}
	jobs, _ = poll()
	var b fsBody
	json.Unmarshal([]byte(jobs[0].Body), &b)
	if b.SHA256 != up["sha256"] || b.Size != 5 || !strings.HasPrefix(b.URL, "/api/agent/file/") {
		t.Fatalf("put body: %+v", b)
	}
	if code, body := raw("GET", b.URL, "", nil, nil); code != 200 || body != "hello" {
		t.Fatalf("agent fetch: %d %q", code, body)
	}
	if code, _ := e.do("POST", "/api/admin/devices/7/files", tok, map[string]any{"op": "put", "path": `C:\x`, "token": strings.Repeat("0", 32)}); code != 400 {
		t.Fatalf("unknown token: %d", code)
	}
	if code, _ := e.do("POST", "/api/admin/devices/7/files", tok, map[string]any{"op": "format", "path": `C:\`}); code != 400 {
		t.Fatalf("bad op: %d", code)
	}
}
