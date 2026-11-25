package photos

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"testing"
	"time"
)

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y += 7 {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{200, uint8(x), 50, 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func jpegSize(t *testing.T, data []byte) (int, int) {
	t.Helper()
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if format != "jpeg" {
		t.Fatalf("format = %q, want jpeg", format)
	}
	return cfg.Width, cfg.Height
}

func TestProcessLargePNG(t *testing.T) {
	full, thumb, err := Process(pngBytes(t, 4000, 3000))
	if err != nil {
		t.Fatal(err)
	}
	if w, h := jpegSize(t, full); w != 2000 || h != 1500 {
		t.Errorf("full = %dx%d, want 2000x1500", w, h)
	}
	if w, h := jpegSize(t, thumb); w != 300 || h != 225 {
		t.Errorf("thumb = %dx%d, want 300x225", w, h)
	}
}

func TestProcessNoUpscale(t *testing.T) {
	full, _, err := Process(pngBytes(t, 100, 80))
	if err != nil {
		t.Fatal(err)
	}
	if w, h := jpegSize(t, full); w != 100 || h != 80 {
		t.Errorf("full = %dx%d, want 100x80", w, h)
	}
}

func TestProcessJPEGInput(t *testing.T) {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 50, 30)), nil); err != nil {
		t.Fatal(err)
	}
	full, _, err := Process(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if w, h := jpegSize(t, full); w != 50 || h != 30 {
		t.Errorf("full = %dx%d", w, h)
	}
}

func TestProcessEXIFOrientation(t *testing.T) {
	data, err := os.ReadFile("testdata/exif6.jpg")
	if err != nil {
		t.Fatal(err)
	}
	if w, h := jpegSize(t, data); w != 40 || h != 20 {
		t.Fatalf("fixture = %dx%d, want 40x20", w, h)
	}
	full, _, err := Process(data)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := jpegSize(t, full); w != 20 || h != 40 {
		t.Errorf("full = %dx%d, want 20x40", w, h)
	}
}

func TestProcessUnsupported(t *testing.T) {
	for _, in := range [][]byte{[]byte("not an image"), nil, []byte("\x00\x00\x00\x18ftypheic")} {
		_, _, err := Process(in)
		if !errors.Is(err, ErrUnsupported) {
			t.Errorf("Process(%q) err = %v, want ErrUnsupported", in, err)
		}
	}
}

func TestMediaType(t *testing.T) {
	if MediaType != "image/jpeg" {
		t.Fatal(MediaType)
	}
}

// save runs the pipeline then stores the result, as the wine service does.
func save(s Store, wineID int64, kind string, data []byte) (relPath, thumbPath string, err error) {
	full, thumb, err := Process(data)
	if err != nil {
		return "", "", err
	}
	return s.SaveProcessed(wineID, kind, full, thumb)
}

func TestSaveRemove(t *testing.T) {
	dir := t.TempDir()
	s := Store{Dir: dir}
	raw := pngBytes(t, 100, 80)
	p, tp, err := save(s, 42, "FR", raw)
	if err != nil {
		t.Fatal(err)
	}
	if path.Dir(p) != "photos/42" || path.Dir(tp) != "photos/42" {
		t.Errorf("paths = %q %q", p, tp)
	}
	for _, rel := range []string{p, tp} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Errorf("missing %s: %v", rel, err)
		}
	}
	p2, tp2, err := save(s, 42, "FR", raw)
	if err != nil || p2 == p {
		t.Fatalf("second save p2=%q err=%v", p2, err)
	}
	s.Remove(p, tp, "photos/42/does-not-exist.jpg")
	s.Remove(p2, tp2)
	if _, err := os.Stat(filepath.Join(dir, "photos", "42")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("wine dir should be gone, err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "photos")); err != nil {
		t.Errorf("photos dir should remain: %v", err)
	}
}

func TestSaveUnsupportedWritesNothing(t *testing.T) {
	dir := t.TempDir()
	_, _, err := save(Store{Dir: dir}, 1, "FR", []byte("junk"))
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "photos")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("photos dir created: %v", err)
	}
}

func TestSaveRejectsBadKind(t *testing.T) {
	dir := t.TempDir()
	for _, k := range []string{"../../x", "", "fr", "XX", "FR/../.."} {
		_, _, err := save(Store{Dir: dir}, 42, k, pngBytes(t, 10, 10))
		if !errors.Is(err, ErrInvalidKind) {
			t.Errorf("kind %q err = %v", k, err)
		}
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Errorf("files written: %v", entries)
	}
	for _, k := range []string{"FR", "BA", "LF", "LB"} {
		if _, _, err := save(Store{Dir: dir}, 1, k, pngBytes(t, 10, 10)); err != nil {
			t.Errorf("kind %s: %v", k, err)
		}
	}
}

func TestRemoveRefusesOutsidePhotos(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "cellar.db")
	if err := os.WriteFile(db, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "photos", "42"), 0o755); err != nil {
		t.Fatal(err)
	}
	Store{Dir: dir}.Remove("cellar.db", "photos/42/../..", "photos/42/../../cellar.db", "photos", "photos/42", "/etc/passwd")
	if _, err := os.Stat(db); err != nil {
		t.Errorf("cellar.db removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "photos", "42")); err != nil {
		t.Errorf("photos/42 removed: %v", err)
	}
}

func TestProcessHugeDeclaredSize(t *testing.T) {
	// A valid PNG header declaring 20000x20000 with no pixel data.
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	data := b.Bytes()
	binary.BigEndian.PutUint32(data[16:], 20000)
	binary.BigEndian.PutUint32(data[20:], 20000)
	// Fix the IHDR CRC so only the size check can reject it.
	binary.BigEndian.PutUint32(data[29:], crc32.ChecksumIEEE(data[12:29]))
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil || cfg.Width != 20000 {
		t.Fatalf("fixture header not accepted: %v", err)
	}
	start := time.Now()
	_, _, err := Process(data)
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("err = %v", err)
	}
	if time.Since(start) > time.Second {
		t.Errorf("too slow: %v", time.Since(start))
	}
}

func TestProcessWebP(t *testing.T) {
	// 1x1 lossless WebP.
	data, err := base64.StdEncoding.DecodeString("UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==")
	if err != nil {
		t.Fatal(err)
	}
	full, thumb, err := Process(data)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := jpegSize(t, full); w != 1 || h != 1 {
		t.Errorf("full = %dx%d", w, h)
	}
	jpegSize(t, thumb)
}

func TestProcessFlattensTransparency(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8)) // fully transparent
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	full, _, err := Process(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	out, err := jpeg.Decode(bytes.NewReader(full))
	if err != nil {
		t.Fatal(err)
	}
	r, g, bl, _ := out.At(4, 4).RGBA()
	if r>>8 < 240 || g>>8 < 240 || bl>>8 < 240 {
		t.Errorf("pixel not white: %d %d %d", r>>8, g>>8, bl>>8)
	}
}

func TestSaveProcessed(t *testing.T) {
	dir := t.TempDir()
	s := Store{Dir: dir}
	full, thumb, err := Process(pngBytes(t, 100, 80))
	if err != nil {
		t.Fatal(err)
	}
	p, tp, err := s.SaveProcessed(7, "BA", full, thumb)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, p))
	if err != nil || !bytes.Equal(got, full) {
		t.Fatalf("full not written as given: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, tp)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.SaveProcessed(7, "XX", full, thumb); !errors.Is(err, ErrInvalidKind) {
		t.Fatalf("bad kind err = %v", err)
	}
}
