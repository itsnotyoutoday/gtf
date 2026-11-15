// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package cmcpui

import (
	"fmt"
	"math"

	"github.com/itsnotyoutoday/cmcp/pack"
	"github.com/itsnotyoutoday/gtf/internal/layout"
)

var (
	spaceTop = rgb{3, 4, 12}
	spaceBot = rgb{8, 10, 26}
)

func (d *drawer) accentRGB(name string, def rgb) rgb {
	return rgbOf(d.env.Theme.Token(name), def)
}

// iffRGB is the colour of a contact by allegiance.
func iffRGB(iff string) rgb {
	switch iff {
	case "friend", "friendly":
		return rgb{90, 230, 130}
	case "hostile", "enemy":
		return rgb{255, 70, 60}
	case "neutral":
		return rgb{90, 180, 255}
	}
	return rgb{255, 210, 90}
}

// radar draws the sensor dish as a picture: a softly lit disc, anti-aliased range rings, a sweep
// with a fading trail and glowing contacts (selected ones ringed), in 24-bit colour.
func (d *drawer) radar(b *pack.BoundNode, r Rect, foc bool) {
	th := d.env.Theme
	ws := d.st.ws(b.Node.Path)
	bl := d.blips(b)
	ws.cur = max(0, min(ws.cur, len(bl)-1))
	info := r.H >= 6
	dh := r.H
	if info {
		dh--
	}
	p := newPix(r.W, dh)
	base := d.accentRGB("color.accent2", rgb{60, 200, 210})
	if base == (rgb{}) {
		base = rgb{60, 200, 210}
	}
	cx, cy := float64(p.w)/2, float64(p.h)/2
	rad := math.Min(cx, cy) - 1.5
	for y := 0; y < p.h; y++ {
		for x := 0; x < p.w; x++ {
			dd := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy) / rad
			c := spaceTop.mix(spaceBot, float64(y)/float64(p.h))
			if dd <= 1 {
				c = c.add(base.scale(0.10 * (1 - dd*0.7)))
			}
			p.set(x, y, c)
		}
	}
	for i := 1; i <= 3; i++ {
		p.ring(cx, cy, rad*float64(i)/3, 1, base, 0.35)
	}
	p.ring(cx, cy, rad, 1.4, base, 0.7)
	p.line(cx-rad, cy, cx+rad, cy, 1, base, 0.18)
	p.line(cx, cy-rad, cx, cy+rad, 1, base, 0.18)
	// the sweep: a bright head and a trail fading behind it, one turn in 6 s
	head := math.Mod(float64(d.env.Now.UnixMilli())/6000, 1) * 2 * math.Pi
	for y := 0; y < p.h; y++ {
		for x := 0; x < p.w; x++ {
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			if math.Hypot(dx, dy) > rad {
				continue
			}
			a := math.Atan2(dx, -dy) // 0 = up, clockwise
			behind := math.Mod(head-a+4*math.Pi, 2*math.Pi)
			if behind < 1.2 {
				f := 1 - behind/1.2
				p.addLight(x, y, base, f*f*0.32)
			}
		}
	}
	dmax := numOr(prop(b, "range_m"), 0)
	for _, x := range bl {
		dmax = math.Max(dmax, x.d)
	}
	sel := str(prop(b, "selected"))
	type dot struct {
		x, y float64
		x0   blip
	}
	var dots []dot
	for _, x := range bl {
		rf := 0.0
		if dmax > 0 {
			rf = math.Log10(1+x.d) / math.Log10(1+dmax)
		}
		a := x.az * math.Pi / 180
		px, py := cx+rad*rf*math.Sin(a), cy-rad*rf*math.Cos(a)
		col := iffRGB(x.iff)
		if x.iff == "" {
			col = rgb{225, 225, 235}
		}
		size := 1.3
		switch x.typ {
		case "Ship":
			size = 2
		case "Planet", "Star":
			size = 2.6
		}
		p.glow(px, py, size*2.4, col, 0.32)
		p.disc(px, py, size, func(_, _ float64) rgb { return col.mix(rgb{255, 255, 255}, 0.25) })
		if x.cid == sel {
			p.ring(px, py, size+3, 1.2, rgb{255, 255, 255}, 0.95)
		}
		dots = append(dots, dot{px, py, x})
	}
	if foc && len(bl) > 0 {
		d0 := dots[ws.cur]
		p.ring(d0.x, d0.y, 5.5, 1.2, rgb{255, 230, 120}, 1)
	}
	p.disc(cx, cy, 1.6, func(_, _ float64) rgb { return rgb{255, 255, 255} })
	p.flush(d.c, r.X, r.Y)
	if info {
		line := "no contacts"
		if len(bl) > 0 {
			x := bl[ws.cur]
			line = fmt.Sprintf("%s %s %s", x.cid, x.name, str(x.rel))
		}
		a := th.text()
		if foc {
			a = focused(th.accent())
		}
		d.c.text(r.X, r.Y+dh, line, a, r.W)
	}
}

// planetPalette picks a planet's colours from its class and name (stable for a given body).
func planetPalette(class, name string) (lo, hi rgb) {
	h := hash01(len(name)*131 + int(name[0]))
	switch class {
	case "M", "Earth":
		return rgb{20, 70, 140}.mix(rgb{40, 110, 70}, h), rgb{120, 190, 255}
	case "J", "Gas", "gas":
		return rgb{150, 90, 40}, rgb{245, 200, 140}.mix(rgb{230, 170, 110}, h)
	case "K", "Barren":
		return rgb{90, 60, 50}, rgb{200, 160, 130}
	}
	return rgb{60, 80, 110}.mix(rgb{110, 70, 90}, h), rgb{190, 200, 230}
}

// viewscreen draws the forward view as a 24-bit picture: a graded sky with nebula light, stars
// that drift with the heading, lit and shaded planets, then the scene's ship art, markers and
// effects on top. Contacts come through pack.Project like every client's viewscreen.
func (d *drawer) viewscreen(b *pack.BoundNode, r Rect) {
	th := d.env.Theme
	seed := 0
	for _, c := range str(prop(b, "scene")) {
		seed = seed*31 + int(c)
	}
	p := newPix(r.W, r.H)
	acc := d.accentRGB("color.accent2", rgb{90, 70, 200})
	warm := d.accentRGB("color.accent", rgb{200, 90, 120})
	hd := asMap(prop(b, "heading"))
	shift := numOr(hd["az"], 0) / 360 * float64(p.w) * 3
	p.fillFunc(func(u, v float64) rgb {
		c := spaceTop.mix(spaceBot, v)
		x := (u*float64(p.w) + shift) / 14
		n1 := noise(x, v*float64(p.h)/9, seed)
		n2 := noise(x*2.3+7, v*float64(p.h)/5, seed+1)
		neb := math.Max(0, n1*n2*2.2-0.35)
		return c.add(acc.scale(neb * 0.30)).add(warm.scale(math.Max(0, n2-0.55) * 0.22))
	})
	// stars: deterministic from the scene, moving with the heading
	for i := 0; i < r.W*r.H/2; i++ {
		x := int(math.Mod(hash01(seed+i*3)*float64(p.w*3)-shift+float64(p.w*9), float64(p.w*3)))
		if x >= p.w {
			continue
		}
		y := int(hash01(seed+i*3+1) * float64(p.h))
		br := 0.25 + 0.75*hash01(seed+i*3+2)
		col := rgb{255, 255, 255}.mix(rgb{170, 200, 255}, hash01(seed+i)).scale(br)
		p.addLight(x, y, col, 1)
		if br > 0.9 {
			p.addLight(x+1, y, col, 0.35)
			p.addLight(x-1, y, col, 0.35)
			p.addLight(x, y+1, col, 0.25)
			p.addLight(x, y-1, col, 0.25)
		}
	}
	fov := 60.0
	scene := str(prop(b, "scene"))
	type shipAt struct {
		x, y int
		b    blip
		a    layout.Attr
	}
	var ships []shipAt
	for _, x := range d.blips(b) {
		rel := asMap(x.raw["rel"])
		if rel == nil {
			rel = asMap(x.raw["bearing"])
		}
		relAz := numOr(rel["az"], 0)
		if relAz > 180 {
			relAz -= 360
		}
		fx, fy, vis := pack.Project(relAz, numOr(rel["mark"], 0), fov, float64(p.h)/float64(p.w)/2)
		if !vis {
			continue
		}
		px, py := fx*float64(p.w), fy*float64(p.h)
		switch x.typ {
		case "Planet", "Star":
			rad := math.Max(2.5, math.Min(float64(p.h)*0.42, 9/math.Max(0.7, math.Log10(1+x.d)-5.5)))
			lo, hi := planetPalette(str(x.raw["class"]), x.name)
			if x.typ == "Star" {
				lo, hi = rgb{255, 150, 40}, rgb{255, 245, 200}
				p.glow(px, py, rad*3, rgb{255, 190, 90}, 0.7)
			}
			light := [2]float64{-0.55, -0.6}
			p.disc(px, py, rad, func(dx, dy float64) rgb {
				z := math.Sqrt(math.Max(0, 1-dx*dx-dy*dy))
				lit := math.Max(0, dx*light[0]+dy*light[1]+z*0.55)
				c := lo.mix(hi, math.Min(1, lit*1.1))
				rim := math.Pow(1-z, 3) * 0.35
				return c.scale(0.25 + 0.85*lit).add(acc.scale(rim))
			})
		case "Ship":
			a := th.attr(iffColor(th, x.iff))
			if x.iff == "" {
				a = th.text()
			}
			ships = append(ships, shipAt{int(px), int(py), x, a})
			p.glow(px, py, 5, iffRGB(x.iff), 0.25)
		default:
			p.addLight(int(px), int(py), rgb{200, 200, 220}, 0.8)
		}
	}
	for _, e := range d.env.Effects {
		age := d.env.Now.Sub(e.At).Seconds()
		if age < 0 || age > 2 {
			continue
		}
		fade := 1 - age/2
		switch e.Type {
		case "fire", "fire_phaser", "phaser":
			p.line(float64(p.w)/2, float64(p.h-1), float64(p.w)/2+float64(p.w)/6, float64(p.h)/2, 3, rgb{255, 90, 60}, fade)
			p.line(float64(p.w)/2, float64(p.h-1), float64(p.w)/2+float64(p.w)/6, float64(p.h)/2, 1, rgb{255, 240, 200}, fade)
		case "hit", "hit_shield":
			for x := 0; x < p.w; x++ {
				p.addLight(x, 0, rgb{255, 190, 60}, fade)
				p.addLight(x, p.h-1, rgb{255, 190, 60}, fade)
			}
		case "destroyed":
			p.glow(float64(p.w)/2, float64(p.h)/2, float64(p.h)/2, rgb{255, 170, 60}, fade)
		}
	}
	p.flush(d.c, r.X, r.Y)
	for _, s := range ships {
		x := s.b
		wc := max(int(pack.ApparentFraction(numOr(x.raw["size_m"], 0), x.d, fov)*float64(r.W)), 6)
		if blk := d.artFor(scene, x.raw, min(wc, r.W/2), max(3, min(wc/2, r.H/2))); blk != nil {
			for y := 0; y < blk.H; y++ {
				for xx := 0; xx < blk.W; xx++ {
					c := blk.Cells[y*blk.W+xx]
					if c.R == ' ' && c.A.BG.Kind == layout.Default {
						continue
					}
					cx, cy := r.X+s.x-blk.W/2+xx, r.Y+s.y/2-blk.H/2+y
					if c.A.BG.Kind == layout.Default {
						c.A.BG = d.f.Grid.At(max(0, min(cx, d.f.Grid.W-1)), max(0, min(cy, d.f.Grid.H-1))).A.BG
					}
					d.c.put(cx, cy, c.R, c.A)
				}
			}
		} else {
			d.c.put(r.X+s.x, r.Y+s.y/2, '▲', s.a)
		}
		d.c.text(r.X+s.x-runeLen(x.name)/2, r.Y+s.y/2+2, x.name, s.a, r.X+r.W-(r.X+s.x-runeLen(x.name)/2))
	}
}
