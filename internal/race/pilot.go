package race

import "math"

// pilot is a rival's character.
type pilot struct {
	pace   float64 // top speed, as a share of the player's
	care   float64 // 0 careless to 1 precise
	greed  float64 // how readily it burns its coil
	temper float64 // how readily it shoots
	lane   float64
	wob    float64
	r      rng
	think  float64
	next   Input
	warned bool
}

func newPilot(r *rng, id, tier int) pilot {
	t := float64(tier)
	p := pilot{
		pace:   newPace(id, tier),
		care:   min(1, 0.55+0.07*t+0.3*r.float()),
		greed:  min(1, 0.3+0.08*t+0.4*r.float()),
		temper: min(1, 0.1+0.15*t+0.3*r.float()),
		lane:   (r.float()*2 - 1) * 0.35,
		wob:    r.float() * 6,
		r:      rng{r.next()},
	}
	if id == 0 {
		p.pace = 1
	}
	return p
}

// think decides what a rival does.
func (r *Race) think(s *Ship) Input {
	a := &s.ai
	in := Input{}
	// Where to be: its own line, unless sparks or rocks say otherwise.
	want := a.lane + 0.12*math.Sin(r.Time*0.7+a.wob)
	best := 5.0
	for i, m := range r.T.Motes {
		if d := r.T.Along(s.S, m.S); d > 0.3 && d < best && r.MoteHere(i, s) && s.Flux < 85 {
			best, want = d, m.X
		}
	}
	for i, k := range r.T.Rocks {
		d := r.T.Along(s.S, k.S)
		if d > 0 && d < 1.6+1.6*a.care && r.RockHere(i, s) && math.Abs(k.X-want) < 0.3 {
			if k.X > 0 {
				want = k.X - 0.36
			} else {
				want = k.X + 0.36
			}
		}
	}
	for _, o := range r.Ship {
		if o != s && !o.Out {
			d := o.S - s.S
			if d > 0 && d < 0.9 && math.Abs(o.X-s.X) < 0.22 && o.V < s.V {
				if o.X > 0 {
					want = o.X - 0.3
				} else {
					want = o.X + 0.3
				}
			}
		}
	}
	want = min(max(want, -Half*0.78), Half*0.78)
	// Hold against the pull and the bend.
	f := r.T.Frame(s.S + s.V*0.12)
	g := r.Gravity(f.At(s.X, 0))
	side := r.throw(s, f, g)
	steer := ((want-s.X)*26 - s.VX*5 - side*(0.75+0.25*a.care)) / steerPush
	in.Steer = min(max(steer, -1), 1)
	// Burn when there is plenty, more when behind.
	a.think -= Dt
	if a.think <= 0 {
		a.think = 0.5 + a.r.float()
		hot := s.Flux > 95-55*a.greed || s == r.Last() && s.Flux > 15
		a.next.Boost = hot && a.r.float() < 0.75
	}
	in.Boost = a.next.Boost && s.Flux > 4
	// Lift for a bend that would throw it off, and brake for a worse one.
	ahead := *s
	load := 0.0
	for _, d := range []float64{0.15, 0.4, 0.7} {
		fa := r.T.Frame(s.S + s.V*d)
		load = max(load, math.Abs(r.throw(&ahead, fa, r.Gravity(fa.P)))/steerPush)
	}
	if load > 0.62 {
		in.Boost = false
	}
	in.Brake = load > 0.85
	if s.ID == 0 {
		return in
	}
	r.rivalLance(s)
	// A little elastic, so the race stays a race.
	gap := s.S - r.Ship[0].S
	base := newPace(s.ID, r.Tier)
	switch {
	case r.Ship[0].Out:
	case gap > 5:
		base *= 0.965
	case gap < -5:
		base *= 1.035
	}
	a.pace += (base - a.pace) * Dt
	return in
}

func newPace(id, tier int) float64 {
	return 0.862 + 0.026*float64(tier) + 0.06*math.Mod(float64(id)/7*3.7, 1)
}

// rivalLance lets a rival shoot the ship just ahead. The player gets a
// warning first, and the beam goes where the player was: move and it misses.
func (r *Race) rivalLance(s *Ship) {
	if s.Wait > 0 || s.Stun > 0 || s.Tether > 0 || r.Over {
		s.aim = 0
		return
	}
	var t *Ship
	for _, o := range r.Ship {
		if o != s && !o.Out && o.Safe <= 0 {
			if d := o.S - s.S; d > 0.5 && d < 4.5 && (t == nil || o.S < t.S) {
				t = o
			}
		}
	}
	if t == nil || s.Flux < 45 {
		s.aim = 0
		return
	}
	if s.aim == 0 {
		// Think about it now and then.
		if s.ai.r.float() > 0.0035*(0.2+s.ai.temper) {
			return
		}
		if t.ID == 0 {
			r.emit(EvWarn, s.ID, 0, 0)
		}
	}
	s.aim += Dt
	if s.aim < 0.75 {
		s.aimX = t.X
		return
	}
	if s.aim < 1.0 {
		return
	}
	s.aim = 0
	s.Flux -= 30
	s.Wait = 4 + 5*s.ai.r.float()
	r.emit(EvLance, s.ID, t.ID, 0)
	if math.Abs(t.X-s.aimX) > 0.2 || t.SlipFor > 0 {
		r.Beams = append(r.Beams, Beam{From: s.ID, To: t.ID, X: s.aimX, S: t.S})
		r.emit(EvMiss, s.ID, t.ID, 0)
		return
	}
	if t.Kit[PartMirror] > 0 && r.r.float() < 0.5*float64(t.Kit[PartMirror]) {
		r.emit(EvReflect, t.ID, s.ID, 0)
		r.strike(t, s, false)
		return
	}
	r.strike(s, t, false)
}

// Bot plays like an attentive person: it decides a few times a second, and
// not perfectly. Skill runs from 0 to 1.
type Bot struct {
	Skill float64
	r     rng
	wait  float64
	in    Input
	err   float64
}

// NewBot makes one.
func NewBot(seed uint64, skill float64) *Bot { return &Bot{Skill: skill, r: rng{seed}} }

// Drive is the bot's input this tick.
func (b *Bot) Drive(r *Race) Input {
	p := r.Ship[0]
	b.wait -= Dt
	once := Input{}
	if b.wait <= 0 {
		b.wait = 0.24 - 0.14*b.Skill
		b.err = (b.r.float()*2 - 1) * (0.7 - 0.45*b.Skill)
		in := r.think(p)
		b.in = Input{Brake: in.Brake, Steer: min(max(in.Steer+b.err, -1), 1), Boost: p.Flux > 70 || p == r.Last() && p.Flux > 10 || b.in.Boost && p.Flux > 35 && p.Flux > 10}
		if in.Brake {
			b.in.Boost = false
		}
		if r.Target >= 0 && p.Flux > 40 && b.r.float() < 0.15 {
			once.Lance = true
		}
		if p == r.Last() && p.Flux > 60 && b.r.float() < 0.1 {
			once.Slip = true
		}
	}
	in := b.in
	in.Lance, in.Slip = once.Lance, once.Slip
	return in
}
