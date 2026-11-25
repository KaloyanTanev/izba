// Package photos resizes, orients and stores uploaded label photos.
package photos

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/png" // register the PNG decoder
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // register the WebP decoder
)

// MediaType is the media type of everything Process outputs.
const MediaType = "image/jpeg"

const (
	maxEdge     = 2000
	thumbHeight = 225
	jpegQuality = 85
	// maxPixels guards against decompression bombs.
	maxPixels = 50_000_000
	// maxConcurrent bounds how many images are decoded at once.
	maxConcurrent = 2
)

var sem = make(chan struct{}, maxConcurrent)

// validKinds is the allow-list of photo kinds (front, back, label front, label back).
var validKinds = map[string]bool{"FR": true, "BA": true, "LF": true, "LB": true}

// ErrInvalidKind is returned by SaveProcessed for a kind outside the allow-list.
var ErrInvalidKind = errors.New("invalid photo kind")

// ErrUnsupported is returned for anything that is not a decodable JPEG, PNG or WebP.
var ErrUnsupported = errors.New("Unsupported image format")

// Process decodes a JPEG, PNG or WebP image, applies its EXIF orientation,
// fits it within 2000x2000 (never upscaling) and encodes it as JPEG q85. The
// thumbnail is 225 px high (also never upscaled).
func Process(data []byte) (full, thumb []byte, err error) {
	sem <- struct{}{}
	defer func() { <-sem }()

	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, nil, ErrUnsupported
	}
	switch format {
	case "jpeg", "png", "webp":
	default:
		return nil, nil, ErrUnsupported
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxPixels {
		return nil, nil, ErrUnsupported
	}

	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrUnsupported, err)
	}

	if b := img.Bounds(); b.Dx() > maxEdge || b.Dy() > maxEdge {
		scale := float64(maxEdge) / float64(max(b.Dx(), b.Dy()))
		img = resize(img, int(float64(b.Dx())*scale+0.5), int(float64(b.Dy())*scale+0.5))
	}
	if format == "jpeg" {
		img = orient(img, jpegOrientation(data))
	}
	img = flatten(img)
	full, err = encode(img)
	if err != nil {
		return nil, nil, err
	}

	th := img
	if img.Bounds().Dy() > thumbHeight {
		b := img.Bounds()
		th = resize(img, max(1, int(float64(b.Dx())*thumbHeight/float64(b.Dy())+0.5)), thumbHeight)
	}
	thumb, err = encode(th)
	if err != nil {
		return nil, nil, err
	}
	return full, thumb, nil
}

// resize scales img to w x h with Catmull-Rom, a sharp filter close to Lanczos.
func resize(img image.Image, w, h int) image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), xdraw.Src, nil)
	return dst
}

// flatten composites transparent pixels onto white, since JPEG has no alpha.
func flatten(img image.Image) image.Image {
	if op, ok := img.(interface{ Opaque() bool }); ok && op.Opaque() {
		return img
	}
	b := img.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Over)
	return dst
}

func encode(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return nil, fmt.Errorf("encode jpeg: %w", err)
	}
	return buf.Bytes(), nil
}

// Store keeps processed photos on disk under Dir.
type Store struct{ Dir string }

// SaveProcessed writes already-processed full and thumbnail bytes (from
// Process) to photos/<wineID>/<kind>-<random>.jpg and -thumb.jpg. The returned
// paths are relative to Dir. Only the known kinds are accepted, and nothing is
// left behind when a write fails.
func (s Store) SaveProcessed(wineID int64, kind string, full, thumb []byte) (relPath, thumbPath string, err error) {
	if !validKinds[kind] {
		return "", "", fmt.Errorf("%w: %q", ErrInvalidKind, kind)
	}
	var rnd [8]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return "", "", fmt.Errorf("random name: %w", err)
	}
	base := fmt.Sprintf("%s-%s", kind, hex.EncodeToString(rnd[:]))
	rel := path.Join("photos", fmt.Sprint(wineID))
	relPath = path.Join(rel, base+".jpg")
	thumbPath = path.Join(rel, base+"-thumb.jpg")

	if err := os.MkdirAll(s.abs(rel), 0o755); err != nil {
		return "", "", fmt.Errorf("create photo dir: %w", err)
	}
	if err := os.WriteFile(s.abs(relPath), full, 0o644); err != nil {
		s.Remove(relPath)
		return "", "", fmt.Errorf("write photo: %w", err)
	}
	if err := os.WriteFile(s.abs(thumbPath), thumb, 0o644); err != nil {
		s.Remove(relPath, thumbPath)
		return "", "", fmt.Errorf("write thumbnail: %w", err)
	}
	return relPath, thumbPath, nil
}

func (s Store) abs(rel string) string { return filepath.Join(s.Dir, filepath.FromSlash(rel)) }

// Remove deletes the given Dir-relative files under photos/, ignoring ones
// that do not exist, and removes any wine directory left empty.
func (s Store) Remove(paths ...string) {
	for _, p := range paths {
		clean := path.Clean(filepath.ToSlash(p))
		if !filepath.IsLocal(filepath.FromSlash(clean)) || !strings.HasPrefix(clean, "photos/") || strings.Count(clean, "/") != 2 {
			slog.Warn("photos: refusing to remove path", "path", p)
			continue
		}
		if err := os.Remove(s.abs(clean)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			slog.Warn("photos: remove failed", "path", p, "err", err)
			continue
		}
		// Fails harmlessly while the directory still has files.
		_ = os.Remove(s.abs(path.Dir(clean)))
	}
}
