package render

import (
	"math"

	"github.com/vanvonvan/lastlight/internal/vec"
)

// tri is one face of a model.
type tri struct {
	v     [3]int
	n     [3]vec.V
	uv    [3][2]float64
	col   [3]float64
	tint  bool    // takes the ship's colour
	glow  float64 // gives its own light
	shine float64
	panel float64
	two   bool // seen from both sides
}

type model struct {
	pos     []vec.V
	tri     []tri
	engX    float64
	outline [][2]vec.V
}

func (m *model) point(p vec.V) int {
	m.pos = append(m.pos, p)
	return len(m.pos) - 1
}

// paint is how faces look.
type paint struct {
	col         [3]float64
	tint        bool
	glow, shine float64
	panel       float64
	two         bool
}

func (m *model) face(a, b, c int, na, nb, nc vec.V, p paint) {
	uv := func(i int) [2]float64 {
		q := m.pos[i]
		return [2]float64{q.X*9 + q.Z*4, q.Y * 9}
	}
	m.tri = append(m.tri, tri{v: [3]int{a, b, c}, n: [3]vec.V{na, nb, nc}, uv: [3][2]float64{uv(a), uv(b), uv(c)},
		col: p.col, tint: p.tint, glow: p.glow, shine: p.shine, panel: p.panel, two: p.two})
}

// flat adds a face with one normal.
func (m *model) flat(a, b, c vec.V, p paint) {
	n := b.Sub(a).Cross(c.Sub(a)).Unit()
	m.face(m.point(a), m.point(b), m.point(c), n, n, n, p)
}

func (m *model) quad(a, b, c, d vec.V, p paint) {
	m.flat(a, b, c, p)
	m.flat(a, c, d, p)
}

// section is a slice across a hull: how far forward, its centre, and its
// half width and half height.
type section struct{ y, x, z, w, h float64 }

// loft stretches a skin over slices. Sharp gives it hard edges.
func (m *model) loft(ss []section, sides int, p paint) {
	ring := func(s section) []vec.V {
		out := make([]vec.V, sides)
		for i := range out {
			a := 2*math.Pi*float64(i)/float64(sides) + math.Pi/float64(sides)
			c, sn := math.Cos(a), math.Sin(a)
			out[i] = vec.V{X: s.x + s.w*c, Y: s.y, Z: s.z + s.h*sn}
		}
		return out
	}
	// Each slice's outward direction, for a smooth skin.
	out := func(k, i int) vec.V {
		a := 2*math.Pi*float64(i)/float64(sides) + math.Pi/float64(sides)
		c, sn := math.Cos(a), math.Sin(a)
		lo, hi := ss[max(0, k-1)], ss[min(len(ss)-1, k+1)]
		slope := 0.0
		if d := lo.y - hi.y; d > 0 {
			slope = ((hi.w + hi.h) - (lo.w + lo.h)) / 2 / d
		}
		s := ss[k]
		return vec.V{X: c / max(s.w, 0.002), Z: sn / max(s.h, 0.002)}.Unit().Add(vec.V{Y: slope}).Unit()
	}
	prev := ring(ss[0])
	for k := 1; k < len(ss); k++ {
		cur := ring(ss[k])
		for i := range sides {
			j := (i + 1) % sides
			// Going backward along the hull, right side out.
			a, b, c, d := m.point(prev[i]), m.point(cur[i]), m.point(cur[j]), m.point(prev[j])
			m.face(a, b, c, out(k-1, i), out(k, i), out(k, j), p)
			m.face(a, c, d, out(k-1, i), out(k, j), out(k-1, j), p)
		}
		prev = cur
	}
}

// slab is a thin wing between four corners, seen from both sides.
func (m *model) slab(a, b, c, d vec.V, p paint) {
	p.two = true
	m.quad(a, b, c, d, p)
}

// shipModel is one of three ships. X is right, Y ahead, Z up.
func shipModel(kind int) model {
	m := model{}
	wide, long, tall := 1.0, 1.0, 1.0
	switch kind {
	case 1:
		wide, long, tall = 0.86, 1.1, 0.92
	case 2:
		wide, long, tall = 1.14, 0.94, 1.1
	}
	metal := paint{col: [3]float64{0.24, 0.27, 0.33}, shine: 1, panel: 1}
	dark := paint{col: [3]float64{0.09, 0.10, 0.125}, shine: 0.9, panel: 1}
	glass := paint{col: [3]float64{0.02, 0.06, 0.10}, shine: 1.5, glow: 0.8}
	black := paint{col: [3]float64{0.012, 0.012, 0.016}}
	lit := paint{tint: true, glow: 0.9, two: true}
	skin := paint{tint: true, col: [3]float64{}, shine: 0.9, panel: 1}
	x := func(v float64) float64 { return v * wide }
	y := func(v float64) float64 { return v * long }
	z := func(v float64) float64 { return v * tall }

	// The hull: a needle that swells to the shoulders.
	m.loft([]section{
		{y(0.200), 0, z(-0.004), 0.001, 0.001},
		{y(0.150), 0, z(-0.002), x(0.010), z(0.007)},
		{y(0.085), 0, 0, x(0.019), z(0.013)},
		{y(0.020), 0, z(0.002), x(0.028), z(0.019)},
		{y(-0.050), 0, z(0.003), x(0.032), z(0.020)},
	}, 14, metal)
	m.loft([]section{
		{y(-0.050), 0, z(0.003), x(0.032), z(0.020)},
		{y(-0.085), 0, z(0.003), x(0.029), z(0.016)},
		{y(-0.125), 0, z(0.002), x(0.022), z(0.009)},
	}, 14, dark)
	// The tail is a flat slot with a lit slit across it.
	m.loft([]section{{y(-0.125), 0, z(0.002), x(0.022), z(0.009)}, {y(-0.122), 0, z(0.002), 0.001, 0.001}}, 14, black)
	m.slab(vec.V{X: x(-0.018), Y: y(-0.126), Z: z(0.0035)}, vec.V{X: x(0.018), Y: y(-0.126), Z: z(0.0035)},
		vec.V{X: x(0.018), Y: y(-0.126), Z: z(0.0005)}, vec.V{X: x(-0.018), Y: y(-0.126), Z: z(0.0005)}, lit)
	// The canopy.
	m.loft([]section{
		{y(0.085), 0, z(0.010), 0.001, 0.001},
		{y(0.055), 0, z(0.015), x(0.008), z(0.007)},
		{y(0.015), 0, z(0.019), x(0.011), z(0.010)},
		{y(-0.030), 0, z(0.022), x(0.006), z(0.005)},
		{y(-0.045), 0, z(0.022), 0.001, 0.001},
	}, 10, glass)
	m.engX = x(0.072)
	for _, s := range []float64{-1, 1} {
		// Engines out to the sides, with dark mouths.
		e := s * m.engX
		m.loft([]section{
			{y(0.075), e, 0, x(0.004), z(0.004)},
			{y(0.060), e, 0, x(0.013), z(0.013)},
			{y(-0.020), e, 0, x(0.018), z(0.017)},
			{y(-0.100), e, 0, x(0.017), z(0.016)},
			{y(-0.145), e, 0, x(0.011), z(0.011)},
			{y(-0.143), e, 0, 0.001, 0.001},
		}, 12, dark)
		// A band of the ship's colour round each.
		m.loft([]section{
			{y(-0.030), e, 0, x(0.0186), z(0.0176)},
			{y(-0.052), e, 0, x(0.0186), z(0.0176)},
		}, 12, skin)
		// Inner wing, from the hull to the engine, and the outer, swept
		// back and down, with a lit edge.
		m.slab(vec.V{X: s * x(0.022), Y: y(0.060)}, vec.V{X: s * x(0.060), Y: y(0.020)},
			vec.V{X: s * x(0.060), Y: y(-0.085)}, vec.V{X: s * x(0.025), Y: y(-0.100)}, metal)
		tip := vec.V{X: s * x(0.150), Y: y(-0.125), Z: z(-0.022)}
		m.slab(vec.V{X: s * x(0.085), Y: y(0.020), Z: 0}, vec.V{X: tip.X, Y: y(-0.085), Z: tip.Z},
			tip, vec.V{X: s * x(0.085), Y: y(-0.095), Z: 0}, dark)
		m.slab(vec.V{X: s * x(0.085), Y: y(0.022), Z: z(0.001)}, vec.V{X: tip.X, Y: y(-0.083), Z: tip.Z + 0.001},
			vec.V{X: tip.X, Y: y(-0.092), Z: tip.Z + 0.001}, vec.V{X: s * x(0.085), Y: y(0.010), Z: z(0.001)}, lit)
		// Fins on the engines, leaning out.
		fa, fb := vec.V{X: e, Y: y(-0.050), Z: z(0.014)}, vec.V{X: e + s*x(0.018), Y: y(-0.130), Z: z(0.056)}
		m.slab(fa, fb, vec.V{X: e + s*x(0.018), Y: y(-0.152), Z: z(0.056)}, vec.V{X: e, Y: y(-0.130), Z: z(0.012)}, dark)
		m.slab(fa, fb, fb.Add(vec.V{Y: -0.007}), fa.Add(vec.V{Y: -0.016}), lit)
		// Outline, for the ghost.
		nose := vec.V{Y: y(0.2)}
		m.outline = append(m.outline, [2]vec.V{nose, {X: s * x(0.06), Y: y(0.02)}}, [2]vec.V{{X: s * x(0.06), Y: y(0.02)}, tip}, [2]vec.V{tip, {Y: y(-0.11)}})
	}
	// A stripe down the spine.
	m.slab(vec.V{X: x(-0.004), Y: y(0.145), Z: z(0.0062)}, vec.V{X: x(0.004), Y: y(0.145), Z: z(0.0062)},
		vec.V{X: x(0.005), Y: y(0.088), Z: z(0.0135)}, vec.V{X: x(-0.005), Y: y(0.088), Z: z(0.0135)}, lit)
	return m
}

// rockModel is a lump of something burnt.
func rockModel() model {
	m := model{}
	const lat, lon = 7, 10
	pt := func(i, j int) vec.V {
		a, b := math.Pi*float64(i)/lat, 2*math.Pi*float64(j%lon)/lon
		p := vec.V{X: math.Sin(a) * math.Cos(b), Y: math.Sin(a) * math.Sin(b), Z: math.Cos(a)}
		k := 0.72 + 0.5*hash(i, (j%lon)*btoi(i > 0 && i < lat), 5)
		return p.Mul(k)
	}
	stone := paint{col: [3]float64{0.20, 0.15, 0.14}, shine: 0.5}
	hot := paint{col: [3]float64{1, 0.28, 0.05}, glow: 0.8}
	for i := range lat {
		for j := range lon {
			p := stone
			if hash(i, j, 99) > 0.86 {
				p = hot
			}
			m.quad(pt(i, j), pt(i+1, j), pt(i+1, j+1), pt(i, j+1), p)
		}
	}
	return m
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}
