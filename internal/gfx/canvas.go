// Package gfx is a small software renderer: blended rectangles, anti-aliased rounded shapes, scaled images and text.
package gfx

import (
	"image"
	"image/color"
	"math"
	"runtime"
	"sync"

	"golang.org/x/image/draw"
)

// Rect is a rectangle in pixels with float coordinates.
type Rect struct{ X, Y, W, H float32 }

func (r Rect) Right() float32  { return r.X + r.W }
func (r Rect) Bottom() float32 { return r.Y + r.H }

// Contains reports whether (x, y) is inside r.
func (r Rect) Contains(x, y float32) bool { return x >= r.X && y >= r.Y && x < r.X+r.W && y < r.Y+r.H }

// Intersects reports whether r and o overlap.
func (r Rect) Intersects(o Rect) bool {
	return r.X < o.Right() && o.X < r.Right() && r.Y < o.Bottom() && o.Y < r.Bottom()
}

// Inset shrinks r by d on every side.
func (r Rect) Inset(d float32) Rect { return Rect{r.X + d, r.Y + d, max(r.W-2*d, 0), max(r.H-2*d, 0)} }

// Pixels rounds r to whole pixels.
func (r Rect) Pixels() image.Rectangle {
	return image.Rect(int(math.Round(float64(r.X))), int(math.Round(float64(r.Y))), int(math.Round(float64(r.X+r.W))), int(math.Round(float64(r.Y+r.H))))
}

// Canvas draws into an RGBA image within a clip rectangle.
type Canvas struct {
	Img   *image.RGBA
	clip  image.Rectangle
	clips []image.Rectangle
	rec   Recorder // when set, drawing goes here and Img stays empty
}

// Recorder takes a canvas's drawing as shapes rather than pixels, for printing. Coordinates are the canvas's pixels;
// colours are the canvas's: straight, not premultiplied.
type Recorder interface {
	Push(r Rect)
	PushRound(r Rect, radius float32)
	Pop()
	Fill(r Rect, col color.RGBA)
	RoundRect(r Rect, radius float32, col color.RGBA)
	RoundOutline(r Rect, radius, w float32, col color.RGBA)
	Line(x0, y0, x1, y1, w float32, col color.RGBA)
	Polygon(contours [][][2]float32, col color.RGBA)
	Text(fc *Face, x, y float32, s string, col color.RGBA) float32
	TextTurned(fc *Face, x, y float32, s string, col color.RGBA, angle float64) float32
	Image(src image.Image, dst Rect)
}

// NewRecorder is a canvas of w × h pixels that sends what is drawn on it to rec.
func NewRecorder(w, h int, rec Recorder) *Canvas {
	return &Canvas{Img: &image.RGBA{}, clip: image.Rect(0, 0, w, h), rec: rec}
}

// Recorder is what the canvas is recorded by, nil for one that draws pixels. Code that works on Img itself asks.
func (c *Canvas) Recorder() Recorder { return c.rec }

// NewCanvas allocates a w×h canvas.
func NewCanvas(w, h int) *Canvas {
	c := &Canvas{}
	c.Resize(w, h)
	return c
}

// Resize reallocates the canvas when its size changes.
func (c *Canvas) Resize(w, h int) {
	if c.Img != nil && c.Img.Rect.Dx() == w && c.Img.Rect.Dy() == h {
		return
	}
	c.Img = image.NewRGBA(image.Rect(0, 0, w, h))
	c.clip = c.Img.Rect
	c.clips = c.clips[:0]
}

// Wrap makes a canvas that draws into img.
func Wrap(img *image.RGBA) *Canvas { return &Canvas{Img: img, clip: img.Rect} }

// Push narrows the clip to r until the matching Pop.
func (c *Canvas) Push(r Rect) {
	c.clips = append(c.clips, c.clip)
	c.clip = c.clip.Intersect(r.Pixels())
	if c.rec != nil {
		c.rec.Push(r)
	}
}

// PushRound narrows the clip to a rounded rectangle on a recording canvas, and to its box on one of pixels.
func (c *Canvas) PushRound(r Rect, radius float32) {
	c.clips = append(c.clips, c.clip)
	c.clip = c.clip.Intersect(r.Pixels())
	if c.rec != nil {
		c.rec.PushRound(r, radius)
	}
}

// ResetClip drops every clip pushed, drawing on the whole canvas again, as after a frame that stopped part way.
func (c *Canvas) ResetClip() {
	if c.rec == nil {
		c.clips = c.clips[:0]
		c.clip = c.Img.Rect
	}
}

// Clip is the rectangle drawing is limited to now.
func (c *Canvas) Clip() image.Rectangle { return c.clip }

// Pop restores the clip from before the last Push.
func (c *Canvas) Pop() {
	c.clip = c.clips[len(c.clips)-1]
	c.clips = c.clips[:len(c.clips)-1]
	if c.rec != nil {
		c.rec.Pop()
	}
}

// Clear fills the whole canvas, ignoring the clip.
// ClearTo fills the whole canvas with col exactly, transparency included (col is premultiplied), for windows whose
// pixels may be see-through.
func (c *Canvas) ClearTo(col color.RGBA) {
	if c.rec != nil {
		c.rec.Fill(c.bounds(), col)
		return
	}
	p := c.Img.Pix
	if len(p) == 0 {
		return
	}
	p[0], p[1], p[2], p[3] = col.R, col.G, col.B, col.A
	for k := 4; k < len(p); k *= 2 {
		copy(p[k:], p[:k])
	}
}

// Clear fills the whole canvas with col, opaque.
func (c *Canvas) Clear(col color.RGBA) {
	if c.rec != nil {
		col.A = 255
		c.rec.Fill(c.bounds(), col)
		return
	}
	p := c.Img.Pix
	if len(p) == 0 {
		return
	}
	p[0], p[1], p[2], p[3] = col.R, col.G, col.B, 255
	for k := 4; k < len(p); k *= 2 {
		copy(p[k:], p[:k])
	}
}

// bounds is what the clip allows, as a rectangle.
func (c *Canvas) bounds() Rect {
	return Rect{float32(c.clip.Min.X), float32(c.clip.Min.Y), float32(c.clip.Dx()), float32(c.clip.Dy())}
}

// mul255 computes round(a*b / 255) exactly for a, b in [0, 255].
func mul255(a, b uint32) uint32 {
	v := a*b + 128
	return (v + v>>8) >> 8
}

// blend mixes col into pixel offset i with coverage cov in [0, 1].
func (c *Canvas) blend(i int, col color.RGBA, cov float32) {
	if cov <= 0 || col.A == 0 {
		return
	}
	a := uint32(float32(col.A)*cov + 0.5)
	if a == 0 {
		return
	}
	p := c.Img.Pix[i : i+4 : i+4]
	if a >= 255 {
		p[0], p[1], p[2], p[3] = col.R, col.G, col.B, 255
		return
	}
	inv := 255 - a
	r := uint32(col.R)*a + uint32(p[0])*inv + 128
	g := uint32(col.G)*a + uint32(p[1])*inv + 128
	b := uint32(col.B)*a + uint32(p[2])*inv + 128
	al := 255*a + uint32(p[3])*inv + 128
	p[0] = uint8((r + r>>8) >> 8)
	p[1] = uint8((g + g>>8) >> 8)
	p[2] = uint8((b + b>>8) >> 8)
	p[3] = uint8((al + al>>8) >> 8)
}

// Fill blends col over r.
func (c *Canvas) Fill(r Rect, col color.RGBA) {
	if c.rec != nil {
		c.rec.Fill(r, col)
		return
	}
	b := r.Pixels().Intersect(c.clip)
	if b.Empty() || col.A == 0 {
		return
	}
	stride := c.Img.Stride
	if col.A == 255 {
		row := c.Img.PixOffset(b.Min.X, b.Min.Y)
		for x := 0; x < b.Dx(); x++ {
			c.Img.Pix[row+x*4], c.Img.Pix[row+x*4+1], c.Img.Pix[row+x*4+2], c.Img.Pix[row+x*4+3] = col.R, col.G, col.B, 255
		}
		line := c.Img.Pix[row : row+b.Dx()*4]
		for y := 1; y < b.Dy(); y++ {
			copy(c.Img.Pix[row+y*stride:], line)
		}
		return
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		c.span(c.Img.PixOffset(b.Min.X, y), b.Dx(), col, 1)
	}
}

// RoundRect fills r with corners of the given radius, anti-aliased.
func (c *Canvas) RoundRect(r Rect, radius float32, col color.RGBA) {
	c.roundShape(r, radius, -1, col)
}

// Outline strokes the inside edge of r with a line of width w, square-cornered and anti-aliased.
func (c *Canvas) Outline(r Rect, w float32, col color.RGBA) {
	c.roundShape(r, 0, w, col)
}

// RoundOutline strokes the inside edge of r with a line of width w.
func (c *Canvas) RoundOutline(r Rect, radius, w float32, col color.RGBA) {
	c.roundShape(r, radius, w, col)
}

// roundShape fills (width < 0) or strokes a rounded rectangle from its signed distance. Only the corners and the
// left and right edges are evaluated per pixel: across the middle of each row the distance depends on y alone.
func (c *Canvas) roundShape(r Rect, radius, width float32, col color.RGBA) {
	if c.rec != nil {
		if width < 0 {
			c.rec.RoundRect(r, radius, col)
		} else {
			c.rec.RoundOutline(r, radius, width, col)
		}
		return
	}
	radius = min(radius, r.W/2, r.H/2)
	b := image.Rect(int(math.Floor(float64(r.X))), int(math.Floor(float64(r.Y))), int(math.Ceil(float64(r.X+r.W))), int(math.Ceil(float64(r.Y+r.H)))).Intersect(c.clip)
	if b.Empty() || col.A == 0 {
		return
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	hx, hy := r.W/2-radius, r.H/2-radius
	coverage := func(d float32) float32 {
		cov := clamp01(0.5 - d)
		if width >= 0 {
			cov = min(cov, clamp01(d+width+0.5))
		}
		return cov
	}
	margin := 1.5 + max(width, 0)
	deep := float32(1)
	if width >= 0 {
		deep = 0
	}
	// Pixels whose centre lies within spanHalf of cx form the row's span.
	spanHalf := hx - radius - margin
	// Both ends stay within the clip, in order, even when the span lies wholly to one side of it: an end left of
	// the clip would start a row's pixels on the row before.
	x0, x1 := b.Max.X, b.Max.X
	if spanHalf > 0 {
		x0 = min(max(b.Min.X, int(math.Ceil(float64(cx-spanHalf-0.5)))), b.Max.X)
		x1 = min(max(x0, int(math.Floor(float64(cx+spanHalf-0.5)))+1), b.Max.X)
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		dy := float32(y) + 0.5 - cy
		if dy < 0 {
			dy = -dy
		}
		qy := dy - hy
		oy := max(qy, 0)
		oy2 := oy * oy
		if b.Min.X < x0 {
			i := c.Img.PixOffset(b.Min.X, y)
			for x := b.Min.X; x < x0; x, i = x+1, i+4 {
				dx := float32(x) + 0.5 - cx
				if dx < 0 {
					dx = -dx
				}
				qx := dx - hx
				ox := max(qx, 0)
				var out float32
				if ox > 0 && oy > 0 {
					out = float32(math.Sqrt(float64(ox*ox + oy2)))
				} else {
					out = ox + oy
				}
				d := out + min(max(qx, qy), 0) - radius
				if cov := coverage(d); cov > 0 {
					c.blend(i, col, cov)
				}
			}
		}
		if x0 < x1 {
			cov := deep
			if qy > -(radius + margin) {
				cov = coverage(qy - radius)
			}
			c.span(c.Img.PixOffset(x0, y), x1-x0, col, cov)
		}
		start := max(x1, x0)
		if start < b.Max.X {
			i := c.Img.PixOffset(start, y)
			for x := start; x < b.Max.X; x, i = x+1, i+4 {
				dx := float32(x) + 0.5 - cx
				if dx < 0 {
					dx = -dx
				}
				qx := dx - hx
				ox := max(qx, 0)
				var out float32
				if ox > 0 && oy > 0 {
					out = float32(math.Sqrt(float64(ox*ox + oy2)))
				} else {
					out = ox + oy
				}
				d := out + min(max(qx, qy), 0) - radius
				if cov := coverage(d); cov > 0 {
					c.blend(i, col, cov)
				}
			}
		}
	}
}

// span blends col with coverage cov over n pixels starting at offset i.
func (c *Canvas) span(i, n int, col color.RGBA, cov float32) {
	if cov <= 0 || col.A == 0 || n <= 0 {
		return
	}
	a := uint32(float32(col.A)*cov + 0.5)
	if a == 0 {
		return
	}
	p := c.Img.Pix[i : i+n*4]
	if a >= 255 {
		p[0], p[1], p[2], p[3] = col.R, col.G, col.B, 255
		for k := 4; k < len(p); k *= 2 {
			copy(p[k:], p[:k])
		}
		return
	}
	inv := 255 - a
	sr := uint32(col.R)*a + 128
	sg := uint32(col.G)*a + 128
	sb := uint32(col.B)*a + 128
	sa := 255*a + 128
	for k := 0; k < len(p); k += 4 {
		q := p[k : k+4 : k+4]
		r := sr + uint32(q[0])*inv
		g := sg + uint32(q[1])*inv
		b := sb + uint32(q[2])*inv
		al := sa + uint32(q[3])*inv
		q[0] = uint8((r + r>>8) >> 8)
		q[1] = uint8((g + g>>8) >> 8)
		q[2] = uint8((b + b>>8) >> 8)
		q[3] = uint8((al + al>>8) >> 8)
	}
}

func clamp01(v float32) float32 { return min(max(v, 0), 1) }

// Circle fills a disc.
func (c *Canvas) Circle(x, y, radius float32, col color.RGBA) {
	c.RoundRect(Rect{x - radius, y - radius, 2 * radius, 2 * radius}, radius, col)
}

// Line draws a straight anti-aliased line of width w.
func (c *Canvas) Line(x0, y0, x1, y1, w float32, col color.RGBA) {
	if c.rec != nil {
		c.rec.Line(x0, y0, x1, y1, w, col)
		return
	}
	minX, maxX := min(x0, x1)-w, max(x0, x1)+w
	minY, maxY := min(y0, y1)-w, max(y0, y1)+w
	b := image.Rect(int(minX), int(minY), int(maxX)+1, int(maxY)+1).Intersect(c.clip)
	dx, dy := x1-x0, y1-y0
	l2 := dx*dx + dy*dy
	for y := b.Min.Y; y < b.Max.Y; y++ {
		i := c.Img.PixOffset(b.Min.X, y)
		for x := b.Min.X; x < b.Max.X; x, i = x+1, i+4 {
			px, py := float32(x)+0.5-x0, float32(y)+0.5-y0
			t := float32(0)
			if l2 > 0 {
				t = clamp01((px*dx + py*dy) / l2)
			}
			ex, ey := px-t*dx, py-t*dy
			d := float32(math.Sqrt(float64(ex*ex+ey*ey))) - w/2
			if cov := clamp01(0.5 - d); cov > 0 {
				c.blend(i, col, cov)
			}
		}
	}
}

// Triangle fills the triangle (a, b, c) with 4×4 supersampled edges.
func (c *Canvas) Triangle(ax, ay, bx, by, cx, cy float32, col color.RGBA) {
	if c.rec != nil {
		c.rec.Polygon([][][2]float32{{{ax, ay}, {bx, by}, {cx, cy}}}, col)
		return
	}
	box := image.Rect(int(min(ax, bx, cx)), int(min(ay, by, cy)), int(max(ax, bx, cx))+1, int(max(ay, by, cy))+1).Intersect(c.clip)
	edge := func(x0, y0, x1, y1, px, py float32) float32 { return (x1-x0)*(py-y0) - (y1-y0)*(px-x0) }
	area := edge(ax, ay, bx, by, cx, cy)
	if area == 0 {
		return
	}
	for y := box.Min.Y; y < box.Max.Y; y++ {
		i := c.Img.PixOffset(box.Min.X, y)
		for x := box.Min.X; x < box.Max.X; x, i = x+1, i+4 {
			hits := 0
			for sy := 0; sy < 4; sy++ {
				for sx := 0; sx < 4; sx++ {
					px, py := float32(x)+(float32(sx)+0.5)/4, float32(y)+(float32(sy)+0.5)/4
					w0, w1, w2 := edge(bx, by, cx, cy, px, py), edge(cx, cy, ax, ay, px, py), edge(ax, ay, bx, by, px, py)
					if (area > 0 && w0 >= 0 && w1 >= 0 && w2 >= 0) || (area < 0 && w0 <= 0 && w1 <= 0 && w2 <= 0) {
						hits++
					}
				}
			}
			if hits > 0 {
				c.blend(i, col, float32(hits)/16)
			}
		}
	}
}

// Wedge is a slice of a pie: the angles it spans, in radians clockwise from twelve o'clock (To after From, at most a
// whole turn later), how far it reaches from the centre, where it starts (0 for the centre itself, more for a piece of
// a ring), and its colour.
type Wedge struct {
	From, To, Inner, Radius float32
	Col                     color.RGBA
}

// bounds is the box a wedge around (cx, cy) lies in: its corners, and the outer edge where it crosses an axis.
func (w Wedge) bounds(cx, cy float32) (x0, y0, x1, y1 float64) {
	x0, y0, x1, y1 = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	add := func(a float64, r float32) {
		s, co := math.Sincos(a)
		x, y := float64(cx)+float64(r)*s, float64(cy)-float64(r)*co
		x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
	}
	from, to := float64(w.From), float64(w.To)
	for _, a := range []float64{from, to} {
		add(a, w.Inner)
		add(a, w.Radius)
	}
	for k := math.Ceil(from / (math.Pi / 2)); k <= math.Floor(to/(math.Pi/2)); k++ {
		add(k*math.Pi/2, w.Radius)
	}
	return x0, y0, x1, y1
}

// Pie fills wedges around (cx, cy), anti-aliased, leaving a strip gap pixels wide between neighbours. A negative gap
// grows each wedge past its edges by half of it, as an outline drawn under a wedge does. Each wedge touches only the box
// it lies in, and a pixel of the box beyond its edges or outside its ring is left before any root, so a thin piece of a
// ring costs little and a pie of hundreds stays quick. How far a pixel is from an edge comes from two dot products, not
// from its angle.
func (c *Canvas) Pie(cx, cy float32, wedges []Wedge, gap float32) {
	if c.rec != nil {
		for _, w := range wedges {
			c.rec.Polygon([][][2]float32{wedgePoints(cx, cy, w, gap)}, w.Col)
		}
		return
	}
	const turn = 2 * math.Pi
	// grow is how far a wedge reaches past its edges; a pixel further out than that and one more covers nothing.
	grow := float64(max(-gap/2, 0))
	for _, w := range wedges {
		if w.Radius <= 0 {
			continue
		}
		x0, y0, x1, y1 := w.bounds(cx, cy)
		pad := 1 + grow
		b := image.Rect(int(math.Floor(x0-pad)), int(math.Floor(y0-pad)), int(math.Ceil(x1+pad)), int(math.Ceil(y1+pad))).Intersect(c.clip)
		span := float64(w.To - w.From)
		whole := span >= turn-1e-4
		sinFrom, cosFrom := math.Sincos(float64(w.From))
		sinTo, cosTo := math.Sincos(float64(w.To))
		// A pixel covers something only between these squared distances from the centre.
		outer := float64(w.Radius) + 0.5
		inner := max(float64(w.Inner)-0.5, 0)
		outer2, inner2 := outer*outer, inner*inner
		for y := b.Min.Y; y < b.Max.Y; y++ {
			i := c.Img.PixOffset(b.Min.X, y)
			dy := float64(float32(y) + 0.5 - cy)
			for x := b.Min.X; x < b.Max.X; x, i = x+1, i+4 {
				dx := float64(float32(x) + 0.5 - cx)
				// Each edge is a ray from the centre: across from it lies the side within the wedge, along it how far
				// out a pixel is. Below half a turn the wedge is inside both edges, and a pixel a whole one outside
				// either covers nothing.
				acrossFrom, acrossTo := dx*cosFrom+dy*sinFrom, -(dx*cosTo + dy*sinTo)
				if span < math.Pi && (acrossFrom < -pad || acrossTo < -pad) {
					continue
				}
				r2 := dx*dx + dy*dy
				if r2 >= outer2 || inner > 0 && r2 <= inner2 {
					continue
				}
				r := math.Sqrt(r2)
				cov := clamp01(w.Radius - float32(r) + 0.5)
				if w.Inner > 0 {
					cov = min(cov, clamp01(float32(r)-w.Inner+0.5))
				}
				if cov <= 0 {
					continue
				}
				if !whole {
					// The distance to the nearer of the two edges, inside positive. Beside a ray it is the distance
					// across; behind its start, the distance to the centre.
					ray := func(across, along float64) float64 {
						if along >= 0 {
							return math.Abs(across)
						}
						return r
					}
					d := min(ray(acrossFrom, dx*sinFrom-dy*cosFrom), ray(acrossTo, dx*sinTo-dy*cosTo))
					inside := acrossFrom >= 0 && acrossTo >= 0
					if span > math.Pi {
						inside = acrossFrom >= 0 || acrossTo >= 0
					}
					if !inside {
						d = -d
					}
					cov = min(cov, clamp01(float32(d)-gap/2+0.5))
				}
				if cov > 0 {
					c.blend(i, w.Col, cov)
				}
			}
		}
	}
}

// wedgePoints is the outline of a wedge, its edges moved in by half the gap. A piece of a ring goes out along its
// outer edge and back along its inner one.
func wedgePoints(cx, cy float32, w Wedge, gap float32) [][2]float32 {
	span := float64(w.To - w.From)
	at := func(a float64, r float32) [2]float32 {
		s, co := math.Sincos(a)
		return [2]float32{cx + r*float32(s), cy - r*float32(co)}
	}
	n := max(int(span*40), 4)
	pts := make([][2]float32, 0, 2*n+3)
	if w.Inner <= 0 && span < 2*math.Pi-1e-4 {
		tip := float32(float64(gap/2) / max(math.Sin(span/2), 1e-3))
		pts = append(pts, at(float64(w.From)+span/2, min(tip, w.Radius)))
	}
	for i := 0; i <= n; i++ {
		pts = append(pts, at(float64(w.From)+span*float64(i)/float64(n), w.Radius))
	}
	if w.Inner > 0 {
		for i := n; i >= 0; i-- {
			pts = append(pts, at(float64(w.From)+span*float64(i)/float64(n), w.Inner))
		}
	}
	return pts
}

// Image draws src scaled into dst with bilinear filtering.
func (c *Canvas) Image(src image.Image, dst Rect) {
	if c.rec != nil {
		c.rec.Image(src, dst)
		return
	}
	r := dst.Pixels()
	clipped := r.Intersect(c.clip)
	if clipped.Empty() {
		return
	}
	if r == clipped && r.Size() == src.Bounds().Size() {
		draw.Draw(c.Img, r, src, src.Bounds().Min, draw.Over)
		return
	}
	sub := c.Img.SubImage(clipped).(*image.RGBA)
	draw.ApproxBiLinear.Scale(sub, r, src, src.Bounds(), draw.Over, nil)
}

// Blit copies src with its top-left at (x, y) without scaling; opaque sources replace what is underneath.
func (c *Canvas) Blit(src *image.RGBA, x, y int, opaque bool) {
	if c.rec != nil {
		c.rec.Image(src, Rect{float32(x), float32(y), float32(src.Rect.Dx()), float32(src.Rect.Dy())})
		return
	}
	r := image.Rect(x, y, x+src.Rect.Dx(), y+src.Rect.Dy())
	clipped := r.Intersect(c.clip)
	if clipped.Empty() {
		return
	}
	op := draw.Over
	if opaque {
		op = draw.Src
	}
	draw.Draw(c.Img, clipped, src, src.Rect.Min.Add(clipped.Min.Sub(r.Min)), op)
}

// Scaler keeps one resized copy of an image so it is not resampled again on every frame.
type Scaler struct {
	src  *image.RGBA
	w, h int
	out  *image.RGBA
}

// Scaled returns src resized to w×h, reusing the last result while src and the size stay the same.
func (s *Scaler) Scaled(src *image.RGBA, w, h int) *image.RGBA {
	if w <= 0 || h <= 0 {
		return nil
	}
	if s.src == src && s.w == w && s.h == h && s.out != nil {
		return s.out
	}
	if src.Rect.Dx() == w && src.Rect.Dy() == h {
		s.out = src
	} else {
		if s.out == nil || s.out == s.src || s.out.Rect.Dx() != w || s.out.Rect.Dy() != h {
			s.out = image.NewRGBA(image.Rect(0, 0, w, h))
		}
		scaleBands(s.out, src)
	}
	s.src, s.w, s.h = src, w, h
	return s.out
}

// scaleBands resizes src to fill dst, bands of rows at a time on every processor: a playing video resized for each of
// its pictures has a few milliseconds for one, and one processor takes 90 for a wide window's. Each band samples as a
// part of the whole picture, so the bands meet without a seam.
func scaleBands(dst, src *image.RGBA) {
	const minRows = 64
	h := dst.Rect.Dy()
	bands := min(runtime.GOMAXPROCS(0), h/minRows)
	if bands <= 1 {
		draw.ApproxBiLinear.Scale(dst, dst.Rect, src, src.Rect, draw.Src, nil)
		return
	}
	var wg sync.WaitGroup
	for i := range bands {
		band := dst.Rect
		band.Min.Y, band.Max.Y = dst.Rect.Min.Y+h*i/bands, dst.Rect.Min.Y+h*(i+1)/bands
		wg.Go(func() {
			draw.ApproxBiLinear.Scale(dst.SubImage(band).(*image.RGBA), dst.Rect, src, src.Rect, draw.Src, nil)
		})
	}
	wg.Wait()
}

// Mix interpolates two colours.
func Mix(a, b color.RGBA, t float32) color.RGBA {
	l := func(x, y uint8) uint8 { return uint8(float32(x)*(1-t) + float32(y)*t + 0.5) }
	return color.RGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), l(a.A, b.A)}
}

// Alpha returns col with its opacity scaled by a.
func Alpha(col color.RGBA, a float32) color.RGBA {
	col.A = uint8(float32(col.A)*clamp01(a) + 0.5)
	return col
}

// Hex builds an opaque colour from 0xRRGGBB.
func Hex(v uint32) color.RGBA { return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255} }

// RGBA makes an opaque colour from red, green and blue.
func RGBA(c [3]uint8) color.RGBA { return color.RGBA{c[0], c[1], c[2], 255} }

// RoundCorners clips img to a rounded rectangle of the given radius in place, with anti-aliased edges.
func RoundCorners(img *image.RGBA, radius float32) {
	iw, ih := img.Rect.Dx(), img.Rect.Dy()
	w, h := float32(iw), float32(ih)
	radius = min(radius, w/2, h/2)
	n := min(int(math.Ceil(float64(radius))), iw)
	into := func(v, size float32) float32 { return max(radius-v, v-(size-radius), 0) }
	for y := 0; y < ih; y++ {
		dy := into(float32(y)+0.5, h)
		if dy <= 0 {
			continue
		}
		for x := 0; x < iw; x++ {
			if x == n && x < iw-n {
				x = iw - n
			}
			dx := into(float32(x)+0.5, w)
			if dx <= 0 {
				continue
			}
			cov := clamp01(radius + 0.5 - float32(math.Hypot(float64(dx), float64(dy))))
			p := img.Pix[img.PixOffset(img.Rect.Min.X+x, img.Rect.Min.Y+y):]
			for k := 0; k < 4; k++ {
				p[k] = uint8(float32(p[k])*cov + 0.5)
			}
		}
	}
}

// Fade returns a copy of img with its opacity scaled by a (0 to 1); img itself is returned when a is 1.
func Fade(img *image.RGBA, a float64) *image.RGBA {
	if a >= 1 {
		return img
	}
	out := image.NewRGBA(img.Rect)
	k := uint32(max(a, 0)*255 + 0.5)
	if k == 0 {
		return out
	}
	src, dst := img.Pix, out.Pix
	if len(dst) == len(src) {
		for i, v := range src {
			dst[i] = uint8(mul255(uint32(v), k))
		}
	}
	return out
}
