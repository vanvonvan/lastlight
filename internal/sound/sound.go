// Package sound makes all of Lastlight's sound, live: engines, the hole's
// rumble, every hit and whoosh, and the music, which follows the race.
// There are no audio files.
package sound

import (
	"encoding/binary"
	"math"
	"sync"
)

// Kind is a single sound.
type Kind uint8

// Single sounds.
const (
	Mote Kind = iota
	Pad
	Rock
	Bump
	Fall
	Lance
	Hit
	Hurt
	Miss
	Warn
	Slip
	Lap
	Taken
	Fed
	Count
	Go
	Win
	Lose
	Pass
	Lost
	Click
	Choose
	Near
	Best
	Plunge
	NumKinds
)

// Event is one single sound: where (pan -1 left to 1 right), how loud, and a
// pitch factor. Zero gain and pitch mean 1.
type Event struct {
	Kind  Kind
	Pan   float64
	Gain  float64
	Pitch float64
}

// Mood is what the steady sounds should do, set every tick.
type Mood struct {
	Music  float64 // the music's level, 0 to 1
	Drive  float64 // how hard it pushes: 0 pads only, 1 everything
	Danger float64 // the player is last: a pulse of alarm in the bass
	Engine float64 // the ship's engine, 0 off to 1 flat out
	Boost  float64
	Hole   float64 // the hole's rumble: how near it is
	Grind  float64 // scraping a rail
	Slow   float64 // time is slowed: everything dulls and drops
}

const maxVoices = 56

// Engine makes the sound. Its setters are safe to call while it plays.
type Engine struct {
	mu    sync.Mutex
	mood  Mood
	vol   float64
	queue []Event

	r       rng
	sm      [8]smooth
	master  smooth
	voices  []voice
	limit   float64
	buf     []float32
	beat    float64
	step    int
	ph      [6]float64
	engF    svf
	holeF   svf
	holeN   brown
	rushN   pink
	rushF   svf
	grF     svf
	dull    [2]svf
	duck    float64
	echo    [2][]float32
	echoAt  int
	pending []Event
}

// New makes an engine. The same seed always makes the same sound.
func New(seed uint64) *Engine {
	e := &Engine{r: newRNG(seed), limit: 1, step: -1}
	for i := range e.sm {
		e.sm[i] = newSmooth(0.12)
	}
	e.sm[0], e.sm[1] = newSmooth(0.5), newSmooth(0.8)
	e.sm[7] = newSmooth(0.25)
	e.master = newSmooth(0.08)
	for i := range e.echo {
		e.echo[i] = make([]float32, Rate*60/126*3/4) // a dotted eighth
	}
	return e
}

// SetMood sets what the steady sounds do.
func (e *Engine) SetMood(m Mood) { e.mu.Lock(); e.mood = m; e.mu.Unlock() }

// SetMaster sets the overall volume, 0 to 1. Zero is silence.
func (e *Engine) SetMaster(v float64) { e.mu.Lock(); e.vol = v; e.mu.Unlock() }

// Play queues a single sound.
func (e *Engine) Play(ev Event) {
	e.mu.Lock()
	if len(e.queue) < 96 {
		e.queue = append(e.queue, ev)
	}
	e.mu.Unlock()
}

// Read gives sound as 32-bit float stereo, so the engine can be the
// speaker's source.
func (e *Engine) Read(p []byte) (int, error) {
	n := len(p) / 8
	if cap(e.buf) < n*2 {
		e.buf = make([]float32, n*2)
	}
	b := e.buf[:n*2]
	e.Render(b)
	for i, v := range b {
		binary.LittleEndian.PutUint32(p[i*4:], math.Float32bits(v))
	}
	return n * 8, nil
}

// voice is one note or noise: a tone and some noise, both sliding from one
// pitch to another through a filter, dying away.
type voice struct {
	shape      shape
	f0, f1     float64 // pitch, sliding
	c0, c1     float64 // the filter's cutoff, sliding
	q          float64
	noise      float64 // 0 all tone, 1 all noise
	attack     float64 // seconds
	decay      float64
	hold       float64
	gain, pan  float64
	slide      float64 // seconds the slide takes
	wait       float64
	echo       float64
	ducks      bool
	t, ph, ph2 float64
	f          svf
	gl, gr     float64
}

type shape uint8

const (
	sine shape = iota
	saw
	square
	fat // two saws, a little apart
)

func (v *voice) next(r *rng) (float64, bool) {
	if v.wait > 0 {
		v.wait -= 1.0 / Rate
		return 0, false
	}
	v.t += 1.0 / Rate
	k := 1.0
	if v.slide > 0 {
		k = 1 - math.Exp(-3*v.t/v.slide)
	}
	hz := v.f0 + (v.f1-v.f0)*k
	v.ph += hz / Rate
	v.ph -= math.Floor(v.ph)
	var s float64
	switch v.shape {
	case sine:
		s = math.Sin(2 * math.Pi * v.ph)
	case saw:
		s = v.ph*2 - 1
	case square:
		s = math.Copysign(0.8, v.ph-0.5)
	case fat:
		v.ph2 += hz * 1.007 / Rate
		v.ph2 -= math.Floor(v.ph2)
		s = v.ph + v.ph2 - 1
	}
	if v.noise > 0 {
		s = s*(1-v.noise) + r.white()*v.noise
	}
	if v.c0 > 0 {
		if int(v.t*Rate)%16 == 1 {
			v.f.set(v.c0+(v.c1-v.c0)*k, v.q)
		}
		s, _ = v.f.next(s)
	}
	env := 1.0
	if v.t < v.attack {
		env = v.t / v.attack
	} else if d := v.t - v.attack - v.hold; d > 0 {
		env = math.Exp(-4 * d / v.decay)
		if env < 0.004 {
			return 0, true
		}
	}
	return s * env, false
}

// The music: eight bars round D minor, two to a chord.
var chords = [4][4]float64{
	{146.83, 174.61, 220.00, 293.66}, // Dm
	{116.54, 146.83, 174.61, 233.08}, // Bb
	{174.61, 220.00, 261.63, 349.23}, // F
	{130.81, 164.81, 196.00, 261.63}, // C
}

// Tone is a note of the chord playing now, so that sounds belong to the music.
func (e *Engine) tone(i int) float64 {
	c := chords[max(0, e.step)/32%4]
	return c[((i%4)+4)%4] * math.Pow(2, math.Floor(float64(i)/4))
}

func (e *Engine) add(v voice) {
	if len(e.voices) >= maxVoices {
		e.voices = e.voices[1:]
	}
	if v.q == 0 {
		v.q = 0.8
	}
	if v.c0 > 0 {
		v.f.set(v.c0, v.q)
	}
	l, r := pan(v.pan)
	v.gl, v.gr = l*v.gain, r*v.gain
	e.voices = append(e.voices, v)
}

// sixteenth plays what falls on one sixteenth note.
func (e *Engine) sixteenth(s int, mus, drive, danger float64) {
	pos := s % 16
	bar := s / 16
	c := chords[bar/2%4]
	if pos == 0 && bar%2 == 0 {
		for k := 0; k < 4; k++ {
			e.add(voice{shape: fat, f0: c[k], f1: c[k], c0: 300 + 500*drive, c1: 900 + 900*drive, slide: 2, attack: 0.5, hold: 2.4, decay: 1.6, gain: 0.050 * mus, pan: float64(k)*0.5 - 0.75, ducks: true})
		}
	}
	// The arpeggio.
	if drive > 0.02 || pos%2 == 0 {
		pat := [16]int{0, 4, 2, 5, 3, 6, 4, 7, 2, 5, 3, 6, 4, 7, 5, 8}
		n := pat[(pos+bar*3)%16]
		g := 0.045 + 0.03*drive
		if pos%4 == 0 {
			g *= 1.3
		}
		f := c[n%4] * math.Pow(2, float64(n/4))
		e.add(voice{shape: square, f0: f, f1: f, c0: 900 + 2600*drive, c1: 400, slide: 0.15, q: 1.6, attack: 0.002, decay: 0.22, gain: g * mus, pan: math.Sin(float64(s)*0.7) * 0.7, echo: 0.5})
	}
	if drive < 0.12 {
		return
	}
	// Bass.
	root := c[0] / 2
	if root > 80 {
		root /= 2
	}
	if pos%4 != 0 {
		f := root
		if pos == 11 || pos == 14 {
			f *= 2
		}
		cut := 220 + 900*drive
		if danger > 0.5 {
			cut *= 1.7
		}
		e.add(voice{shape: fat, f0: f, f1: f, c0: cut * 1.6, c1: cut * 0.5, slide: 0.12, q: 2.2, attack: 0.003, decay: 0.16, hold: 0.04, gain: 0.17 * mus, ducks: true})
	}
	// Drums.
	if pos%4 == 0 && drive > 0.3 {
		e.add(voice{f0: 150, f1: 46, slide: 0.05, attack: 0.001, decay: 0.28, gain: 0.5 * mus})
		e.duck = 1
	}
	if (pos == 4 || pos == 12) && drive > 0.45 {
		e.add(voice{f0: 190, f1: 160, noise: 0.85, c0: 5200, c1: 2400, slide: 0.1, attack: 0.001, decay: 0.2, gain: 0.23 * mus, echo: 0.15})
	}
	if pos%2 == 1 && drive > 0.4 || pos%4 == 2 && drive > 0.25 {
		e.add(voice{noise: 1, c0: 9000, c1: 9000, q: 3, attack: 0.001, decay: 0.05, gain: (0.05 + 0.03*e.r.float()) * mus, pan: 0.25})
	}
	if danger > 0.5 && (pos == 0 || pos == 6) {
		e.add(voice{shape: square, f0: c[0] * 2, f1: c[0]*2 - 4, c0: 1400, c1: 700, slide: 0.3, attack: 0.005, decay: 0.3, gain: 0.07 * mus, echo: 0.4})
	}
	// A line over the top once it is nearly over.
	if drive > 0.8 && pos%8 == 0 {
		n := [8]int{4, 6, 5, 7, 8, 7, 6, 5}[(s/8)%8]
		f := c[n%4] * math.Pow(2, float64(n/4))
		e.add(voice{shape: fat, f0: f, f1: f, c0: 2600, c1: 1800, slide: 0.3, attack: 0.02, hold: 0.2, decay: 0.4, gain: 0.075 * mus, echo: 0.5})
	}
}

// Render fills out with interleaved stereo samples.
func (e *Engine) Render(out []float32) {
	e.mu.Lock()
	m := e.mood
	target := e.vol
	e.pending = append(e.pending[:0], e.queue...)
	e.queue = e.queue[:0]
	e.mu.Unlock()
	for _, ev := range e.pending {
		e.start(ev)
	}
	want := [8]float64{m.Music, m.Drive, m.Danger, m.Engine, m.Boost, m.Hole, m.Grind, m.Slow}
	for i := 0; i+1 < len(out); i += 2 {
		var lv [8]float64
		for k := range lv {
			lv[k] = e.sm[k].next(want[k])
		}
		mus, drive, danger, eng, boost, hole, grind, slow := lv[0], lv[1], lv[2], lv[3], lv[4], lv[5], lv[6], lv[7]
		if mus > 0.001 {
			e.beat += (112 + 16*drive) * (1 - 0.35*slow) / 60 * 4 / Rate
			if s := int(e.beat); s != e.step {
				e.step = s
				e.sixteenth(s, mus, drive, danger)
			}
		}
		e.duck *= 1 - 9.0/Rate
		var l, r, el, er float64
		keep := e.voices[:0]
		for vi := range e.voices {
			v := &e.voices[vi]
			s, done := v.next(&e.r)
			if v.ducks {
				s *= 1 - 0.65*e.duck
			}
			l += s * v.gl
			r += s * v.gr
			el += s * v.gl * v.echo
			er += s * v.gr * v.echo
			if !done {
				keep = append(keep, *v)
			}
		}
		e.voices = keep
		sl, sr := e.steady(i/2, eng, boost, hole, grind, slow)
		l += sl
		r += sr
		// The echo crosses from side to side.
		a, b := float64(e.echo[0][e.echoAt]), float64(e.echo[1][e.echoAt])
		e.echo[0][e.echoAt] = float32(el + b*0.42)
		e.echo[1][e.echoAt] = float32(er + a*0.42)
		e.echoAt = (e.echoAt + 1) % len(e.echo[0])
		l += a * 0.8
		r += b * 0.8
		// Slowed time is heard as if through water.
		if slow > 0.003 {
			if i%64 == 0 {
				hz := 16000 * math.Pow(0.03, slow)
				e.dull[0].set(hz, 0.8)
				e.dull[1].set(hz, 0.8)
			}
			l, _ = e.dull[0].next(l)
			r, _ = e.dull[1].next(r)
		}
		g := e.master.next(target)
		l, r = e.limiter(l*g, r*g)
		out[i], out[i+1] = float32(l), float32(r)
	}
}

// steady is the engine, the rush, the hole and the rail.
func (e *Engine) steady(i int, eng, boost, hole, grind, slow float64) (float64, float64) {
	osc := func(k int, hz float64) float64 {
		e.ph[k] += hz / Rate
		e.ph[k] -= math.Floor(e.ph[k])
		return e.ph[k]*2 - 1
	}
	var l, r float64
	if eng > 0.002 {
		hz := (38 + 62*eng + 26*boost) * (1 - 0.4*slow)
		a, b := osc(0, hz), osc(1, hz*1.503)
		c := osc(2, hz*4.01)
		if i%32 == 0 {
			e.engF.set(180+500*eng+900*boost, 1.4)
			e.rushF.set(500+1500*eng+1200*boost, 0.7)
		}
		lo, _ := e.engF.next(a*0.6 + b*0.5 + c*0.10)
		_, bp := e.rushF.next(e.rushN.next(e.r.white()))
		x := lo*0.085*eng + lo*0.05*boost + bp*(0.02*eng+0.10*boost)
		l += x * 1.02
		r += x * 0.98
	}
	if hole > 0.002 {
		if i%64 == 0 {
			e.holeF.set(60+50*hole, 1.2)
		}
		lo, _ := e.holeF.next(e.holeN.next(e.r.white()))
		e.ph[3] += 31.0 / Rate
		e.ph[3] -= math.Floor(e.ph[3])
		x := lo*0.09*hole + math.Sin(2*math.Pi*e.ph[3])*0.05*hole
		l += x
		r += x
	}
	if grind > 0.002 {
		if i%64 == 0 {
			e.grF.set(2300, 2.5)
		}
		_, bp := e.grF.next(e.r.white() * (0.6 + 0.4*osc(4, 83)))
		l += bp * 0.11 * grind
		r += bp * 0.11 * grind
	}
	return l, r
}

// limiter keeps peaks under 1 smoothly.
func (e *Engine) limiter(l, r float64) (float64, float64) {
	peak := math.Max(math.Abs(l), math.Abs(r))
	want := 1.0
	if peak*e.limit > 0.9 {
		want = 0.9 / peak
	}
	if want < e.limit {
		e.limit = want
	} else {
		e.limit += (want - e.limit) * 0.0005
	}
	return math.Tanh(l * e.limit), math.Tanh(r * e.limit)
}

func (e *Engine) start(ev Event) {
	p, g := ev.Pitch, ev.Gain
	if p == 0 {
		p = 1
	}
	if g == 0 {
		g = 1
	}
	add := func(v voice) {
		v.gain *= g
		v.f0 *= p
		v.f1 *= p
		v.pan = min(max(v.pan+ev.Pan, -1), 1)
		e.add(v)
	}
	chime := func(from, n int, gap, gain float64) {
		for i := range n {
			f := e.tone(from + i)
			add(voice{shape: sine, f0: f, f1: f, attack: 0.002, decay: 0.5, gain: gain, wait: float64(i) * gap, echo: 0.4, pan: float64(i)*0.15 - 0.3})
			add(voice{shape: sine, f0: f * 3, f1: f * 3, attack: 0.001, decay: 0.12, gain: gain * 0.35, wait: float64(i) * gap, echo: 0.4})
		}
	}
	switch ev.Kind {
	case Mote:
		f := e.tone(8 + int(e.r.next()%4))
		add(voice{f0: f, f1: f, attack: 0.001, decay: 0.16, gain: 0.10, echo: 0.3})
		add(voice{f0: f * 2.76, f1: f * 2.76, attack: 0.001, decay: 0.06, gain: 0.04})
	case Pad:
		add(voice{shape: fat, f0: 110, f1: 440, slide: 0.4, c0: 600, c1: 4000, attack: 0.01, decay: 0.5, gain: 0.22})
		add(voice{noise: 1, f0: 1, f1: 1, c0: 800, c1: 5000, slide: 0.4, q: 1.5, attack: 0.02, decay: 0.5, gain: 0.2})
	case Rock:
		add(voice{f0: 120, f1: 34, slide: 0.12, attack: 0.001, decay: 0.5, gain: 0.7})
		add(voice{noise: 1, f0: 1, f1: 1, c0: 3800, c1: 200, slide: 0.35, attack: 0.001, decay: 0.5, gain: 0.6})
	case Bump:
		add(voice{f0: 210, f1: 80, slide: 0.06, noise: 0.35, c0: 2400, c1: 500, attack: 0.001, decay: 0.16, gain: 0.35})
	case Fall:
		add(voice{shape: fat, f0: 520, f1: 60, slide: 0.8, c0: 3000, c1: 300, attack: 0.005, decay: 1.0, gain: 0.3})
		add(voice{shape: saw, f0: 70, f1: 210, slide: 0.6, c0: 500, c1: 1800, wait: 0.35, attack: 0.1, decay: 0.6, gain: 0.2})
	case Lance:
		add(voice{shape: fat, f0: 2600, f1: 180, slide: 0.16, c0: 9000, c1: 900, q: 2, attack: 0.001, decay: 0.34, gain: 0.32, echo: 0.4})
		add(voice{f0: 90, f1: 45, slide: 0.1, attack: 0.001, decay: 0.25, gain: 0.4})
	case Hit:
		add(voice{noise: 0.7, f0: 400, f1: 80, slide: 0.2, c0: 6000, c1: 500, attack: 0.001, decay: 0.4, gain: 0.34, wait: 0.03})
		chime(8, 2, 0.06, 0.13)
	case Hurt:
		add(voice{noise: 0.6, f0: 300, f1: 60, slide: 0.2, c0: 5000, c1: 300, attack: 0.001, decay: 0.5, gain: 0.6})
		add(voice{shape: square, f0: 98, f1: 92, c0: 900, c1: 300, slide: 0.4, attack: 0.002, decay: 0.5, gain: 0.22})
	case Miss:
		add(voice{noise: 0.8, f0: 900, f1: 300, slide: 0.15, c0: 5000, c1: 900, q: 3, attack: 0.005, decay: 0.25, gain: 0.25})
	case Warn:
		for i := range 4 {
			add(voice{shape: square, f0: 932, f1: 932, c0: 3000, c1: 3000, attack: 0.002, decay: 0.07, hold: 0.03, gain: 0.11, wait: float64(i) * 0.19})
		}
	case Slip:
		add(voice{shape: fat, f0: 660, f1: 40, slide: 0.9, c0: 5000, c1: 200, attack: 0.01, decay: 1.4, gain: 0.32, echo: 0.5})
	case Lap:
		chime(4, 4, 0.07, 0.14)
	case Taken:
		add(voice{f0: 1200, f1: 70, slide: 1.6, attack: 0.01, decay: 1.8, gain: 0.16, echo: 0.6})
		add(voice{f0: 60, f1: 38, slide: 0.5, attack: 0.01, decay: 1.2, gain: 0.5})
	case Fed:
		add(voice{f0: 44, f1: 24, slide: 1.2, attack: 0.03, hold: 0.3, decay: 1.8, gain: 0.45})
		add(voice{noise: 1, f0: 1, f1: 1, c0: 90, c1: 700, slide: 0.8, attack: 0.4, decay: 1.2, gain: 0.5})
	case Count:
		f := e.tone(4)
		add(voice{shape: square, f0: f, f1: f, c0: 1600, c1: 500, slide: 0.2, attack: 0.002, decay: 0.3, gain: 0.2, echo: 0.3})
	case Go:
		for i := range 3 {
			f := e.tone(4 + i*2)
			add(voice{shape: fat, f0: f, f1: f, c0: 5000, c1: 800, slide: 0.5, attack: 0.002, hold: 0.1, decay: 0.9, gain: 0.14, echo: 0.4})
		}
	case Win:
		chime(4, 9, 0.09, 0.2)
		for i := range 4 {
			f := e.tone(i)
			add(voice{shape: fat, f0: f, f1: f, c0: 700, c1: 3000, slide: 1.5, attack: 0.4, hold: 1.5, decay: 2, gain: 0.07})
		}
	case Lose:
		for i := range 4 {
			f := e.tone(6 - i*2)
			add(voice{shape: fat, f0: f, f1: f * 0.94, slide: 1, c0: 1800, c1: 300, attack: 0.02, hold: 0.1, decay: 0.8, gain: 0.14, wait: float64(i) * 0.22, echo: 0.4})
		}
	case Pass:
		chime(6, 2, 0.07, 0.15)
	case Lost:
		f := e.tone(3)
		add(voice{shape: square, f0: f, f1: f * 0.84, slide: 0.2, c0: 1400, c1: 600, attack: 0.003, decay: 0.25, gain: 0.12})
	case Click:
		f := e.tone(8)
		add(voice{f0: f, f1: f, attack: 0.001, decay: 0.08, gain: 0.12})
	case Choose:
		chime(4, 3, 0.06, 0.16)
	case Near:
		add(voice{noise: 1, f0: 1, f1: 1, c0: 900, c1: 300, slide: 0.2, q: 2.5, attack: 0.04, decay: 0.25, gain: 0.4})
	case Best:
		chime(4, 6, 0.06, 0.17)
	case Plunge:
		add(voice{shape: fat, f0: 220, f1: 27, slide: 6, c0: 1800, c1: 90, attack: 0.4, hold: 4, decay: 3, gain: 0.3})
		add(voice{noise: 1, f0: 1, f1: 1, c0: 200, c1: 900, slide: 6, attack: 4, hold: 1.5, decay: 2, gain: 0.25})
	}
}
