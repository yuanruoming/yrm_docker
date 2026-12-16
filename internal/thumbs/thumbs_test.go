package thumbs

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// picture is red on the left half and blue on the right.
func picture(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{230, 10, 10, 255}
			if x >= w/2 {
				c = color.RGBA{10, 10, 230, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func withOrientation(jpg []byte, o uint16) []byte {
	tiff := []byte{'M', 'M', 0, 42, 0, 0, 0, 8, 0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, byte(o >> 8), byte(o), 0, 0, 0, 0, 0, 0}
	seg := append([]byte("Exif\x00\x00"), tiff...)
	out := []byte{0xFF, 0xD8, 0xFF, 0xE1}
	out = binary.BigEndian.AppendUint16(out, uint16(len(seg)+2))
	out = append(out, seg...)
	return append(out, jpg[2:]...)
}

func get(t *testing.T, c *Cache, path string) ([]byte, error) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	st, _ := f.Stat()
	return c.Get(context.Background(), path, f, st)
}

func cached(dir string) (n int) {
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n++
		}
		return nil
	})
	return n
}

func TestPhonePhotoIsTurnedUpright(t *testing.T) {
	var jpg bytes.Buffer
	_ = jpeg.Encode(&jpg, picture(1200, 600), nil)
	p := filepath.Join(t.TempDir(), "a.jpg")
	data := withOrientation(jpg.Bytes(), 6) // the camera was held upright
	_ = os.WriteFile(p, data, 0o600)

	if w, h, err := Size(bytes.NewReader(data)); err != nil || w != 600 || h != 1200 {
		t.Fatalf("Size = %d %d %v", w, h, err)
	}
	c := New(t.TempDir(), 1<<20)
	out, err := get(t, c, p)
	if err != nil {
		t.Fatal(err)
	}
	img, format, err := image.Decode(bytes.NewReader(out))
	if err != nil || format != "jpeg" || img.Bounds().Dx() != 240 || img.Bounds().Dy() != 480 {
		t.Fatalf("thumbnail = %v %s %v", img.Bounds(), format, err)
	}
	// Turned clockwise: the left half (red) is on top.
	if r, _, b, _ := img.At(120, 60).RGBA(); r < b {
		t.Error("top should be red")
	}
	if r, _, b, _ := img.At(120, 420).RGBA(); r > b {
		t.Error("bottom should be blue")
	}
	if cached(c.Dir) != 1 {
		t.Error("not cached")
	}
	// A changed file gets a new thumbnail.
	later := time.Now().Add(time.Minute)
	_ = os.Chtimes(p, later, later)
	if _, err := get(t, c, p); err != nil || cached(c.Dir) != 2 {
		t.Errorf("after a change: %d files, %v", cached(c.Dir), err)
	}
}

func TestTransparentAndSmallPictures(t *testing.T) {
	img := picture(100, 50)
	img.SetRGBA(0, 0, color.RGBA{})
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	p := filepath.Join(t.TempDir(), "a.png")
	_ = os.WriteFile(p, buf.Bytes(), 0o600)
	out, err := get(t, New(t.TempDir(), 1<<20), p)
	if err != nil {
		t.Fatal(err)
	}
	cfg, format, _ := image.DecodeConfig(bytes.NewReader(out))
	if format != "png" || cfg.Width != 100 || cfg.Height != 50 {
		t.Errorf("thumbnail = %s %dx%d", format, cfg.Width, cfg.Height)
	}
}

func TestNotAPicture(t *testing.T) {
	var jpg bytes.Buffer
	_ = jpeg.Encode(&jpg, picture(800, 600), nil)
	c := New(t.TempDir(), 1<<20)
	for name, data := range map[string][]byte{"text.jpg": []byte("hello"), "empty.jpg": nil, "cut.jpg": jpg.Bytes()[:700]} {
		p := filepath.Join(t.TempDir(), name)
		_ = os.WriteFile(p, data, 0o600)
		if _, err := get(t, c, p); !errors.Is(err, ErrUnsupported) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if cached(c.Dir) != 0 {
		t.Error("failures must not be cached")
	}
}

func TestExifOrientationSurvivesGarbage(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	var jpg bytes.Buffer
	_ = jpeg.Encode(&jpg, picture(8, 8), nil)
	good := withOrientation(jpg.Bytes(), 3)
	for range 20000 {
		b := bytes.Clone(good[:rnd.Intn(len(good))])
		for range 4 {
			if len(b) > 4 {
				b[2+rnd.Intn(min(len(b)-2, 50))] = byte(rnd.Intn(256))
			}
		}
		if o := exifOrientation(b); o < 1 || o > 8 {
			t.Fatal(o)
		}
	}
}

func TestOldestThumbnailsGoFirst(t *testing.T) {
	c := New(t.TempDir(), 1000)
	for i, name := range []string{"aa/old", "bb/mid", "cc/new"} {
		p := filepath.Join(c.Dir, name)
		if err := c.write(p, make([]byte, 300)); err != nil {
			t.Fatal(err)
		}
		when := time.Now().Add(time.Duration(i-10) * time.Hour)
		_ = os.Chtimes(p, when, when)
	}
	if err := c.write(filepath.Join(c.Dir, "dd/latest"), make([]byte, 300)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "aa/old")); !os.IsNotExist(err) {
		t.Error("the oldest should be gone")
	}
	if n := cached(c.Dir); n != 3 {
		t.Errorf("%d left", n)
	}
}

func BenchmarkPhone12MP(b *testing.B) {
	img := image.NewRGBA(image.Rect(0, 0, 4000, 3000))
	for i := range img.Pix {
		img.Pix[i] = byte(i * 7 >> 5)
	}
	var jpg bytes.Buffer
	_ = jpeg.Encode(&jpg, img, nil)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := render(bytes.NewReader(jpg.Bytes()), 6); err != nil {
			b.Fatal(err)
		}
	}
}
