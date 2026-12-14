package attachments

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func testJPEGWithExif(t *testing.T) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	// Insert an APP1 EXIF segment with a fake GPS marker after SOI.
	exif := append([]byte{0xFF, 0xE1, 0x00, 0x16}, []byte("Exif\x00\x00GPSLatitude47N")...)
	out := append([]byte{}, b[:2]...)
	out = append(out, exif...)
	return append(out, b[2:]...)
}

func TestSanitizeStripsMetadata(t *testing.T) {
	in := testJPEGWithExif(t)
	if !bytes.Contains(in, []byte("GPSLatitude")) {
		t.Fatal("fixture lacks metadata")
	}
	out, ct, err := Sanitize(in)
	if err != nil {
		t.Fatal(err)
	}
	if ct != "image/jpeg" || bytes.Contains(out, []byte("GPSLatitude")) || bytes.Contains(out, []byte("Exif")) {
		t.Fatal("metadata not stripped")
	}
}

func TestSanitizeRejects(t *testing.T) {
	for name, data := range map[string][]byte{
		"html":      []byte("<html><script>alert(1)</script></html>"),
		"svg":       []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"truncated": {0xFF, 0xD8, 0xFF, 0xE0, 0, 0},
		"gif":       []byte("GIF89a\x01\x00\x01\x00"),
		"empty":     {},
	} {
		if _, _, err := Sanitize(data); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestSanitizeDownscalesPNG(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 3200, 800))
	for x := 0; x < 3200; x++ {
		img.Set(x, 0, color.NRGBA{255, 0, 0, 255})
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	out, ct, err := Sanitize(buf.Bytes())
	if err != nil || ct != "image/png" {
		t.Fatal(err, ct)
	}
	cfg, _, _ := image.DecodeConfig(bytes.NewReader(out))
	if cfg.Width != MaxEdge || cfg.Height != 400 {
		t.Fatalf("size %dx%d", cfg.Width, cfg.Height)
	}
}
