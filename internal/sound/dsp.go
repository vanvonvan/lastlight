package sound

import "math"

// Rate is the number of sound frames per second.
const Rate = 48000

// rng is a small, fast random source (xorshift64*). Sound needs millions of
// random numbers a second, and the same seed must give the same sound in tests.
type rng struct{ s uint64 }

func newRNG(seed uint64) rng {
	if seed == 0 {
		seed = 0x9E3779B97F4A7C15
	}
	return rng{seed}
}

func (r *rng) next() uint64 {
	r.s ^= r.s >> 12
	r.s ^= r.s << 25
	r.s ^= r.s >> 27
	return r.s * 2685821657736338717
}

// float returns a number in [0, 1).
func (r *rng) float() float64 { return float64(r.next()>>11) / (1 << 53) }

// white returns a number in [-1, 1).
func (r *rng) white() float64 { return r.float()*2 - 1 }

// between returns a number in [lo, hi).
func (r *rng) between(lo, hi float64) float64 { return lo + (hi-lo)*r.float() }

// pink is pink noise (equal energy per octave), Paul Kellet's refined filter.
type pink struct{ b0, b1, b2, b3, b4, b5, b6 float64 }

func (p *pink) next(white float64) float64 {
	p.b0 = 0.99886*p.b0 + white*0.0555179
	p.b1 = 0.99332*p.b1 + white*0.0750759
	p.b2 = 0.96900*p.b2 + white*0.1538520
	p.b3 = 0.86650*p.b3 + white*0.3104856
	p.b4 = 0.55000*p.b4 + white*0.5329522
	p.b5 = -0.7616*p.b5 - white*0.0168980
	out := p.b0 + p.b1 + p.b2 + p.b3 + p.b4 + p.b5 + p.b6 + white*0.5362
	p.b6 = white * 0.115926
	return out * 0.11
}

// brown is brown noise: white noise summed up, with a leak so it stays centred.
type brown struct{ y float64 }

func (b *brown) next(white float64) float64 {
	b.y = 0.997*b.y + white*0.06
	return b.y * 1.8
}

// lowpass is a one-pole low-pass filter.
type lowpass struct{ a, y float64 }

func (f *lowpass) set(hz float64) { f.a = 1 - math.Exp(-2*math.Pi*hz/Rate) }
func (f *lowpass) next(x float64) float64 {
	f.y += f.a * (x - f.y)
	return f.y
}

// highpass is a one-pole high-pass filter: the input less its low-passed self.
type highpass struct{ lowpass }

func (f *highpass) next(x float64) float64 { return x - f.lowpass.next(x) }

// svf is a state-variable filter (the "topology-preserving" form, which stays
// stable while its frequency moves). It gives low, band and high pass at once.
type svf struct {
	g, k, a1, a2, a3 float64
	ic1, ic2         float64
}

func (f *svf) set(hz, q float64) {
	hz = min(max(hz, 10), Rate*0.45)
	f.g = math.Tan(math.Pi * hz / Rate)
	f.k = 1 / q
	f.a1 = 1 / (1 + f.g*(f.g+f.k))
	f.a2 = f.g * f.a1
	f.a3 = f.g * f.a2
}

// next returns the low-pass and band-pass outputs.
func (f *svf) next(x float64) (low, band float64) {
	v3 := x - f.ic2
	v1 := f.a1*f.ic1 + f.a2*v3
	v2 := f.ic2 + f.a2*f.ic1 + f.a3*v3
	f.ic1 = 2*v1 - f.ic1
	f.ic2 = 2*v2 - f.ic2
	return v2, v1
}

// resonator rings at one frequency when struck: a water drop, a click of glass.
type resonator struct{ c1, c2, y1, y2, g float64 }

// strike sets its pitch and how fast it dies away (seconds to fall to 1/1000).
func (r *resonator) strike(hz, decay float64) {
	rad := math.Pow(0.001, 1/(decay*Rate))
	r.c1 = 2 * rad * math.Cos(2*math.Pi*hz/Rate)
	r.c2 = -rad * rad
	r.g = math.Sin(2 * math.Pi * hz / Rate) // so a strike of 1 rings at about 1, whatever the pitch
}

func (r *resonator) next(x float64) float64 {
	y := r.c1*r.y1 + r.c2*r.y2 + x*r.g
	r.y2, r.y1 = r.y1, y
	return y
}

// smooth moves a value toward its target so that changes never click.
type smooth struct{ v, a float64 }

func newSmooth(seconds float64) smooth { return smooth{a: 1 - math.Exp(-1/(seconds*Rate))} }
func (s *smooth) next(target float64) float64 {
	s.v += s.a * (target - s.v)
	return s.v
}

// pan returns the left and right gains for a position from -1 (left) to 1
// (right), keeping the loudness the same across the field.
func pan(p float64) (l, r float64) {
	p = min(max(p, -1), 1)
	a := (p + 1) * math.Pi / 4
	return math.Cos(a), math.Sin(a)
}
