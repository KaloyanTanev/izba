package photos

import (
	"image"
	"image/color"
	"os"
	"testing"
)

func TestJPEGOrientation(t *testing.T) {
	data, err := os.ReadFile("testdata/exif6.jpg")
	if err != nil {
		t.Fatal(err)
	}
	if o := jpegOrientation(data); o != 6 {
		t.Fatalf("orientation = %d, want 6", o)
	}
	if o := jpegOrientation([]byte("not a jpeg")); o != 1 {
		t.Fatalf("orientation = %d, want 1", o)
	}
}

// A 2x1 image, red left and blue right, turned upright by each orientation:
// where red ends up and the new size.
func TestOrient(t *testing.T) {
	red, blue := color.RGBA{255, 0, 0, 255}, color.RGBA{0, 0, 255, 255}
	src := image.NewRGBA(image.Rect(0, 0, 2, 1))
	src.Set(0, 0, red)
	src.Set(1, 0, blue)
	for o, want := range map[int]struct {
		w, h   int
		redAt  image.Point
		blueAt image.Point
	}{
		1: {2, 1, image.Pt(0, 0), image.Pt(1, 0)},
		2: {2, 1, image.Pt(1, 0), image.Pt(0, 0)},
		3: {2, 1, image.Pt(1, 0), image.Pt(0, 0)},
		4: {2, 1, image.Pt(0, 0), image.Pt(1, 0)},
		5: {1, 2, image.Pt(0, 0), image.Pt(0, 1)},
		6: {1, 2, image.Pt(0, 0), image.Pt(0, 1)}, // rotate 90° clockwise
		7: {1, 2, image.Pt(0, 1), image.Pt(0, 0)},
		8: {1, 2, image.Pt(0, 1), image.Pt(0, 0)}, // rotate 90° anticlockwise
	} {
		got := orient(src, o)
		b := got.Bounds()
		if b.Dx() != want.w || b.Dy() != want.h || got.At(want.redAt.X, want.redAt.Y) != red || got.At(want.blueAt.X, want.blueAt.Y) != blue {
			t.Errorf("orientation %d: %dx%d, red at %v = %v", o, b.Dx(), b.Dy(), want.redAt, got.At(want.redAt.X, want.redAt.Y))
		}
	}
}
