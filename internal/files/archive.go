package files

import (
	"archive/zip"
	"compress/flate"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Already compressed: deflating them again costs time and saves nothing.
var storedExts = func() map[string]bool {
	m := map[string]bool{}
	for _, e := range strings.Fields(`jpg jpeg png gif webp heic heif avif mp4 mkv mov avi webm m4v wmv flv mpg mpeg
		mp3 flac ogg m4a aac opus wma zip rar 7z gz tgz bz2 xz zst docx xlsx pptx apk jar`) {
		m["."+e] = true
	}
	return m
}()

type zipper struct {
	ctx      context.Context
	zw       *zip.Writer
	root     *os.Root
	progress func(n int64)
	skip     func()
}

// add writes rel (and what is in it) under name. Links to files become files; links to
// folders are followed only when selected themselves, as they could lead in circles.
func (z *zipper) add(rel, name string, top bool) error {
	if err := z.ctx.Err(); err != nil {
		return err
	}
	info, err := z.root.Lstat(rel)
	if err != nil {
		return err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		if info, err = z.root.Stat(rel); err != nil || (info.IsDir() && !top) {
			z.skip()
			return nil
		}
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		z.skip()
		return nil
	}
	h, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	h.Name = name
	if info.IsDir() {
		h.Name += "/"
		if _, err := z.zw.CreateHeader(h); err != nil {
			return err
		}
		names, err := readNames(z.root, rel)
		if err != nil {
			return err
		}
		for _, n := range names {
			err := z.add(filepath.Join(rel, n), name+"/"+n, false)
			if err != nil && !errors.Is(err, fs.ErrNotExist) { // removed meanwhile
				return err
			}
		}
		return nil
	}
	f, err := z.root.Open(rel)
	if err != nil {
		return err
	}
	defer f.Close()
	if !storedExts[strings.ToLower(filepath.Ext(name))] {
		h.Method = zip.Deflate
	}
	w, err := z.zw.CreateHeader(h)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, &progressReader{z.ctx, f, z.progress})
	return err
}

// progressReader reports what is read and stops when the context ends.
type progressReader struct {
	ctx    context.Context
	r      io.Reader
	report func(n int64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	if err := p.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := p.r.Read(b)
	p.report(int64(n))
	return n, err
}

func (m *Manager) writeZip(ctx context.Context, w io.Writer, paths []string, progress func(int64), skip func()) error {
	zw := zip.NewWriter(w)
	zw.RegisterCompressor(zip.Deflate, func(out io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(out, flate.BestSpeed)
	})
	for _, p := range paths {
		root, rel, err := m.open(p)
		if err != nil {
			return err
		}
		z := zipper{ctx: ctx, zw: zw, root: root, progress: progress, skip: skip}
		err = z.add(rel, filepath.Base(filepath.Clean(p)), true)
		root.Close()
		if err != nil {
			return itemError(p, err)
		}
	}
	return zw.Close()
}

// StreamZip sends paths as one archive without storing it.
func (m *Manager) StreamZip(ctx context.Context, w io.Writer, paths []string) error {
	return m.writeZip(ctx, w, paths, func(int64) {}, func() {})
}

// Exists checks that path can be reached.
func (m *Manager) Exists(path string) error {
	root, rel, err := m.open(path)
	if err != nil {
		return err
	}
	defer root.Close()
	_, err = root.Lstat(rel)
	return err
}

// jobWriter lets the job stop a write: canceled, or the disk is almost full.
type jobWriter struct {
	w io.Writer
	j *job
}

func (c jobWriter) Write(b []byte) (int, error) {
	n, err := c.w.Write(b)
	if err == nil {
		err = c.j.wrote(int64(n))
	}
	return n, err
}

func (m *Manager) compress(j *job, req JobRequest) error {
	paths := make([]string, len(req.Items))
	var total int64
	for i, it := range req.Items {
		paths[i] = it.Path
		n, err := m.measurePath(j.ctx, it.Path)
		if err != nil {
			return itemError(it.Path, err)
		}
		total += n
	}
	j.update(func(s *JobStatus) { s.Total = total })

	dst, dstRel, err := m.open(req.Dest)
	if err != nil {
		return err
	}
	defer dst.Close()
	tmp, done := j.newTemp(dst, dstRel, 0)
	defer done()
	out, err := dst.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	err = m.writeZip(j.ctx, jobWriter{out, j}, paths, j.progress, j.skip)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	inherit(dst, dstRel, tmp, false)
	name, _, err := pickName(dst, dstRel, req.Name, "", false)
	if err != nil {
		return err
	}
	if err := dst.Rename(tmp, filepath.Join(dstRel, name)); err != nil {
		return err
	}
	j.created(name)
	return nil
}

// multiPart reads name.001, name.002, … (or a single file) as one.
type multiPart struct {
	files []*os.File
	ends  []int64 // offset at which each file ends
	size  int64
}

func (m *multiPart) add(root *os.Root, rel string) error {
	info, err := root.Stat(rel)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return ErrNotFile
	}
	f, err := root.Open(rel)
	if err != nil {
		return err
	}
	m.size += info.Size()
	m.files = append(m.files, f)
	m.ends = append(m.ends, m.size)
	return nil
}

func openParts(root *os.Root, rel string) (*multiPart, error) {
	m := &multiPart{}
	first, split := strings.CutSuffix(rel, ".001")
	if !split {
		if ext := filepath.Ext(rel); strings.EqualFold(ext, ".zip") {
			for _, e := range []string{".z01", ".Z01"} {
				if _, err := root.Lstat(strings.TrimSuffix(rel, ext) + e); err == nil {
					return nil, errors.New("ZIP files split into .z01, .z02, … are not supported")
				}
			}
		}
		if err := m.add(root, rel); err != nil {
			return nil, err
		}
		return m, nil
	}
	for i := 1; ; i++ {
		err := m.add(root, fmt.Sprintf("%s.%03d", first, i))
		if errors.Is(err, fs.ErrNotExist) && i > 1 {
			return m, nil
		}
		if err != nil {
			m.Close()
			return nil, err
		}
	}
}

func (m *multiPart) Close() {
	for _, f := range m.files {
		f.Close()
	}
}

func (m *multiPart) ReadAt(b []byte, off int64) (int, error) {
	done := 0
	for i, f := range m.files {
		if done == len(b) {
			break
		}
		if off >= m.ends[i] {
			continue
		}
		start := int64(0)
		if i > 0 {
			start = m.ends[i-1]
		}
		want := b[done:]
		if left := m.ends[i] - off; int64(len(want)) > left {
			want = want[:left]
		}
		n, err := f.ReadAt(want, off-start)
		done += n
		off += int64(n)
		if n < len(want) {
			if err == nil || err == io.EOF { // shorter than a moment ago
				err = io.ErrUnexpectedEOF
			}
			return done, err
		}
	}
	if done < len(b) {
		return done, io.EOF
	}
	return done, nil
}
