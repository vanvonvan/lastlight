// Package ui is the window: input, screens, sound, and the race between
// them.
package ui

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/vanvonvan/lastlight/internal/race"
	"github.com/vanvonvan/lastlight/internal/render"
	"github.com/vanvonvan/lastlight/internal/sound"
	"github.com/vanvonvan/lastlight/internal/store"
	"github.com/vanvonvan/lastlight/internal/vec"
)

// Player plays the sound: the speaker, or nothing.
type Player interface {
	Play(sound.Event)
	SetMood(sound.Mood)
	SetMaster(float64)
}

type silent struct{}

func (silent) Play(sound.Event)   {}
func (silent) SetMood(sound.Mood) {}
func (silent) SetMaster(float64)  {}

// App is the whole program as Ebitengine sees it.
type App struct {
	f            *flow
	r            *render.Renderer
	ears         Player
	lastX, lastY float64
	full         bool
	shown        *race.Race
	fallFrom     vec.V
	fallMass     float64
	t            float64
	white        *ebiten.Image
	warnUp       float64
	stick        float64 // the steering keys, eased
}

// NewApp opens the game. st holds settings and records; p plays the sound,
// or is nil for silence. startErr, if any, is shown on the title.
func NewApp(st *store.Store, p Player, startErr error) *App {
	ebiten.SetWindowTitle("Lastlight")
	w, h := 1440, 900
	if st.Width > 0 && st.Height > 0 {
		w, h = st.Width, st.Height
	}
	ebiten.SetWindowSize(w, h)
	ebiten.SetWindowSizeLimits(900, 560, -1, -1)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetWindowClosingHandled(true)
	a := newApp(st, p)
	if startErr != nil {
		a.f.saveErr = startErr.Error()
	}
	a.full = st.Fullscreen
	ebiten.SetFullscreen(a.full)
	return a
}

func newApp(st *store.Store, p Player) *App {
	if p == nil {
		p = silent{}
	}
	a := &App{f: newFlow(st, time.Now, rand.Uint64), r: render.New(), ears: p}
	a.white = ebiten.NewImage(3, 3)
	a.white.Fill(white)
	return a
}

func pressed(keys ...ebiten.Key) bool {
	for _, k := range keys {
		if ebiten.IsKeyPressed(k) {
			return true
		}
	}
	return false
}

func justPressed(keys ...ebiten.Key) bool {
	for _, k := range keys {
		if inpututil.IsKeyJustPressed(k) {
			return true
		}
	}
	return false
}

// cursor is where the mouse is, in screen pixels: LayoutF gives every
// device pixel, and so does the cursor. Tests replace it.
var cursor = ebiten.CursorPositionF

// keys reads this tick's input.
func (a *App) keys() Keys {
	mx, my := cursor()
	racing := a.f.screen == scRace
	k := Keys{
		Up:      justPressed(ebiten.KeyArrowUp, ebiten.KeyW),
		Down:    justPressed(ebiten.KeyArrowDown, ebiten.KeyS),
		Left:    justPressed(ebiten.KeyArrowLeft, ebiten.KeyA),
		Right:   justPressed(ebiten.KeyArrowRight, ebiten.KeyD),
		Confirm: justPressed(ebiten.KeyEnter, ebiten.KeyNumpadEnter, ebiten.KeySpace),
		Back:    justPressed(ebiten.KeyEscape) || racing && justPressed(ebiten.KeyP),
		Mute:    justPressed(ebiten.KeyM),
		Full: justPressed(ebiten.KeyF11) || pressed(ebiten.KeyAlt) && justPressed(ebiten.KeyEnter) ||
			pressed(ebiten.KeyMeta) && pressed(ebiten.KeyControl) && justPressed(ebiten.KeyF),
		Click:   inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft),
		MX:      mx,
		MY:      my,
		Moved:   mx != a.lastX || my != a.lastY,
		Pressed: justPressedNames(),
		Focused: ebiten.IsFocused(),
	}
	a.lastX, a.lastY = mx, my
	for i, key := range []ebiten.Key{ebiten.Key1, ebiten.Key2, ebiten.Key3} {
		if justPressed(key) {
			k.Number = i + 1
		}
	}
	b := a.f.binds
	if b.held(actRight) {
		k.Race.Steer++
	}
	if b.held(actLeft) {
		k.Race.Steer--
	}
	// A key goes over in a moment rather than at once, so taps are small.
	a.stick += (k.Race.Steer - a.stick) * 0.21
	k.Race.Steer = a.stick
	k.Race.Boost, k.Race.Brake = b.held(actBoost), b.held(actBrake)
	k.Race.Lance, k.Race.Slip = b.hit(actLance), b.hit(actSlip)
	return k
}

// Update reads the keys and plays one tick.
func (a *App) Update() error {
	if ebiten.IsWindowBeingClosed() || pressed(ebiten.KeyMeta) && justPressed(ebiten.KeyQ) {
		a.close()
		return ebiten.Termination
	}
	// The green window button changes full screen too: follow it.
	if full := ebiten.IsFullscreen(); full != a.full {
		a.full = full
		a.f.fullWant, a.f.st.Fullscreen = full, full
		a.f.save()
	}
	a.advance(a.keys())
	if a.f.quit {
		a.close()
		return ebiten.Termination
	}
	if a.f.fullWant != a.full {
		a.full = a.f.fullWant
		ebiten.SetFullscreen(a.full)
	}
	if a.f.screen == scRace || a.f.screen == scFall {
		ebiten.SetCursorMode(ebiten.CursorModeHidden)
	} else {
		ebiten.SetCursorMode(ebiten.CursorModeVisible)
	}
	return nil
}

// advance plays one tick with the given input.
func (a *App) advance(k Keys) {
	f := a.f
	prev := f.screen
	f.update(k)
	a.t += race.Dt
	rc := f.shown()
	if f.opened || rc != a.shown {
		f.opened = false
		a.r.Reset()
		a.shown = rc
	}
	if f.stepped || rc == f.demo {
		a.r.Feed(rc, race.Dt)
	}
	if f.st.Calm {
		a.r.Shake, a.r.Split, a.r.Flash = 0, 0, [3]float64{}
	}
	a.camera(rc, prev)
	a.hear(rc, prev)
}

// camera points the renderer's eye for the screen.
func (a *App) camera(rc *race.Race, prev screen) {
	f := a.f
	a.r.Fade = 1
	switch {
	case f.screen == scFall:
		p := rc.Ship[0]
		if prev != scFall {
			a.fallFrom, a.fallMass = a.r.Cam.Eye, rc.Mass
			if f.ending {
				a.ears.Play(sound.Event{Kind: sound.Plunge})
			}
		}
		if f.fallK <= 0 && p.Fall {
			// Watch it drop.
			a.r.Watch(p.P, race.Dt)
		} else {
			if f.fallK > 0 && f.fallK < 0.004 && !f.ending {
				a.ears.Play(sound.Event{Kind: sound.Plunge})
			}
			a.r.Plunge(a.fallFrom, a.fallMass, f.fallK)
			a.r.Fade = min(1, f.fallK*25) * (1 - math.Max(0, (f.fallK-0.93)/0.07))
		}
	case rc == f.rc && rc != nil && f.screen != scParts:
		p := rc.Ship[0]
		if p.Out && f.screen == scRace {
			a.r.Watch(p.P, race.Dt)
		} else if p.Out {
			a.r.Orbit(rc, a.t)
			a.r.Fade = min(1, float64(f.ticks)/40)
		} else if f.stepped || prev != f.screen {
			a.r.Chase(rc, p, race.Dt)
		}
	default:
		a.r.Orbit(rc, a.t)
		if f.screen == scEnd {
			a.r.Fade = min(1, float64(f.ticks)/60)
		}
	}
}

// hear turns what happened into sound.
func (a *App) hear(rc *race.Race, prev screen) {
	f := a.f
	a.ears.SetMaster(f.volume())
	if f.clicked {
		k := sound.Click
		if prev == scParts {
			k = sound.Choose
		}
		a.ears.Play(sound.Event{Kind: k})
	}
	m := sound.Mood{Drive: 0.08, Hole: 0.25}
	if !f.st.NoMusic {
		m.Music = 1
	}
	if f.screen == scPause {
		m.Music *= 0.35 // a pause should sound like one
		m.Hole = 0.1
	}
	p := rc.Ship[0]
	if rc == f.rc && (f.screen == scRace || f.screen == scResult && rc.Won) {
		d := rc.Pos(p).Len() / rc.Mass
		m.Hole = min(1, max(0.1, (10-d)/7))
		if !p.Out && rc.Time > -3 {
			m.Engine = min(1, max(0.12, p.V/9))
		}
		m.Drive = min(1, 0.5+0.06*float64(rc.Gate))
		if rc.Alive() <= 3 && !rc.Trial {
			m.Drive = 1
		}
		if rc.Time < 0 {
			m.Drive = 0.25
		}
		m.Danger = f.alarm
		if p.Boosted || p.Pad > 0 {
			m.Boost = 1
		}
		if p.Grind != 0 {
			m.Grind = 1
		}
		if p.SlipFor > 0 {
			m.Slow = 1
		}
	}
	if f.screen == scPause {
		m.Drive, m.Slow = 0.3, 0.8
	}
	if f.screen == scFall {
		m.Drive, m.Hole, m.Slow = 0.05, 0.4+0.6*f.fallK, f.fallK
		m.Music *= 1 - f.fallK*0.8
	}
	a.ears.SetMood(m)
	if f.stepped {
		for _, e := range rc.Events {
			a.sound(rc, e)
		}
	}
}

// sound plays one race event, from where it happened.
func (a *App) sound(rc *race.Race, e race.Event) {
	mine := e.A == 0
	s := sound.Event{Gain: 1}
	if e.A > 0 {
		// The others are heard by how near they are, and from their side.
		d := e.P.Dist(a.r.Cam.Eye)
		s.Gain = 0.7 / (1 + d*d*0.25)
		if x, _, _, ok := a.r.Where(e.P, false); ok {
			s.Pan = min(1, max(-1, x*2-1))
		}
		if s.Gain < 0.03 && e.Kind != race.EvTaken && e.Kind != race.EvFed {
			return
		}
	}
	switch e.Kind {
	case race.EvMote:
		if !mine {
			return
		}
		s.Kind = sound.Mote
	case race.EvPad:
		s.Kind = sound.Pad
	case race.EvRock:
		s.Kind = sound.Rock
	case race.EvBump:
		s.Kind = sound.Bump
	case race.EvFall:
		s.Kind = sound.Fall
	case race.EvLance:
		s.Kind = sound.Lance
	case race.EvHit:
		s.Kind = sound.Hit
		if e.B == 0 {
			s.Kind, s.Gain = sound.Hurt, 1
		}
	case race.EvMiss:
		s.Kind = sound.Miss
		if e.B == 0 {
			s.Gain = 1
		}
	case race.EvReflect:
		s.Kind, s.Gain, s.Pitch = sound.Hit, 1, 1.5
	case race.EvWarn:
		s.Kind, s.Gain, s.Pan = sound.Warn, 1, 0
	case race.EvSlip:
		s.Kind = sound.Slip
	case race.EvLap:
		if !mine {
			return
		}
		s.Kind = sound.Lap
	case race.EvTaken, race.EvWreck:
		s.Kind, s.Gain = sound.Taken, max(0.6, s.Gain)
	case race.EvFed:
		s.Kind, s.Gain, s.Pan = sound.Fed, 1, 0
	case race.EvCount:
		s.Kind = sound.Count
		if e.N == 0 {
			s.Kind = sound.Go
		}
	case race.EvFinish:
		s.Kind = sound.Lose
		if rc.Won {
			s.Kind = sound.Win
		}
	case race.EvPass:
		s.Kind = sound.Pass
	case race.EvLost:
		s.Kind = sound.Lost
	case race.EvBest:
		s.Kind = sound.Best
	case race.EvNear:
		s.Kind = sound.Near
	default:
		return
	}
	a.ears.Play(s)
}

// close remembers the window size before the program ends.
func (a *App) close() {
	if !a.full {
		a.f.st.Width, a.f.st.Height = ebiten.WindowSize()
	}
	a.f.save()
}

// Draw paints the race and the screen on top of it.
func (a *App) Draw(screen *ebiten.Image) {
	b := screen.Bounds()
	a.f.w, a.f.h = float64(b.Dx()), float64(b.Dy())
	f := a.f
	rc := f.shown()
	o := render.Options{}
	if f.screen == scRace || f.screen == scPause {
		o.Alarm = f.alarm
	}
	if rc.Trial && rc.Time > 0 {
		o.Ghost, o.GhostAt = f.ghost, rc.Time-rc.Ship[0].LapAt
	}
	if f.screen == scFall && f.fallK > 0 {
		o.SkyOnly = true
	}
	a.r.Draw(screen, rc, o)
	a.drawScreen(screen, rc)
}

// LayoutF asks for every pixel the display has.
func (a *App) LayoutF(w, h float64) (float64, float64) {
	s := ebiten.Monitor().DeviceScaleFactor()
	return w * s, h * s
}

// Layout is not used: LayoutF is.
func (a *App) Layout(int, int) (int, int) { panic("LayoutF is used instead") }
