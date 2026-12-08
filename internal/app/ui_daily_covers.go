package app

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// dailyCoverCount is how many cover designs the daily songs take turns
// with, one a day. Each borrows the look of one of Spotify's year-end
// covers, flat shapes in loud colors, stepped pixels, heat maps, a zine's
// page or glow through grain, but draws something of its own: the day.
const dailyCoverCount = 5

// dailyCoverVariant returns the design the day of now takes: one more
// each calendar day, across months and years too.
func dailyCoverVariant(now time.Time) int {
	v := int(coverDay(now) % dailyCoverCount)
	if v < 0 {
		v += dailyCoverCount
	}
	return v
}

// coverDay numbers the calendar day of now, in its own time zone.
func coverDay(now time.Time) int64 {
	y, m, d := now.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400
}

// coverHash returns a number in [0, 1) that stays the same for a seed and
// i: the day's pattern, the same each time it draws.
func coverHash(seed int64, i int) float32 {
	h := uint64(seed)*0x9E3779B97F4A7C15 ^ uint64(i+1)*0xBF58476D1CE4E5B9
	h ^= h >> 31
	h *= 0x94D049BB133111EB
	h ^= h >> 29
	return float32(h>>40) / float32(1<<24)
}

// coverNumeralFont is the face of the covers' big dates: heavy and wide,
// as the years on Spotify's covers. Where it is missing, the date falls
// back to the app's font at the same weight.
const coverNumeralFont = "Arial Black"

// drawDailyCover paints design variant of the day of now in r for src.
func drawDailyCover(p *ui.Painter, r ui.Rect, radius float32, now time.Time, variant int, src searchSource) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	c := cover{p: p, r: r, s: min(r.W, r.H), seed: coverDay(now), src: src}
	p.Clip(r, radius, func() {
		switch ((variant % dailyCoverCount) + dailyCoverCount) % dailyCoverCount {
		case 0:
			c.sunrise(now)
		case 1:
			c.heat(now)
		case 2:
			c.equalizer(now)
		case 3:
			c.week(now)
		default:
			c.glow(now)
		}
	})
	p.Stroke(r, ui.RGBA(255, 255, 255, 0.08), radius, 1)
}

// cover paints in r, a square whose side is s; x and y place a point
// given as parts of the side. seed is the day's.
type cover struct {
	p    *ui.Painter
	r    ui.Rect
	s    float32
	seed int64
	src  searchSource
}

func (c cover) x(f float32) float32 { return c.r.X + f*c.s }
func (c cover) y(f float32) float32 { return c.r.Y + f*c.s }

// coverLine is a line of a cover's title and the height it takes, as a
// part of its size: tighter than text's own, as on a poster.
type coverLine struct {
	sp ui.Span
	lh float32
}

// fitSpan shrinks sp to at most maxW wide, and returns its size.
func fitSpan(p *ui.Painter, sp ui.Span, maxW float32) (ui.Span, float32, float32) {
	w, h := p.MeasureText(0, sp)
	if maxW > 0 && w > maxW {
		k := maxW / w
		sp.Size *= k
		sp.LetterSpacing *= k
		w, h = p.MeasureText(0, sp)
	}
	return sp, w, h
}

// laidLine is a coverLine fitted, where it goes.
type laidLine struct {
	sp        ui.Span
	w, h, box float32
}

// lay fits lines into maxW, and returns them and their height together.
func (c cover) lay(maxW float32, lines []coverLine) ([]laidLine, float32) {
	all := make([]laidLine, len(lines))
	total := float32(0)
	for i, l := range lines {
		sp, w, h := fitSpan(c.p, l.sp, maxW)
		all[i] = laidLine{sp, w, h, sp.Size * l.lh}
		total += all[i].box
	}
	return all, total
}

// stack sets lines centered on cx, the block of them centered on cy.
func (c cover) stack(cx, cy, maxW float32, lines ...coverLine) {
	all, total := c.lay(maxW, lines)
	y := cy - total/2
	for _, l := range all {
		c.p.RichText(cx-l.w/2, y+(l.box-l.h)/2, 0, l.sp)
		y += l.box
	}
}

// badge is the platform mark in the top-left corner: Spotify's three arcs,
// NetEase Cloud Music's spiral clef, or QQ Music's bold tilted note.
func (c cover) badge(bg, fg ui.Color) {
	d := c.s * 0.088
	x, y := c.x(0.056), c.y(0.056)
	c.p.Fill(ui.Rect{X: x, Y: y, W: d, H: d}, bg, d/2)

	cx, cy := x+d/2, y+d/2
	px := func(fx float32) float32 { return cx + fx*d }
	py := func(fy float32) float32 { return cy + fy*d }

	switch c.src {
	case searchSourceNetEase:
		// NetEase Cloud Music's iconic spiral clef/note mark.
		var outer ui.Path
		outer.Cap(ui.RoundCap).Join(ui.RoundJoin)
		outer.MoveTo(px(0.04), py(-0.30))
		outer.CubeTo(px(-0.28), py(-0.26), px(-0.34), py(0.04), px(-0.20), py(0.22))
		outer.CubeTo(px(-0.04), py(0.38), px(0.28), py(0.32), px(0.31), py(0.08))
		outer.CubeTo(px(0.33), py(-0.10), px(0.16), py(-0.20), px(0.00), py(-0.16))
		outer.CubeTo(px(-0.14), py(-0.12), px(-0.16), py(0.06), px(-0.04), py(0.13))
		outer.CubeTo(px(0.06), py(0.19), px(0.15), py(0.10), px(0.12), py(-0.01))
		outer.CubeTo(px(0.09), py(-0.11), px(0.03), py(-0.22), px(0.10), py(-0.32))
		outer.CubeTo(px(0.14), py(-0.37), px(0.22), py(-0.34), px(0.24), py(-0.27))
		c.p.StrokePath(&outer, max(1.3, d*0.092), fg)

	case searchSourceQQ:
		// QQ Music's bold tilted eighth-note mark.
		c.p.Transform(ui.Rotation(-12), cx, cy, func() {
			// Tilted oval note head at bottom-left.
			c.p.Transform(ui.Scaling(1.22, 0.92), px(-0.09), py(0.20), func() {
				r := d * 0.145
				c.p.Fill(ui.Rect{X: px(-0.09) - r, Y: py(0.20) - r, W: 2 * r, H: 2 * r}, fg, r)
			})
			// Bold stem rising from right side of note head.
			sw := max(1.4, d*0.115)
			c.p.Fill(ui.Rect{X: px(0.01), Y: py(-0.28), W: sw, H: d * 0.49}, fg, sw/2)
			// Sweeping curved flag to the right.
			var flag ui.Path
			flag.MoveTo(px(0.05), py(-0.29))
			flag.CubeTo(px(0.20), py(-0.25), px(0.32), py(-0.13), px(0.27), py(0.03))
			flag.CubeTo(px(0.23), py(-0.08), px(0.14), py(-0.14), px(0.05), py(-0.15))
			flag.Close()
			c.p.FillPath(&flag, fg)
		})

	default:
		// Spotify's three slightly tilted curved sound arcs.
		arc := func(x0, y0, cx1, cy1, x1, y1, w float32) {
			var p ui.Path
			p.Cap(ui.RoundCap)
			p.MoveTo(px(x0), py(y0))
			p.QuadTo(px(cx1), py(cy1), px(x1), py(y1))
			c.p.StrokePath(&p, max(1.2, d*w), fg)
		}
		arc(-0.27, -0.14, 0.03, -0.25, 0.29, -0.07, 0.105)
		arc(-0.23, 0.03, 0.02, -0.06, 0.24, 0.09, 0.088)
		arc(-0.18, 0.19, 0.01, 0.12, 0.18, 0.23, 0.072)
	}
}

// dotDate is the date in numerals alone: 12.07.
func dotDate(now time.Time) string { return fmt.Sprintf("%02d.%02d", now.Month(), now.Day()) }

// sunrise, in the flat, loud shapes of Spotify's 2022 covers: the day's
// sun coming up between pixel hills, its rays across an orange sky.
func (c cover) sunrise(now time.Time) {
	p, s := c.p, c.s
	ink := ui.Hex("#22103A")
	sunX, sunY := c.x(0.5), c.y(0.84)

	p.Fill(c.r, ui.Hex("#FF7A1A"), 0)
	// Rays, every other wedge lighter, out from the sun past the corners.
	const rays = 20
	for i := 0; i < rays; i += 2 {
		a0 := math.Pi + float64(i)*math.Pi/rays
		a1 := a0 + math.Pi/rays
		var w ui.Path
		w.MoveTo(sunX, sunY)
		w.LineTo(sunX+1.6*s*float32(math.Cos(a0)), sunY+1.6*s*float32(math.Sin(a0)))
		w.LineTo(sunX+1.6*s*float32(math.Cos(a1)), sunY+1.6*s*float32(math.Sin(a1)))
		w.Close()
		p.FillPath(&w, ui.Hex("#FF9A2E"))
	}
	// The sun: rings of cream and yellow.
	for _, ring := range []struct {
		rad float32
		hex string
	}{{0.33, "#FFF1D6"}, {0.25, "#FFD23F"}, {0.15, "#FFF1D6"}} {
		rad := ring.rad * s
		p.Fill(ui.Rect{X: sunX - rad, Y: sunY - rad, W: 2 * rad, H: 2 * rad}, ui.Hex(ring.hex), rad)
	}
	// Hills of pixel steps rising to the sides, plum behind pink, the sun
	// in the valley between them.
	g := s / 12
	for i := range 4 {
		for _, layer := range []struct {
			extra float32
			hex   string
		}{{1, "#5A1450"}, {0, "#FF4FA0"}} {
			h := (float32(4-i) + layer.extra) * g
			for _, x := range []float32{float32(i) * g, s - float32(i+1)*g} {
				p.Fill(ui.Rect{X: c.r.X + x, Y: c.r.Y + s - h, W: g + 0.5, H: h}, ui.Hex(layer.hex), 0)
			}
		}
	}
	c.badge(ink, ui.Hex("#FFD23F"))
	c.stack(c.x(0.5), c.y(0.30), s*0.8,
		coverLine{ui.Span{Text: "Your Daily Mix", Size: s * 0.088, Weight: 900, LetterSpacing: -s * 0.002, Color: ink}, 1.15},
		coverLine{ui.Span{Text: dotDate(now), Font: coverNumeralFont, Size: s * 0.2, Weight: 900, LetterSpacing: -s * 0.008, Features: "tnum", Color: ink}, 1.0},
	)
}

// pixelPath traces curve, from t 0 to 1, in steps of a grid of g, as a
// pixel line draws it: across, then up or down.
func pixelPath(curve func(t float32) (float32, float32), g float32) *ui.Path {
	var path ui.Path
	snap := func(v float32) float32 { return float32(math.Round(float64(v/g))) * g }
	px, py := curve(0)
	px, py = snap(px), snap(py)
	path.MoveTo(px, py)
	for i := 1; i <= 160; i++ {
		x, y := curve(float32(i) / 160)
		x, y = snap(x), snap(y)
		if x == px && y == py {
			continue
		}
		if x != px {
			path.LineTo(x, py)
		}
		if y != py {
			path.LineTo(x, y)
		}
		px, py = x, y
	}
	path.Join(ui.MiterJoin).Cap(ui.SquareCap)
	return &path
}

// heat, in the heat maps and pixel scribbles of Spotify's 2023 covers:
// warm spots glowing out of lavender, and the title set on its blocks.
func (c cover) heat(now time.Time) {
	p, s := c.p, c.s
	ink, lavender := ui.Hex("#121016"), ui.Hex("#ADA7FF")
	violet := ui.Hex("#5D3BFF")

	p.Fill(c.r, lavender, 0)
	spot := func(fx, fy, frad float32, stops ...string) {
		rad := frad * s
		gs := make([]ui.GradientStop, 0, len(stops)+1)
		for i, h := range stops {
			gs = append(gs, ui.GradientStop{Color: ui.Hex(h), At: float32(i) / float32(len(stops))})
		}
		gs = append(gs, ui.GradientStop{Color: lavender.Alpha(0), At: 1})
		p.FillRadialGradient(ui.Rect{X: c.x(fx) - rad, Y: c.y(fy) - rad, W: 2 * rad, H: 2 * rad},
			ui.RadialGradient{Center: ui.Point{X: 0.5, Y: 0.5}, Radius: rad, Oklab: true, Stops: gs}, 0)
	}
	spot(0.86, 0.12, 0.62, "#FFF6A0", "#FFE23D", "#FF9A1F", "#FF4A2A", "#E8308F", "#B67BFF")
	spot(0.60, 0.04, 0.26, "#FFFBD0", "#FFC533", "#FF6A2A")
	spot(0.08, 1.02, 0.42, "#FFF6A0", "#FFD12E", "#FF7A2A", "#E83C9A")

	// Pixel scribbles in violet, looping over the heat as a pen loops.
	g := s / 64
	w := max(1.5, s*0.012)
	loops := func(x0, y0, x1, y1, r float32, n float64) *ui.Path {
		return pixelPath(func(t float32) (float32, float32) {
			a := float64(t) * n * 2 * math.Pi
			return c.x(x0 + (x1-x0)*t - r*float32(math.Cos(a)) + r), c.y(y0 + (y1-y0)*t - r*float32(math.Sin(a)))
		}, g)
	}
	p.StrokePath(loops(0.40, 0.10, 0.96, 0.26, 0.065, 3), w, violet)
	p.StrokePath(loops(0.02, 0.93, 0.50, 0.97, 0.05, 2), w, violet)

	c.badge(ink, lavender)
	// The title, left, each line on a block of lavender.
	all, total := c.lay(s*0.84, []coverLine{
		{ui.Span{Text: "你的", Size: s * 0.08, Weight: 900, Color: ink}, 1.24},
		{ui.Span{Text: fmt.Sprintf("%d月%d日", now.Month(), now.Day()), Size: s * 0.215, Weight: 900, LetterSpacing: -s * 0.01, Color: ink}, 1.04},
		{ui.Span{Text: "每日推荐", Size: s * 0.09, Weight: 900, Color: ink}, 1.24},
	})
	x, y := c.x(0.08), c.y(0.56)-total/2
	pad := s * 0.018
	for _, l := range all {
		p.Fill(ui.Rect{X: x - pad, Y: y + l.box*0.06, W: l.w + 2*pad, H: l.box * 0.88}, lavender, 0)
		p.RichText(x, y+(l.box-l.h)/2, 0, l.sp)
		y += l.box
	}
}

// equalizer, in the stepped pixels of Spotify's 2024 covers: the bars of
// an equalizer rising from the foot and hanging from the top, as the
// day's songs might set them, another pattern each day.
func (c cover) equalizer(now time.Time) {
	p, s := c.p, c.s
	ink := ui.Hex("#160A28")
	p.Fill(c.r, ui.Hex("#CBFF3E"), 0)

	const cols = 12
	cell := s / cols
	gap := cell * 0.14
	// From the edge in: darkest at the edge, as an equalizer's lights.
	shades := []ui.Color{ui.Hex("#1C0A3D"), ui.Hex("#5B21FF"), ui.Hex("#FF2E93"), ui.Hex("#FF8A1A")}
	bar := func(col, n int, down bool) {
		for k := range n {
			y := s - float32(k+1)*cell + gap/2
			if down {
				y = float32(k)*cell + gap/2
			}
			p.Fill(ui.Rect{X: c.r.X + float32(col)*cell + gap/2, Y: c.r.Y + y, W: cell - gap, H: cell - gap}, shades[min(k, len(shades)-1)], 0)
		}
	}
	for col := range cols {
		// Rising from the foot, taller to the sides, as music's bass and
		// treble; hanging from the top, shorter.
		edge := float32(math.Abs(float64(col)-5.5)) / 5.5
		bar(col, min(4, 1+int(edge*1.4+coverHash(c.seed, col)*3.2)), false)
		bar(col, min(3, int(edge*1.3+coverHash(c.seed, col+cols)*2.8)), true)
	}
	c.badge(ink, ui.Hex("#CBFF3E"))
	c.stack(c.x(0.5), c.y(0.5), s*0.82,
		coverLine{ui.Span{Text: "Your Daily Mix", Size: s * 0.088, Weight: 900, LetterSpacing: -s * 0.002, Color: ink}, 1.15},
		coverLine{ui.Span{Text: dotDate(now), Font: coverNumeralFont, Size: s * 0.2, Weight: 900, LetterSpacing: -s * 0.008, Features: "tnum", Color: ink}, 1.0},
	)
}

// week, in the zine pages of Spotify's 2025 covers: paper, a line drawn
// across it, the title in black, and the week below in stripes, its days
// gone solid, the ones to come hatched, today in mint under the date.
func (c cover) week(now time.Time) {
	p, s := c.p, c.s
	paper, ink := ui.Hex("#EFEEE8"), ui.Hex("#151517")
	mint, coral := ui.Hex("#7FEBC6"), ui.Hex("#FF7E6B")
	p.Fill(c.r, paper, 0)

	var line ui.Path
	line.MoveTo(c.x(0.20), c.y(-0.02))
	line.CubeTo(c.x(0.18), c.y(0.12), c.x(0.40), c.y(0.16), c.x(0.50), c.y(0.10))
	line.CubeTo(c.x(0.58), c.y(0.05), c.x(0.52), c.y(-0.01), c.x(0.47), c.y(0.03))
	line.CubeTo(c.x(0.42), c.y(0.07), c.x(0.56), c.y(0.12), c.x(0.66), c.y(0.03))
	line.CubeTo(c.x(0.69), c.y(0.00), c.x(0.70), c.y(-0.02), c.x(0.71), c.y(-0.04))
	p.StrokePath(&line, max(1, s*0.0055), ink.Alpha(0.8))

	no := ui.Span{Text: fmt.Sprintf("NO.%03d", now.YearDay()), Size: s * 0.042, Weight: 700, LetterSpacing: s * 0.004, Features: "tnum", Color: ink.Alpha(0.6)}
	nw, _ := p.MeasureText(0, no)
	p.RichText(c.x(0.94)-nw, c.y(0.067), 0, no)

	// The week, Monday first.
	today := (int(now.Weekday()) + 6) % 7
	top, colW := c.y(0.64), s/7
	for d := range 7 {
		x := c.r.X + float32(d)*colW
		label := ui.Span{Text: []string{"一", "二", "三", "四", "五", "六", "日"}[d], Size: s * 0.042, Weight: 600, Color: ink.Alpha(0.45)}
		if d == today {
			label.Weight, label.Color = 900, ink
		}
		lw, lh := p.MeasureText(0, label)
		p.RichText(x+(colW-lw)/2, top-lh-s*0.012, 0, label)
		col := ui.Rect{X: x, Y: top, W: colW + 0.5, H: c.r.Y + c.r.H - top}
		switch {
		case d < today:
			p.Fill(ui.Rect{X: x + colW*0.12, Y: top, W: colW * 0.76, H: col.H}, ink, 0)
		case d == today:
			p.Fill(col, mint, 0)
		default:
			for k := range 3 {
				p.Fill(ui.Rect{X: x + colW*(0.16+0.28*float32(k)), Y: top, W: colW * 0.12, H: col.H}, ink, 0)
			}
		}
	}
	p.Fill(ui.Rect{X: c.r.X, Y: top, W: c.r.W, H: max(1, s*0.006)}, ink, 0)

	c.badge(ink, paper)
	all, total := c.lay(s*0.8, []coverLine{
		{ui.Span{Text: "你的", Size: s * 0.07, Weight: 900, Color: ink}, 1.3},
		{ui.Span{Text: "每日推荐", Size: s * 0.15, Weight: 900, LetterSpacing: s * 0.004, Color: ink}, 1.12},
		{ui.Span{Text: fmt.Sprintf("%d月 · %s", now.Month(), weekday(now)), Size: s * 0.048, Weight: 700, LetterSpacing: s * 0.003, Color: ink.Alpha(0.55)}, 1.6},
	})
	y := c.y(0.34) - total/2
	for _, l := range all {
		p.RichText(c.x(0.08), y+(l.box-l.h)/2, 0, l.sp)
		y += l.box
	}
	// Today's date, large over the week, outlined in ink.
	c.stack(c.x(0.5), c.y(0.8), s*0.9, coverLine{ui.Span{
		Text: fmt.Sprintf("%02d", now.Day()), Font: coverNumeralFont, Size: s * 0.34, Weight: 900, LetterSpacing: -s * 0.01, Features: "tnum",
		Color: coral, Stroke: ui.NewTextStroke(s*0.03, ink), Shadow: ui.NewTextShadow(s*0.014, s*0.018, 0, ink),
	}, 1})
}

// glow, in the grainy glow of Spotify's 2026 covers: lights blurred in
// the dark, film grain over them, and the date set dark across them.
func (c cover) glow(now time.Time) {
	p, s := c.p, c.s
	lilac := ui.Hex("#D2BFFF")
	p.Fill(c.r, ui.Hex("#161214"), 0)

	// Lights: ellipses of glow, centered on x, y, rx by ry.
	light := func(x, y, rx, ry float32, hex string, alpha float32) {
		cx, cy, rad := c.x(x), c.y(y), ry*s
		col := ui.Hex(hex)
		p.Transform(ui.Scaling(rx/ry, 1), cx, cy, func() {
			p.FillRadialGradient(ui.Rect{X: cx - rad, Y: cy - rad, W: 2 * rad, H: 2 * rad}, ui.RadialGradient{
				Center: ui.Point{X: 0.5, Y: 0.5}, Radius: rad, Stops: []ui.GradientStop{
					{Color: col.Alpha(alpha), At: 0}, {Color: col.Alpha(alpha * 0.55), At: 0.45}, {Color: col.Alpha(0), At: 1},
				}}, 0)
		})
	}
	light(0.80, 0.60, 0.38, 0.14, "#FF3D9E", 0.85)
	light(0.18, 0.78, 0.50, 0.22, "#14E3B8", 0.95)
	light(0.72, 0.92, 0.55, 0.24, "#2F5BFF", 1)
	light(0.20, 0.86, 0.16, 0.07, "#D4FF3D", 0.85)
	light(0.50, 0.68, 0.42, 0.035, "#FFFFFF", 0.45)

	// Film grain, light specks on everything.
	n := int(s * s / 90)
	dot := max(0.7, s*0.0045)
	for i := range n {
		x := c.r.X + coverHash(c.seed, 3*i)*c.r.W
		y := c.r.Y + coverHash(c.seed, 3*i+1)*c.r.H
		p.Fill(ui.Rect{X: x, Y: y, W: dot, H: dot}, white.Alpha(0.04+0.08*coverHash(c.seed, 3*i+2)), 0)
	}

	c.badge(lilac, ui.Hex("#161214"))
	c.stack(c.x(0.5), c.y(0.27), s*0.8,
		coverLine{ui.Span{Text: "Your Daily", Size: s * 0.125, Weight: 900, LetterSpacing: -s * 0.003, Color: lilac}, 1.0},
		coverLine{ui.Span{Text: "Mix", Size: s * 0.125, Weight: 900, LetterSpacing: -s * 0.003, Color: lilac}, 1.0},
	)
	c.stack(c.x(0.5), c.y(0.75), s*0.94, coverLine{ui.Span{
		Text: dotDate(now), Font: coverNumeralFont, Size: s * 0.3, Weight: 900, Italic: true, LetterSpacing: -s * 0.012, Features: "tnum",
		Color: ui.Hex("#1C1518"), Shadow: ui.NewTextShadow(0, 0, s*0.025, ui.Hex("#14E3B8").Alpha(0.9)),
	}, 1})
}
