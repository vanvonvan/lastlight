package render

import (
	"math"

	"github.com/vanvonvan/lastlight/internal/race"
	"github.com/vanvonvan/lastlight/internal/vec"
)

// chase is the camera behind a ship.
type chase struct {
	s       float64
	fwd, up vec.V
	x       float64
	fov     float64
	set     bool
	kick    float64
	tick    int
}

// bit is a spark.
type bit struct {
	p, v vec.V
	life float64
	size float64
	col  [3]float64
}

// Reset forgets the last race.
func (r *Renderer) Reset() {
	r.chase = chase{}
	r.bits = r.bits[:0]
	for i := range r.trails {
		r.trails[i] = nil
	}
	r.Flash, r.Shake, r.Beta, r.Split = [3]float64{}, 0, 0, 0
}

func (r *Renderer) rand() float64 {
	r.rnd = r.rnd*1664525 + 1013904223
	return float64(r.rnd>>8) / (1 << 24)
}

func (r *Renderer) burst(p vec.V, along vec.V, n int, speed float64, col [3]float64) {
	if len(r.bits) > 500 {
		return
	}
	for range n {
		d := vec.V{X: r.rand() - 0.5, Y: r.rand() - 0.5, Z: r.rand() - 0.5}.Unit()
		r.bits = append(r.bits, bit{p, along.Add(d.Mul(speed * (0.3 + r.rand()))), 0.3 + r.rand()*0.5, 0.004, col})
	}
}

// Feed moves the sparks, trails and shakes on by dt, with what happened.
func (r *Renderer) Feed(rc *race.Race, dt float64) {
	r.Time += dt
	if dt <= 0 {
		return
	}
	for _, e := range rc.Events {
		if e.A < 0 {
			continue
		}
		s := rc.Ship[e.A]
		f := rc.T.Frame(s.S)
		v := f.T.Mul(s.V)
		mine := e.A == 0
		switch e.Kind {
		case race.EvRock:
			r.burst(e.P, v.Mul(0.6), 34, 2.2, [3]float64{1, 0.45, 0.15})
			if mine {
				r.Shake = 1
				r.Flash = [3]float64{0.35, 0.06, 0.02}
				r.Split = 0.03
			}
		case race.EvBump:
			r.burst(e.P, v, 12, 1.2, [3]float64{1, 0.85, 0.5})
			if mine || e.B == 0 {
				r.Shake = max(r.Shake, 0.45)
			}
		case race.EvMote:
			if mine {
				r.burst(e.P, v.Mul(0.55), 5, 0.7, Looks[max(0, r.look)].Road)
			}
		case race.EvPad:
			if mine {
				r.chase.kick = max(r.chase.kick, 0.8)
				r.Split = 0.012
			}
		case race.EvFall:
			if mine {
				r.Shake = 0.8
				r.Flash = [3]float64{0.1, 0.05, 0.2}
			}
		case race.EvHit:
			t := rc.Ship[max(0, e.B)]
			r.burst(rc.Pos(t), rc.T.Frame(t.S).T.Mul(t.V*0.8), 40, 2.4, ShipColours[e.A])
			if e.B == 0 {
				r.Shake = 1
				r.Flash = [3]float64{0.3, 0.05, 0.1}
				r.Split = 0.04
			} else if mine {
				r.Shake = max(r.Shake, 0.2)
			}
		case race.EvTaken, race.EvWreck:
			r.burst(e.P, v, 60, 2.5, ShipColours[e.A])
			r.Shake = max(r.Shake, 0.3)
		case race.EvFed:
			r.Shake = max(r.Shake, 0.6)
			w := Looks[max(0, r.look)].Warm
			r.Flash = [3]float64{w[0] * 0.22, w[1] * 0.22, w[2] * 0.22}
			r.Split = max(r.Split, 0.02)
		case race.EvSlip:
			r.Flash = [3]float64{0.12, 0.06, 0.3}
			r.Split = 0.05
		}
	}
	keep := r.bits[:0]
	for _, b := range r.bits {
		b.life -= dt
		b.p = b.p.Add(b.v.Mul(dt))
		b.v = b.v.Mul(1 - 1.5*dt)
		if b.life > 0 {
			keep = append(keep, b)
		}
	}
	r.bits = keep
	for i, s := range rc.Ship {
		if s.Out && !s.Fall {
			if n := len(r.trails[i]); n > 0 {
				r.trails[i] = r.trails[i][1:]
			}
			continue
		}
		p, fwd, _, _ := axes(rc, s)
		n := 16
		if s.Fall {
			n = 90
		}
		r.trails[i] = append(r.trails[i], p.Sub(fwd.Mul(0.15)))
		if len(r.trails[i]) > n {
			r.trails[i] = r.trails[i][len(r.trails[i])-n:]
		}
		if s.Grind != 0 && r.rand() < 0.6 {
			f := rc.T.Frame(s.S)
			r.burst(f.At(math.Copysign(race.Half, s.X), 0.04), f.T.Mul(s.V*0.5), 2, 0.9, Looks[max(0, r.look)].Road)
		}
		if s.Fall && r.rand() < 0.7 {
			r.burst(p, s.Vel.Mul(0.3), 2, 0.8, ShipColours[i])
		}
	}
	r.Shake *= math.Exp(-5 * dt)
	r.Split *= math.Exp(-5 * dt)
	for i := range r.Flash {
		r.Flash[i] *= math.Exp(-6 * dt)
	}
	r.chase.kick *= math.Exp(-2.5 * dt)
}

// Chase puts the camera behind a ship.
func (r *Renderer) Chase(rc *race.Race, s *race.Ship, dt float64) {
	c := &r.chase
	f := rc.T.Frame(s.S)
	look := rc.Facing(s)
	up := f.U.Lerp(vec.V{Z: 1}, 0.35).Unit()
	fov := 1.06 + 0.028*(s.V-4.7) + c.kick*0.12
	if s.Boosted {
		fov += 0.13
	}
	if s.SlipFor > 0 {
		fov += 0.18
	}
	if !c.set {
		c.fwd, c.up, c.fov, c.x, c.set = look, up, fov, s.X, true
	}
	k := 1 - math.Exp(-9*dt)
	c.fwd = c.fwd.Lerp(look, k).Unit()
	c.up = c.up.Lerp(up, 1-math.Exp(-5*dt)).Unit()
	c.fov += (fov - c.fov) * (1 - math.Exp(-5*dt))
	c.x += (s.X - c.x) * (1 - math.Exp(-14*dt))
	c.s = s.S
	at := f.At(c.x, 0.09)
	roll := s.Lean * 0.10
	right := c.fwd.Cross(c.up).Unit()
	u := right.Cross(c.fwd).Add(right.Mul(roll)).Unit()
	eye := at.Sub(c.fwd.Mul(0.78)).Add(f.U.Mul(0.27))
	if j := r.Shake; j > 0.01 {
		t := r.Time * 60
		eye = eye.Add(right.Mul(math.Sin(t*1.7) * 0.02 * j)).Add(u.Mul(math.Sin(t*2.3+1) * 0.02 * j))
	}
	// Look a little above the ship, so the road ahead fills the middle.
	fwd := c.fwd.Add(u.Mul(-0.10)).Unit()
	r.Cam = Aim(eye, fwd, u, c.fov)
	beta := min(0.16, max(0, (s.V-4.7)*0.03))
	if s.Boosted {
		beta += 0.09
	}
	r.Beta += (beta - r.Beta) * (1 - math.Exp(-4*dt))
}

// Orbit circles slowly, looking past the hole: the title.
func (r *Renderer) Orbit(rc *race.Race, t float64) {
	a := t*0.045 + 0.9
	d := 17.5
	eye := vec.V{X: d * math.Cos(a), Y: d * math.Sin(a), Z: 3.2 + 1.2*math.Sin(t*0.07)}
	right := eye.Unit().Cross(vec.V{Z: 1}).Unit()
	look := eye.Mul(-1).Unit().Add(right.Mul(0.20)).Add(vec.V{Z: 0.02})
	r.Cam = Aim(eye, look, vec.V{Z: 1}.Add(right.Mul(0.12)), 0.66)
	r.chase.s = rc.Ship[0].S
	r.Beta = 0
}

// Plunge falls into the hole: k runs from 0 at the road to 1 at the dark.
// From is where the ship was.
func (r *Renderer) Plunge(from vec.V, mass, k float64) {
	d0 := from.Len()
	// Each moment goes the same share of the way to the edge, so the last of
	// it, where the sky closes up, is given its time.
	e := smooth(0, 0.97, k)
	const last = 0.0022
	d := mass * (1 + (d0/mass-1)*math.Pow(last/(d0/mass-1), e))
	ang := e * 2.6
	o := from.Unit()
	side := vec.V{Z: 1}.Cross(o).Unit()
	dir := o.Mul(math.Cos(ang)).Add(side.Mul(math.Sin(ang)))
	dir = dir.Add(vec.V{Z: 0.10 * (1 - e)}).Unit()
	eye := dir.Mul(d)
	// First look at the dark, then back at everything there ever was.
	turn := smooth(0.40, 0.68, k) * math.Pi
	tan := vec.V{Z: 1}.Cross(dir).Unit()
	in := dir.Mul(-1)
	look := in.Mul(math.Cos(turn)).Add(tan.Mul(math.Sin(turn)))
	r.Cam = Aim(eye, look, vec.V{Z: 1}.Add(tan.Mul(0.5*math.Sin(k*4))), 1.15)
	r.Beta = 0
	r.Shake = 0
}

// Watch turns the still camera to follow a point.
func (r *Renderer) Watch(p vec.V, dt float64) {
	to := p.Sub(r.Cam.Eye).Unit()
	f := r.Cam.Fwd.Lerp(to, 1-math.Exp(-4*dt)).Unit()
	r.Cam = Aim(r.Cam.Eye, f, r.Cam.Up, r.Cam.FOV)
	r.Beta *= math.Exp(-3 * dt)
}
