package render

import (
	"math"
	"sort"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/vanvonvan/lastlight/internal/race"
	"github.com/vanvonvan/lastlight/internal/vec"
)

// Materials, as the mesh shader numbers them.
const (
	mHull = iota
	mRoad
	mGlow
	mLine
	mPad
)

const near = 0.03

// item is some triangles at one depth.
type item struct {
	depth float64
	at, n int // in ib
}

func (r *Renderer) see(p vec.V) (vec.V, bool) { return r.seeAs(p, false) }

// seeAs turns a point in space into camera space (right, up, ahead), moved
// to where light bent by the hole makes it seem to be.
func (r *Renderer) seeAs(p vec.V, ghost bool) (vec.V, bool) {
	rel := p.Sub(r.Cam.Eye)
	d := rel.Len()
	dir := rel
	if d > 1.2 || ghost {
		pd := p.Len()
		if pd < 1.02*r.mass {
			return vec.V{}, false
		}
		cos := min(max(r.out.Dot(p)/pd, -1), 1)
		phi := math.Acos(cos)
		side := p.Sub(r.out.Mul(cos * pd)).Unit()
		if ghost {
			phi, side = 2*math.Pi-phi, side.Mul(-1)
		}
		a, ok := r.tab.Sight(pd/r.mass, phi)
		if !ok {
			return vec.V{}, false
		}
		sin, c := math.Sincos(a)
		bent := side.Mul(sin).Sub(r.out.Mul(c))
		// Close by, space is all but flat.
		w := smooth(1.2, 3.5, d)
		if ghost {
			w = 1
		}
		dir = rel.Mul(1/d).Lerp(bent, w).Unit().Mul(d)
	}
	return vec.V{X: dir.Dot(r.Cam.Right), Y: dir.Dot(r.Cam.Up), Z: dir.Dot(r.Cam.Fwd)}, true
}

func (r *Renderer) px(c vec.V) (float32, float32) {
	k := r.focal / c.Z
	return float32(r.w/2 + c.X*k), float32(r.h/2 - c.Y*k)
}

func (r *Renderer) add(v ebiten.Vertex) uint32 {
	r.vb = append(r.vb, v)
	return uint32(len(r.vb) - 1)
}

func (r *Renderer) begun() int { return len(r.ib) }
func (r *Renderer) done(at int, depth float64) {
	if n := len(r.ib) - at; n > 0 {
		r.items = append(r.items, item{depth, at, n})
	}
}

// flush draws what was built, far to near.
func (r *Renderer) flush(rc *race.Race, o Options) {
	sort.SliceStable(r.items, func(i, j int) bool { return r.items[i].depth > r.items[j].depth })
	r.order = r.order[:0]
	for _, it := range r.items {
		r.order = append(r.order, r.ib[it.at:it.at+it.n]...)
	}
	if len(r.order) == 0 {
		return
	}
	op := &ebiten.DrawTrianglesShaderOptions{AntiAlias: true}
	op.Uniforms = map[string]any{"Time": float32(math.Mod(r.Time, 1000)), "Road": f3(Looks[r.look].Road), "Alarm": float32(o.Alarm)}
	r.scene.DrawTrianglesShader32(r.vb, r.order, r.mesh, op)
}

// roadPt is a corner of the road, before it is on the screen.
type roadPt struct {
	c          vec.V
	s, x, l    float64
	cr, cg, cb float64
	a          float64
	ok         bool
}

func lerpPt(a, b roadPt, k float64) roadPt {
	m := func(x, y float64) float64 { return x + (y-x)*k }
	return roadPt{a.c.Lerp(b.c, k), m(a.s, b.s), m(a.x, b.x), m(a.l, b.l), m(a.cr, b.cr), m(a.cg, b.cg), m(a.cb, b.cb), m(a.a, b.a), true}
}

func (r *Renderer) roadVertex(p roadPt, mat float32) uint32 {
	x, y := r.px(p.c)
	iw := 1 / p.c.Z
	return r.add(ebiten.Vertex{DstX: x, DstY: y, SrcX: float32(p.s * iw), SrcY: float32(p.x * iw),
		ColorR: float32(p.cr), ColorG: float32(p.cg), ColorB: float32(p.cb), ColorA: float32(p.a),
		Custom0: float32(iw), Custom1: mat, Custom2: float32(p.l * iw)})
}

// quad adds a piece of road, cutting off what is behind the eye.
func (r *Renderer) quad(a, b, c, d roadPt, mat float32) {
	in := [4]roadPt{a, b, c, d}
	poly := make([]roadPt, 0, 6)
	for i := range in {
		p, q := in[i], in[(i+1)%4]
		pi, qi := p.c.Z >= near, q.c.Z >= near
		if pi {
			poly = append(poly, p)
		}
		if pi != qi {
			poly = append(poly, lerpPt(p, q, (near-p.c.Z)/(q.c.Z-p.c.Z)))
		}
	}
	if len(poly) < 3 {
		return
	}
	var id [6]uint32
	for i, p := range poly {
		id[i] = r.roadVertex(p, mat)
	}
	for i := 2; i < len(poly); i++ {
		r.ib = append(r.ib, id[0], id[i-1], id[i])
	}
}

// road builds the whole lap, finely near the eye and coarsely far off.
func (r *Renderer) road(rc *race.Race, from float64) {
	t := rc.T
	l := Looks[r.look]
	base := math.Floor(from/4) * 4
	const wide = race.Half + 0.02
	nearX := []float64{-wide, -0.31, 0, 0.31, wide}
	farX := []float64{-wide, 0, wide}
	row := func(s float64, xs []float64) (out [5]roadPt, mid vec.V, n int) {
		f := t.Frame(s)
		d := f.P.Len() / r.mass
		warm := min(1.2, 5/(d+1)) * 0.42
		line := t.Along(0, s)
		for i, x := range xs {
			p := f.At(x, 0)
			c, ok := r.see(p)
			// Light glancing off the glass from the disk.
			v := p.Sub(r.Cam.Eye).Unit()
			h := p.Mul(-1).Unit()
			ref := v.Sub(f.U.Mul(2 * v.Dot(f.U)))
			g := warm * (0.15 + 1.5*math.Pow(max(0, ref.Dot(h)), 3)) * (0.3 + 0.7*math.Pow(1-math.Abs(v.Dot(f.U)), 3))
			out[i] = roadPt{c, s - base, x, line, l.Warm[0] * g, l.Warm[1] * g, l.Warm[2] * g, 1, ok}
		}
		return out, out[len(xs)/2].c, len(xs)
	}
	end := from + t.Length - 1.4
	s := from - 1.4
	xs := nearX
	prev, pm, _ := row(s, xs)
	for s < end {
		step := 0.4
		gone := s - from
		if gone < 12 {
			step = 0.08
		} else {
			// Nearly behind the hole the light changes fast.
			p := t.Frame(s).P
			if r.out.Dot(p.Unit()) < -0.8 {
				step = 0.1
			}
		}
		if gone >= 12 && len(xs) == 5 {
			xs = farX
			prev, pm, _ = row(s, xs)
		}
		s = min(s+step, end)
		cur, cm, n := row(s, xs)
		dist := cm.Len()
		torn := dist > 2.5 && pm.Unit().Dot(cm.Unit()) < 0.94
		if !torn {
			at := r.begun()
			for i := 0; i+1 < n; i++ {
				if prev[i].ok && prev[i+1].ok && cur[i].ok && cur[i+1].ok {
					r.quad(prev[i], prev[i+1], cur[i+1], cur[i], mRoad)
				}
			}
			r.done(at, (dist+pm.Len())/2)
		}
		prev, pm = cur, cm
	}
}

// decal lays a patch on the road: a pad.
func (r *Renderer) decal(rc *race.Race, s, x, half, long float64, col [3]float64, a float64) {
	at := r.begun()
	const n = 5
	var prev [2]roadPt
	depth := 0.0
	for i := range n {
		f := rc.T.Frame(s + long*(float64(i)/(n-1)-0.5))
		var cur [2]roadPt
		for k, sx := range []float64{-1, 1} {
			c, ok := r.see(f.At(x+sx*half, 0.006))
			cur[k] = roadPt{c, float64(i) / (n - 1), sx, 0, col[0], col[1], col[2], a, ok}
		}
		if i > 0 && prev[0].ok && prev[1].ok && cur[0].ok && cur[1].ok {
			r.quad(prev[0], prev[1], cur[1], cur[0], mPad)
		}
		prev = cur
		depth += cur[0].c.Len() / n
	}
	r.done(at, depth-0.12)
}

// glow is a round light in space: its size in space, its least size in
// pixels, and how white its middle is.
func (r *Renderer) glow(p vec.V, size, least float64, col [3]float64, a, core, bias float64) {
	c, ok := r.see(p)
	if !ok {
		return
	}
	r.glowAt(c, size, least, col, a, core, bias)
}

func (r *Renderer) glowAt(c vec.V, size, least float64, col [3]float64, a, core, bias float64) {
	if c.Z < near {
		return
	}
	x, y := r.px(c)
	s := size * r.focal / c.Z
	if s < least*r.h/1000 {
		a *= max(0.35, s/(least*r.h/1000))
		s = least * r.h / 1000
	}
	if s > r.h*1.5 {
		s = r.h * 1.5
	}
	fs := float32(s)
	if x+fs < 0 || y+fs < 0 || x-fs > float32(r.w) || y-fs > float32(r.h) {
		return
	}
	at := r.begun()
	var id [4]uint32
	for i, q := range [4][2]float32{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
		id[i] = r.add(ebiten.Vertex{DstX: x + q[0]*fs, DstY: y + q[1]*fs, SrcX: q[0], SrcY: q[1],
			ColorR: float32(col[0]), ColorG: float32(col[1]), ColorB: float32(col[2]), ColorA: float32(a), Custom1: mGlow, Custom2: float32(core)})
	}
	r.ib = append(r.ib, id[0], id[1], id[2], id[0], id[2], id[3])
	r.done(at, c.Len()-bias)
}

// line is a streak of light between two points in space.
func (r *Renderer) line(p, q vec.V, wide, least float64, col [3]float64, a0, a1, core, bias float64) {
	c, ok := r.see(p)
	d, ok2 := r.see(q)
	if !ok || !ok2 {
		return
	}
	r.lineAt(c, d, wide, least, col, a0, a1, core, bias)
}

func (r *Renderer) lineAt(c, d vec.V, wide, least float64, col [3]float64, a0, a1, core, bias float64) {
	if c.Z < near && d.Z < near {
		return
	}
	if c.Z < near {
		c = c.Lerp(d, (near-c.Z)/(d.Z-c.Z))
	} else if d.Z < near {
		d = d.Lerp(c, (near-d.Z)/(c.Z-d.Z))
	}
	x0, y0 := r.px(c)
	x1, y1 := r.px(d)
	dx, dy := float64(x1-x0), float64(y1-y0)
	l := math.Hypot(dx, dy)
	if l < 0.01 || l > 4*r.w {
		return
	}
	nx, ny := -dy/l, dx/l
	min1 := least * r.h / 1000
	w0, w1 := max(wide*r.focal/c.Z, min1), max(wide*r.focal/d.Z, min1)
	at := r.begun()
	v := func(x, y float32, w, side, a float64) uint32 {
		return r.add(ebiten.Vertex{DstX: x + float32(nx*w*side), DstY: y + float32(ny*w*side), SrcY: float32(side),
			ColorR: float32(col[0]), ColorG: float32(col[1]), ColorB: float32(col[2]), ColorA: float32(a), Custom1: mLine, Custom2: float32(core)})
	}
	i0, i1 := v(x0, y0, w0, -1, a0), v(x0, y0, w0, 1, a0)
	i2, i3 := v(x1, y1, w1, -1, a1), v(x1, y1, w1, 1, a1)
	r.ib = append(r.ib, i0, i1, i2, i1, i3, i2)
	r.done(at, (c.Len()+d.Len())/2-bias)
}

// hoop is a ring of light the road passes through.
func (r *Renderer) hoop(f race.Frame, rad float64, wide float64, col [3]float64, a float64) {
	const n = 30
	var prev vec.V
	for i := range n + 1 {
		ang := 2 * math.Pi * float64(i) / n
		p := f.At(rad*math.Cos(ang), 0.1+rad*math.Sin(ang))
		if i > 0 {
			r.line(prev, p, wide, 1.1, col, a, a, 0.35, 0)
		}
		prev = p
	}
}

// axes are the directions of a ship's nose, right wing and roof.
func axes(rc *race.Race, s *race.Ship) (p, fwd, right, up vec.V) {
	if s.Fall {
		fwd = s.Vel.Unit()
		right = fwd.Cross(vec.V{Z: 1}).Unit()
		up = right.Cross(fwd)
		c, sn := math.Cos(s.FallT*5), math.Sin(s.FallT*5)
		right, up = right.Mul(c).Add(up.Mul(sn)), up.Mul(c).Sub(right.Mul(sn))
		return s.P, fwd, right, up
	}
	f := rc.T.Frame(s.S)
	h := 0.085 + 0.006*math.Sin(rc.Time*5+float64(s.ID)*2)
	if s.Tether > 0 {
		h -= 0.25 * math.Sin(math.Pi*min(1, s.Tether))
	}
	p = f.At(s.X, h)
	yaw := math.Atan2(s.VX, max(s.V, 1)) * 0.9
	if s.Stun > 0 {
		yaw += math.Sin(s.Stun*18) * 0.5 * s.Stun
	}
	fwd = f.T.Mul(math.Cos(yaw)).Add(f.R.Mul(math.Sin(yaw)))
	right = f.R.Mul(math.Cos(yaw)).Sub(f.T.Mul(math.Sin(yaw)))
	roll := min(max(s.Lean, -1), 1) * 0.75
	if s.Stun > 0 {
		roll += s.Stun * 6.28 / 1.1 * 0.5 * math.Copysign(1, s.VX)
	}
	c, sn := math.Cos(roll), math.Sin(roll)
	right, up = right.Mul(c).Sub(f.U.Mul(sn)), f.U.Mul(c).Add(right.Mul(sn))
	return
}

// solid draws a model, lit by the disk, the sky and the road.
func (r *Renderer) solid(m *model, p, fwd, right, up vec.V, size float64, tint [3]float64, bias float64) {
	c0, ok := r.see(p)
	if !ok || c0.Z < -0.3 {
		return
	}
	l := Looks[r.look]
	at := r.begun()
	hole := p.Mul(-1).Unit()
	power := min(1.5, 7/(p.Len()/r.mass+1.5))
	type face struct {
		d float64
		i int
	}
	faces := make([]face, 0, len(m.tri))
	cam := make([]vec.V, len(m.pos))
	world := make([]vec.V, len(m.pos))
	good := make([]bool, len(m.pos))
	for i, q := range m.pos {
		w := p.Add(right.Mul(q.X * size)).Add(fwd.Mul(q.Y * size)).Add(up.Mul(q.Z * size))
		world[i] = w
		cam[i], good[i] = r.see(w)
		good[i] = good[i] && cam[i].Z > near
	}
	for i, t := range m.tri {
		a, b, c := t.v[0], t.v[1], t.v[2]
		if !good[a] || !good[b] || !good[c] {
			continue
		}
		if n := cam[b].Sub(cam[a]).Cross(cam[c].Sub(cam[a])); n.Dot(cam[a]) >= 0 && !t.two {
			continue
		}
		faces = append(faces, face{cam[a].Add(cam[b]).Add(cam[c]).Len(), i})
	}
	sort.Slice(faces, func(i, j int) bool { return faces[i].d > faces[j].d })
	for _, fc := range faces {
		t := m.tri[fc.i]
		var id [3]uint32
		for k, vi := range t.v {
			n := right.Mul(t.n[k].X).Add(fwd.Mul(t.n[k].Y)).Add(up.Mul(t.n[k].Z))
			v := r.Cam.Eye.Sub(world[vi]).Unit()
			if t.two && n.Dot(v) < 0 {
				n = n.Mul(-1)
			}
			dif := max(0, n.Dot(hole)) * power
			hv := hole.Add(v).Unit()
			sp := math.Pow(max(0, n.Dot(hv)), 48) * power * t.shine
			rim := math.Pow(1-max(0, n.Dot(v)), 3)
			sky := 0.5 + 0.5*n.Z
			under := max(0, -n.Dot(up))
			var col [3]float64
			for c := range 3 {
				base := t.col[c]
				if t.tint {
					base = tint[c]
				}
				col[c] = base*(0.25+0.35*sky+l.Warm[c]*dif*1.9+l.Road[c]*under*0.9) + l.Hot[c]*sp*0.55 + (0.30*l.Warm[c]+0.20*l.Road[c])*rim*0.8*t.shine + base*t.glow
			}
			x, y := r.px(cam[vi])
			id[k] = r.add(ebiten.Vertex{DstX: x, DstY: y, SrcX: float32(t.uv[k][0]), SrcY: float32(t.uv[k][1]),
				ColorR: float32(min(col[0], 1)), ColorG: float32(min(col[1], 1)), ColorB: float32(min(col[2], 1)), ColorA: 1, Custom1: mHull, Custom2: float32(t.panel)})
		}
		r.ib = append(r.ib, id[0], id[1], id[2])
	}
	r.done(at, c0.Len()-bias)
}

func mix3(a, b [3]float64, k float64) [3]float64 {
	return [3]float64{a[0] + (b[0]-a[0])*k, a[1] + (b[1]-a[1])*k, a[2] + (b[2]-a[2])*k}
}

// build makes everything there is to draw.
func (r *Renderer) build(rc *race.Race, o Options) {
	t := rc.T
	l := Looks[r.look]
	from := r.chase.s
	r.road(rc, from)

	// Hoops to fly through: the start is white, the rest mark the way.
	const hoops = 10
	for i := range hoops {
		s := t.Length * float64(i) / hoops
		f := t.Frame(s)
		col, a := l.Road, 0.5
		if i == 0 {
			col, a = [3]float64{1, 1, 1}, 0.9
			if rc.Gate > 0 && !rc.Trial {
				col = mix3(col, [3]float64{1, 0.2, 0.1}, o.Alarm)
			}
		}
		// One right by the eye is only a line across the picture.
		a *= smooth(0.8, 3, f.P.Dist(r.Cam.Eye))
		r.hoop(f, 0.98, 0.014, col, a)
	}

	p := rc.Ship[0]
	view := p
	if p.Out {
		for _, s := range rc.Ship {
			if !s.Out && s.Place == 1 {
				view = s
			}
		}
	}
	for i, m := range t.Motes {
		if !rc.MoteHere(i, view) {
			continue
		}
		pos := t.Frame(m.S).At(m.X, 0.07+0.012*math.Sin(r.Time*4+m.S*3))
		r.glow(pos, 0.075, 1.6, mix3(l.Road, [3]float64{1, 1, 1}, 0.25), 0.95, 0.8, 0.02)
	}
	for _, q := range t.Pads {
		r.decal(rc, q.S, q.X, 0.15, 0.42, [3]float64{0.4, 1, 0.55}, 1)
	}
	for i, k := range t.Rocks {
		if !rc.RockHere(i, view) {
			continue
		}
		f := t.Frame(k.S)
		pos := f.At(k.X, 0.11+0.015*math.Sin(r.Time*2+k.Spin))
		a, b := r.Time*0.7+k.Spin, r.Time*0.45+k.Spin*2
		fw := vec.V{X: math.Cos(a), Y: math.Sin(a) * math.Cos(b), Z: math.Sin(a) * math.Sin(b)}
		rt := fw.Cross(vec.V{X: 0.3, Y: 0.1, Z: 0.95}).Unit()
		up := rt.Cross(fw)
		r.glow(pos, 0.34, 3, [3]float64{1, 0.16, 0.04}, 0.75+0.25*math.Sin(r.Time*6+k.Spin), 0, -0.06)
		r.solid(&r.rock, pos, fw, rt, up, 0.12, [3]float64{0.3, 0.25, 0.25}, 0)
	}

	for _, s := range rc.Ship {
		r.drawShip(rc, s, o)
	}
	if len(o.Ghost) > 0 {
		if s, x, ok := race.GhostAt(o.Ghost, o.GhostAt); ok {
			f := t.Frame(s)
			at := f.At(x, 0.09)
			r.glow(at, 0.16, 3, [3]float64{0.7, 0.7, 1}, 0.8, 0.3, 0)
			for _, e := range m4(r.ship[0].outline) {
				a := at.Add(f.R.Mul(e[0].X)).Add(f.T.Mul(e[0].Y)).Add(f.U.Mul(e[0].Z))
				b := at.Add(f.R.Mul(e[1].X)).Add(f.T.Mul(e[1].Y)).Add(f.U.Mul(e[1].Z))
				r.line(a, b, 0.004, 1, [3]float64{0.7, 0.75, 1}, 0.7, 0.7, 0.2, 0.05)
			}
		}
	}

	// Lances.
	for _, b := range rc.Beams {
		a := 1 - b.Age/0.5
		a *= a
		col := ShipColours[b.From]
		src := rc.Ship[b.From]
		dst := rc.Ship[b.To]
		sp, sf, _, _ := axes(rc, src)
		start := sp.Add(sf.Mul(0.18))
		end := t.Frame(b.S).At(b.X, 0.09)
		if b.Hit {
			end, _, _, _ = axes(rc, dst)
		}
		w := 0.010 + 0.02*a
		if b.From == 0 {
			// The player's own lance runs along the line of sight, which
			// to the player is straight, however bent the way.
			c, ok := r.see(start)
			d, ok2 := r.seeAs(end, b.Bent)
			if ok && ok2 {
				r.lineAt(c, d, w, 2.2, col, a, a, a, 0.3)
				r.lineAt(c, d, w*4, 6, col, a*0.5, a*0.5, 0, 0.3)
			}
		} else {
			prev := start
			for i := 1; i <= 8; i++ {
				q := start.Lerp(end, float64(i)/8)
				r.line(prev, q, w, 2, col, a, a, a, 0.2)
				r.line(prev, q, w*4, 5, col, a*0.5, a*0.5, 0, 0.2)
				prev = q
			}
		}
		r.glow(end, 0.34*a+0.06, 6, col, a, a*0.8, 0.3)
	}

	// Dust going by: how speed is felt.
	v := 1.0
	if !view.Out {
		v = view.V
	}
	if from > -1e8 {
		k0 := math.Floor(from * 5)
		for i := range 70 {
			k := int(k0) + i - 4
			h := func(n uint32) float64 { return hash(k, 7, n) }
			side := h(1)*2 - 1
			x := side*2.8 + math.Copysign(0.75, side)
			pos := t.Frame(float64(k) / 5)
			a := pos.At(x, h(2)*2.4-0.7)
			if a.Dist(r.Cam.Eye) < 0.8 {
				continue
			}
			b := a.Add(pos.T.Mul(0.02 + v*0.028))
			r.line(a, b, 0.0028, 0.7, [3]float64{0.7, 0.8, 1}, 0.0, min(0.5, v*0.06), 0, 0)
		}
	}
	for _, b := range r.bits {
		a := min(1, b.life*2)
		r.line(b.p, b.p.Sub(b.v.Mul(0.035)), b.size, 0.9, b.col, a, 0, a*0.8, 0.1)
	}
}

func m4(x [][2]vec.V) [][2]vec.V { return x }

func (r *Renderer) drawShip(rc *race.Race, s *race.Ship, o Options) {
	if s.Out && !s.Fall || s.ID == 0 && o.Cockpit {
		return
	}
	col := ShipColours[s.ID]
	p, fwd, right, up := axes(rc, s)
	// Where it has been.
	tr := r.trails[s.ID]
	for i := 1; i < len(tr); i++ {
		a0, a1 := float64(i-1)/float64(len(tr)), float64(i)/float64(len(tr))
		w := 0.016
		if s.Fall {
			w = 0.03
		}
		if tr[i].Dist(tr[i-1]) < 1 {
			r.line(tr[i-1], tr[i], w, 1.3, col, a0*a0*0.55, a1*a1*0.55, 0, 0.14)
		}
	}
	c, ok := r.see(p)
	if !ok {
		return
	}
	far := c.Len()
	m := &r.ship[s.ID%3]
	if far < 26 {
		r.solid(m, p, fwd, right, up, 1, col, 0.16)
	}
	// Engines.
	burn := 0.55 + 0.08*math.Sin(r.Time*47+float64(s.ID)*3) + s.V*0.03
	if s.Boosted || s.Pad > 0 {
		burn *= 1.75
	}
	if s.Stun > 0 {
		burn *= 0.3 + 0.3*math.Sin(r.Time*60)
	}
	for _, x := range []float64{-1, 1} {
		e := p.Add(right.Mul(x * m.engX)).Sub(fwd.Mul(0.145))
		r.line(e, e.Sub(fwd.Mul(0.20*burn)), 0.017, 0.8, col, 1, 0, 0.95, 0.15)
		r.glow(e, 0.07*burn, 1, col, 0.9, 0.75, 0.15)
	}
	// Far off, a ship is its lights.
	r.glow(p.Sub(fwd.Mul(0.1)), 0.1+0.10*burn, 3.2, col, 0.12+min(0.88, far/16), min(0.9, far/14), 0.1)
	if far > 3.5 && s.ID != 0 {
		if g, ok := r.seeAs(p, true); ok && g.Z > near {
			r.glowAt(g, 0.12, 2.2, col, 0.5, 0.3, 0)
		}
	}
	if s.SlipFor > 0 && s.ID == 0 {
		f := rc.T.Frame(s.S + 0.06)
		if !s.Fall {
			r.hoop(race.Frame{P: p.Sub(f.U.Mul(0.1)), R: right, U: up}, 0.2, 0.006, [3]float64{0.75, 0.6, 1}, min(1, s.SlipFor))
		}
	}
}
