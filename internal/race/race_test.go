package race

import (
	"fmt"
	"math"
	"os"
	"testing"

	"github.com/vanvonvan/lastlight/internal/vec"
)

func play(t *testing.T, r *Race, b *Bot, limit float64) {
	t.Helper()
	for !r.Over {
		r.Step(b.Drive(r))
		if r.Time > limit {
			t.Fatalf("still racing after %v s", limit)
		}
		for _, s := range r.Ship {
			if s.S != s.S || s.X != s.X || s.V != s.V || s.P.X != s.P.X {
				t.Fatalf("%s is nowhere", s.Name)
			}
		}
	}
}

func allCircuits() []Circuit {
	cs := append([]Circuit{}, Circuits...)
	for i := range 40 {
		cs = append(cs, Generated(uint64(i)))
	}
	return cs
}

// Every road is smooth, closed, clear of the hole, and never meets itself.
func TestRoads(t *testing.T) {
	for _, c := range allCircuits() {
		tr := NewTrack(c, 1)
		sharp, near, gap := 0.0, 99.0, 99.0
		for i := range samples {
			a, b := tr.frames[i], tr.frames[(i+1)%samples]
			if a.T.Dot(b.T) < 0.97 {
				t.Fatalf("%s: a kink at %d", c.Name, i)
			}
			if a.P.Dist(b.P) > tr.step*1.6 {
				t.Fatalf("%s: a jump at %d", c.Name, i)
			}
			if math.Abs(a.R.Dot(a.T)) > 1e-6 || math.Abs(a.U.Dot(a.R)) > 1e-6 {
				t.Fatalf("%s: frame not square at %d", c.Name, i)
			}
			if a.U.Z < 0 {
				t.Fatalf("%s: upside down at %d", c.Name, i)
			}
			sharp = max(sharp, math.Abs(a.Bend))
			near = min(near, a.P.Len())
			for j := i + 90; j < samples && j < i+samples-90; j += 4 {
				gap = min(gap, a.P.Dist(tr.frames[j].P))
			}
		}
		t.Logf("%-12s %d/%d length %5.1f nearest %.2f sharpest %.2f closest pass %.2f", c.Name, c.Dives, c.Turns, tr.Length, near, sharp, gap)
		if near < 2.4 {
			t.Errorf("%s: too near the hole: %.2f", c.Name, near)
		}
		if sharp > 1.15 {
			t.Errorf("%s: too sharp a bend: %.2f", c.Name, sharp)
		}
		if gap < 0.5 {
			t.Errorf("%s: the road meets itself: %.2f", c.Name, gap)
		}
		if tr.Length < 45 || tr.Length > 190 {
			t.Errorf("%s: length %.0f", c.Name, tr.Length)
		}
	}
}

func TestSameSeedSameRace(t *testing.T) {
	end := func() string {
		r := New(NewTrack(Circuits[1], 5), 5, 1, Kit{})
		play(t, r, NewBot(1, 0.6), 600)
		return fmt.Sprint(r.Time, r.Ship[0].Place, r.Ship[3].S)
	}
	if a, b := end(), end(); a != b {
		t.Fatalf("%s and then %s", a, b)
	}
}

func TestOneTakenEachLap(t *testing.T) {
	taken := 0
	for seed := range uint64(3) {
		r := New(NewTrack(Circuits[0], seed), seed, 0, Kit{})
		b := NewBot(3, 1)
		last := 1.0
		for !r.Over && r.Time < 600 {
			r.Step(b.Drive(r))
			for _, e := range r.Events {
				switch e.Kind {
				case EvTaken:
					taken++
					if s := r.Ship[e.A]; s.Place != r.Alive()+1 {
						t.Errorf("taken in place %d with %d left", s.Place, r.Alive())
					}
				case EvFed:
					if r.mass <= last {
						t.Error("the hole did not grow")
					}
					last = r.mass
				}
			}
		}
	}
	if taken < 6 {
		t.Fatalf("only %d taken", taken)
	}
}

func fresh() *Race {
	r := New(NewTrack(Circuits[0], 1), 1, 0, Kit{})
	for r.Time < 0 {
		r.Step(Input{})
	}
	return r
}

func TestLastIsSwallowedAndPlayerLoses(t *testing.T) {
	r := fresh()
	for i, s := range r.Ship {
		s.S = r.T.Length + 1
		if i == 0 {
			s.S = r.T.Length - 3
		}
	}
	r.Step(Input{})
	if !r.Over || r.Won || !r.Ship[0].Out || r.Ship[0].Place != 8 {
		t.Fatalf("over %v won %v place %d", r.Over, r.Won, r.Ship[0].Place)
	}
	for range 600 {
		r.Step(Input{})
	}
	if r.Ship[0].Fall || r.Eaten < 1 || r.Mass < 1.05 {
		t.Fatalf("never reached the dark: eaten %d", r.Eaten)
	}
}

func TestLastOneLeftWins(t *testing.T) {
	r := fresh()
	for _, s := range r.Ship[1:] {
		r.hurt(s, 1000)
	}
	if !r.Over || !r.Won || r.Ship[0].Place != 1 {
		t.Fatal("seven wrecks should be a win")
	}
}

func TestBoostIsFasterAndCosts(t *testing.T) {
	run := func(in Input) (float64, float64) {
		r := NewTrial(NewTrack(Circuits[0], 1))
		for r.Time < 2 {
			r.Step(in)
		}
		return r.Ship[0].S, r.Ship[0].Flux
	}
	s0, f0 := run(Input{})
	s1, f1 := run(Input{Boost: true})
	if s1 <= s0*1.1 || f1 >= f0 {
		t.Fatalf("boost went %.1f for %.1f flux, cruising %.1f and %.1f", s1, f1, s0, f0)
	}
}

func TestSteeringAndTheEdge(t *testing.T) {
	r := fresh()
	p := r.Ship[0]
	for range 12 {
		r.Step(Input{Steer: 1})
	}
	if p.VX <= 0.3 {
		t.Fatalf("steering right gives %.2f", p.VX)
	}
	fell := false
	for range 240 {
		r.Step(Input{Steer: 1})
		for _, e := range r.Events {
			fell = fell || e.Kind == EvFall && e.A == 0
		}
	}
	if !fell || p.Hull >= 100 {
		t.Fatal("held hard over the edge and nothing happened")
	}
}

// Nothing pulls the ship over while the pilot holds the middle.
func TestAnAttentivePilotStaysOn(t *testing.T) {
	for _, c := range Circuits {
		r := NewTrial(NewTrack(c, 1))
		b := NewBot(1, 1)
		falls := 0
		for r.Time < 60 {
			r.Step(b.Drive(r))
			for _, e := range r.Events {
				if e.Kind == EvFall {
					falls++
				}
			}
		}
		if falls > 1 {
			t.Errorf("%s: fell %d times in a minute", c.Name, falls)
		}
	}
}

// The road doesn't steer for anyone: hands off, a ship soon goes over, on
// every circuit and all the way round.
func TestHandsOffFallsOff(t *testing.T) {
	for _, c := range Circuits {
		r := NewTrial(NewTrack(c, 1))
		falls, last, longest := 0, 0.0, 0.0
		for r.Time < 60 {
			r.Step(Input{})
			for _, e := range r.Events {
				if e.Kind == EvFall {
					falls++
					longest = max(longest, r.Time-last)
					last = r.Time
				}
			}
		}
		if falls < 12 || longest > 8 {
			t.Errorf("%s: hands off, %d falls in a minute and %.1f seconds without one", c.Name, falls, longest)
		}
	}
}

func TestLanceHitsWhatIsSeen(t *testing.T) {
	r := fresh()
	p := r.Ship[0]
	for _, s := range r.Ship[1:] {
		s.S = p.S - 20
		s.Safe = 0
	}
	o := r.Ship[3]
	o.S, o.X = p.S+2, p.X
	p.Flux = 100
	for range 6 {
		r.Step(Input{})
	}
	if r.Target != 3 {
		t.Fatalf("aiming at %d", r.Target)
	}
	v := o.V
	r.Step(Input{Lance: true})
	if o.Stun <= 0 || o.V > v*0.6 || p.Flux > 75 || r.Lit != 1 || len(r.Beams) != 1 {
		t.Fatalf("stun %.1f speed %.1f flux %.0f", o.Stun, o.V, p.Flux)
	}
	r.Step(Input{Lance: true})
	if r.Lit != 1 {
		t.Error("fired again at once")
	}
}

// A ship behind the hole can be seen, and hit, round its edge.
func TestLanceBendsRoundTheHole(t *testing.T) {
	r := fresh()
	hits := 0
	p := r.Ship[0]
	for s := 0.0; s < r.T.Length; s += 0.5 {
		for _, o := range r.Ship[1:] {
			o.S = 5000
			o.Safe = 9
		}
		p.S = s
		p.X = 0
		eye := r.Pos(p)
		o := r.Ship[1]
		for d := 5.0; d < r.T.Length-5; d += 1 {
			o.S, o.Safe = s+d, 0
			// Hidden, were light straight?
			to := r.Pos(o).Sub(eye)
			near := eye.Add(to.Mul(min(1, max(0, -eye.Dot(to)/to.Dot(to))))).Len()
			if near > 1 {
				continue
			}
			r.aimPlayer()
			if r.Target == 1 {
				hits++
			}
		}
	}
	if hits == 0 {
		t.Fatal("never saw a ship behind the hole")
	}
	t.Logf("%d sights of ships behind the hole", hits)
}

func TestRivalsLanceCanBeDodged(t *testing.T) {
	r := fresh()
	p, o := r.Ship[0], r.Ship[2]
	setup := func() {
		o.S, o.Flux, o.Wait, o.Stun, o.Tether = p.S-2, 90, 0, 0, 0
		o.aim, o.aimX = 0.99, p.X
		p.Safe = 0
	}
	for _, s := range r.Ship[3:] {
		s.S = p.S - 30
	}
	r.Ship[1].S = p.S - 30
	setup()
	r.rivalLance(o)
	if p.Stun <= 0 {
		t.Fatal("sitting still was not hit")
	}
	p.Stun = 0
	setup()
	p.X += 0.3
	r.rivalLance(o)
	if p.Stun > 0 {
		t.Fatal("a dodge was hit")
	}
}

func TestSlipSlowsTheOthers(t *testing.T) {
	r := fresh()
	p := r.Ship[0]
	p.Flux = 100
	r.Step(Input{Slip: true})
	if p.SlipFor <= 0 || p.Flux > 60 {
		t.Fatal("slip did not start")
	}
	a, b := p.S, r.Ship[2].S
	for range 30 {
		r.Step(Input{})
	}
	if (r.Ship[2].S-b)*1.6 > p.S-a {
		t.Fatal("the others were not slowed")
	}
}

func TestTrialKeepsTheBestLap(t *testing.T) {
	r := NewTrial(NewTrack(Circuits[0], 1))
	b := NewBot(1, 1)
	for r.Time < 70 {
		r.Step(b.Drive(r))
	}
	if r.BestT == 0 || len(r.BestLap) < 50 {
		t.Fatalf("best %.1f, %d samples", r.BestT, len(r.BestLap))
	}
	s, _, ok := GhostAt(r.BestLap, r.BestT/2)
	if !ok || s < r.T.Length*0.2 || s > r.T.Length*0.8 {
		t.Fatalf("half way round the ghost is at %.0f of %.0f", s, r.T.Length)
	}
	if _, _, ok := GhostAt(r.BestLap, 999); ok {
		t.Error("the ghost goes on past its lap")
	}
}

func TestSeason(t *testing.T) {
	s := NewSeason(4)
	s.Finish(4, 0)
	if s.Round != 1 || s.Done || s.Offer[0] == s.Offer[1] || s.Offer[1] == s.Offer[2] {
		t.Fatalf("after a pass: %+v", s)
	}
	s.Choose(1)
	s.Choose(7)
	n := 0
	for _, k := range s.Kit {
		n += k
	}
	if n != 1 {
		t.Fatalf("%d parts", n)
	}
	s.Finish(8, 0)
	if s.Round != 1 || s.Lives != 2 || s.Done {
		t.Fatalf("after a fail: %+v", s)
	}
	for !s.Done {
		s.Finish(1, 3)
		s.Choose(0)
	}
	if !s.Won || s.Score < 500 {
		t.Fatalf("at the end: %+v", s)
	}
	l := NewSeason(4)
	l.Finish(8, 0)
	l.Finish(8, 0)
	l.Finish(8, 0)
	if !l.Done || l.Won {
		t.Fatal("three failures should end it")
	}
}

func TestPartsDoSomething(t *testing.T) {
	if (Kit{}).MaxFlux() != 100 || (Kit{PartCoil: 2}).MaxFlux() != 170 || (Kit{PartPlating: 1}).MaxHull() != 135 {
		t.Fatal("kit sums")
	}
	for p, i := range Parts {
		if i.Name == "" || i.What == "" || i.Max < 1 {
			t.Errorf("part %d is not described", p)
		}
	}
	r := fresh()
	r.Ship[0].Kit[PartHarvest] = 1
	r.Ship[0].Flux = 10
	o := r.Ship[4]
	o.Out, o.Fall = true, true
	o.P = vec.V{X: 0.5}
	r.falling(o, Dt)
	if r.Ship[0].Flux != 50 {
		t.Errorf("harvest left %.0f flux", r.Ship[0].Flux)
	}
}

// LASTLIGHT_BALANCE=0.6 plays races with a bot of that skill.
func TestBalance(t *testing.T) {
	v := os.Getenv("LASTLIGHT_BALANCE")
	if v == "" {
		t.Skip("set LASTLIGHT_BALANCE to a skill from 0 to 1")
	}
	var skill float64
	fmt.Sscan(v, &skill)
	for tier, c := range Circuits {
		var places [9]int
		pass, falls, rocks, shots, passes, rivalFalls, wrecks, grind := 0, 0, 0, 0, 0, 0, 0, 0
		secs, lap := 0.0, 0.0
		const n = 12
		for k := range n {
			seed := uint64(k*31 + tier)
			r := New(NewTrack(c, seed), seed, tier, Kit{PartKeel: min(tier, 1), PartSiphon: min(1, tier/2)})
			b := NewBot(seed, skill)
			for !r.Over && r.Time < 500 {
				r.Step(b.Drive(r))
				if r.Ship[0].Grind != 0 {
					grind++
				}
				for _, e := range r.Events {
					switch e.Kind {
					case EvFall:
						if e.A == 0 {
							falls++
						} else {
							rivalFalls++
						}
					case EvRock:
						if e.A == 0 {
							rocks++
						}
					case EvHit:
						if e.B == 0 {
							shots++
						}
					case EvPass:
						passes++
					case EvWreck:
						wrecks++
					}
				}
			}
			places[r.Ship[0].Place]++
			if r.Ship[0].Place <= Need[tier] {
				pass++
			}
			secs += r.Time
			lap += r.Ship[0].Best
		}
		t.Logf("%-10s pass %2d/%d places %v race %3.0fs lap %.1f falls %.1f rocks %.1f hit %.1f passes %.1f wrecks %.1f rivalfalls %.1f grind %.1fs", c.Name, pass, n, places[1:], secs/n, lap/n, float64(falls)/n, float64(rocks)/n, float64(shots)/n, float64(passes)/n, float64(wrecks)/n, float64(rivalFalls)/n, float64(grind)/n/60)
	}
}

// The view, and so the camera, stays behind the ship.
func TestViewIsFromBehind(t *testing.T) {
	for i := range Circuits {
		tr := NewTrack(Circuits[i], 1)
		r := New(tr, 1, i, Kit{})
		sum, n := 0.0, 0
		for s := 0.0; s < tr.Length; s += 0.5 {
			p := &Ship{S: s}
			sum += math.Acos(min(1, r.Facing(p).Dot(tr.Frame(s).T)))
			n++
		}
		if deg := sum / float64(n) * 180 / math.Pi; deg > 16 {
			t.Errorf("%s: the view is %.0f degrees off on average", Circuits[i].Name, deg)
		}
	}
}
