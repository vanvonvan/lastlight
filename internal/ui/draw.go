package ui

import (
	"fmt"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/vanvonvan/lastlight/internal/race"
	"github.com/vanvonvan/lastlight/internal/render"
)

var (
	white = color.NRGBA{255, 255, 255, 255}
	pale  = color.NRGBA{214, 226, 236, 255}
	dim   = color.NRGBA{150, 166, 182, 255}
	ember = color.NRGBA{255, 96, 64, 255}
	good  = color.NRGBA{140, 255, 200, 255}
)

func alpha(c color.NRGBA, a float64) color.NRGBA {
	c.A = uint8(float64(c.A) * min(1, max(0, a)))
	return c
}

func of(c [3]float64) color.NRGBA {
	return color.NRGBA{uint8(255 * min(1, c[0])), uint8(255 * min(1, c[1])), uint8(255 * min(1, c[2])), 255}
}

func rect(dst *ebiten.Image, x, y, w, h float64, c color.NRGBA) {
	vector.FillRect(dst, float32(x), float32(y), float32(w), float32(h), c, true)
}

func stroke(dst *ebiten.Image, x0, y0, x1, y1, w float64, c color.NRGBA) {
	vector.StrokeLine(dst, float32(x0), float32(y0), float32(x1), float32(y1), float32(w), c, true)
}

// shade darkens the picture, from alpha a on one side to b on the other.
func (a *App) shade(dst *ebiten.Image, x, y, w, h float64, l, r float32, down bool) {
	v := func(px, py float64, al float32) ebiten.Vertex {
		return ebiten.Vertex{DstX: float32(px), DstY: float32(py), SrcX: 1, SrcY: 1, ColorA: al}
	}
	tr, bl := r, l
	if down {
		tr, bl = l, r
	}
	dst.DrawTriangles([]ebiten.Vertex{v(x, y, l), v(x+w, y, tr), v(x, y+h, bl), v(x+w, y+h, r)}, []uint16{0, 1, 2, 1, 3, 2}, a.white, nil)
}

// soft draws text with a shadow, to be read over anything.
func soft(dst *ebiten.Image, s string, x, y, size float64, f font, al align, c color.NRGBA) {
	sh := color.NRGBA{0, 0, 0, uint8(float64(c.A) * 0.55)}
	o := max(1, min(size*0.045, 1+size*0.012))
	drawText(dst, s, x+o, y+o, size, f, al, sh)
	drawText(dst, s, x-o*0.6, y+o, size, f, al, sh)
	drawText(dst, s, x, y, size, f, al, c)
}

// fit is the largest size, up to size, at which s is no wider than w.
func fit(s string, size float64, f font, w float64) float64 {
	if tw := textWidth(s, size, f); tw > w {
		return size * w / tw
	}
	return size
}

// drawScreen paints whatever goes over the picture.
func (a *App) drawScreen(dst *ebiten.Image, rc *race.Race) {
	f := a.f
	u := f.u()
	in := min(1, float64(f.ticks)/18)
	switch f.screen {
	case scTitle:
		a.shade(dst, 0, 0, f.w*0.62, f.h, 0.78, 0, false)
		a.wordmark(dst, f.w*0.07-4*u, f.h-100*u-float64(len(f.entries()))*50*u-64*u)
		a.list(dst, in)
		if f.saveErr != "" {
			for i, l := range wrap(f.saveErr, 18*u, medium, f.w*0.5) {
				soft(dst, l, f.w*0.07, (44+float64(i)*24)*u, 18*u, medium, left, ember)
			}
		}
	case scPick:
		a.shade(dst, 0, 0, f.w*0.62, f.h, 0.78, 0, false)
		h := "Single race"
		if f.mode == modeTrial {
			h = "Time trial"
		}
		soft(dst, h, f.w*0.07, f.h-100*u-6*50*u-50*u, 72*u, thin, left, white)
		a.list(dst, in)
	case scBrief:
		a.brief(dst, in)
	case scRace:
		a.hud(dst, rc)
	case scPause:
		a.hud(dst, rc)
		a.dim(dst, 0.62*in)
		a.panel(dst, "Paused", in)
	case scSettings:
		a.dim(dst, 0.62)
		a.panel(dst, "Settings", 1)
	case scControls:
		a.controls(dst)
	case scHelp:
		a.help(dst)
	case scFall:
		a.fallText(dst)
	case scResult:
		a.result(dst, rc, in)
	case scParts:
		a.parts(dst, in)
	case scEnd:
		a.end(dst, in)
	}
}

func (a *App) dim(dst *ebiten.Image, k float64) {
	rect(dst, 0, 0, a.f.w, a.f.h, color.NRGBA{2, 3, 6, uint8(255 * k)})
}

// wordmark is the game's name. The letters are lit one after another, and
// the last stays brightest.
func (a *App) wordmark(dst *ebiten.Image, x, base float64) {
	u := a.f.u()
	size := 168 * u
	word := "lastlight"
	for i, r := range word {
		on := min(1, max(0, a.t*2.2-float64(i)*0.22))
		c := alpha(white, on*(0.62+0.38*float64(i)/float64(len(word)-1)))
		soft(dst, string(r), x, base, size, thin, left, c)
		x += textWidth(string(r), size, thin) + 9*u
	}
}

// list draws the menu down the left.
func (a *App) list(dst *ebiten.Image, in float64) {
	f := a.f
	u := f.u()
	es := f.entries()
	for i, e := range es {
		x, y, _, h := f.box(i, len(es))
		base := y + h*0.68
		c, fn := alpha(pale, 0.72*in), light
		if i == f.sel {
			c, fn = white, medium
			rect(dst, x-18*u, y+h*0.24, 3*u, h*0.52, of(render.ShipColours[0]))
		}
		soft(dst, e.label, x, base, 30*u, fn, left, c)
	}
	if f.sel < len(es) && es[f.sel].note != "" {
		x, _, _, _ := f.box(0, len(es))
		soft(dst, es[f.sel].note, x, f.h-52*u, fit(es[f.sel].note, 21*u, light, f.w*0.86), light, left, pale)
	}
}

// panel is a menu in the middle.
func (a *App) panel(dst *ebiten.Image, title string, in float64) {
	f := a.f
	u := f.u()
	es := f.entries()
	x, y, w, _ := f.box(0, len(es))
	soft(dst, title, x, y-34*u, 84*u, thin, left, alpha(white, in))
	for i, e := range es {
		_, y, _, h := f.box(i, len(es))
		base := y + h*0.66
		c, fn := alpha(pale, 0.72*in), light
		if i == f.sel {
			c, fn = white, medium
			rect(dst, x-18*u, y+h*0.24, 3*u, h*0.52, of(render.ShipColours[0]))
		}
		drawText(dst, e.label, x, base, 30*u, fn, left, c)
		if e.value != "" {
			drawText(dst, e.value, x+w, base, 30*u, fn, right, c)
			if i == f.sel && e.label == "Volume" {
				drawText(dst, "‹", x+w*0.70, base, 30*u, light, center, dim)
				drawText(dst, "›", x+w+16*u, base, 30*u, light, center, dim)
			}
		}
		if e.note != "" && i == f.sel {
			drawText(dst, e.note, x+w, base, 22*u, light, right, dim)
		}
	}
}

func (a *App) brief(dst *ebiten.Image, in float64) {
	f := a.f
	u := f.u()
	s := f.season
	c := race.Circuits[s.Round]
	a.shade(dst, 0, 0, f.w*0.7, f.h, 0.82, 0, false)
	x := f.w * 0.07
	_, top, _, _ := f.box(0, 2)
	soft(dst, c.Name, x-4*u, top-150*u, fit(c.Name, 168*u, thin, f.w*0.6), thin, left, alpha(white, in))
	soft(dst, fmt.Sprintf("Circuit %d of 5. %s", s.Round+1, c.Blurb), x, top-104*u, 26*u, light, left, alpha(pale, in))
	need := fmt.Sprintf("Finish %s or better to go on.", ordinal(race.Need[s.Round]))
	if race.Need[s.Round] == 1 {
		need = "Only the last light goes on."
	}
	need += fmt.Sprintf(" You have %d %s.", s.Lives, plural(s.Lives, "life", "lives"))
	soft(dst, need, x, top-68*u, 26*u, medium, left, alpha(white, in))
	// What is fitted.
	var parts string
	for p, n := range s.Kit {
		if n > 0 {
			if parts != "" {
				parts += ", "
			}
			parts += race.Parts[p].Name
			if n > 1 {
				parts += fmt.Sprintf(" ×%d", n)
			}
		}
	}
	if parts != "" {
		soft(dst, parts, x, f.h-52*u, fit(parts, 21*u, light, f.w*0.86), light, left, pale)
	}
	a.list(dst, in)
}

// hud is what is shown during a race.
func (a *App) hud(dst *ebiten.Image, rc *race.Race) {
	f := a.f
	u := f.u()
	p := rc.Ship[0]
	m := 40 * u
	road := of(render.Looks[rc.T.Look].Road)
	a.shade(dst, 0, 0, f.w, 130*u, 0.5, 0, true)
	a.shade(dst, 0, f.h-170*u, f.w, 170*u, 0, 0.6, true)

	if rc.Trial {
		soft(dst, clock(max(0, rc.Time-p.LapAt)), m, m+62*u, 84*u, thin, left, white)
		best := "No lap yet"
		if l, ok := f.st.Laps[rc.T.Name]; ok {
			best = "Best " + clock(l.Seconds)
		}
		soft(dst, best, m, m+96*u, 24*u, light, left, pale)
	} else {
		n := fmt.Sprint(p.Place)
		soft(dst, n, m, m+82*u, 116*u, thin, left, white)
		x := m + textWidth(n, 116*u, thin) + 10*u
		soft(dst, fmt.Sprintf("of %d", rc.Alive()), x, m+82*u, 30*u, light, left, pale)
		soft(dst, fmt.Sprintf("Lap %d", rc.Lap(p)), x, m+48*u, 30*u, light, left, pale)
		a.ladder(dst, rc)
	}

	// Speed, as a share of light's.
	sp := fmt.Sprintf("%.2f", p.V*0.062)
	x := f.w - m
	soft(dst, "c", x, f.h-m, 40*u, light, right, pale)
	soft(dst, sp, x-26*u, f.h-m, 92*u, thin, right, white)

	// The coil: how much there is, and what it would buy.
	bw, bh := 420*u, 9*u
	bx, by := f.w/2-bw/2, f.h-m-34*u
	rect(dst, bx, by, bw, bh, color.NRGBA{255, 255, 255, 34})
	k := p.Flux / p.Kit.MaxFlux()
	rect(dst, bx, by, bw*k, bh, alpha(road, 0.95))
	tick := func(cost float64) {
		tx := bx + bw*cost/p.Kit.MaxFlux()
		rect(dst, tx-u, by-3*u, 2*u, bh+6*u, alpha(white, 0.8))
	}
	if !rc.Trial {
		tick(p.LanceCost())
		tick(45)
	}
	// The hull, thin under it.
	hk := p.Hull / p.Kit.MaxHull()
	hc := alpha(pale, 0.85)
	if hk < 0.35 {
		hc = ember
		if math.Sin(a.t*9) < 0 {
			hc = alpha(ember, 0.5)
		}
	}
	if !rc.Trial {
		rect(dst, bx, by+bh+6*u, bw, 4*u, color.NRGBA{255, 255, 255, 34})
		rect(dst, bx, by+bh+6*u, bw*hk, 4*u, hc)
	}
	soft(dst, "flux", bx-12*u, by+bh-1*u, 20*u, light, right, pale)
	if !rc.Trial {
		soft(dst, "hull", bx-12*u, by+bh+19*u, 20*u, light, right, pale)
	}
	hint := func(cx float64, act action, what string, can bool) {
		c := alpha(dim, 0.75)
		if can {
			c = white
		}
		soft(dst, f.binds.short(act)+"  "+what, cx, by-14*u, 21*u, medium, center, c)
	}
	if rc.Trial {
		hint(f.w/2, actBoost, "boost", p.Flux > 8)
	} else {
		hint(bx+bw*0.14, actBoost, "boost", p.Flux > 8)
		hint(bx+bw*0.5, actLance, "lance", p.Flux >= p.LanceCost() && rc.Target >= 0)
		hint(bx+bw*0.86, actSlip, "slip", p.Flux >= 45)
	}

	// Who the lance would reach.
	if t := rc.Target; t >= 0 && !p.Out && f.screen == scRace {
		o := rc.Ship[t]
		if fx, fy, d, ok := a.r.Where(rc.Pos(o), rc.Ghosted); ok && !o.Out {
			cx, cy := fx*f.w, fy*f.h
			r := min(60*u, max(12*u, 0.13/d*f.h))
			c := of(render.ShipColours[t])
			if p.Flux < p.LanceCost() {
				c = alpha(c, 0.4)
			}
			for _, q := range [4][2]float64{{-1, -1}, {1, -1}, {-1, 1}, {1, 1}} {
				ex, ey := cx+q[0]*r, cy+q[1]*r
				stroke(dst, ex, ey, ex-q[0]*r*0.45, ey, 2*u, c)
				stroke(dst, ex, ey, ex, ey-q[1]*r*0.45, 2*u, c)
			}
			name := o.Name
			if rc.Ghosted {
				name += ", round the hole"
			}
			soft(dst, name, cx, cy-r-9*u, 19*u, medium, center, c)
		}
	}

	// The middle of the screen: one thing at a time.
	if f.screen != scRace {
		return
	}
	y := f.h * 0.27
	if rc.Time < 0 || f.countAt < 0.8 && f.count == 0 && rc.Time < 2 {
		s := fmt.Sprint(int(f.count))
		if f.count == 0 {
			s = "go"
		}
		k := min(1, f.countAt*1.2)
		if f.count > 0 || rc.Time > 0 {
			soft(dst, s, f.w/2, y+60*u, (230-50*k)*u, thin, center, alpha(white, 1-k*k))
		}
		return
	}
	if f.warn > 0 {
		soft(dst, f.warnBy+" is aiming at you. Swerve!", f.w/2, f.h*0.18, 34*u, bold, center, alpha(ember, 0.6+0.4*math.Sin(a.t*25)))
	}
	for i := len(f.toasts) - 1; i >= 0; i-- {
		t := f.toasts[i]
		k := min(1, t.age*6) * min(1, (t.life-t.age)*3)
		c := white
		if t.tone == 2 {
			c = good
		}
		size := 62 * u
		if t.big {
			size = 150 * u
		}
		soft(dst, t.text, f.w/2, y, size, thin, center, alpha(c, k))
		soft(dst, t.sub, f.w/2, y+34*u, 24*u, light, center, alpha(pale, k))
		break
	}
}

// ladder shows the ships from last to first. The left end is the hole.
func (a *App) ladder(dst *ebiten.Image, rc *race.Race) {
	f := a.f
	u := f.u()
	p := rc.Ship[0]
	w := min(f.w*0.42, 620*u)
	x0, y := f.w/2-w/2, 46*u
	var lo, hi float64 = math.Inf(1), math.Inf(-1)
	for _, s := range rc.Ship {
		if !s.Out {
			lo, hi = min(lo, s.S), max(hi, s.S)
		}
	}
	// Close racing is stretched out, so that the gaps can be read.
	span := max(hi-lo, 4)
	at := func(s float64) float64 { return x0 + 34*u + (w-34*u)*math.Pow(max(0, s-lo)/span, 0.75) }
	vector.StrokeLine(dst, float32(x0+20*u), float32(y), float32(x0+w), float32(y), float32(1.5*u), alpha(white, 0.35), true)
	c := mixc(pale, ember, f.alarm)
	vector.FillCircle(dst, float32(x0+8*u), float32(y), float32(10*u), color.NRGBA{0, 0, 0, 255}, true)
	vector.StrokeCircle(dst, float32(x0+8*u), float32(y), float32(10*u), float32(2*u), of(render.Looks[rc.T.Look].Warm), true)
	for i := len(rc.Ship) - 1; i >= 0; i-- {
		s := rc.Ship[i]
		if s.Out {
			continue
		}
		r := 5 * u
		if s.ID == 0 {
			r = 8 * u
			vector.FillCircle(dst, float32(at(s.S)), float32(y), float32(r+3*u), color.NRGBA{0, 0, 0, 200}, true)
		}
		col := of(render.ShipColours[s.ID])
		vector.FillCircle(dst, float32(at(s.S)), float32(y), float32(r), col, true)
	}
	if rc.Over || rc.Time < 0 {
		return
	}
	line := float64(rc.Gate)*rc.T.Length - p.S
	var msg string
	switch {
	case rc.Last() == p:
		msg = fmt.Sprintf("You are last. The cut is in %s.", secs(line/max(p.V, 2)))
		if line <= 0 {
			msg = "You are last."
		}
	case line > 0:
		msg = fmt.Sprintf("Last ship is lost in %s", secs(line/max(p.V, 2)))
	default:
		msg = "Through. The last ship is lost."
	}
	fn := light
	if f.alarm > 0.5 {
		fn = bold
	}
	soft(dst, msg, f.w/2, y+36*u, 23*u, fn, center, c)
}

func secs(s float64) string {
	n := int(math.Ceil(s))
	return fmt.Sprintf("%d %s", n, plural(n, "second", "seconds"))
}

func mixc(a, b color.NRGBA, k float64) color.NRGBA {
	m := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*k) }
	return color.NRGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), m(a.A, b.A)}
}

// help says how to play, with the player's own keys.
func (a *App) help(dst *ebiten.Image) {
	f := a.f
	u := f.u()
	a.dim(dst, 0.8)
	b := f.binds
	x := f.w/2 - 400*u
	y := f.h/2 - 220*u
	drawText(dst, "How to play", x, y, 84*u, thin, left, white)
	y += 46 * u
	for _, l := range wrap("Eight ships race round a black hole. Each time the pack finishes a lap, the ship in last place is dropped into it, and the hole grows. Be the last one left.", 25*u, light, 800*u) {
		drawText(dst, l, x, y, 25*u, light, left, pale)
		y += 33 * u
	}
	y += 22 * u
	rows := [][2]string{
		{b.label(actLeft) + ",  " + b.label(actRight), "Steer into the bends, or they throw you off. There is no rail."},
		{b.label(actBoost), "Boost. It burns flux: gather sparks, and fly close to the hole, for more."},
		{b.label(actLance), "Lance. Hits the ship in the brackets, even one behind the hole."},
		{b.label(actSlip), "Slip. Slows time for everyone but you."},
		{b.label(actBrake), "Brake for the sharpest bends. You turn harder too."},
		{"Esc", "Pause"},
	}
	for _, r := range rows {
		drawText(dst, r[0], x+220*u, y, fit(r[0], 25*u, medium, 235*u), medium, right, white)
		drawText(dst, r[1], x+250*u, y, fit(r[1], 25*u, light, f.w-x-270*u), light, left, pale)
		y += 40 * u
	}
	if math.Sin(a.t*4) > -0.4 {
		what := "Press Enter"
		if f.back == scRace {
			what = "Press Enter to race"
		}
		drawText(dst, what, f.w/2, y+44*u, 28*u, medium, center, white)
	}
}

func (a *App) controls(dst *ebiten.Image) {
	f := a.f
	u := f.u()
	a.dim(dst, 0.74)
	es := f.entries()
	n := len(es)
	x := f.w/2 - 300*u
	_, top, _, _ := f.box(0, n)
	drawText(dst, "Controls", x, top-30*u, 84*u, thin, left, white)
	for i, e := range es {
		bx, by, bw, bh := f.box(i, n)
		base := by + bh*0.66
		on := i == f.sel
		if i >= n-2 {
			c, fn := alpha(pale, 0.75), light
			if on {
				c, fn = white, medium
				rect(dst, bx-18*u, by+bh*0.24, 3*u, bh*0.52, of(render.ShipColours[0]))
			}
			drawText(dst, e.label, bx, base, 28*u, fn, left, c)
			continue
		}
		if i%2 == 0 {
			drawText(dst, e.label, x, base, 28*u, light, left, pale)
		}
		bg := color.NRGBA{255, 255, 255, 20}
		if on {
			bg = color.NRGBA{255, 255, 255, 56}
		}
		rect(dst, bx, by+5*u, bw, bh-10*u, bg)
		v, c := e.value, white
		if f.capture == i {
			v, c = "Press a key", of(render.ShipColours[0])
		}
		drawText(dst, v, bx+bw/2, base, fit(v, 25*u, medium, bw-12*u), medium, center, c)
	}
	hint := "Enter or click to change. Esc, F11, Enter, M and P are taken."
	if f.capture >= 0 {
		hint = "Press a key or mouse button. Backspace clears it, Esc leaves it."
	}
	_, by, _, bh := f.box(n-1, n)
	drawText(dst, hint, x, by+bh+38*u, 21*u, light, left, dim)
}

// fallText speaks over the fall.
func (a *App) fallText(dst *ebiten.Image) {
	f := a.f
	u := f.u()
	k := f.fallK
	say := func(s, s2 string, from, to float64) {
		if k < from || k > to {
			return
		}
		al := min(1, (k-from)/0.06) * min(1, (to-k)/0.05)
		soft(dst, s, f.w/2, f.h*0.80, 46*u, thin, center, alpha(white, al))
		soft(dst, s2, f.w/2, f.h*0.80+40*u, 25*u, light, center, alpha(pale, al))
	}
	if f.ending {
		say("Seven lights have gone before you.", "You let go of the road.", 0.06, 0.36)
		say("Behind you, all of time is hurrying past.", "", 0.48, 0.72)
		say("Yours is the last light.", "", 0.76, 1)
		return
	}
	n := race.Ships + 1 - f.rc.Ship[0].Place
	say("You were the "+ordinal(n)+" light to go out.", "", 0.08, 0.34)
	say("Everything there ever was is behind you.", "It is getting small.", 0.55, 0.86)
}

func (a *App) result(dst *ebiten.Image, rc *race.Race, in float64) {
	f := a.f
	u := f.u()
	a.dim(dst, 0.72*in)
	p := rc.Ship[0]
	cx, y := f.w/2, f.h/2-70*u
	head := ordinal(p.Place)
	if rc.Won {
		head = "Last light"
	}
	if rc.Trial {
		head = "Time trial"
	}
	soft(dst, head, cx, y, 200*u, thin, center, alpha(white, in))
	line := ""
	c := pale
	switch {
	case f.mode == modeSeason && f.season.Done && !f.season.Won:
		line, c = "That was your last life. The season is over.", ember
	case f.mode == modeSeason && f.season.Passed:
		line, c = "Through to the next circuit.", good
	case f.mode == modeSeason:
		need := race.Need[f.season.Round]
		line = fmt.Sprintf("You needed %s. %d %s left.", ordinal(need), f.season.Lives, plural(f.season.Lives, "life", "lives"))
		c = ember
	case rc.Won:
		line, c = "Seven lights went out. Yours didn't.", good
	default:
		line = fmt.Sprintf("%d lights outlasted you.", p.Place-1)
		if p.Place == 2 {
			line = "One light outlasted you."
		}
	}
	soft(dst, line, cx, y+60*u, 32*u, medium, center, alpha(c, in))
	stats := [][2]string{{fmt.Sprint(rc.Lit), "lances landed"}, {clock(max(0, rc.Time)), "on the road"}}
	if p.Best > 0 {
		stats = append(stats, [2]string{clock(p.Best), "best lap"})
	}
	if f.mode == modeSeason {
		stats = append(stats, [2]string{fmt.Sprint(f.season.Score), "season points"})
	}
	gap := 190 * u
	x := cx - gap*float64(len(stats)-1)/2
	for _, s := range stats {
		soft(dst, s[0], x, y+130*u, 46*u, light, center, alpha(white, in))
		soft(dst, s[1], x, y+160*u, 22*u, light, center, alpha(pale, in))
		x += gap
	}
	es := f.entries()
	for i, e := range es {
		bx, by, bw, bh := f.box(i, len(es))
		cc, fn := alpha(pale, 0.72*in), light
		if i == f.sel {
			cc, fn = white, medium
			tw := textWidth(e.label, 30*u, medium)
			rect(dst, bx+bw/2-tw/2, by+bh*0.84, tw, 2.5*u, of(render.ShipColours[0]))
		}
		soft(dst, e.label, bx+bw/2, by+bh*0.66, 30*u, fn, center, cc)
	}
}

func (a *App) parts(dst *ebiten.Image, in float64) {
	f := a.f
	u := f.u()
	a.dim(dst, 0.6)
	_, top, _, _ := f.box(0, 3)
	soft(dst, "Choose a part", f.w/2, top-62*u, 96*u, thin, center, white)
	soft(dst, fmt.Sprintf("Next: %s", race.Circuits[f.season.Round].Name), f.w/2, top-22*u, 25*u, light, center, pale)
	for i, e := range f.entries() {
		x, y, w, h := f.box(i, 3)
		slide := (1 - min(1, max(0, float64(f.ticks)/16-float64(i)*0.35))) * 40 * u
		y += slide
		on := i == f.sel
		rect(dst, x, y, w, h, color.NRGBA{8, 12, 20, 205})
		col := of(render.Looks[race.Circuits[f.season.Round].Look].Road)
		if on {
			rect(dst, x, y, w, 4*u, col)
			rect(dst, x, y, w, h, color.NRGBA{255, 255, 255, 16})
		}
		glyph(dst, f.season.Offer[i], x+58*u, y+74*u, 30*u, col)
		drawText(dst, e.label, x+28*u, y+156*u, fit(e.label, 42*u, light, w-56*u), light, left, white)
		ly := y + 194*u
		for _, l := range wrap(e.value, 24*u, light, w-56*u) {
			drawText(dst, l, x+28*u, ly, 24*u, light, left, pale)
			ly += 30 * u
		}
		drawText(dst, fmt.Sprint(i+1), x+w-24*u, y+40*u, 24*u, light, right, dim)
		if e.note != "" {
			drawText(dst, e.note, x+28*u, y+h-20*u, 20*u, light, left, dim)
		}
	}
}

// glyph is a small drawing for each part.
func glyph(dst *ebiten.Image, p race.Part, x, y, r float64, c color.NRGBA) {
	l := func(x0, y0, x1, y1 float64) { stroke(dst, x+x0*r, y+y0*r, x+x1*r, y+y1*r, r*0.09, c) }
	o := func(cx, cy, k float64) {
		vector.StrokeCircle(dst, float32(x+cx*r), float32(y+cy*r), float32(k*r), float32(r*0.09), c, true)
	}
	dot := func(cx, cy, k float64) {
		vector.FillCircle(dst, float32(x+cx*r), float32(y+cy*r), float32(k*r), c, true)
	}
	switch p {
	case race.PartCoil:
		o(0, 0, 0.9)
		o(0, 0, 0.6)
		o(0, 0, 0.3)
	case race.PartSiphon:
		dot(-0.4, 0, 0.45)
		l(0.2, 0, 1, 0)
		l(0.2, -0.4, 0.9, -0.7)
		l(0.2, 0.4, 0.9, 0.7)
	case race.PartDrafter:
		l(-0.9, -0.5, 0.9, -0.5)
		l(-0.5, 0, 0.9, 0)
		l(-0.9, 0.5, 0.9, 0.5)
	case race.PartOverburn, race.PartOberth:
		l(0, -1, -0.5, 0.2)
		l(0, -1, 0.5, 0.2)
		l(-0.3, 0.4, -0.3, 0.9)
		l(0, 0.4, 0, 1.1)
		l(0.3, 0.4, 0.3, 0.9)
	case race.PartColdBurn:
		for i := range 3 {
			a := float64(i) * math.Pi / 3
			l(-math.Cos(a), -math.Sin(a), math.Cos(a), math.Sin(a))
		}
	case race.PartPrism:
		l(-0.8, 0.6, 0, -0.8)
		l(0, -0.8, 0.8, 0.6)
		l(0.8, 0.6, -0.8, 0.6)
		l(0.4, 0, 1.2, -0.2)
		l(0.4, 0, 1.2, 0.3)
	case race.PartThief:
		o(0, 0, 0.5)
		l(-1, 0, -0.5, 0)
		l(0.5, 0, 1, 0)
		dot(0, 0, 0.18)
	case race.PartIris:
		o(0, 0, 0.9)
		for i := range 6 {
			a := float64(i) * math.Pi / 3
			l(0.9*math.Cos(a), 0.9*math.Sin(a), 0.4*math.Cos(a+1), 0.4*math.Sin(a+1))
		}
	case race.PartLongSecond:
		o(0, 0, 0.9)
		l(0, 0, 0, -0.65)
		l(0, 0, 0.45, 0.2)
	case race.PartKeel:
		l(0, -0.9, 0, 0.9)
		l(0, 0.9, -0.7, 0.3)
		l(0, 0.9, 0.7, 0.3)
	case race.PartPlating:
		l(-0.8, -0.7, 0.8, -0.7)
		l(-0.8, -0.7, -0.6, 0.4)
		l(0.8, -0.7, 0.6, 0.4)
		l(-0.6, 0.4, 0, 1)
		l(0.6, 0.4, 0, 1)
	case race.PartTether:
		dot(0, -0.8, 0.2)
		l(0, -0.8, 0, 0.3)
		o(0, 0.65, 0.35)
	case race.PartMender:
		l(-0.8, 0, 0.8, 0)
		l(0, -0.8, 0, 0.8)
	case race.PartMirror:
		l(0.5, -1, 0.5, 1)
		l(-1, -0.7, 0.5, 0)
		l(0.5, 0, -1, 0.7)
	case race.PartHarvest:
		o(0, 0, 0.45)
		for i := range 8 {
			a := float64(i) * math.Pi / 4
			l(0.65*math.Cos(a), 0.65*math.Sin(a), math.Cos(a), math.Sin(a))
		}
	}
}

func (a *App) end(dst *ebiten.Image, in float64) {
	f := a.f
	u := f.u()
	s := f.season
	a.shade(dst, 0, 0, f.w*0.75, f.h, 0.85, 0.05, false)
	x := f.w * 0.07
	head, line := "Swallowed", fmt.Sprintf("You got as far as %s.", race.Circuits[s.Round].Name)
	if s.Won {
		head, line = "Last light", "Five circuits, thirty-five ships, and you."
	}
	_, by, _, _ := f.box(0, 2)
	y := min(by-260*u, f.h*0.30)
	soft(dst, head, x-4*u, y, 168*u, thin, left, alpha(white, in))
	soft(dst, line, x, y+48*u, 28*u, light, left, alpha(pale, in))
	soft(dst, fmt.Sprint(s.Score), x, y+120*u, 60*u, light, left, alpha(white, in))
	pts := "points"
	if f.topped {
		pts = "points, your best season"
	}
	soft(dst, pts, x+textWidth(fmt.Sprint(s.Score), 60*u, light)+12*u, y+120*u, 26*u, light, left, alpha(pale, in))
	soft(dst, fmt.Sprintf("%s on the road, %d %s", clock(f.seconds), s.Races, plural(s.Races, "race", "races")), x, y+158*u, 24*u, light, left, alpha(dim, in))
	a.list(dst, in)
	// The best seasons.
	if len(f.st.Seasons) > 1 {
		ry := y + 215*u
		soft(dst, "Best seasons", x, ry, 26*u, medium, left, white)
		for i, r := range f.st.Seasons {
			ly := ry + float64(i+1)*32*u
			if i > 4 || ly > by-20*u {
				break
			}
			what := fmt.Sprintf("%d of 5 circuits", r.Round)
			if r.Won {
				what = "won"
			}
			soft(dst, fmt.Sprint(r.Score), x+58*u, ly, 24*u, medium, right, white)
			soft(dst, r.Date+", "+what, x+74*u, ly, 24*u, light, left, pale)
		}
	}
}
