// Command icons writes the home-screen icons to internal/web/static.
// Run it from the repository root: go run ./cmd/icons
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

var (
	paper    = color.RGBA{0xfb, 0xf6, 0xec, 0xff}
	gold     = color.RGBA{0xc9, 0xb4, 0x8f, 0xff}
	burgundy = color.RGBA{0x8e, 0x1d, 0x3b, 0xff}
)

func main() {
	for _, size := range []int{180, 512} {
		path := fmt.Sprintf("internal/web/static/icon-%d.png", size)
		f, err := os.Create(path)
		if err != nil {
			fmt.Fprintln(os.Stderr, "icons:", err)
			os.Exit(1)
		}
		if err := png.Encode(f, draw(size)); err != nil {
			fmt.Fprintln(os.Stderr, "icons:", err)
			os.Exit(1)
		}
		f.Close()
	}
}

// coverage reports the colour at a point of the unit square, or ok=false for
// paper. Shapes: a gold ring, a burgundy disc, a paper bottle silhouette.
func shade(x, y float64) color.RGBA {
	d := math.Hypot(x-0.5, y-0.5)
	switch {
	case d < 0.30 && inBottle(x, y):
		return paper
	case d < 0.30:
		return burgundy
	case d > 0.36 && d < 0.375:
		return gold
	}
	return paper
}

func inBottle(x, y float64) bool {
	switch {
	case y >= 0.30 && y < 0.46: // neck
		return math.Abs(x-0.5) < 0.035
	case y >= 0.46 && y < 0.50: // shoulder, widening
		return math.Abs(x-0.5) < 0.035+(y-0.46)/0.04*0.075
	case y >= 0.50 && y <= 0.70: // body
		return math.Abs(x-0.5) < 0.11
	}
	return false
}

// draw renders with 4x4 supersampling for smooth edges.
func draw(n int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	const ss = 4
	for py := 0; py < n; py++ {
		for px := 0; px < n; px++ {
			var r, g, b int
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					c := shade((float64(px)+(float64(sx)+0.5)/ss)/float64(n), (float64(py)+(float64(sy)+0.5)/ss)/float64(n))
					r, g, b = r+int(c.R), g+int(c.G), b+int(c.B)
				}
			}
			k := ss * ss
			img.SetRGBA(px, py, color.RGBA{uint8(r / k), uint8(g / k), uint8(b / k), 0xff})
		}
	}
	return img
}
