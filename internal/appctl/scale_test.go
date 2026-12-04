package appctl

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"localcode/internal/provider"
)

// A picture always fits both the model's own scaling bound and every
// provider's hard limits, and a window inside the bound is not scaled.
func TestFitPictureStaysInsideTheLimits(t *testing.T) {
	if PictureMaxSide > provider.MaxImageSide {
		t.Fatalf("PictureMaxSide %d is past the provider's %d", PictureMaxSide, provider.MaxImageSide)
	}
	sizes := [][2]int{
		{1, 1}, {800, 600}, {1568, 700}, {1569, 700}, {1920, 1080}, {2560, 1440},
		{3840, 2160}, {7680, 4320}, {1000, 1150}, {1072, 1072}, {1073, 1073},
		{20000, 300}, {300, 20000}, {16384, 16384},
	}
	for _, s := range sizes {
		pw, ph, scale := FitPicture(s[0], s[1])
		if scale < 1 {
			t.Errorf("%v: scale %v < 1", s, scale)
		}
		if pw > PictureMaxSide || ph > PictureMaxSide {
			t.Errorf("%v: picture %dx%d is past %d on a side", s, pw, ph, PictureMaxSide)
		}
		if pw*ph > PictureMaxPixels {
			t.Errorf("%v: picture %dx%d is %d pixels, past %d", s, pw, ph, pw*ph, PictureMaxPixels)
		}
		if pw < 1 || ph < 1 {
			t.Errorf("%v: empty picture %dx%d", s, pw, ph)
		}
		// The aspect survives within a pixel.
		if want := float64(s[0]) / scale; math.Abs(float64(pw)-want) > 1 {
			t.Errorf("%v: width %d, want about %.1f", s, pw, want)
		}
	}
	if pw, ph, scale := FitPicture(1280, 800); pw != 1280 || ph != 800 || scale != 1 {
		t.Errorf("a window inside the bound was scaled: %dx%d at %v", pw, ph, scale)
	}
}

// Picture to screen and back lands in the same picture pixel, for every
// pixel of the picture and at the scales a display gives.
func TestFrameMapsBothWaysToTheSamePixel(t *testing.T) {
	for _, size := range [][2]int{{800, 600}, {1920, 1080}, {3840, 2160}, {2000, 3000}, {5000, 333}} {
		f := FrameFor(-1920+37, 120, size[0], size[1])
		pw, ph := f.PictureSize()
		step := max(1, pw/97)
		for x := 0; x < pw; x += step {
			for _, y := range []int{0, ph / 3, ph - 1} {
				sx, sy, err := f.ToScreen(x, y)
				if err != nil {
					t.Fatalf("%v: ToScreen(%d, %d): %v", size, x, y, err)
				}
				if !f.Contains(sx, sy) {
					t.Fatalf("%v: (%d, %d) maps to (%d, %d), outside the frame", size, x, y, sx, sy)
				}
				if bx, by := f.ToPicture(sx, sy); bx != x || by != y {
					t.Fatalf("%v at scale %v: (%d, %d) -> (%d, %d) -> (%d, %d)", size, f.Scale, x, y, sx, sy, bx, by)
				}
			}
		}
		for _, p := range [][2]int{{-1, 0}, {0, -1}, {pw, 0}, {0, ph}} {
			if _, _, err := f.ToScreen(p[0], p[1]); err == nil {
				t.Errorf("%v: (%d, %d) outside a %dx%d picture was mapped", size, p[0], p[1], pw, ph)
			}
		}
	}
}

// A read's rectangle and a click at its centre agree: the centre of an
// element's rectangle in picture pixels maps back inside the element.
func TestARectanglesCentreClicksInsideIt(t *testing.T) {
	f := FrameFor(100, 50, 3840, 2160)
	r := rand.New(rand.NewPCG(1, 2))
	for range 2000 {
		left := 100 + r.IntN(3700)
		top := 50 + r.IntN(2100)
		w, h := 4+r.IntN(300), 4+r.IntN(200)
		right, bottom := min(left+w, 100+3840), min(top+h, 50+2160)
		pr := f.RectToPicture(left, top, right, bottom)
		cx, cy := pr.X+pr.W/2, pr.Y+pr.H/2
		sx, sy, err := f.ToScreen(cx, cy)
		if err != nil {
			t.Fatalf("centre of %+v: %v", pr, err)
		}
		// Within one picture pixel of the element, the most a picture
		// at this scale can say.
		slack := int(math.Ceil(f.Scale))
		if sx < left-slack || sx >= right+slack || sy < top-slack || sy >= bottom+slack {
			t.Fatalf("element (%d,%d)-(%d,%d) is %+v in the picture; its centre maps to (%d, %d)", left, top, right, bottom, pr, sx, sy)
		}
	}
	if got := f.RectToPicture(500, 500, 500, 600); got.W != 0 || got.H != 0 {
		t.Errorf("an empty rectangle got an area: %+v", got)
	}
	// A rectangle partly off the window keeps its true place.
	if got := f.RectToPicture(0, 0, 300, 300); got.X >= 0 || got.Y >= 0 {
		t.Errorf("a rectangle left of and above the window was clamped: %+v", got)
	}
}

func TestAPictureOfABadScaleIsTakenAtOne(t *testing.T) {
	for _, s := range []float64{0, -3, 0.5, math.NaN(), math.Inf(1)} {
		f := Frame{Left: 10, Top: 10, W: 100, H: 100, Scale: s}
		if w, h := f.PictureSize(); w != 100 || h != 100 {
			t.Errorf("scale %v: picture %dx%d", s, w, h)
		}
	}
}

func TestDownscaleAveragesWhatEachPixelCovers(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 4, 2))
	// Left half black, right half white.
	for y := 0; y < 2; y++ {
		for x := 0; x < 4; x++ {
			v := uint8(0)
			if x >= 2 {
				v = 255
			}
			src.Set(x, y, color.RGBA{v, v, v, 255})
		}
	}
	dst := Downscale(src, 2, 1)
	if c := dst.RGBAAt(0, 0); c.R != 0 || c.A != 255 {
		t.Errorf("left pixel %v", c)
	}
	if c := dst.RGBAAt(1, 0); c.R != 255 {
		t.Errorf("right pixel %v", c)
	}
	half := Downscale(src, 1, 1)
	if c := half.RGBAAt(0, 0); c.R < 126 || c.R > 129 {
		t.Errorf("the average of black and white is %v", c)
	}
	// Non-integer factors cover every source pixel once.
	big := image.NewRGBA(image.Rect(0, 0, 7, 5))
	for i := range big.Pix {
		big.Pix[i] = 200
	}
	out := Downscale(big, 3, 2)
	for y := 0; y < 2; y++ {
		for x := 0; x < 3; x++ {
			if c := out.RGBAAt(x, y); c.R != 200 || c.A != 200 {
				t.Errorf("(%d,%d) = %v, want 200 throughout", x, y, c)
			}
		}
	}
	// A sub-image is read from its own origin.
	sub := src.SubImage(image.Rect(2, 0, 4, 2)).(*image.RGBA)
	if c := Downscale(sub, 1, 1).RGBAAt(0, 0); c.R != 255 {
		t.Errorf("a sub-image of the white half reads %v", c)
	}
}

func TestBlankIsOneFlatColour(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 50, 40))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 0, 0, 0, 255
	}
	if !IsBlank(img) {
		t.Error("an all-black picture is not blank")
	}
	img.Pix[len(img.Pix)/2] = 3 // noise within the tolerance
	if !IsBlank(img) {
		t.Error("a black picture with a little noise is not blank")
	}
	img.SetRGBA(49, 39, color.RGBA{255, 255, 255, 255})
	if IsBlank(img) {
		t.Error("a picture with one white pixel is blank")
	}
	if !IsBlank(image.NewRGBA(image.Rect(0, 0, 0, 0))) {
		t.Error("an empty picture is not blank")
	}
}

// The encoded picture is within the provider's limits, and the frame
// returned carries the factor the picture was made at.
func TestEncodePictureFitsTheProviderAndKeepsItsFactor(t *testing.T) {
	// Noise: the worst case for PNG, so the byte limit is what bites.
	r := rand.New(rand.NewPCG(3, 4))
	img := image.NewRGBA(image.Rect(0, 0, 2400, 1800))
	for i := range img.Pix {
		img.Pix[i] = uint8(r.Uint32())
	}
	f := FrameFor(0, 0, 2400, 1800)
	pic, got, err := EncodePicture(img, f)
	if err != nil {
		t.Fatal(err)
	}
	if why := provider.ImageTooBig(pic.PNG); why != "" {
		t.Fatalf("the provider would refuse the picture: %s", why)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(pic.PNG))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != pic.W || cfg.Height != pic.H {
		t.Errorf("picture says %dx%d, PNG is %dx%d", pic.W, pic.H, cfg.Width, cfg.Height)
	}
	if got.Scale != pic.Scale || pic.Scale < f.Scale {
		t.Errorf("frame scale %v, picture scale %v, fitted scale %v", got.Scale, pic.Scale, f.Scale)
	}
	if w, h := got.PictureSize(); w != pic.W || h != pic.H {
		t.Errorf("the frame's picture is %dx%d, the picture %dx%d", w, h, pic.W, pic.H)
	}
	// A plain picture is not shrunk past the fitted size.
	flat := image.NewRGBA(image.Rect(0, 0, 1000, 700))
	pic, got, err = EncodePicture(flat, FrameFor(5, 5, 1000, 700))
	if err != nil {
		t.Fatal(err)
	}
	if pic.W != 1000 || pic.H != 700 || pic.Scale != 1 || got.Scale != 1 {
		t.Errorf("a small flat picture became %dx%d at %v", pic.W, pic.H, pic.Scale)
	}
}

// A capture is bounded by area as well as by side, before any memory is
// taken for it. (Review round 1: a 16384-pixel square passed.)
func TestACaptureIsBoundedByArea(t *testing.T) {
	for _, s := range [][2]int{{16384, 16384}, {16385, 10}, {10, 16385}, {9000, 8000}} {
		if !captureTooLarge(s[0], s[1]) {
			t.Errorf("%dx%d is captured", s[0], s[1])
		}
	}
	for _, s := range [][2]int{{3840, 2160}, {7680, 4320}, {16384, 100}, {1, 1}} {
		if captureTooLarge(s[0], s[1]) {
			t.Errorf("%dx%d is refused", s[0], s[1])
		}
	}
}

// Coordinates the model was given mean the same place only while the
// window keeps its size and the picture its factor; a window that moved
// keeps them. (Review round 1: a click after a resize landed at the old
// offset in a new layout.)
func TestCoordinatesGoStaleWhenTheWindowChangesSize(t *testing.T) {
	shown := FrameFor(100, 100, 1000, 800)
	if coordsMoved(shown, FrameFor(300, 50, 1000, 800)) {
		t.Error("a window that only moved has stale coordinates")
	}
	for _, now := range []Frame{FrameFor(100, 100, 1920, 1080), FrameFor(100, 100, 1000, 801)} {
		if !coordsMoved(shown, now) {
			t.Errorf("%+v after %+v keeps its coordinates", now, shown)
		}
	}
	scaled := shown
	scaled.Scale = 1.5
	if !coordsMoved(shown, scaled) {
		t.Error("a picture factor that changed keeps its coordinates")
	}
}

func TestABlankPictureIsNotBlamedOnTheAppAlone(t *testing.T) {
	for _, want := range []string{"keeps its window out of pictures", "nothing drawn yet"} {
		if !strings.Contains(blankPictureReason, want) {
			t.Errorf("%q does not say %q", blankPictureReason, want)
		}
	}
}
