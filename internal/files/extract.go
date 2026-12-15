package files

import (
	"archive/tar"
	"archive/zip"
	"compress/bzip2"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bodgit/sevenzip"
	"github.com/klauspost/compress/zstd"
	"github.com/nwaples/rardecode/v2"
	"github.com/ulikunitz/xz"
	"golang.org/x/text/encoding/simplifiedchinese"
)

var (
	errPassword = errors.New("archives with a password are not supported")
	errUnsafe   = errors.New("the archive contains a path that points outside its folder")
	errDamaged  = errors.New("the archive is damaged or incomplete")
	errMethod   = errors.New("the archive uses a compression method that is not supported")
	errNotFirst = errors.New("this is not the first part of the archive")
	errMissing  = errors.New("a part of this archive is missing")
)

var archiveExts = []struct{ ext, kind string }{
	{".tar.gz", "gz"}, {".tar.bz2", "bz2"}, {".tar.xz", "xz"}, {".tar.zst", "zst"},
	{".tgz", "gz"}, {".tbz2", "bz2"}, {".txz", "xz"}, {".tzst", "zst"},
	{".tar", "tar"}, {".zip", "zip"}, {".7z", "7z"}, {".rar", "rar"},
}

// archiveType returns the kind of archive and the name of the folder it is extracted to.
func archiveType(name string) (kind, base string, ok bool) {
	base = strings.TrimSuffix(name, ".001")
	for _, a := range archiveExts {
		if len(base) <= len(a.ext) || !strings.EqualFold(base[len(base)-len(a.ext):], a.ext) {
			continue
		}
		base = base[:len(base)-len(a.ext)]
		if a.kind == "rar" { // name.part1.rar, name.part01.rar
			if i := strings.LastIndex(strings.ToLower(base), ".part"); i > 0 && strings.Trim(base[i+5:], "0123456789") == "" {
				base = base[:i]
			}
		}
		if strings.Trim(base, ". ") == "" {
			base = "archive"
		}
		return a.kind, base, true
	}
	return "", "", false
}

func (m *Manager) extract(j *job, req JobRequest) error {
	for i, it := range req.Items {
		if err := m.extractOne(j, it.Path, i); err != nil {
			return itemError(it.Path, err)
		}
	}
	return nil
}

func (m *Manager) extractOne(j *job, archive string, n int) error {
	kind, base, _ := archiveType(filepath.Base(archive))
	src, srcRel, err := m.open(archive)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, dstRel, err := m.open(j.dest)
	if err != nil {
		return err
	}
	defer dst.Close()
	like, err := dst.Stat(dstRel)
	if err != nil {
		return err
	}
	tmp, done := j.newTemp(dst, dstRel, n)
	defer done()
	if err := dst.Mkdir(tmp, 0o700); err != nil {
		return err
	}
	x := &extractor{j: j, dst: dst, base: tmp, like: like, dirs: map[string]time.Time{}}
	if err := x.read(kind, src, srcRel); err != nil {
		return archiveError(err)
	}
	if err := x.finish(); err != nil {
		return err
	}

	names, err := readNames(dst, tmp)
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return errors.New("the archive is empty")
	}
	// An archive that already holds one folder of that name does not get a second one around it.
	result := tmp
	if _, isDir := x.dirs[names[0]]; isDir && len(names) == 1 && strings.EqualFold(names[0], base) {
		result, base = filepath.Join(tmp, names[0]), names[0]
	} else {
		inheritFrom(dst, tmp, like, true, false)
	}
	name, _, err := pickName(dst, dstRel, base, "keep", true)
	if err != nil {
		return err
	}
	if err := dst.Rename(result, filepath.Join(dstRel, name)); err != nil {
		return err
	}
	j.created(name)
	return nil
}

func archiveError(err error) error {
	var read *sevenzip.ReadError
	var pathErr *fs.PathError
	switch {
	case errors.As(err, &read) && read.Encrypted,
		errors.Is(err, rardecode.ErrArchiveEncrypted), errors.Is(err, rardecode.ErrArchivedFileEncrypted), errors.Is(err, rardecode.ErrBadPassword):
		return errPassword
	case errors.Is(err, rardecode.ErrBadVolumeNumber):
		return errNotFirst
	case errors.Is(err, zip.ErrAlgorithm):
		return errMethod
	case errors.As(err, &pathErr):
		return err
	case errors.Is(err, zip.ErrFormat), errors.Is(err, zip.ErrChecksum), errors.Is(err, tar.ErrHeader), errors.Is(err, gzip.ErrHeader),
		errors.Is(err, gzip.ErrChecksum), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, io.EOF):
		return errDamaged
	}
	for _, lib := range []string{"rardecode: ", "sevenzip: ", "xz: ", "lzma: ", "flate: ", "bzip2 "} {
		if strings.Contains(err.Error(), lib) {
			return fmt.Errorf("%w (%v)", errDamaged, err)
		}
	}
	return err
}

// entry is one item of an archive, whatever the format.
type entry struct {
	name     string
	dir      bool
	exec     bool
	special  bool
	modified time.Time
	link     string // target of a symbolic link
	hard     string // another entry with the same contents
	open     func() (io.ReadCloser, error)
}

type extractor struct {
	j     *job
	dst   *os.Root
	base  string // folder everything goes into, relative to dst
	like  os.FileInfo
	dirs  map[string]time.Time // created folders and their dates
	order []string             // the same, parents first
	links []entry              // created last, so that nothing is written through them
}

func (x *extractor) read(kind string, src *os.Root, rel string) error {
	if kind == "rar" {
		return x.rar(src, rel)
	}
	parts, err := openParts(src, rel)
	if err != nil {
		return err
	}
	defer parts.Close()
	switch kind {
	case "zip":
		return x.zip(parts)
	case "7z":
		return x.sevenZip(parts)
	}
	return x.tar(parts, kind)
}

// clean checks a path from an archive and returns it relative to the target folder.
// An empty result means the entry is not wanted.
func clean(name string) (string, error) {
	if !utf8.ValidString(name) {
		// Old Windows programs write names in the local encoding without saying which.
		if s, err := simplifiedchinese.GB18030.NewDecoder().String(name); err == nil && !strings.ContainsRune(s, utf8.RuneError) {
			name = s
		} else {
			name = strings.ToValidUTF8(name, "_")
		}
	}
	var parts []string
	for _, p := range strings.Split(strings.ReplaceAll(name, `\`, "/"), "/") {
		switch {
		case p == "" || p == ".":
			continue
		case p == "..", strings.ContainsRune(p, 0):
			return "", errUnsafe
		}
		parts = append(parts, p)
	}
	if len(parts) > 0 && parts[0] == "__MACOSX" {
		return "", nil
	}
	return strings.Join(parts, "/"), nil
}

func (x *extractor) path(rel string) string { return filepath.Join(x.base, filepath.FromSlash(rel)) }

func (x *extractor) mkdir(rel string) error {
	if _, ok := x.dirs[rel]; ok || rel == "." {
		return nil
	}
	if err := x.mkdir(path.Dir(rel)); err != nil {
		return err
	}
	if err := x.dst.Mkdir(x.path(rel), 0o700); err != nil {
		return err
	}
	x.dirs[rel] = time.Time{}
	x.order = append(x.order, rel)
	return nil
}

func (x *extractor) add(e entry) error {
	if err := x.j.ctx.Err(); err != nil {
		return err
	}
	rel, err := clean(e.name)
	if err != nil || rel == "" {
		return err
	}
	if e.special {
		x.j.skip()
		return nil
	}
	if e.dir {
		if err := x.mkdir(rel); err != nil {
			return err
		}
		x.dirs[rel] = e.modified
		return nil
	}
	if err := x.mkdir(path.Dir(rel)); err != nil {
		return err
	}
	if e.link != "" || e.hard != "" {
		e.name = rel
		x.links = append(x.links, e)
		return nil
	}

	in, err := e.open()
	if err != nil {
		return err
	}
	defer in.Close()
	to := x.path(rel)
	const flags = os.O_WRONLY | os.O_CREATE | os.O_EXCL
	out, err := x.dst.OpenFile(to, flags, 0o600)
	if errors.Is(err, fs.ErrExist) { // listed twice: the last one counts
		if err := x.dst.Remove(to); err != nil {
			return err
		}
		out, err = x.dst.OpenFile(to, flags, 0o600)
	}
	if err != nil {
		return err
	}
	_, err = io.Copy(jobWriter{out, x.j}, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	inheritFrom(x.dst, to, x.like, false, e.exec)
	if !e.modified.IsZero() {
		_ = x.dst.Chtimes(to, e.modified, e.modified)
	}
	return nil
}

func (x *extractor) finish() error {
	for _, e := range x.links {
		if err := x.j.ctx.Err(); err != nil {
			return err
		}
		to := x.path(e.name)
		if e.hard != "" {
			from, err := clean(e.hard)
			if err != nil || from == "" || x.dst.Link(x.path(from), to) != nil {
				x.j.skip()
			}
			continue
		}
		// Only links that stay inside the extracted folder.
		target := path.Join(path.Dir(e.name), e.link)
		if path.IsAbs(e.link) || target == ".." || strings.HasPrefix(target, "../") || x.dst.Symlink(e.link, to) != nil {
			x.j.skip()
			continue
		}
		if uid, gid, ok := ownerOf(x.like); ok {
			_ = x.dst.Lchown(to, uid, gid)
		}
	}
	for i := len(x.order) - 1; i >= 0; i-- {
		rel := x.order[i]
		inheritFrom(x.dst, x.path(rel), x.like, true, false)
		if t := x.dirs[rel]; !t.IsZero() {
			_ = x.dst.Chtimes(x.path(rel), t, t)
		}
	}
	return x.j.ctx.Err()
}

// counted reports what is read from an entry as progress.
func (x *extractor) counted(open func() (io.ReadCloser, error)) func() (io.ReadCloser, error) {
	return func() (io.ReadCloser, error) {
		r, err := open()
		if err != nil {
			return nil, err
		}
		return struct {
			io.Reader
			io.Closer
		}{&progressReader{x.j.ctx, r, x.j.progress}, r}, nil
	}
}

// fromInfo fills in what zip and 7z describe the same way.
func fromInfo(name string, mode fs.FileMode, modified time.Time, open func() (io.ReadCloser, error)) (entry, error) {
	e := entry{name: name, dir: mode.IsDir(), exec: mode&0o100 != 0, modified: modified, open: open}
	switch {
	case mode&fs.ModeSymlink != 0:
		r, err := open()
		if err != nil {
			return e, err
		}
		defer r.Close()
		b, err := io.ReadAll(io.LimitReader(r, 4096))
		if err != nil {
			return e, err
		}
		e.link = string(b)
	case !mode.IsDir() && !mode.IsRegular():
		e.special = true
	}
	return e, nil
}

func (x *extractor) zip(src *multiPart) error {
	r, err := zip.NewReader(src, src.size)
	if err != nil {
		return err
	}
	r.RegisterDecompressor(12, func(in io.Reader) io.ReadCloser { return io.NopCloser(bzip2.NewReader(in)) })
	r.RegisterDecompressor(zstd.ZipMethodWinZip, zstd.ZipDecompressor())
	var total uint64
	for _, f := range r.File {
		if f.Flags&1 != 0 {
			return errPassword
		}
		total += f.UncompressedSize64
	}
	if err := x.j.expect(int64(min(total, 1<<62))); err != nil {
		return err
	}
	for _, f := range r.File {
		mode := f.Mode()
		if host := f.CreatorVersion >> 8; host != 3 && host != 19 { // not made on Unix or macOS: no real permissions
			mode &^= 0o111
		}
		e, err := fromInfo(f.Name, mode, f.Modified, x.counted(f.Open))
		if err != nil {
			return err
		}
		if err := x.add(e); err != nil {
			return err
		}
	}
	return nil
}

func (x *extractor) sevenZip(src *multiPart) error {
	r, err := sevenzip.NewReader(src, src.size)
	if err != nil {
		return err
	}
	var total uint64
	for _, f := range r.File {
		total += f.UncompressedSize
	}
	if err := x.j.expect(int64(min(total, 1<<62))); err != nil {
		return err
	}
	for _, f := range r.File {
		mode := f.Mode()
		if f.Attributes&0x8000 == 0 { // no Unix permissions stored
			mode &^= 0o111
		}
		e, err := fromInfo(f.Name, mode, f.Modified, x.counted(f.Open))
		if err != nil {
			return err
		}
		if err := x.add(e); err != nil {
			return err
		}
	}
	return nil
}

func (x *extractor) rar(src *os.Root, rel string) error {
	name := filepath.ToSlash(rel)
	opts := []rardecode.Option{rardecode.FileSystem(src.FS()), rardecode.MaxDictionarySize(1 << 30)}
	list, err := rardecode.List(name, opts...)
	if errors.Is(err, fs.ErrNotExist) {
		return errMissing
	}
	if err != nil {
		return err
	}
	var total int64
	for _, f := range list {
		if f.Encrypted || f.HeaderEncrypted {
			return errPassword
		}
		if !f.UnKnownSize {
			total += f.UnPackedSize
		}
	}
	if err := x.j.expect(total); err != nil {
		return err
	}
	r, err := rardecode.OpenReader(name, opts...)
	if err != nil {
		return err
	}
	defer r.Close()
	for {
		h, err := r.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		mode := h.Mode()
		e := entry{
			name: h.Name, dir: h.IsDir, modified: h.ModificationTime,
			exec: h.HostOS == rardecode.HostOSUnix && mode&0o100 != 0,
			open: x.counted(func() (io.ReadCloser, error) { return io.NopCloser(r), nil }),
		}
		switch {
		case h.LinkTarget != "" && mode&fs.ModeSymlink != 0:
			e.link = h.LinkTarget
		case h.LinkTarget != "":
			e.hard = h.LinkTarget
		}
		if err := x.add(e); err != nil {
			return err
		}
	}
}

// tar reports as progress how much of the archive has been read: the size of the
// contents is not known beforehand.
func (x *extractor) tar(src *multiPart, kind string) error {
	x.j.update(func(s *JobStatus) { s.Total += src.size })
	var in io.Reader = &progressReader{x.j.ctx, io.NewSectionReader(src, 0, src.size), x.j.progress}
	var err error
	switch kind {
	case "gz":
		in, err = gzip.NewReader(in)
	case "bz2":
		in = bzip2.NewReader(in)
	case "xz":
		in, err = xz.NewReader(in)
	case "zst":
		var d *zstd.Decoder
		if d, err = zstd.NewReader(in); err == nil {
			defer d.Close()
			in = d
		}
	}
	if err != nil {
		return err
	}
	r := tar.NewReader(in)
	for {
		h, err := r.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		e := entry{
			name: h.Name, modified: h.ModTime, exec: h.Mode&0o100 != 0,
			open: func() (io.ReadCloser, error) { return io.NopCloser(r), nil },
		}
		switch h.Typeflag {
		case tar.TypeReg, tar.TypeGNUSparse:
		case tar.TypeDir:
			e.dir = true
		case tar.TypeSymlink:
			e.link = h.Linkname
		case tar.TypeLink:
			e.hard = h.Linkname
		case tar.TypeXGlobalHeader:
			continue
		default:
			e.special = true
		}
		if err := x.add(e); err != nil {
			return err
		}
	}
}
