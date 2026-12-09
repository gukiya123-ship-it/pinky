package gateway

import (
	"image"
	"image/color"
	"testing"
)

// The grid's step is one round number of pixels on both axes, about twelve
// lines along the long side.
func TestGridStepFor(t *testing.T) {
	for _, c := range []struct{ longSide, want int }{
		{480, 50},
		{1080, 100},
		{2400, 200},
		{4000, 500},
	} {
		if got := GridStepFor(c.longSide, 12); got != c.want {
			t.Errorf("GridStepFor(%d) = %d, want %d", c.longSide, got, c.want)
		}
	}
	if got := GridStepFor(1080, 0); got != 100 {
		t.Errorf("GridStepFor with no target = %d", got)
	}
}

func TestGridMarks(t *testing.T) {
	got := GridMarks(400, 100)
	if len(got) != 3 || got[0] != 100 || got[2] != 300 {
		t.Errorf("GridMarks(400, 100) = %v", got)
	}
	if GridMarks(100, 100) != nil || GridMarks(0, 100) != nil || GridMarks(100, 0) != nil {
		t.Error("marks where there is no room")
	}
}

// The overlay draws its lines on a copy, labelled, and leaves the picture it
// was given as it was.
func TestGridOverlay(t *testing.T) {
	white := color.RGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
	img := image.NewRGBA(image.Rect(0, 0, 400, 300))
	for y := 0; y < 300; y++ {
		for x := 0; x < 400; x++ {
			img.SetRGBA(x, y, white)
		}
	}
	out := GridOverlay(img, 100)
	if b := out.Bounds(); b.Dx() != 400 || b.Dy() != 300 {
		t.Fatalf("bounds %v", b)
	}
	if img.RGBAAt(100, 150) != white {
		t.Error("the original picture was changed")
	}
	// The line at x=100 crosses the middle; a point between lines stays white.
	if got := out.(*image.RGBA).RGBAAt(100, 150); got == white {
		t.Error("no line at x=100")
	}
	if got := out.(*image.RGBA).RGBAAt(150, 150); got != white {
		t.Errorf("a point between lines changed: %v", got)
	}
	// The label's backing sits at the top of each line.
	if got := out.(*image.RGBA).RGBAAt(105, 8); got == white {
		t.Error("no label at x=100")
	}
}
