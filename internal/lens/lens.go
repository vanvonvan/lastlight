// Package lens bends light. It follows rays through the curved space round
// a black hole (the Schwarzschild solution) and keeps what they do in a
// table, so that a picture can be ray traced by looking things up and a
// point in space can be placed where its light really arrives.
//
// Lengths are in Schwarzschild radii: the horizon is at 1, light can circle
// at 1.5, and a hole that looks R wide casts a shadow 2.6 R wide.
package lens

import (
	"math"
	"runtime"
	"sync"
)

// The table's size. Columns are the angle between a ray and the direction
// of the hole, the first Caught of them rays that fall in. Rows are the
// angle swept round the hole, from 0 to Sweep.
const (
	Cols   = 512
	Caught = 128
	Rows   = 256
	Sweep  = 3 * math.Pi

	uLo, uHi   = -0.25, 1.25 // the range of 1/r kept
	escapeTop  = 6 * math.Pi // the widest escape angle kept
	capPow     = 2.5
	freePow    = 3.0
	colsFree   = Cols - Caught
	dphi       = Sweep / (Rows - 1)
	minAngle   = 1e-4
	photonBend = 2.5980762113533160 // 3√3/2: the impact parameter of the photon sphere
)

// Table holds the rays seen by a still observer at one distance.
type Table struct {
	R      float64 // the observer's distance
	Edge   float64 // the shadow's edge: rays nearer the hole than this fall in
	U      [Rows * Cols]float32
	Escape [Cols]float32 // the angle swept by the time a ray is far away
}

// EdgeAt is the angle from the hole's centre to the edge of its shadow,
// for an observer at distance r.
func EdgeAt(r float64) float64 {
	s := photonBend * math.Sqrt(1-1/r) / r
	a := math.Asin(min(1, s))
	if r < 1.5 {
		a = math.Pi - a // inside the photon sphere the dark fills most of the sky
	}
	return a
}

// angle is the ray angle of column c.
func (t *Table) angle(c int) float64 {
	if c < Caught {
		f := 1 - (float64(c)+0.5)/Caught
		return t.Edge * (1 - math.Pow(f, capPow))
	}
	f := (float64(c-Caught) + 0.5) / colsFree
	return t.Edge + (math.Pi-t.Edge)*math.Pow(f, freePow)
}

// column is where in the table a ray angle falls, between columns. The
// shader has the same formula.
func (t *Table) column(a float64) float64 {
	if a < t.Edge {
		f := math.Pow(max(0, 1-a/t.Edge), 1/capPow)
		return (1-f)*Caught - 0.5
	}
	f := math.Pow(min(1, (a-t.Edge)/(math.Pi-t.Edge)), 1/freePow)
	return f*colsFree + Caught - 0.5
}

// step moves a ray on by h radians round the hole. u is 1/r and w is du/dφ:
// light obeys u” = -u + 3/2 u².
func step(u, w, h float64) (float64, float64) {
	acc := func(u float64) float64 { return u * (1.5*u - 1) }
	k1u, k1w := w, acc(u)
	k2u, k2w := w+h/2*k1w, acc(u+h/2*k1u)
	k3u, k3w := w+h/2*k2w, acc(u+h/2*k2u)
	k4u, k4w := w+h*k3w, acc(u+h*k3u)
	return u + h/6*(k1u+2*k2u+2*k3u+k4u), w + h/6*(k1w+2*k2w+2*k3w+k4w)
}

// start is the slope of a ray leaving distance r at angle a from the
// direction of the hole, as a still observer measures it.
func start(r, a float64) (u, w float64) {
	a = min(max(a, minAngle), math.Pi-minAngle)
	return 1 / r, math.Sqrt(1-1/r) / (r * math.Tan(a))
}

// Fill works out the table for an observer at distance r (more than 1).
func (t *Table) Fill(r float64) {
	r = max(r, 1.002)
	t.R, t.Edge = r, EdgeAt(r)
	var wg sync.WaitGroup
	n := min(8, max(1, runtime.NumCPU()-1))
	for k := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for c := k; c < Cols; c += n {
				t.ray(c)
			}
		}()
	}
	wg.Wait()
}

func (t *Table) ray(c int) {
	u, w := start(t.R, t.angle(c))
	esc := float32(0)
	held := math.NaN()
	for row := range Rows {
		v := u
		if held == held {
			v = held
		}
		t.U[row*Cols+c] = float32(min(max(v, uLo), uHi))
		if held == held {
			continue
		}
		// Steep rays are followed in smaller steps.
		k := 1 + int(min(40, math.Abs(w)*4))
		for j := range k {
			pu := u
			u, w = step(u, w, dphi/float64(k))
			if esc == 0 && pu > 0 && u <= 0 {
				esc = float32((float64(row) + (float64(j)+pu/(pu-u))/float64(k)) * dphi)
			}
			if u >= uHi {
				held = uHi
				break
			}
			if u <= uLo {
				held = uLo
				break
			}
			if u < 0 && w >= 0 {
				// It is long gone. Followed on, the equation would bring it back.
				held = u
				break
			}
		}
	}
	if c >= Caught && esc == 0 {
		if held < 0 {
			esc = dphi
		} else {
			esc = Sweep // wound round more than the table follows
		}
	}
	t.Escape[c] = esc
}

// at reads the table between its entries.
func (t *Table) at(col, row float64) float64 {
	row = min(max(row, 0), Rows-1.001)
	r0 := int(row)
	fr := row - float64(r0)
	lo, hi := 0, Cols-1
	if col >= Caught-0.5 {
		lo = Caught
	} else {
		hi = Caught - 1
	}
	col = min(max(col, float64(lo)), float64(hi))
	c0 := min(int(col), hi-1)
	fc := col - float64(c0)
	a := t.U[r0*Cols+c0:]
	b := t.U[(r0+1)*Cols+c0:]
	x := float64(a[0])*(1-fc) + float64(a[1])*fc
	y := float64(b[0])*(1-fc) + float64(b[1])*fc
	return x*(1-fr) + y*fr
}

// InvR is 1/r along the ray at angle a, once it has swept phi round the
// hole. Nothing or less means it has gone; 1 or more, that it fell in.
func (t *Table) InvR(a, phi float64) float64 { return t.at(t.column(a), phi/dphi) }

// Sight is the angle from the hole's direction at which light arrives from
// a point at distance r, an angle phi round the hole from the observer.
// Phi under π is the direct view; 2π-phi is the ghost, which came round the
// other side. It is false when that light never arrives.
func (t *Table) Sight(r, phi float64) (float64, bool) {
	u := 1 / r
	row := phi / dphi
	if row >= Rows-1 {
		return 0, false
	}
	// Away from the hole a ray thins out sooner, so 1/r falls as the
	// column grows: find where it passes u.
	lo, hi := float64(Caught), float64(Cols-1)
	if t.at(lo, row) < u {
		if phi > math.Pi {
			return 0, false // a ghost inside the shadow's edge is too faint to count
		}
		lo, hi = 0, Caught-1
		if t.at(lo, row) < u {
			return 0, false
		}
	}
	if t.at(hi, row) > u {
		return t.angleAt(hi), true
	}
	for range 18 {
		m := (lo + hi) / 2
		if t.at(m, row) > u {
			lo = m
		} else {
			hi = m
		}
	}
	return t.angleAt((lo + hi) / 2), true
}

func (t *Table) angleAt(col float64) float64 {
	if col < Caught-0.5 {
		f := 1 - (col+0.5)/Caught
		return t.Edge * (1 - math.Pow(f, capPow))
	}
	f := (col - Caught + 0.5) / colsFree
	return t.Edge + (math.Pi-t.Edge)*math.Pow(f, freePow)
}

// Pixels writes the table as a picture, Cols wide and Rows+1 high: 1/r in
// red and green, and in the last row the escape angle the same way. Alpha
// is full throughout, so nothing is lost to premultiplying.
func (t *Table) Pixels(p []byte) {
	put := func(i int, v float64) {
		n := int(min(max(v, 0), 1)*65535 + 0.5)
		p[i], p[i+1], p[i+2], p[i+3] = byte(n>>8), byte(n), 0, 255
	}
	for i, u := range t.U {
		put(i*4, (float64(u)-uLo)/(uHi-uLo))
	}
	for c, e := range t.Escape {
		put((Rows*Cols+c)*4, float64(e)/escapeTop)
	}
}

// Path follows light from distance r at angle a from the hole's direction,
// giving its distance after each of n equal angles up to phi. It stops
// where the light falls in or flies off.
func Path(r, a, phi float64, n int) []float64 {
	u, w := start(r, a)
	out := make([]float64, 0, n+1)
	out = append(out, r)
	const sub = 8
	for range n {
		for range sub {
			u, w = step(u, w, phi/float64(n*sub))
		}
		if u >= 1 || u <= 0.002 {
			break
		}
		out = append(out, 1/u)
	}
	return out
}
