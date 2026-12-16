package thumbs

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"io"

	_ "golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	maxSide = 480 // longest side of a thumbnail
	// Decoding a JPEG needs 1.5 bytes per pixel (6 when progressive), the others up to 8.
	maxJPEGPixels  = 110_000_000 // 108 megapixel phones
	maxOtherPixels = 50_000_000
)

var ErrUnsupported = errors.New("this picture cannot be shown")

// info returns the size as displayed (turned upright) and how the file stores it.
func info(r io.ReadSeeker) (cfg image.Config, format string, orientation int, err error) {
	cfg, format, err = image.DecodeConfig(r)
	if err != nil || cfg.Width < 1 || cfg.Height < 1 {
		return cfg, format, 1, ErrUnsupported
	}
	orientation = 1
	if format == "jpeg" {
		if _, err = r.Seek(0, io.SeekStart); err != nil {
			return cfg, format, 1, err
		}
		head, _ := io.ReadAll(io.LimitReader(r, 256<<10))
		orientation = exifOrientation(head)
	}
	_, err = r.Seek(0, io.SeekStart)
	return cfg, format, orientation, err
}

// Size is the width and height of a picture the way browsers show it.
func Size(r io.ReadSeeker) (w, h int, err error) {
	cfg, _, orientation, err := info(r)
	if orientation >= 5 {
		return cfg.Height, cfg.Width, err
	}
	return cfg.Width, cfg.Height, err
}

func tooLarge(cfg image.Config, format string) bool {
	pixels := int64(cfg.Width) * int64(cfg.Height)
	if format == "jpeg" {
		return pixels > maxJPEGPixels
	}
	return pixels > maxOtherPixels
}

func render(r io.Reader, orientation int) ([]byte, error) {
	src, _, err := image.Decode(r)
	if err != nil {
		return nil, ErrUnsupported
	}
	b := src.Bounds()
	w, h := fit(b.Dx(), b.Dy())
	small := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.BiLinear.Scale(small, small.Bounds(), src, b, draw.Src, nil)
	small = upright(small, orientation)
	var out bytes.Buffer
	if small.Opaque() {
		err = jpeg.Encode(&out, small, &jpeg.Options{Quality: 80})
	} else {
		err = png.Encode(&out, small)
	}
	return out.Bytes(), err
}

// fit never enlarges.
func fit(w, h int) (int, int) {
	long := max(w, h)
	if long <= maxSide {
		return w, h
	}
	return max(1, w*maxSide/long), max(1, h*maxSide/long)
}

// upright applies an EXIF orientation (1–8).
func upright(src *image.RGBA, o int) *image.RGBA {
	if o < 2 || o > 8 {
		return src
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range h {
		for x := range w {
			var dx, dy int
			switch o {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			c := src.RGBAAt(x, y)
			dst.SetRGBA(dx, dy, c)
		}
	}
	return dst
}

// exifOrientation finds the orientation tag in the first bytes of a JPEG; 1 when there is none.
func exifOrientation(b []byte) int {
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return 1
	}
	for i := 2; i+4 <= len(b) && b[i] == 0xFF; {
		marker, size := b[i+1], int(binary.BigEndian.Uint16(b[i+2:]))
		if marker == 0xFF { // padding
			i++
			continue
		}
		if marker == 0xDA || size < 2 || i+2+size > len(b) {
			return 1
		}
		seg := b[i+4 : i+2+size]
		if marker == 0xE1 && bytes.HasPrefix(seg, []byte("Exif\x00\x00")) {
			return tiffOrientation(seg[6:])
		}
		i += 2 + size
	}
	return 1
}

func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var order binary.ByteOrder = binary.BigEndian
	if t[0] == 'I' {
		order = binary.LittleEndian
	}
	at := int64(order.Uint32(t[4:]))
	if at+2 > int64(len(t)) {
		return 1
	}
	n := int64(order.Uint16(t[at:]))
	for i := range n {
		e := at + 2 + i*12
		if e+12 > int64(len(t)) {
			break
		}
		if order.Uint16(t[e:]) == 0x0112 {
			if o := int(order.Uint16(t[e+8:])); o >= 1 && o <= 8 {
				return o
			}
			break
		}
	}
	return 1
}
