package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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
		}
	}
	return g
}

func writeFileError(w http.ResponseWriter, err error) {
	status, msg := http.StatusBadRequest, err.Error()
	switch {
	case errors.Is(err, files.ErrExists), errors.Is(err, files.ErrOffset), errors.Is(err, files.ErrBusy):
		status = http.StatusConflict
	case errors.Is(err, files.ErrOutside), errors.Is(err, files.ErrProtected), errors.Is(err, files.ErrReadOnly):
		status = http.StatusForbidden
	case errors.Is(err, os.ErrDeadlineExceeded), errors.Is(err, io.ErrUnexpectedEOF):
		status, msg = http.StatusRequestTimeout, "connection lost"
	case errors.Is(err, fs.ErrNotExist):
		status, msg = http.StatusNotFound, "it no longer exists"
	case errors.Is(err, fs.ErrPermission):
		status, msg = http.StatusForbidden, "permission denied"
	case errors.Is(err, syscall.ENOSPC):
		status, msg = http.StatusInsufficientStorage, "the disk is full"
	case errors.Is(err, syscall.EROFS):
		status, msg = http.StatusForbidden, "this folder is mounted read-only"
	}
	writeJSON(w, status, map[string]any{"error": msg, "exists": errors.Is(err, files.ErrExists)})
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(v); err != nil {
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
	res := map[string]any{"path": dir, "items": items, "writable": s.files.Writable(dir, g)}
	if total, free, err := diskSpace(dir); err == nil {
		res["total"], res["free"] = total, free
	}
	writeJSON(w, http.StatusOK, res)
}

// handleFileDownload always sends an attachment: nothing in these folders is rendered
// on the panel's origin. Range requests let the browser resume a broken download.
func (s *Server) handleFileDownload(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	f, info, err := s.files.OpenFile(path)
	if err != nil {
		writeFileError(w, err)
		return
	}
	defer f.Close()
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Disposition", attachment(filepath.Base(path)))
	h.Set("ETag", fmt.Sprintf(`"%x-%x"`, info.Size(), info.ModTime().UnixNano()))
	h.Set("Cache-Control", "private, no-cache") // no-store would stop browsers from resuming
	http.ServeContent(w, r, "", info.ModTime(), f)
}

func attachment(name string) string {
	if v := mime.FormatMediaType("attachment", map[string]string{"filename": name}); v != "" {
		return v
	}
	return "attachment"
}

// handleFileSummary tells the delete dialog what is about to go and who is using it.
func (s *Server) handleFileSummary(w http.ResponseWriter, r *http.Request) {
	path := filepath.Clean(r.URL.Query().Get("path"))
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	sum, err := s.files.Summarize(ctx, path)
	if err != nil {
		writeFileError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"summary": sum, "usedBy": s.fileUsers(r.Context(), path)})
}

// fileUsers names the running containers that have path mounted.
func (s *Server) fileUsers(ctx context.Context, path string) []string {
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
	return mountUsers(list, path, s.compose.Roots, selfID)
}

// mountUsers matches path against bind mounts. Items inside a mount only count below a
// compose folder: there a mount is the app's own data, while something like /data mounted
// into a media server holds ordinary files.
func mountUsers(list []docker.ContainerSummary, path string, stackRoots []string, selfID string) []string {
	out := []string{}
	for _, c := range list {
		if c.State != "running" || c.ID == selfID {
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
	if err := s.files.Rename(body.Path, body.Name, s.fileGuard(r.Context())); err != nil {
		writeFileError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleFileDelete(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if err := s.files.Delete(body.Path, s.fileGuard(r.Context())); err != nil {
		writeFileError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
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
