package gateway

import (
	"image"
	"image/color"
	"image/draw"
	"strconv"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

// The coordinate grid phone_observe draws over a screenshot (grid): lines at
// a round number of screen pixels, each labelled with its own pixel value,
// so that an agent reads a point off the picture without converting between
// the picture and the screen it taps. The steps and the rule are the same as
// Pinky's app uses for its own screenshots (GridLines in
// android/companion), one list in both.

// GridSteps are the round steps, in screen pixels, a grid may use.
var GridSteps = []int{50, 100, 200, 250, 500, 1000}

// GridStepFor is the step for a screen whose long side is longSide pixels:
// the smallest step that still leaves about target lines at most along it.
func GridStepFor(longSide, target int) int {
	if target <= 0 {
		target = 12
	}
	for _, step := range GridSteps {
		if longSide/step <= target {
			return step
		}
	}
	return GridSteps[len(GridSteps)-1]
}

// GridMarks are the screen-pixel positions of the lines across a side of
// extent pixels, every step pixels: the screen's own edges are not lines.
func GridMarks(extent, step int) []int {
	if extent <= 0 || step <= 0 {
		return nil
	}
	var out []int
	for at := step; at < extent; at += step {
		out = append(out, at)
	}
	return out
}

var (
	gridLineColor   = color.NRGBA{R: 0xFF, G: 0x2D, B: 0x55, A: 0x66}
	gridBackColor   = color.NRGBA{R: 0xC2, G: 0x18, B: 0x5B, A: 0xCC}
	gridLabelColor  = color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
	gridLabelHeight = basicfont.Face7x13.Height
)

// GridOverlay returns a copy of img with the coordinate grid of every step
// pixels over it, each line labelled with its pixel value along the top and
// the left edge. img is left as it was.
func GridOverlay(img image.Image, step int) image.Image {
	if img == nil || step <= 0 {
		return img
	}
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), img, b.Min, draw.Src)
	for _, x := range GridMarks(b.Dx(), step) {
		for y := 0; y < b.Dy(); y++ {
			blend(out, x, y, gridLineColor)
		}
		gridLabel(out, strconv.Itoa(x), x+2, gridLabelHeight+2)
	}
	for _, y := range GridMarks(b.Dy(), step) {
		for x := 0; x < b.Dx(); x++ {
			blend(out, x, y, gridLineColor)
		}
		gridLabel(out, strconv.Itoa(y), 2, y-2)
	}
	return out
}

// blend puts c over the pixel at x, y.
func blend(img *image.RGBA, x, y int, c color.NRGBA) {
	if !(image.Point{X: x, Y: y}).In(img.Bounds()) {
		return
	}
	a := uint32(c.A)
	back := img.RGBAAt(x, y)
	mix := func(over, under uint8) uint8 {
		return uint8((uint32(over)*a + uint32(under)*(0xFF-a)) / 0xFF)
	}
	img.SetRGBA(x, y, color.RGBA{R: mix(c.R, back.R), G: mix(c.G, back.G), B: mix(c.B, back.B), A: 0xFF})
}

// gridLabel writes text on a small dark backing at x, y, so that it reads
// over any picture.
func gridLabel(img *image.RGBA, text string, x, y int) {
	w := font.MeasureString(basicfont.Face7x13, text).Ceil()
	box := image.Rect(x-1, y-gridLabelHeight, x+w+1, y+3)
	draw.Draw(img, box, &image.Uniform{C: gridBackColor}, image.Point{}, draw.Over)
	d := &font.Drawer{
		Dst:  img,
		Src:  &image.Uniform{C: gridLabelColor},
		Face: basicfont.Face7x13,
		Dot:  fixed.P(x, y),
	}
	d.DrawString(text)
}
