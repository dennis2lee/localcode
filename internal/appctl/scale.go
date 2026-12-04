package appctl

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"math"

	"localcode/internal/provider"
)

// Pictures of a window, and the one coordinate space the model sees.
//
// A window is captured in its own pixels and scaled down so the model
// receives it whole: a picture a server shrinks again on arrival is one
// whose coordinates the model reads in a space nobody here knows. The
// factor is kept, and every coordinate the model sees (a picture's pixels,
// a read's rectangles) or gives (a click) is in the picture's space and
// mapped through Frame.

// PictureMaxSide and PictureMaxPixels bound a picture. Anthropic's API
// scales an image down past 1568 pixels on its long side or about 1.15
// megapixels, and every coordinate the model then names is in the
// scaled image; sending it no larger keeps one space. Both are far inside
// provider.MaxImageSide, the hard limit every adapter's server takes.
const (
	PictureMaxSide   = 1568
	PictureMaxPixels = 1_150_000
)

// pictureMaxBytes is the largest PNG sent: the provider's limit for one
// image.
const pictureMaxBytes = provider.MaxImageBytes

// FitPicture is the size a w by h window picture is sent at, and the
// factor from picture pixels to window pixels (>= 1). A window inside the
// bounds is sent as it is.
func FitPicture(w, h int) (pw, ph int, scale float64) {
	if w <= 0 || h <= 0 {
		return 0, 0, 1
	}
	scale = 1
	if long := max(w, h); long > PictureMaxSide {
		scale = float64(long) / PictureMaxSide
	}
	if px := float64(w) * float64(h) / (scale * scale); px > PictureMaxPixels {
		scale *= math.Sqrt(px / PictureMaxPixels)
	}
	if limit := float64(provider.MaxImageSide); float64(max(w, h))/scale > limit {
		scale = float64(max(w, h)) / limit
	}
	pw = max(1, int(math.Floor(float64(w)/scale)))
	ph = max(1, int(math.Floor(float64(h)/scale)))
	return pw, ph, scale
}

// Frame is where a window's picture is on the screen: the window's
// visible frame (DWMWA_EXTENDED_FRAME_BOUNDS, without the invisible
// resize borders), in screen pixels, and the factor from picture pixels
// to screen pixels.
type Frame struct {
	Left, Top int
	// W and H are the frame's size in screen pixels.
	W, H  int
	Scale float64
}

// FrameFor is a frame at left, top of w by h screen pixels, with the
// factor a picture of it gets.
func FrameFor(left, top, w, h int) Frame {
	_, _, s := FitPicture(w, h)
	return Frame{Left: left, Top: top, W: w, H: h, Scale: s}
}

// PictureSize is the size of the frame's picture.
func (f Frame) PictureSize() (int, int) {
	s := f.scale()
	return max(1, int(math.Floor(float64(f.W)/s))), max(1, int(math.Floor(float64(f.H)/s)))
}

func (f Frame) scale() float64 {
	if f.Scale < 1 || math.IsNaN(f.Scale) || math.IsInf(f.Scale, 0) {
		return 1
	}
	return f.Scale
}

// ErrOutside is a point outside the picture.
var ErrOutside = errors.New("the point is outside the window's picture")

// ToScreen is the screen pixel at the centre of picture pixel x, y.
func (f Frame) ToScreen(x, y int) (int, int, error) {
	pw, ph := f.PictureSize()
	if x < 0 || y < 0 || x >= pw || y >= ph {
		return 0, 0, ErrOutside
	}
	s := f.scale()
	sx := f.Left + int(math.Floor((float64(x)+0.5)*s))
	sy := f.Top + int(math.Floor((float64(y)+0.5)*s))
	// The centre of the last picture pixel can round onto the frame's
	// edge; stay inside it.
	sx = min(sx, f.Left+f.W-1)
	sy = min(sy, f.Top+f.H-1)
	return sx, sy, nil
}

// ToPicture is the picture pixel that the centre of screen pixel sx, sy
// falls in: the centre, so that ToScreen and ToPicture undo each other
// at any factor. A point outside the frame maps outside the picture,
// unclamped, so a rectangle partly off the window keeps its true place.
func (f Frame) ToPicture(sx, sy int) (int, int) {
	s := f.scale()
	return int(math.Floor((float64(sx-f.Left) + 0.5) / s)), int(math.Floor((float64(sy-f.Top) + 0.5) / s))
}

// RectToPicture is a screen rectangle (left, top, right, bottom) in
// picture pixels. A rectangle with no area stays without one.
func (f Frame) RectToPicture(left, top, right, bottom int) Rect {
	if right <= left || bottom <= top {
		x, y := f.ToPicture(left, top)
		return Rect{X: x, Y: y}
	}
	x0, y0 := f.ToPicture(left, top)
	s := f.scale()
	x1 := int(math.Ceil(float64(right-f.Left) / s))
	y1 := int(math.Ceil(float64(bottom-f.Top) / s))
	return Rect{X: x0, Y: y0, W: max(1, x1-x0), H: max(1, y1-y0)}
}

// Contains reports whether screen pixel sx, sy is inside the frame.
func (f Frame) Contains(sx, sy int) bool {
	return sx >= f.Left && sy >= f.Top && sx < f.Left+f.W && sy < f.Top+f.H
}

// Downscale is src scaled to w by h by averaging the source pixels each
// target pixel covers: text stays legible, where dropping pixels would
// break thin strokes.
func Downscale(src *image.RGBA, w, h int) *image.RGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 || sw == 0 || sh == 0 {
		return image.NewRGBA(image.Rect(0, 0, max(w, 0), max(h, 0)))
	}
	if w == sw && h == sh {
		return src
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	fx := float64(sw) / float64(w)
	fy := float64(sh) / float64(h)
	for y := 0; y < h; y++ {
		y0 := float64(y) * fy
		y1 := y0 + fy
		for x := 0; x < w; x++ {
			x0 := float64(x) * fx
			x1 := x0 + fx
			var r, g, bl, a, wt float64
			for sy := int(y0); sy < sh && float64(sy) < y1; sy++ {
				cy := math.Min(float64(sy+1), y1) - math.Max(float64(sy), y0)
				if cy <= 0 {
					continue
				}
				for sx := int(x0); sx < sw && float64(sx) < x1; sx++ {
					cx := math.Min(float64(sx+1), x1) - math.Max(float64(sx), x0)
					if cx <= 0 {
						continue
					}
					k := cx * cy
					i := src.PixOffset(b.Min.X+sx, b.Min.Y+sy)
					r += float64(src.Pix[i]) * k
					g += float64(src.Pix[i+1]) * k
					bl += float64(src.Pix[i+2]) * k
					a += float64(src.Pix[i+3]) * k
					wt += k
				}
			}
			o := y*dst.Stride + x*4
			if wt > 0 {
				dst.Pix[o] = uint8(math.Round(r / wt))
				dst.Pix[o+1] = uint8(math.Round(g / wt))
				dst.Pix[o+2] = uint8(math.Round(bl / wt))
				dst.Pix[o+3] = uint8(math.Round(a / wt))
			}
		}
	}
	return dst
}

// IsBlank reports whether a picture shows nothing: every pixel within a
// small distance of the first. A window that keeps itself out of
// pictures (SetWindowDisplayAffinity) is captured as one flat colour,
// and no app a person works in is one flat colour.
func IsBlank(img *image.RGBA) bool {
	b := img.Bounds()
	if b.Empty() {
		return true
	}
	o := img.PixOffset(b.Min.X, b.Min.Y)
	first := img.Pix[o : o+4]
	const tolerance = 6
	for y := b.Min.Y; y < b.Max.Y; y++ {
		start := img.PixOffset(b.Min.X, y)
		row := img.Pix[start : start+b.Dx()*4]
		for i := 0; i < len(row); i += 4 {
			for c := 0; c < 3; c++ {
				d := int(row[i+c]) - int(first[c])
				if d > tolerance || d < -tolerance {
					return false
				}
			}
		}
	}
	return true
}

// EncodePicture scales a capture of frame f to the picture the model is
// sent and encodes it as PNG. When the PNG is still over the provider's
// byte limit it scales further, and the frame it returns carries the
// factor actually used, which is the one coordinates must go through.
func EncodePicture(img *image.RGBA, f Frame) (Picture, Frame, error) {
	b := img.Bounds()
	if b.Dx() != f.W || b.Dy() != f.H {
		f.W, f.H = b.Dx(), b.Dy()
	}
	pw, ph, s := FitPicture(f.W, f.H)
	for range 6 {
		f.Scale = s
		small := Downscale(img, pw, ph)
		var buf bytes.Buffer
		if err := png.Encode(&buf, small); err != nil {
			return Picture{}, f, err
		}
		if buf.Len() <= pictureMaxBytes {
			return Picture{PNG: buf.Bytes(), W: pw, H: ph, Scale: s}, f, nil
		}
		// PNG size grows about with the pixel count: shrink both sides
		// by the square root of how far over it is, and a little more.
		shrink := math.Sqrt(float64(buf.Len())/float64(pictureMaxBytes)) * 1.1
		s *= shrink
		pw = max(1, int(math.Floor(float64(f.W)/s)))
		ph = max(1, int(math.Floor(float64(f.H)/s)))
	}
	return Picture{}, f, errors.New("the picture could not be made small enough to send")
}

// maxCaptureSide and maxCapturePixels bound a capture before any memory
// is taken for it: a window larger than any screen is not one to
// picture, and a bitmap, its copy and its RGBA copy of a 16384-pixel
// square would be a gigabyte each.
const (
	maxCaptureSide   = 16384
	maxCapturePixels = 64 << 20
)

// captureTooLarge reports whether a w by h window is past what is
// captured.
func captureTooLarge(w, h int) bool {
	return w > maxCaptureSide || h > maxCaptureSide || int64(w)*int64(h) > maxCapturePixels
}

// blankPictureReason is what the model is told of a picture that is one
// flat colour. That is a window kept out of pictures
// (SetWindowDisplayAffinity), or one with nothing drawn yet (a splash, a
// black video frame); the picture cannot tell which.
const blankPictureReason = "the picture is one flat colour: the app keeps its window out of pictures, or has nothing drawn yet; read it instead, or try again in a moment"

// coordsMoved reports whether coordinates the model was shown in frame
// shown no longer mean the same place in the window now: the window's
// size or the picture's factor changed, so the same picture pixel is
// another part of the layout. A window that only moved keeps its
// coordinates, which are from its own top left.
func coordsMoved(shown, now Frame) bool {
	return shown.W != now.W || shown.H != now.H || shown.scale() != now.scale()
}
