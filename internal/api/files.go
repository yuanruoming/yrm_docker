package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"yrm_docker/internal/docker"
	"yrm_docker/internal/files"
)

// Larger than the front end's chunks (16 MB), small enough for reverse proxies.
const uploadMaxChunk = 64 << 20

func (s *Server) fileGuard(ctx context.Context) files.Guard {
	var g files.Guard
	if self, err := s.docker.Self(ctx); err == nil && self.ComposeWorkingDir != "" {
		g.SelfDir = filepath.Clean(self.ComposeWorkingDir)
	}
	if projects, err := s.compose.ScanProjects(); err == nil {
		for _, p := range projects {
			g.Projects = append(g.Projects, p.Dir)
			g.Files = append(g.Files, filepath.Join(p.Dir, p.File))
		}
	}
	return g
}

func writeFileError(w http.ResponseWriter, err error) {
	status, msg := http.StatusBadRequest, files.Explain(err)
	switch {
	case errors.Is(err, files.ErrExists), errors.Is(err, files.ErrOffset), errors.Is(err, files.ErrBusy):
		status = http.StatusConflict
	case errors.Is(err, files.ErrOutside), errors.Is(err, files.ErrProtected), errors.Is(err, files.ErrReadOnly):
		status = http.StatusForbidden
	case errors.Is(err, files.ErrTooLarge):
		status = http.StatusRequestEntityTooLarge
	case errors.Is(err, files.ErrNotText):
		status = http.StatusUnsupportedMediaType
	case errors.Is(err, os.ErrDeadlineExceeded), errors.Is(err, io.ErrUnexpectedEOF):
		status, msg = http.StatusRequestTimeout, "connection lost"
	case errors.Is(err, fs.ErrNotExist):
		status = http.StatusNotFound
	case errors.Is(err, fs.ErrPermission), errors.Is(err, syscall.EROFS):
		status = http.StatusForbidden
	case errors.Is(err, syscall.ENOSPC), errors.Is(err, files.ErrNoSpace):
		status = http.StatusInsufficientStorage
	}
	writeJSON(w, status, map[string]any{"error": msg, "exists": errors.Is(err, files.ErrExists)})
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return false
	}
	return true
}

func (s *Server) handleFileRoots(w http.ResponseWriter, r *http.Request) {
	type rootInfo struct {
		Path      string `json:"path"`
		Available bool   `json:"available"`
	}
	out := make([]rootInfo, 0, len(s.files.Roots))
	for _, p := range s.files.Roots {
		info, err := os.Stat(p)
		out = append(out, rootInfo{Path: p, Available: err == nil && info.IsDir()})
	}
	writeJSON(w, http.StatusOK, map[string]any{"roots": out})
}

func (s *Server) handleFileList(w http.ResponseWriter, r *http.Request) {
	dir := filepath.Clean(r.URL.Query().Get("path"))
	g := s.fileGuard(r.Context())
	items, err := s.files.List(dir, g)
	if err != nil {
		writeFileError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": dir, "items": items, "writable": s.files.Writable(dir, g)})
}

// handleFileDownload always sends an attachment: nothing in these folders is rendered
// on the panel's origin. Range requests let the browser resume a broken download.
func (s *Server) handleFileDownload(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	s.serveDownload(w, r, path, filepath.Base(path))
}

func (s *Server) serveDownload(w http.ResponseWriter, r *http.Request, path, name string) {
	f, info, err := s.files.OpenFile(path)
	if err != nil {
		writeFileError(w, err)
		return
	}
	defer f.Close()
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Disposition", attachment(name))
	h.Set("ETag", fmt.Sprintf(`"%x-%x"`, info.Size(), info.ModTime().UnixNano()))
	h.Set("Cache-Control", "private, no-cache") // no-store would stop browsers from resuming
	http.ServeContent(w, r, "", info.ModTime(), f)
}

func attachment(name string) string { return contentDisposition("attachment", name) }

func contentDisposition(how, name string) string {
	if v := mime.FormatMediaType(how, map[string]string{"filename": name}); v != "" {
		return v
	}
	return how
}

// handleFileSummary tells what is affected and who is using it, before anything is changed.
func (s *Server) handleFileSummary(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Paths     []string `json:"paths"`
		UsersOnly bool     `json:"usersOnly"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	sum := files.Summary{Complete: true, Dir: len(body.Paths) > 1}
	for i, p := range body.Paths {
		body.Paths[i] = filepath.Clean(p)
		if body.UsersOnly {
			continue
		}
		one, err := s.files.Summarize(ctx, p)
		if err != nil {
			writeFileError(w, err)
			return
		}
		if one.Dir && len(body.Paths) > 1 {
			one.Folders++ // the selected folder itself
		}
		sum.Dir = sum.Dir || one.Dir
		sum.Files += one.Files
		sum.Folders += one.Folders
		sum.Bytes += one.Bytes
		sum.Complete = sum.Complete && one.Complete
	}
	writeJSON(w, http.StatusOK, map[string]any{"summary": sum, "usedBy": s.fileUsers(r.Context(), body.Paths)})
}

// fileUsers names the running containers that have one of the paths mounted.
func (s *Server) fileUsers(ctx context.Context, paths []string) []string {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	list, err := s.docker.ListContainers(ctx)
	if err != nil {
		return []string{}
	}
	selfID := ""
	if self, err := s.docker.Self(ctx); err == nil {
		selfID = self.ID
	}
	out := []string{}
	for _, p := range paths {
		for _, name := range mountUsers(list, p, s.compose.Roots, selfID) {
			if !slices.Contains(out, name) {
				out = append(out, name)
			}
		}
	}
	return out
}

// refuseInUse answers the request when a running container uses one of the paths: moving,
// renaming or deleting them would break the app or damage its data.
func (s *Server) refuseInUse(w http.ResponseWriter, r *http.Request, paths ...string) bool {
	clean := make([]string, len(paths))
	for i, p := range paths {
		clean[i] = filepath.Clean(p)
	}
	users := s.fileUsers(r.Context(), clean)
	if len(users) == 0 {
		return false
	}
	msg := users[0] + " is using this. Stop it first."
	if len(users) > 1 {
		msg = strings.Join(users, ", ") + " are using this. Stop them first."
	}
	writeJSON(w, http.StatusConflict, map[string]any{"error": msg, "usedBy": users})
	return true
}

// mountUsers matches path against bind mounts. Items inside a mount only count below a
// compose folder: there a mount is the app's own data, while something like /data mounted
// into a media server holds ordinary files.
func mountUsers(list []docker.ContainerSummary, path string, stackRoots []string, selfID string) []string {
	out := []string{}
	for _, c := range list {
		active := c.State == "running" || c.State == "paused" || c.State == "restarting"
		if !active || c.ID == selfID {
			continue
		}
		for _, m := range c.Mounts {
			if !filepath.IsAbs(m.Source) {
				continue // named volume
			}
			src := filepath.Clean(m.Source)
			used := pathWithin(src, path)
			for _, root := range stackRoots {
				used = used || (src != root && pathWithin(src, root) && pathWithin(path, src))
			}
			if used {
				out = append(out, c.Name)
				break
			}
		}
	}
	return out
}

func pathWithin(path, root string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (s *Server) handleFileMkdir(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Dir  string `json:"dir"`
		Name string `json:"name"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if err := s.files.Mkdir(body.Dir, body.Name, s.fileGuard(r.Context())); err != nil {
		writeFileError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleFileRename(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
		Name string `json:"name"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if s.refuseInUse(w, r, body.Path) {
		return
	}
	if err := s.files.Rename(body.Path, body.Name, s.fileGuard(r.Context())); err != nil {
		writeFileError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleFileDelete(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Paths []string `json:"paths"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if s.refuseInUse(w, r, body.Paths...) {
		return
	}
	g := s.fileGuard(r.Context())
	for _, p := range body.Paths {
		if err := s.files.Delete(p, g); err != nil {
			if len(body.Paths) > 1 {
				err = fmt.Errorf("%s: %w", filepath.Base(p), err)
			}
			writeFileError(w, err)
			return
		}
		s.favoriteMoved(p, "")
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---- Copy, move, compress, extract ----

func (s *Server) handleFileJobStart(w http.ResponseWriter, r *http.Request) {
	var req files.JobRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if req.Kind == "move" {
		paths := make([]string, len(req.Items))
		for i, it := range req.Items {
			paths[i] = it.Path
		}
		if s.refuseInUse(w, r, paths...) {
			return
		}
	}
	job, err := s.files.StartJob(req, s.fileGuard(r.Context()))
	if err != nil {
		writeFileError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (s *Server) handleFileJobs(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"jobs": s.files.Jobs()})
}

func (s *Server) handleFileJobCancel(w http.ResponseWriter, r *http.Request) {
	s.files.CancelJob(pathParam(r, "id"))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---- Download as ZIP ----

// zipTickets holds selections for a short time: a download is a plain link, and a long
// list of paths does not fit into one.
type zipTickets struct {
	mu   sync.Mutex
	list map[string]zipTicket
}

type zipTicket struct {
	paths   []string
	name    string
	expires time.Time
}

func (z *zipTickets) add(t zipTicket) string {
	z.mu.Lock()
	defer z.mu.Unlock()
	if z.list == nil {
		z.list = map[string]zipTicket{}
	}
	for id, old := range z.list {
		if time.Now().After(old.expires) {
			delete(z.list, id)
		}
	}
	id := rand.Text()
	z.list[id] = t
	return id
}

func (z *zipTickets) get(id string) (zipTicket, bool) {
	z.mu.Lock()
	defer z.mu.Unlock()
	t, ok := z.list[id]
	return t, ok && time.Now().Before(t.expires)
}

func (s *Server) handleZipPrepare(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Paths []string `json:"paths"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if len(body.Paths) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "nothing selected"})
		return
	}
	for _, p := range body.Paths {
		if err := s.files.Exists(p); err != nil {
			writeFileError(w, err)
			return
		}
	}
	name := filepath.Clean(body.Paths[0])
	if len(body.Paths) > 1 {
		name = filepath.Dir(name)
	}
	id := s.zips.add(zipTicket{paths: body.Paths, name: filepath.Base(name) + ".zip", expires: time.Now().Add(10 * time.Minute)})
	writeJSON(w, http.StatusOK, map[string]string{"id": id})
}

func (s *Server) handleZipDownload(w http.ResponseWriter, r *http.Request) {
	t, ok := s.zips.get(pathParam(r, "id"))
	if !ok {
		http.Error(w, "This download has expired. Start it again from the Files window.", http.StatusGone)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/zip")
	h.Set("Content-Disposition", attachment(t.name))
	h.Set("Cache-Control", "no-store")
	if err := s.files.StreamZip(r.Context(), w, t.paths); err != nil {
		if r.Context().Err() == nil {
			log.Printf("[files] ZIP download of %s: %v", t.name, err)
		}
		panic(http.ErrAbortHandler) // the browser must not take the half file for a complete one
	}
}

func (s *Server) handleUploadStart(w http.ResponseWriter, r *http.Request) {
	var u files.Upload
	if !decodeBody(w, r, &u) {
		return
	}
	free := int64(-1)
	if _, f, err := diskSpace(u.Dir); err == nil {
		free = int64(f)
	}
	id, offset, err := s.files.StartUpload(u, free, s.fileGuard(r.Context()))
	if err != nil {
		writeFileError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "offset": offset})
}

// idleReader gives up when the sender goes silent. A dropped connection is not always
// noticed, and a stuck request would block the upload from being continued.
type idleReader struct {
	r  io.Reader
	rc *http.ResponseController
}

func (i idleReader) Read(p []byte) (int, error) {
	_ = i.rc.SetReadDeadline(time.Now().Add(30 * time.Second))
	return i.r.Read(p)
}

func (s *Server) handleUploadChunk(w http.ResponseWriter, r *http.Request) {
	offset, err := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
	if err != nil || offset < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid offset"})
		return
	}
	rc := http.NewResponseController(w)
	body := idleReader{r: http.MaxBytesReader(w, r.Body, uploadMaxChunk), rc: rc}
	next, err := s.files.WriteChunk(r.URL.Query().Get("dir"), pathParam(r, "id"), offset, body, s.fileGuard(r.Context()))
	_ = rc.SetReadDeadline(time.Time{})
	if err != nil {
		writeFileError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"offset": next})
}

func (s *Server) handleUploadFinish(w http.ResponseWriter, r *http.Request) {
	var u files.Upload
	if !decodeBody(w, r, &u) {
		return
	}
	name, err := s.files.FinishUpload(u, s.fileGuard(r.Context()))
	if err != nil {
		writeFileError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": name})
}

func (s *Server) handleUploadCancel(w http.ResponseWriter, r *http.Request) {
	if err := s.files.CancelUpload(r.URL.Query().Get("dir"), pathParam(r, "id"), s.fileGuard(r.Context())); err != nil {
		writeFileError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
