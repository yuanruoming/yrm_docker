package api

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
)

// Types that are played or shown in the page. They are fixed by the extension and browsers
// are told not to guess, so a file can never be treated as a page with script.
var mediaTypes = map[string]string{
	".mp4": "video/mp4", ".m4v": "video/mp4", ".mov": "video/mp4", // same container as MP4
	".webm": "video/webm", ".mkv": "video/x-matroska", ".avi": "video/x-msvideo",
	".wmv": "video/x-ms-wmv", ".flv": "video/x-flv", ".m2ts": "video/mp2t",
	".mpg": "video/mpeg", ".mpeg": "video/mpeg",
	".mp3": "audio/mpeg", ".flac": "audio/flac", ".wav": "audio/wav", ".ogg": "audio/ogg",
	".opus": "audio/ogg", ".m4a": "audio/mp4", ".aac": "audio/aac", ".wma": "audio/x-ms-wma",
	".pdf": "application/pdf",
}

// handleFileMedia streams a video, a song or a PDF. Range requests make seeking work.
func (s *Server) handleFileMedia(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	kind := mediaTypes[strings.ToLower(filepath.Ext(path))]
	if kind == "" {
		writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "this file cannot be shown"})
		return
	}
	f, info, err := s.files.OpenFile(path)
	if err != nil {
		writeFileError(w, err)
		return
	}
	defer f.Close()
	h := w.Header()
	h.Set("Content-Type", kind)
	h.Set("Content-Disposition", contentDisposition("inline", filepath.Base(path)))
	h.Set("ETag", fmt.Sprintf(`"%x-%x"`, info.Size(), info.ModTime().UnixNano()))
	h.Set("Cache-Control", "private, no-cache")
	// Chrome's PDF reader is a plugin: the panel's own policy (object-src 'none') would block it.
	h.Set("Content-Security-Policy", "frame-ancestors 'self'")
	http.ServeContent(w, r, "", info.ModTime(), f)
}
