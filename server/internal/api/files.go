package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/zeonos/rd/server/internal/store"
)

// File browser. The console asks for a folder listing, a download or an
// upload; the server turns each into a short "fs" job for the agent, which
// runs it as SYSTEM. File contents pass through the server's data dir
// (DataDir/files) and are deleted after fileKeep.
//
// - download: the agent posts the file to /api/agent/file, signed with its
//   device key; the console then fetches it from /api/admin/files/{job}.
// - upload: the console posts the file to /api/admin/uploads first and gets
//   a token; the signed job carries the token and the file's SHA-256, and
//   the agent fetches /api/agent/file/{token} and checks the hash.
//
// While the browser is in use the device is told to poll every fastPoll, so
// answers come back in a second or two.

const (
	fsJobTTL      = 2 * time.Minute // a PC that is off does not pick it up later
	fsTransferTTL = 30 * time.Minute
	fileKeep      = time.Hour
	maxFileBytes  = 1 << 30
	fastPollFor   = 3 * time.Minute
	fastPoll      = 2
)

type fsRequest struct {
	Op        string `json:"op"` // list | get | put | mkdir | delete
	Path      string `json:"path"`
	Token     string `json:"token,omitempty"` // put: from /api/admin/uploads
	Overwrite bool   `json:"overwrite,omitempty"`
}

// fsBody is the job body the agent gets.
type fsBody struct {
	Op        string `json:"op"`
	Path      string `json:"path"`
	URL       string `json:"url,omitempty"`
	SHA256    string `json:"sha256,omitempty"`
	Size      int64  `json:"size,omitempty"`
	Overwrite bool   `json:"overwrite,omitempty"`
}

func (s *Server) filesDir(sub string) string { return filepath.Join(s.cfg.DataDir, "files", sub) }

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *Server) markFastPoll(id string, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fastPoll == nil {
		s.fastPoll = map[string]time.Time{}
	}
	s.fastPoll[id] = now.Add(fastPollFor)
}

func (s *Server) pollPeriod(id string, now time.Time) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if until, ok := s.fastPoll[id]; ok {
		if now.Before(until) {
			return fastPoll
		}
		delete(s.fastPoll, id)
	}
	return agentPollPeriod
}

// adminFiles starts a file job on one device.
func (s *Server) adminFiles(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req fsRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Bad request")
		return
	}
	d, err := s.store.GetDevice(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "Device not found")
			return
		}
		s.internalError(w, err)
		return
	}
	now := s.now()
	if !d.Online(now) {
		writeError(w, http.StatusConflict, "The device is offline")
		return
	}
	if len(req.Path) > 1000 || strings.ContainsRune(req.Path, 0) {
		writeError(w, http.StatusBadRequest, "Bad path")
		return
	}
	body := fsBody{Op: req.Op, Path: req.Path, Overwrite: req.Overwrite}
	ttl := fsJobTTL
	name := ""
	switch req.Op {
	case "list":
		name = "Browse " + req.Path
	case "mkdir", "delete":
		if strings.TrimSpace(req.Path) == "" {
			writeError(w, http.StatusBadRequest, "path is required")
			return
		}
		name = req.Op + " " + req.Path
	case "get":
		if strings.TrimSpace(req.Path) == "" {
			writeError(w, http.StatusBadRequest, "path is required")
			return
		}
		name, ttl = "Download "+req.Path, fsTransferTTL
	case "put":
		if strings.TrimSpace(req.Path) == "" || !validToken(req.Token) {
			writeError(w, http.StatusBadRequest, "path and token are required")
			return
		}
		meta, err := s.readUploadMeta(req.Token)
		if err != nil {
			writeError(w, http.StatusBadRequest, "That upload has expired. Upload the file again.")
			return
		}
		body.URL, body.SHA256, body.Size = "/api/agent/file/"+req.Token, meta.SHA256, meta.Size
		name, ttl = "Upload "+req.Path, fsTransferTTL
	default:
		writeError(w, http.StatusBadRequest, "op must be list, get, put, mkdir or delete")
		return
	}
	b, _ := json.Marshal(body)
	j := &store.Job{Kind: "fs", Name: name, Body: string(b), RunAs: "system", TimeoutSec: int(ttl / time.Second),
		Target: id, CreatedBy: userFrom(r).Name, NotBefore: now, Deadline: now.Add(ttl)}
	if err := s.store.CreateJob(r.Context(), j, []string{id}); err != nil {
		s.internalError(w, err)
		return
	}
	s.markFastPoll(id, now)
	if req.Op != "list" {
		s.cfg.Logger.Info("file job", "job", j.ID, "device", id, "op", req.Op, "path", req.Path, "by", userFrom(r).Name)
	}
	writeJSON(w, http.StatusOK, map[string]any{"job": j.ID})
}

// adminFileJob reports a file job's state; the console polls it.
func (s *Server) adminFileJob(w http.ResponseWriter, r *http.Request) {
	jid, err := strconv.ParseInt(r.PathValue("job"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Bad job")
		return
	}
	j, runs, err := s.store.GetJob(r.Context(), jid)
	if err != nil || j.Kind != "fs" || len(runs) != 1 || runs[0].DeviceID != r.PathValue("id") {
		writeError(w, http.StatusNotFound, "Job not found")
		return
	}
	s.markFastPoll(runs[0].DeviceID, s.now())
	out := map[string]any{"status": runs[0].Status, "output": runs[0].Output}
	if runs[0].Status == store.RunSuccess {
		var b fsBody
		json.Unmarshal([]byte(j.Body), &b)
		if b.Op == "get" {
			if _, err := os.Stat(s.filesDir(strconv.FormatInt(jid, 10))); err == nil {
				out["download"] = fmt.Sprintf("/api/admin/files/%d", jid)
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// adminDownloadFile hands a file the agent sent to the console.
func (s *Server) adminDownloadFile(w http.ResponseWriter, r *http.Request) {
	longTransfer(w)
	jid, err := strconv.ParseInt(r.PathValue("job"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Bad job")
		return
	}
	j, _, err := s.store.GetJob(r.Context(), jid)
	if err != nil || j.Kind != "fs" {
		writeError(w, http.StatusNotFound, "Not found")
		return
	}
	var b fsBody
	json.Unmarshal([]byte(j.Body), &b)
	f, err := os.Open(s.filesDir(strconv.FormatInt(jid, 10)))
	if err != nil {
		writeError(w, http.StatusNotFound, "The file is no longer on the server. Download it again.")
		return
	}
	defer f.Close()
	name := winBase(b.Path)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q; filename*=UTF-8''%s", asciiName(name), urlPathEscape(name)))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", time.Time{}, f)
}

type uploadMeta struct {
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
	Name   string `json:"name"`
}

// longTransfer lifts the server's 30-second read and write timeouts for a
// file transfer.
func longTransfer(w http.ResponseWriter) {
	rc := http.NewResponseController(w)
	until := time.Now().Add(fsTransferTTL)
	rc.SetReadDeadline(until)
	rc.SetWriteDeadline(until)
}

func validToken(t string) bool {
	if len(t) != 32 {
		return false
	}
	_, err := hex.DecodeString(t)
	return err == nil
}

func (s *Server) readUploadMeta(token string) (*uploadMeta, error) {
	b, err := os.ReadFile(s.filesDir("up-" + token + ".json"))
	if err != nil {
		return nil, err
	}
	var m uploadMeta
	return &m, json.Unmarshal(b, &m)
}

// adminUpload stores a file the console wants to send to a device.
func (s *Server) adminUpload(w http.ResponseWriter, r *http.Request) {
	longTransfer(w)
	if err := os.MkdirAll(s.filesDir(""), 0o700); err != nil {
		s.internalError(w, err)
		return
	}
	token := randomHex(16)
	path := s.filesDir("up-" + token)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		s.internalError(w, err)
		return
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), http.MaxBytesReader(w, r.Body, maxFileBytes))
	f.Close()
	if err != nil {
		os.Remove(path)
		writeError(w, http.StatusBadRequest, "Upload failed or the file is larger than 1 GB")
		return
	}
	m := uploadMeta{SHA256: hex.EncodeToString(h.Sum(nil)), Size: n, Name: r.URL.Query().Get("name")}
	b, _ := json.Marshal(m)
	if err := os.WriteFile(s.filesDir("up-"+token+".json"), b, 0o600); err != nil {
		os.Remove(path)
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "sha256": m.SHA256, "size": n})
}

// handleAgentFileGet serves an upload to the agent. The token is only in
// the signed job, and the agent checks the SHA-256 from the job.
func (s *Server) handleAgentFileGet(w http.ResponseWriter, r *http.Request) {
	longTransfer(w)
	token := r.PathValue("token")
	if !validToken(token) {
		writeError(w, http.StatusNotFound, "Not found")
		return
	}
	f, err := os.Open(s.filesDir("up-" + token))
	if err != nil {
		writeError(w, http.StatusNotFound, "Not found")
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, "", time.Time{}, f)
}

func FileMessage(id string, job int64, sha, ts string) string {
	return fmt.Sprintf("rd-file\n%s\n%d\n%s\n%s", id, job, sha, ts)
}

// handleAgentFilePost receives a file for a "get" job.
func (s *Server) handleAgentFilePost(w http.ResponseWriter, r *http.Request) {
	id, ts, sum, sig := r.Header.Get("X-RD-ID"), r.Header.Get("X-RD-TS"), strings.ToLower(r.Header.Get("X-RD-SHA256")), r.Header.Get("X-RD-Sig")
	jid, err := strconv.ParseInt(r.Header.Get("X-RD-Job"), 10, 64)
	if err != nil || len(sum) != 64 {
		writeError(w, http.StatusBadRequest, "Bad request")
		return
	}
	dev, err := s.verifyAgent(r.Context(), id, ts, sig, FileMessage(id, jid, sum, ts))
	if err != nil {
		s.cfg.Logger.Warn("agent file rejected", "id", id, "ip", s.clientIP(r), "err", err)
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	longTransfer(w)
	j, runs, err := s.store.GetJob(r.Context(), jid)
	if err != nil || j.Kind != "fs" || len(runs) != 1 || runs[0].DeviceID != dev.ID || runs[0].Status != store.RunSent {
		writeError(w, http.StatusNotFound, "No such download")
		return
	}
	var b fsBody
	if json.Unmarshal([]byte(j.Body), &b) != nil || b.Op != "get" {
		writeError(w, http.StatusNotFound, "No such download")
		return
	}
	if err := os.MkdirAll(s.filesDir(""), 0o700); err != nil {
		s.internalError(w, err)
		return
	}
	final := s.filesDir(strconv.FormatInt(jid, 10))
	tmp := final + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		s.internalError(w, err)
		return
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h), http.MaxBytesReader(w, r.Body, maxFileBytes))
	f.Close()
	if err != nil {
		os.Remove(tmp)
		writeError(w, http.StatusBadRequest, "Upload failed or the file is larger than 1 GB")
		return
	}
	if hex.EncodeToString(h.Sum(nil)) != sum {
		os.Remove(tmp)
		writeError(w, http.StatusBadRequest, "SHA-256 does not match")
		return
	}
	if err := os.Rename(tmp, final); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}

// cleanFiles deletes transferred files older than fileKeep and old file jobs.
func (s *Server) cleanFiles(now time.Time) {
	entries, _ := os.ReadDir(s.filesDir(""))
	for _, e := range entries {
		if info, err := e.Info(); err == nil && now.Sub(info.ModTime()) > fileKeep {
			os.Remove(s.filesDir(e.Name()))
		}
	}
}

func winBase(p string) string {
	p = strings.TrimRight(p, `\/`)
	if i := strings.LastIndexAny(p, `\/`); i >= 0 {
		p = p[i+1:]
	}
	if p == "" {
		p = "download"
	}
	return p
}

func asciiName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 0x20 || r > 0x7e || r == '"' || r == '\\' {
			b.WriteByte('_')
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func urlPathEscape(s string) string {
	const hexd = "0123456789ABCDEF"
	var b strings.Builder
	for _, c := range []byte(s) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("-._~", c) >= 0 {
			b.WriteByte(c)
		} else {
			b.WriteByte('%')
			b.WriteByte(hexd[c>>4])
			b.WriteByte(hexd[c&15])
		}
	}
	return b.String()
}
