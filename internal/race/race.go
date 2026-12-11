package race

import (
	"math"
	"sort"

	"github.com/vanvonvan/lastlight/internal/lens"
	"github.com/vanvonvan/lastlight/internal/vec"
)

// Dt is one tick.
const Dt = 1.0 / 60

// Ships start each race.
const Ships = 8

// Tuning. Lengths are in horizons, times in seconds.
const (
	cruise     = 4.7 // the speed a ship settles at
	boostBy    = 1.42
	pull       = 24.0 // the hole's gravity
	shipLong   = 0.24
	shipWide   = 0.15
	countdown  = 3.2
	lanceWait  = 0.6
	tetherTime = 1.0
	coil       = 100.0
)

// Kind of event.
type Kind uint8

// What can happen in a tick.
const (
	EvMote Kind = iota
	EvPad
	EvRock
	EvBump
	EvFall    // over the edge; the tether catches
	EvLance   // A shot at B
	EvHit     // the lance landed on B
	EvMiss    // dodged
	EvWarn    // a rival is aiming at the player
	EvSlip    // slip begun
	EvLap     // A began a lap
	EvTaken   // A was swallowed: its tether is cut
	EvFed     // A reached the dark; the hole grows
	EvWreck   // A broke up
	EvCount   // the countdown: N is 3, 2, 1, 0
	EvFinish  // the race is over
	EvPass    // the player gained a place
	EvLost    // the player lost one
	EvBest    // a best lap, in a time trial
	EvReflect // a lance thrown back
	EvNear    // a ship passed close
)

// Event is something that happened, for the sound and the picture.
type Event struct {
	Kind Kind
	A, B int // ships; -1 for none
	N    float64
	P    vec.V
	Bent bool // a lance that went round the hole
}

// Input is what one pilot does in a tick.
type Input struct {
	Steer        float64 // -1 left to 1 right
	Boost, Brake bool
	Lance, Slip  bool
}

// Ship is one racer.
type Ship struct {
	ID    int
	Name  string
	S     float64 // distance gone, lap after lap
	X     float64 // off the middle of the road, to the right
	V, VX float64
	Flux  float64
	Hull  float64
	Out   bool // swallowed or broken
	Place int  // 1 is first; fixed once out
	Kit   Kit
	In    Input

	Stun    float64 // seconds of being dazed
	Tether  float64 // seconds left hanging by the tether
	Safe    float64 // seconds during which nothing hurts
	SlipFor float64
	Wait    float64 // until the lance is ready
	Boosted bool
	Draft   bool
	Grind   int // which edge it scrapes: -1, 0, 1
	Lean    float64
	Pad     float64
	LapAt   float64 // when this lap began
	Best    float64 // best lap

	// Falling, once taken.
	Fall    bool
	P, Vel  vec.V
	FallT   float64
	gone    map[int]int // sparks and rocks used, by lap
	ai      pilot
	aim     float64 // rival: seconds of aiming so far
	aimX    float64
	lastLap int
}

// Beam is a lance in flight, for the picture.
type Beam struct {
	From, To int
	Hit      bool
	Bent     bool
	Age      float64
	X        float64 // where on the road it landed
	S        float64
}

// Race is one race.
type Race struct {
	T       *Track
	Ship    []*Ship // Ship[0] is the player
	Time    float64 // since the start; negative in the countdown
	Mass    float64 // the hole's size
	Eaten   int
	Gate    int // the lap at whose end the last ship is taken
	Over    bool
	Won     bool
	Trial   bool // a time trial: alone, no taking
	Tier    int
	Events  []Event
	Beams   []Beam
	Target  int     // the rival the player's lance would reach, or -1
	Ghosted bool    // reaching it goes round the hole
	Ended   float64 // seconds since the race ended
	Lit     int     // lances the player landed

	r       rng
	mass    float64 // what Mass is growing to
	lastPos int
	lens    lens.Table
	tick    int
	lastCnt int
	Record  []Sample // the player's lap so far, for a ghost
	BestLap []Sample
	BestT   float64
}

// Sample is where a ship was, for ghosts.
type Sample struct {
	S float32 `json:"s"`
	X float32 `json:"x"`
}

// RivalNames are the other seven.
var RivalNames = [Ships]string{"You", "Osei", "Marlow", "Ines", "Tamsin", "Kestrel", "Yun", "Brandt"}

// New sets up a race: the player and seven rivals, harder with each tier.
func New(t *Track, seed uint64, tier int, kit Kit) *Race {
	r := &Race{T: t, Time: -countdown, Mass: 1, mass: 1, Gate: 1, r: rng{seed ^ 0xabcdef}, Target: -1, Tier: tier, lastCnt: 9, lastPos: 5}
	order := []int{5, 1, 2, 3, 0, 4, 6, 7} // the player starts fifth
	for id := range Ships {
		s := &Ship{ID: id, Name: RivalNames[id], Hull: 100, Flux: 35, gone: map[int]int{}, Kit: Kit{}}
		for pos, who := range order {
			if who == id {
				s.S = -0.4 - float64(pos)*0.42
				s.X = []float64{-0.25, 0.25}[pos%2]
				s.Place = pos + 1
			}
		}
		if id == 0 {
			s.Kit = kit
			s.Hull = kit.MaxHull()
		}
		s.ai = newPilot(&r.r, id, tier)
		r.Ship = append(r.Ship, s)
	}
	r.lastPos = r.Ship[0].Place
	return r
}

// NewTrial sets up a time trial.
func NewTrial(t *Track) *Race {
	r := New(t, 1, 0, Kit{})
	r.Trial = true
	r.Ship = r.Ship[:1]
	r.Ship[0].S, r.Ship[0].X, r.Ship[0].Place = -0.6, 0, 1
	return r
}

// Pos is where a ship is in space, just above the road.
func (r *Race) Pos(s *Ship) vec.V {
	if s.Fall {
		return s.P
	}
	return r.T.Frame(s.S).At(s.X, 0.09)
}

// Alive counts the ships still racing.
func (r *Race) Alive() int {
	n := 0
	for _, s := range r.Ship {
		if !s.Out {
			n++
		}
	}
	return n
}

// Last is the ship that would be taken now, or nil.
func (r *Race) Last() *Ship {
	var l *Ship
	for _, s := range r.Ship {
		if !s.Out && (l == nil || s.S < l.S) {
			l = s
		}
	}
	return l
}

// Lap is the lap a ship is on, from 1.
func (r *Race) Lap(s *Ship) int { return max(1, int(math.Floor(s.S/r.T.Length))+1) }

func (r *Race) emit(k Kind, a, b int, n float64) {
	e := Event{Kind: k, A: a, B: b, N: n}
	if a >= 0 && a < len(r.Ship) {
		e.P = r.Pos(r.Ship[a])
	}
	r.Events = append(r.Events, e)
}

// Step plays one tick.
func (r *Race) Step(in Input) {
	r.Events = r.Events[:0]
	r.tick++
	r.Time += Dt
	r.Mass += (r.mass - r.Mass) * 1.6 * Dt
	keep := r.Beams[:0]
	for _, b := range r.Beams {
		b.Age += Dt
		if b.Age < 0.5 {
			keep = append(keep, b)
		}
	}
	r.Beams = keep
	if r.Time < 0 {
		if n := int(math.Ceil(-r.Time)); n != r.lastCnt && n <= 3 {
			r.lastCnt = n
			r.emit(EvCount, -1, -1, float64(n))
		}
		return
	}
	if r.lastCnt != 0 {
		r.lastCnt = 0
		r.emit(EvCount, -1, -1, 0)
	}
	if r.Over {
		r.Ended += Dt
	}
	p := r.Ship[0]
	slow := 1.0
	if p.SlipFor > 0 && !p.Out {
		slow = 0.38
	}
	for i, s := range r.Ship {
		dt := Dt
		if i > 0 {
			dt *= slow
		}
		if s.Out {
			r.falling(s, dt)
			continue
		}
		if i == 0 {
			s.In = in
			if r.Over {
				s.In = r.think(s) // the pilot coasts on after a win
				s.In.Lance, s.In.Slip = false, false
			}
		} else {
			s.In = r.think(s)
		}
		r.drive(s, dt)
	}
	r.collide()
	if !r.Trial {
		if r.tick%4 == 0 {
			r.aimPlayer()
		}
		r.places()
		r.take()
	} else {
		r.trialTick()
	}
}

// Gravity is the hole's pull at a point.
func (r *Race) Gravity(p vec.V) vec.V {
	d := max(p.Len(), 1)
	return p.Mul(-pull * r.Mass / (d * d * d))
}

// drive moves one ship.
func (r *Race) drive(s *Ship, dt float64) {
	f := r.T.Frame(s.S)
	tick := func(v *float64) { *v = max(0, *v-dt) }
	tick(&s.Stun)
	tick(&s.Safe)
	tick(&s.SlipFor)
	tick(&s.Wait)
	tick(&s.Pad)
	if s.Tether > 0 {
		s.Tether -= dt
		s.V += (cruise*0.4 - s.V) * 4 * dt
		s.X += (0 - s.X) * 4 * dt
		s.VX, s.Grind, s.Boosted = 0, 0, false
		s.Lean += (0 - s.Lean) * 5 * dt
		s.S += s.V * dt
		r.onLap(s)
		return
	}
	g := r.Gravity(f.At(s.X, 0))
	in := s.In
	// Forward.
	dist := f.P.Len() / r.Mass
	fill := 0.0
	if dist < 6.5 {
		fill = 15 * math.Pow(3.5/max(dist, 2), 2) * (1 + 0.6*float64(s.Kit[PartSiphon]))
	}
	s.Draft = false
	reach := 1.7 + 0.9*float64(s.Kit[PartDrafter])
	for _, o := range r.Ship {
		if o != s && !o.Out {
			d := o.S - s.S
			if d > 0.25 && d < reach && math.Abs(o.X-s.X) < 0.2 {
				s.Draft = true
			}
		}
	}
	if s.Draft {
		fill += 7
	}
	s.Flux = min(s.Kit.MaxFlux(), s.Flux+fill*dt)
	want, k := cruise, 1.1
	if s.ID > 0 {
		want *= s.ai.pace
	}
	if s.Draft {
		want *= 1.06 + 0.04*float64(s.Kit[PartDrafter])
	}
	if s.Pad > 0 {
		want, k = want*1.3, 3
	}
	s.Boosted = false
	if in.Boost && s.Flux > 0 && s.Stun <= 0 {
		s.Boosted = true
		cost := 27 * math.Pow(0.75, float64(s.Kit[PartColdBurn]))
		s.Flux = max(0, s.Flux-cost*dt)
		want, k = want*(boostBy+0.09*float64(s.Kit[PartOverburn])), 2.4
	}
	if in.Brake {
		want, k = want*0.55, 2
	}
	if s.V > want && !in.Brake {
		k *= 0.45 // speed won from a dive lasts a while
	}
	s.V += (want - s.V) * k * dt
	along := g.Dot(f.T)
	if along > 0 {
		along *= 1 + 0.35*float64(s.Kit[PartOberth])
	}
	s.V += along * dt
	s.V = min(max(s.V, 0.5), 11)
	// Sideways: the stick, the hole, and the throw of the bend, which grows
	// with the square of the speed.
	push := steerPush * (1 + 0.2*float64(s.Kit[PartKeel]))
	if in.Brake {
		push *= 1.35
	}
	if s.Stun > 0 {
		push *= 0.5
	}
	side := r.throw(s, f, g)
	a := in.Steer*push + side - s.VX*steerDrag
	// The edge slows a ship that scrapes it, and hardly holds it.
	s.Grind = 0
	if over := math.Abs(s.X) - Half*0.9; over > 0 {
		dir := math.Copysign(1, s.X)
		a -= dir * rail * over
		s.Grind = int(dir)
		s.V -= s.V * 0.5 * dt
	}
	s.VX += a * dt
	s.X += s.VX * dt
	s.S += s.V * dt
	lean := s.VX/2.2 + f.Bend*s.V*0.06
	s.Lean += (lean - s.Lean) * 9 * dt
	if s.Kit[PartMender] > 0 {
		s.Hull = min(s.Kit.MaxHull(), s.Hull+1.4*float64(s.Kit[PartMender])*dt)
	}
	if math.Abs(s.X) > Half+0.13 {
		r.fellOff(s)
	}
	r.pick(s)
	if in.Lance && s.ID == 0 {
		r.fire(s)
	}
	if in.Slip && s.ID == 0 {
		if cost := 45.0; s.Flux >= cost && s.SlipFor <= 0 && !r.Trial {
			s.Flux -= cost
			s.SlipFor = 2.2 + float64(s.Kit[PartLongSecond])
			r.emit(EvSlip, 0, -1, 0)
		}
	}
	r.onLap(s)
}

func (r *Race) onLap(s *Ship) {
	if l := int(math.Floor(s.S / r.T.Length)); l > s.lastLap {
		s.lastLap = l
		lap := r.Time - s.LapAt
		s.LapAt = r.Time
		if s.Best == 0 || lap < s.Best {
			s.Best = lap
		}
		r.emit(EvLap, s.ID, -1, lap)
	}
}

func (r *Race) fellOff(s *Ship) {
	r.emit(EvFall, s.ID, -1, 0)
	s.Tether, s.Safe = tetherTime, tetherTime+1.2
	s.X = math.Copysign(Half+0.1, s.X)
	s.VX = 0
	s.V *= 0.45
	if s.Kit[PartTether] == 0 {
		r.hurt(s, 14)
	}
}

// hurt takes hull, and breaks a ship with none left.
func (r *Race) hurt(s *Ship, n float64) {
	if s.ID > 0 {
		n *= 0.7
	}
	if r.Trial || r.Over {
		return
	}
	s.Hull -= n
	if s.Hull <= 0 && !s.Out {
		s.Hull = 0
		r.emit(EvWreck, s.ID, -1, 0)
		r.out(s)
	}
}

// out takes a ship from the race and starts its fall.
func (r *Race) out(s *Ship) {
	f := r.T.Frame(s.S)
	s.P = f.At(s.X, 0.09)
	s.Vel = f.T.Mul(s.V * 0.6)
	s.Place = r.Alive()
	s.Out, s.Fall = true, true
	s.Boosted, s.Grind, s.Tether = false, 0, 0
	if s.ID == 0 && !r.Over {
		r.Over = true
		r.emit(EvFinish, 0, -1, float64(s.Place))
	}
	if r.Alive() == 1 && !r.Over {
		r.Over, r.Won = true, true
		r.Ship[0].Place = 1
		r.emit(EvFinish, 0, -1, 1)
	}
}

// falling moves a swallowed ship down to the dark.
func (r *Race) falling(s *Ship, dt float64) {
	if !s.Fall {
		return
	}
	s.FallT += dt
	d := s.P.Len()
	in := s.P.Unit().Mul(-1)
	s.Vel = s.Vel.Add(in.Mul((9 + 60*r.Mass/max(d, 1)) * dt * min(1, s.FallT)))
	s.Vel = s.Vel.Sub(s.Vel.Mul(0.8 * dt))
	s.P = s.P.Add(s.Vel.Mul(dt))
	if s.P.Len() < 1.15*r.Mass || s.FallT > 8 {
		s.Fall = false
		r.Eaten++
		r.mass += 0.1
		r.emit(EvFed, s.ID, -1, 0)
		if r.Ship[0].Kit[PartHarvest] > 0 && !r.Ship[0].Out {
			p := r.Ship[0]
			p.Flux = min(p.Kit.MaxFlux(), p.Flux+40*float64(p.Kit[PartHarvest]))
		}
	}
}

// pick lets a ship take what is on the road.
func (r *Race) pick(s *Ship) {
	lap := r.Lap(s)
	used := func(id int) bool { return s.gone[id] == lap }
	for i, m := range r.T.Motes {
		if d := r.T.Along(s.S, m.S); math.Abs(d) < 0.16 && math.Abs(m.X-s.X) < 0.17 && !used(i) {
			s.gone[i] = lap
			s.Flux = min(s.Kit.MaxFlux(), s.Flux+5)
			r.emit(EvMote, s.ID, -1, float64(i))
		}
	}
	for i, p := range r.T.Pads {
		id := 1000 + i
		if d := r.T.Along(s.S, p.S); math.Abs(d) < 0.2 && math.Abs(p.X-s.X) < 0.2 && !used(id) {
			s.gone[id] = lap
			s.Pad = 0.8
			s.V += 1.1
			r.emit(EvPad, s.ID, -1, 0)
		}
	}
	for i, k := range r.T.Rocks {
		id := 2000 + i
		if !r.RockHere(i, s) {
			continue
		}
		d := r.T.Along(s.S, k.S)
		if math.Abs(d) < 0.17 && math.Abs(k.X-s.X) < 0.2 {
			s.gone[id] = lap
			if s.Safe > 0 {
				continue
			}
			s.V *= 0.55
			s.VX += math.Copysign(1.2, s.X-k.X)
			n := 11.0
			if s.Kit[PartPlating] > 0 {
				n /= 2
			}
			r.emit(EvRock, s.ID, -1, float64(i))
			s.Safe = 0.6
			r.hurt(s, n)
			if s.Out {
				return
			}
		} else if d > -0.25 && d < -0.17 && math.Abs(k.X-s.X) < 0.36 && s.ID == 0 {
			s.gone[id] = lap
			r.emit(EvNear, s.ID, -1, 0)
		}
	}
}

// RockHere reports whether rock i is in the way of s on its lap.
func (r *Race) RockHere(i int, s *Ship) bool {
	if r.Trial {
		return false
	}
	lap := r.Lap(s)
	return lap > r.T.Rocks[i].Lap && s.gone[2000+i] != lap
}

// MoteHere reports whether spark i is still there for s.
func (r *Race) MoteHere(i int, s *Ship) bool { return s.gone[i] != r.Lap(s) }

// collide keeps ships out of each other.
func (r *Race) collide() {
	for i, a := range r.Ship {
		if a.Out || a.Tether > 0 {
			continue
		}
		for _, b := range r.Ship[i+1:] {
			if b.Out || b.Tether > 0 {
				continue
			}
			ds, dx := b.S-a.S, b.X-a.X
			if math.Abs(ds) > shipLong || math.Abs(dx) > shipWide {
				continue
			}
			dir := math.Copysign(1, dx)
			rel := math.Abs(a.VX-b.VX) + math.Abs(a.V-b.V)
			need := (shipWide - math.Abs(dx)) / 2
			a.X -= dir * need
			b.X += dir * need
			a.VX, b.VX = b.VX*0.6-dir*0.5, a.VX*0.6+dir*0.5
			if ds > 0 && a.V > b.V || ds < 0 && b.V > a.V {
				a.V, b.V = a.V+(b.V-a.V)*0.6, b.V+(a.V-b.V)*0.6
			}
			if rel > 1.2 && (a.Safe <= 0 || b.Safe <= 0) {
				r.emit(EvBump, a.ID, b.ID, rel)
				if a.Safe <= 0 {
					a.Safe = 0.5
					r.hurt(a, min(2, rel*0.4))
				}
				if b.Safe <= 0 {
					b.Safe = 0.5
					r.hurt(b, min(2, rel*0.4))
				}
			}
		}
	}
}

// Sees is the way light from a point reaches an observer: the direction it
// arrives from, by the straight way round or as a ghost.
func (r *Race) sees(from vec.V, p vec.V, ghost bool) (vec.V, bool) {
	o := from.Unit()
	d := p.Len()
	cos := min(max(o.Dot(p)/d, -1), 1)
	phi := math.Acos(cos)
	side := p.Sub(o.Mul(o.Dot(p))).Unit()
	if ghost {
		phi = 2*math.Pi - phi
		side = side.Mul(-1)
	}
	a, ok := r.lens.Sight(d/r.Mass, phi)
	if !ok {
		return vec.V{}, false
	}
	return o.Mul(-math.Cos(a)).Add(side.Mul(math.Sin(a))), true
}

// lookIn is the most the view turns toward the hole. Much more, and the
// camera is plainly beside the ship instead of behind it.
var lookIn = 0.05

// Facing is the way a ship's pilot looks: along the road, turned a little
// toward the hole.
func (r *Race) Facing(s *Ship) vec.V {
	f := r.T.Frame(s.S)
	ahead := r.T.Frame(s.S+1.4).At(s.X*0.8, 0).Sub(f.At(s.X, 0.2)).Unit()
	hole := f.P.Mul(-1).Unit()
	// Turn toward the hole by part of the way, unless it is behind.
	ang := math.Acos(min(max(ahead.Dot(hole), -1), 1))
	turn := min(0.45*ang, lookIn) * min(1, max(0, (2.5-ang)/0.6))
	side := hole.Sub(ahead.Mul(ahead.Dot(hole))).Unit()
	return ahead.Mul(math.Cos(turn)).Add(side.Mul(math.Sin(turn)))
}

// aimPlayer finds the rival the player's lance would reach: the one seen
// nearest the middle of the view. Light carries the lance, so whatever can
// be seen can be hit, even behind the hole.
func (r *Race) aimPlayer() {
	p := r.Ship[0]
	r.Target = -1
	if p.Out || r.Over {
		return
	}
	eye := r.Pos(p)
	r.lens.Fill(eye.Len() / r.Mass)
	look := r.Facing(p)
	road := r.T.Frame(p.S+1.5).At(p.X, 0.09).Sub(eye).Unit()
	best := 0.66 // most of the picture's half width, and a little less than the cone
	for _, o := range r.Ship[1:] {
		if o.Out || o.Safe > 0 {
			continue
		}
		at := r.Pos(o)
		for g := range 2 {
			dir, ok := at.Sub(eye).Unit(), true
			d := at.Dist(eye)
			if g == 1 && d < 4 {
				continue // its ghost is no use when it is right here
			}
			if g == 1 || d > 2 {
				dir, ok = r.sees(eye, at, g == 1)
			}
			if !ok {
				continue
			}
			ang := math.Acos(min(1, max(dir.Dot(look), dir.Dot(road))))
			if ang > 0.62 {
				continue
			}
			score := ang + d*0.012 + float64(g)*0.1
			if o.S < p.S {
				score += 0.15
			}
			if score < best {
				best, r.Target, r.Ghosted = score, o.ID, g == 1
			}
		}
	}
}

// LanceCost is what a shot takes from the coil.
func (s *Ship) LanceCost() float64 { return max(10, 30-9*float64(s.Kit[PartIris])) }

func (r *Race) fire(s *Ship) {
	if r.Target < 0 || s.Wait > 0 || s.Flux < s.LanceCost() || r.Trial {
		return
	}
	s.Flux -= s.LanceCost()
	s.Wait = lanceWait
	r.emit(EvLance, 0, r.Target, 0)
	t := r.Ship[r.Target]
	r.strike(s, t, r.Ghosted)
	for range s.Kit[PartPrism] {
		// The prism splits the beam to the next ship near the first.
		var next *Ship
		for _, o := range r.Ship[1:] {
			if !o.Out && o != t && o.Safe <= 0 && (next == nil || math.Abs(o.S-t.S) < math.Abs(next.S-t.S)) {
				next = o
			}
		}
		if next == nil || math.Abs(next.S-t.S) > 8 {
			break
		}
		r.strike(s, next, false)
		t = next
	}
}

// strike lands a lance on t.
func (r *Race) strike(s, t *Ship, ghost bool) {
	a, b := r.Pos(s), r.Pos(t)
	bent := ghost || a.Unit().Dot(b.Unit()) < -0.2
	r.Beams = append(r.Beams, Beam{From: s.ID, To: t.ID, Hit: true, Bent: ghost, X: t.X, S: t.S})
	r.emit(EvHit, s.ID, t.ID, 0)
	r.Events[len(r.Events)-1].Bent = bent
	t.Stun, t.Safe = 1.1, 1.4
	t.V *= 0.42
	t.VX += (r.r.float() - 0.5) * 2.5
	if n := s.Kit[PartThief]; n > 0 {
		s.Flux = min(s.Kit.MaxFlux(), s.Flux+18*float64(n))
	}
	if s.ID == 0 {
		r.Lit++
		if bent {
			s.Flux = min(s.Kit.MaxFlux(), s.Flux+10)
		}
	}
	r.hurt(t, 13)
}

// places ranks the ships.
func (r *Race) places() {
	if r.Over {
		return
	}
	live := make([]*Ship, 0, Ships)
	for _, s := range r.Ship {
		if !s.Out {
			live = append(live, s)
		}
	}
	sort.SliceStable(live, func(i, j int) bool { return live[i].S > live[j].S })
	for i, s := range live {
		s.Place = i + 1
	}
	if p := r.Ship[0].Place; p != r.lastPos {
		if p < r.lastPos {
			r.emit(EvPass, 0, -1, float64(p))
		} else {
			r.emit(EvLost, 0, -1, float64(p))
		}
		r.lastPos = p
	}
}

// take cuts the last ship's tether once every other has finished the lap.
func (r *Race) take() {
	if r.Over {
		return
	}
	line := float64(r.Gate) * r.T.Length
	in, n := 0, 0
	for _, s := range r.Ship {
		if !s.Out {
			n++
			if s.S >= line {
				in++
			}
		}
	}
	if n < 2 || in < n-1 {
		return
	}
	r.Gate++
	l := r.Last()
	for _, s := range r.Ship {
		s.Hull = min(s.Kit.MaxHull(), s.Hull+8) // each lap survived, a little repair
	}
	r.emit(EvTaken, l.ID, -1, 0)
	r.out(l)
}

// ToSafety is how far the player is ahead of the last ship (positive), or,
// when last, behind the next one (negative).
func (r *Race) ToSafety() float64 {
	p := r.Ship[0]
	l := r.Last()
	if l == nil {
		return 0
	}
	if l != p {
		return p.S - l.S
	}
	next := math.Inf(1)
	for _, s := range r.Ship[1:] {
		if !s.Out {
			next = min(next, s.S)
		}
	}
	return p.S - next
}

const sampleEvery = 4

// trialTick records the lap, for the ghost.
func (r *Race) trialTick() {
	p := r.Ship[0]
	for _, e := range r.Events {
		if e.Kind == EvLap {
			if r.Lap(p) > 2 || e.N > 5 {
				if r.BestT == 0 || e.N < r.BestT {
					r.BestT = e.N
					r.BestLap = append([]Sample(nil), r.Record...)
					r.emit(EvBest, 0, -1, e.N)
				}
			}
			r.Record = r.Record[:0]
		}
	}
	if r.tick%sampleEvery == 0 && p.S >= 0 {
		r.Record = append(r.Record, Sample{float32(math.Mod(p.S, r.T.Length)), float32(p.X)})
	}
}

// GhostAt is where a recorded lap was, t seconds in.
func GhostAt(g []Sample, t float64) (s, x float64, ok bool) {
	k := t / (sampleEvery * Dt)
	i := int(k)
	if i < 0 || i+1 >= len(g) {
		return 0, 0, false
	}
	f := k - float64(i)
	a, b := g[i], g[i+1]
	if b.S < a.S {
		return float64(b.S), float64(b.X), true
	}
	return float64(a.S) + float64(b.S-a.S)*f, float64(a.X) + float64(b.X-a.X)*f, true
}

// How a ship holds the road. There is no rail: a pilot who does nothing is
// thrown off within seconds.
const (
	steerPush = 10.0
	steerDrag = 4.0
	swing     = 0.9 // how much of a bend's throw the hover lets through
	hold      = 1.2 // the most a bend can throw, beside the stick's push
	rail      = 0.5 // the edge hardly holds a ship
)

// throw is the sideways push of the hole and of the bend.
func (r *Race) throw(s *Ship, f Frame, g vec.V) float64 {
	lim := steerPush * hold
	return lim * math.Tanh((g.Dot(f.R)*0.3-s.V*s.V*f.Bend*swing)/lim)
}
