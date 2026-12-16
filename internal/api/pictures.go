package api

import (
	"io"
	"log"
	"net/http"
	"os"

	"yrm_docker/internal/thumbs"
)

// What browsers show as a picture and cannot run script. Not SVG.
var viewable = map[string]bool{"image/jpeg": true, "image/png": true, "image/gif": true, "image/webp": true, "image/bmp": true}

// The front end puts size and time in the URL, so a changed file has another URL.
const pictureCache = "private, max-age=604800"

func notAPicture(w http.ResponseWriter) {
	writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": thumbs.ErrUnsupported.Error()})
}

// openPicture goes by the content, the name can be wrong. It answers the request when it fails.
func (s *Server) openPicture(w http.ResponseWriter, r *http.Request) (f *os.File, info os.FileInfo, kind string, ok bool) {
	f, info, err := s.files.OpenFile(r.URL.Query().Get("path"))
	if err != nil {
		writeFileError(w, err)
		return nil, nil, "", false
	}
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	kind = http.DetectContentType(head[:n])
	if _, err := f.Seek(0, io.SeekStart); err != nil || !viewable[kind] {
		f.Close()
		notAPicture(w)
		return nil, nil, "", false
	}
	return f, info, kind, true
}

// handleFileView sends a picture to be shown in the page.
func (s *Server) handleFileView(w http.ResponseWriter, r *http.Request) {
	f, info, kind, ok := s.openPicture(w, r)
	if !ok {
		return
	}
	defer f.Close()
	h := w.Header()
	h.Set("Content-Type", kind)
	h.Set("Content-Security-Policy", mediaCSP)
	h.Set("Cache-Control", pictureCache)
	http.ServeContent(w, r, "", info.ModTime(), f)
}

// handleFilePicture tells the size of a picture, so it has its place before it is loaded.
func (s *Server) handleFilePicture(w http.ResponseWriter, r *http.Request) {
	f, _, _, ok := s.openPicture(w, r)
	if !ok {
		return
	}
	defer f.Close()
	width, height, err := thumbs.Size(f)
	if err != nil {
		notAPicture(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"width": width, "height": height})
}

func (s *Server) handleFileThumb(w http.ResponseWriter, r *http.Request) {
	f, info, _, ok := s.openPicture(w, r)
	if !ok {
		return
	}
	defer f.Close()
	path := r.URL.Query().Get("path")
	data, err := s.thumbs.Get(r.Context(), path, f, info)
	if err != nil {
		if r.Context().Err() == nil {
			log.Printf("[thumbs] %s: %v", path, err)
			notAPicture(w)
		}
		return
	}
	h := w.Header()
	h.Set("Content-Type", http.DetectContentType(data))
	h.Set("Content-Security-Policy", mediaCSP)
	h.Set("Cache-Control", pictureCache)
	_, _ = w.Write(data)
}
