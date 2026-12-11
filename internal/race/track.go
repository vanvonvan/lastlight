// Package race is the game itself: the road, the ships, the hole that eats
// them, and the season. It knows nothing of windows or sound.
package race

import (
	"fmt"
	"math"

	"github.com/vanvonvan/lastlight/internal/vec"
)

// Half is half the road's width.
const Half = 0.62

// Circuit describes a road and the hole it goes round.
type Circuit struct {
	Name   string
	Blurb  string
	Dives  int     // how many times a lap the road dives at the hole
	Turns  int     // how many times a lap it goes round the hole
	Near   float64 // the closest it comes
	Far    float64
	Rise   float64 // how high the outward legs climb
	Wiggle float64
	Phase  float64
	Look   int // the colours
}

// Circuits are the five of the season, in order.
var Circuits = []Circuit{
	{"Trefoil", "Three long dives. Learn how the hole pulls.", 3, 2, 4.0, 12.5, 2.8, 0.06, 1.1, 0},
	{"Halo", "Five sweeps, each from a new side.", 5, 4, 3.7, 9.0, 3.4, 0.06, 2.6, 1},
	{"Maelstrom", "Two spirals, down and out again.", 2, 3, 3.5, 14, 3.4, 0.05, 2.2, 2},
	{"Catherine", "Four dives, and the road never rests.", 4, 3, 3.6, 9.5, 3.0, 0.08, 0.2, 3},
	{"Lastlight", "Closer than anything should come.", 5, 3, 3.0, 9.5, 3.0, 0.05, 0.9, 4},
}

// Generated makes a circuit from a seed, for the daily race.
func Generated(seed uint64) Circuit {
	r := rng{seed ^ 0x5bd1e995}
	shapes := [][2]int{{5, 4}, {3, 2}, {2, 3}, {4, 3}, {5, 3}}
	s := shapes[int(r.float()*float64(len(shapes)))]
	far := []float64{0, 0, 12.5, 11, 9, 8.5}[s[0]]
	return Circuit{Name: names[int(r.float()*float64(len(names)))], Blurb: fmt.Sprintf("%d dives, one day only.", s[0]),
		Dives: s[0], Turns: s[1], Near: 3.4 + r.float()*0.5, Far: far + r.float()*1.5, Rise: 2.8 + r.float()*0.8,
		Wiggle: 0.03 + r.float()*0.06, Phase: r.float() * 6.28, Look: int(r.float() * 5)}
}

var names = []string{"Halcyon", "Vesper", "Meridian", "Corona", "Antumbra", "Syzygy", "Zenith", "Penumbra", "Aphelion", "Solstice", "Lantern", "Tideline"}

// Frame is the road at one place: where its middle is, the way ahead, the
// way up and the way right, and how sharply it bends to the right.
type Frame struct {
	P, T, U, R vec.V
	Bend       float64
}

// At is the point x to the right of the middle and h above it.
func (f Frame) At(x, h float64) vec.V { return f.P.Add(f.R.Mul(x)).Add(f.U.Mul(h)) }

// Mote is a spark of light on the road that fills the coil.
type Mote struct{ S, X float64 }

// Rock is something hard in the way.
type Rock struct {
	S, X, Spin float64
	Lap        int // it arrives on this lap
}

// Pad throws a ship forward.
type Pad struct{ S, X float64 }

// Track is a road, ready to race on.
type Track struct {
	Circuit
	Length float64
	Motes  []Mote
	Rocks  []Rock
	Pads   []Pad
	frames []Frame
	step   float64
}

const samples = 1600

// NewTrack lays a circuit's road, and puts things on it by the seed.
func NewTrack(c Circuit, seed uint64) *Track {
	t := &Track{Circuit: c}
	curve := func(k float64) vec.V {
		a := 2 * math.Pi * k
		d := float64(c.Dives)
		far := (1 - math.Cos(a*d)) / 2 // 0 at a dive, 1 far out
		r := c.Near + (c.Far-c.Near)*math.Pow(far, 0.85)
		r += c.Wiggle * 1.4 * math.Sin(a*d*3+c.Phase) * far
		th := a*float64(c.Turns) + c.Phase + c.Wiggle*math.Sin(a*d*2+c.Phase*3)*far
		out := math.Sin(a * d) // above zero going out, below coming in
		z := 0.42 + far*(0.5+c.Rise*(1+out)/2) + c.Wiggle*2*math.Sin(a*d*2+c.Phase)*far
		return vec.V{X: r * math.Cos(th), Y: r * math.Sin(th), Z: z}
	}
	// Equal steps along the road.
	const fine = samples * 8
	pts := make([]vec.V, fine+1)
	dist := make([]float64, fine+1)
	for i := range pts {
		pts[i] = curve(float64(i) / fine)
		if i > 0 {
			dist[i] = dist[i-1] + pts[i].Dist(pts[i-1])
		}
	}
	// The start is out where it is calm: coming in from the far point.
	t.Length = dist[fine]
	t.step = t.Length / samples
	from := 0.56 / float64(c.Dives)
	offset := dist[int(from*fine)]
	at := func(s float64) vec.V {
		s = math.Mod(s+offset, t.Length)
		lo, hi := 0, fine
		for hi-lo > 1 {
			m := (lo + hi) / 2
			if dist[m] <= s {
				lo = m
			} else {
				hi = m
			}
		}
		return pts[lo].Lerp(pts[hi], (s-dist[lo])/(dist[hi]-dist[lo]))
	}
	t.frames = make([]Frame, samples)
	for i := range t.frames {
		t.frames[i].P = at(float64(i) * t.step)
	}
	n := func(i int) int { return ((i % samples) + samples) % samples }
	for i := range t.frames {
		f := &t.frames[i]
		f.T = t.frames[n(i+3)].P.Sub(t.frames[n(i-3)].P).Unit()
	}
	for i := range t.frames {
		f := &t.frames[i]
		flat := f.T.Cross(vec.V{Z: 1}).Unit()
		turn := t.frames[n(i+8)].T.Sub(t.frames[n(i-8)].T).Mul(1 / (16 * t.step))
		f.Bend = turn.Dot(flat)
		f.R = flat
	}
	// Bank into the bends, smoothly.
	bank := make([]float64, samples)
	for i := range bank {
		s := 0.0
		for k := -40; k <= 40; k++ {
			s += t.frames[n(i+k)].Bend
		}
		bank[i] = math.Atan(s / 81 * 1.5)
	}
	for i := range t.frames {
		f := &t.frames[i]
		up := f.R.Cross(f.T).Unit()
		c, s := math.Cos(bank[i]), math.Sin(bank[i])
		f.R, f.U = f.R.Mul(c).Sub(up.Mul(s)).Unit(), up.Mul(c).Add(f.R.Mul(s)).Unit()
	}
	t.furnish(seed)
	return t
}

// furnish puts sparks, pads and rocks on the road.
func (t *Track) furnish(seed uint64) {
	r := rng{seed ^ 0x9e37}
	lap := 0
	for s := 5.0; s < t.Length-4; {
		x := (r.float()*2 - 1) * (Half - 0.14)
		d := (r.float() - 0.5) * 0.12
		for i := range 5 {
			mx := min(max(x+d*float64(i), -Half+0.1), Half-0.1)
			t.Motes = append(t.Motes, Mote{s + float64(i)*0.45, mx})
		}
		// Something hard by the sparks, more of it on later laps.
		if r.float() < 0.75 {
			rx := (r.float()*2 - 1) * (Half - 0.1)
			t.Rocks = append(t.Rocks, Rock{S: s + 3.0 + r.float(), X: rx, Spin: r.float() * 6, Lap: lap % 5})
			lap++
		}
		if r.float() < 0.35 {
			t.Pads = append(t.Pads, Pad{s + 4.2, (r.float()*2 - 1) * (Half - 0.2)})
		}
		s += 5.5 + r.float()*2.5
	}
}

// Frame is the road at distance s, round and round.
func (t *Track) Frame(s float64) Frame {
	k := math.Mod(s, t.Length) / t.step
	if k < 0 {
		k += samples
	}
	i := int(k)
	f := k - float64(i)
	a, b := t.frames[i%samples], t.frames[(i+1)%samples]
	return Frame{P: a.P.Lerp(b.P, f), T: a.T.Lerp(b.T, f).Unit(), U: a.U.Lerp(b.U, f).Unit(), R: a.R.Lerp(b.R, f).Unit(), Bend: a.Bend + (b.Bend-a.Bend)*f}
}

// Along is how far ahead b is of a, the short way round the lap.
func (t *Track) Along(a, b float64) float64 {
	d := math.Mod(b-a, t.Length)
	if d > t.Length/2 {
		d -= t.Length
	}
	if d < -t.Length/2 {
		d += t.Length
	}
	return d
}

// rng is a small random source: the same seed, the same race.
type rng struct{ s uint64 }

func (r *rng) next() uint64 {
	r.s += 0x9E3779B97F4A7C15
	z := r.s
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

func (r *rng) float() float64 { return float64(r.next()>>11) / (1 << 53) }
