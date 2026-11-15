// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package cmcpui

import (
	"math"

	"github.com/itsnotyoutoday/gtf/internal/layout"
)

// rgb is a 24-bit colour with float channels (0..255) so blending does not lose precision.
type rgb struct{ r, g, b float64 }

func rgbOf(c layout.Color, def rgb) rgb {
	if c.Kind == layout.RGB {
		return rgb{float64(c.R), float64(c.G), float64(c.B)}
	}
	return def
}

func (a rgb) mix(b rgb, t float64) rgb {
	t = math.Max(0, math.Min(1, t))
	return rgb{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t}
}

func (a rgb) scale(f float64) rgb { return rgb{a.r * f, a.g * f, a.b * f} }

func (a rgb) add(b rgb) rgb { return rgb{a.r + b.r, a.g + b.g, a.b + b.b} }

func (a rgb) color() layout.Color {
	cl := func(v float64) uint8 { return uint8(math.Max(0, math.Min(255, math.Round(v)))) }
	return layout.Color{Kind: layout.RGB, R: cl(a.r), G: cl(a.g), B: cl(a.b)}
}

// pix is a w x h pixel picture (h = 2 x rows: a cell shows two pixels, upper and lower half
// block), the surface of the pictures that are drawn rather than typed: starfields, nebulae,
// planets, the radar. Truecolor is the point: terminals with fewer colours quantise it.
type pix struct {
	w, h int
	c    []rgb
}

func newPix(w, rows int) *pix { return &pix{w: w, h: rows * 2, c: make([]rgb, w*rows*2)} }

func (p *pix) at(x, y int) rgb { return p.c[y*p.w+x] }

func (p *pix) set(x, y int, c rgb) {
	if x >= 0 && y >= 0 && x < p.w && y < p.h {
		p.c[y*p.w+x] = c
	}
}

// blend paints c over the pixel with coverage a (0..1).
func (p *pix) blend(x, y int, c rgb, a float64) {
	if x < 0 || y < 0 || x >= p.w || y >= p.h || a <= 0 {
		return
	}
	o := p.c[y*p.w+x]
	p.c[y*p.w+x] = o.mix(c, a)
}

// addLight adds c scaled by a (additive glow, clamped when drawn).
func (p *pix) addLight(x, y int, c rgb, a float64) {
	if x < 0 || y < 0 || x >= p.w || y >= p.h || a <= 0 {
		return
	}
	p.c[y*p.w+x] = p.c[y*p.w+x].add(c.scale(a))
}

// fillFunc sets every pixel from f(x, y) in 0..1 coordinates.
func (p *pix) fillFunc(f func(u, v float64) rgb) {
	for y := 0; y < p.h; y++ {
		for x := 0; x < p.w; x++ {
			p.c[y*p.w+x] = f(float64(x)/float64(max(p.w-1, 1)), float64(y)/float64(max(p.h-1, 1)))
		}
	}
}

// glow adds a soft radial light of radius r (pixels) around cx, cy.
func (p *pix) glow(cx, cy, r float64, c rgb, power float64) {
	for y := int(cy - r); y <= int(cy+r); y++ {
		for x := int(cx - r); x <= int(cx+r); x++ {
			d := math.Hypot(float64(x)-cx, float64(y)-cy) / r
			if d < 1 {
				f := (1 - d)
				p.addLight(x, y, c, f*f*power)
			}
		}
	}
}

// disc paints an anti-aliased disc; shade gives the colour at a point of the disc in -1..1
// disc coordinates (for lit spheres).
func (p *pix) disc(cx, cy, r float64, shade func(dx, dy float64) rgb) {
	for y := int(cy - r - 1); y <= int(cy+r+1); y++ {
		for x := int(cx - r - 1); x <= int(cx+r+1); x++ {
			d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy)
			cov := math.Max(0, math.Min(1, r-d+0.5))
			if cov > 0 {
				p.blend(x, y, shade((float64(x)+0.5-cx)/r, (float64(y)+0.5-cy)/r), cov)
			}
		}
	}
}

// ring paints an anti-aliased circle outline of the given thickness.
func (p *pix) ring(cx, cy, r, thick float64, c rgb, a float64) {
	for y := int(cy - r - thick - 1); y <= int(cy+r+thick+1); y++ {
		for x := int(cx - r - thick - 1); x <= int(cx+r+thick+1); x++ {
			d := math.Abs(math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy) - r)
			p.blend(x, y, c, math.Max(0, math.Min(1, thick/2+0.5-d))*a)
		}
	}
}

// line paints an anti-aliased line with a glow falloff of the given width.
func (p *pix) line(x0, y0, x1, y1, width float64, c rgb, a float64) {
	dx, dy := x1-x0, y1-y0
	l2 := dx*dx + dy*dy
	if l2 == 0 {
		return
	}
	for y := int(math.Min(y0, y1) - width - 1); y <= int(math.Max(y0, y1)+width+1); y++ {
		for x := int(math.Min(x0, x1) - width - 1); x <= int(math.Max(x0, x1)+width+1); x++ {
			t := math.Max(0, math.Min(1, ((float64(x)+0.5-x0)*dx+(float64(y)+0.5-y0)*dy)/l2))
			d := math.Hypot(float64(x)+0.5-(x0+t*dx), float64(y)+0.5-(y0+t*dy))
			p.blend(x, y, c, math.Max(0, math.Min(1, width/2+0.5-d))*a)
		}
	}
}

// flush writes the picture into the canvas at x, y as upper-half blocks: the foreground is the
// upper pixel, the background the lower one.
func (p *pix) flush(c *canvas, x, y int) {
	for row := 0; row < p.h/2; row++ {
		for col := 0; col < p.w; col++ {
			c.put(x+col, y+row, '▀', layout.Attr{FG: p.at(col, row*2).color(), BG: p.at(col, row*2+1).color()})
		}
	}
}

// hash01 is a deterministic pseudo-random value in 0..1 for an integer seed.
func hash01(i int) float64 { return float64(hash(i)) / float64(1<<32) }

// noise is smooth value noise in 0..1.
func noise(x, y float64, seed int) float64 {
	xi, yi := int(math.Floor(x)), int(math.Floor(y))
	fx, fy := x-math.Floor(x), y-math.Floor(y)
	sm := func(t float64) float64 { return t * t * (3 - 2*t) }
	h := func(a, b int) float64 { return hash01(seed + a*73856093 ^ b*19349663) }
	a, b := h(xi, yi), h(xi+1, yi)
	c, d := h(xi, yi+1), h(xi+1, yi+1)
	u, v := sm(fx), sm(fy)
	return (a*(1-u)+b*u)*(1-v) + (c*(1-u)+d*u)*v
}
