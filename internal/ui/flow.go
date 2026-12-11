package ui

import (
	"fmt"
	"math"
	"time"

	"github.com/vanvonvan/lastlight/internal/race"
	"github.com/vanvonvan/lastlight/internal/store"
)

type screen int

const (
	scTitle screen = iota
	scPick
	scHelp
	scBrief
	scRace
	scPause
	scFall
	scResult
	scParts
	scEnd
	scSettings
	scControls
)

// mode is what kind of race is on.
type mode int

const (
	modeSeason mode = iota
	modeSingle
	modeDaily
	modeTrial
)

// Keys is one tick's input.
type Keys struct {
	Up, Down, Left, Right bool
	Confirm, Back, Mute   bool
	Full, Click, Moved    bool
	MX, MY                float64
	Number                int
	Pressed               []string
	Focused               bool
	Race                  race.Input
}

// entry is a line of a menu.
type entry struct {
	label  string
	note   string
	value  string
	do     func()
	change func(d int)
}

// toast is a message in the middle of a race.
type toast struct {
	text, sub string
	age, life float64
	tone      int // 0 plain, 1 alarm, 2 good
	big       bool
}

const (
	fallWait = 1.5 // seconds watching the ship drop
	fallTime = 9.5 // seconds of falling
)

// flow is everything but the drawing: which screen, and what keys do.
type flow struct {
	st    *store.Store
	now   func() time.Time
	seed  func() uint64
	binds binds

	screen, back screen
	ticks        int // on this screen
	sel          int
	w, h         float64
	quit         bool
	fullWant     bool
	saveErr      string

	demo    *race.Race
	demoBot *race.Bot
	demoOf  string
	rc      *race.Race
	coast   *race.Bot
	mode    mode
	circuit int // chosen in the picker
	season  *race.Season
	seconds float64 // raced this season
	stepped bool
	opened  bool // a race has just been set up

	toasts  []toast
	count   float64 // the countdown number showing
	countAt float64
	alarm   float64
	warn    float64
	warnBy  string
	ghost   []race.Sample
	newBest bool
	ending  bool // this fall is the season's end
	topped  bool // the season was the best yet
	capture int  // which control is waiting for a key; -1 for none
	clicked bool // something was chosen this tick
	fallK   float64
}

func newFlow(st *store.Store, now func() time.Time, seed func() uint64) *flow {
	f := &flow{st: st, now: now, seed: seed, binds: loadBinds(st.Controls), fullWant: st.Fullscreen, capture: -1, w: 1440, h: 900}
	f.setDemo(race.Circuits[0])
	return f
}

// setDemo races bots behind the menus, round the given circuit.
func (f *flow) setDemo(c race.Circuit) {
	if f.demoOf == c.Name {
		return
	}
	f.demoOf = c.Name
	f.demo = race.New(race.NewTrack(c, 3), 3, 0, race.Kit{})
	f.demoBot = race.NewBot(5, 1)
	for f.demo.Time < 4 {
		f.demo.Step(f.demoBot.Drive(f.demo))
	}
}

func (f *flow) save() {
	f.st.Controls = f.binds.save()
	if err := f.st.Save(); err != nil {
		f.saveErr = "Your records couldn't be saved. The disk may be full."
	}
}

func (f *flow) volume() float64 {
	if f.st.Muted {
		return 0
	}
	return f.st.Volume
}

func (f *flow) show(s screen) {
	f.screen, f.ticks, f.sel, f.capture = s, 0, 0, -1
}

// shown is the race being drawn.
func (f *flow) shown() *race.Race {
	switch f.screen {
	case scRace, scPause, scFall, scResult, scParts:
		if f.rc != nil {
			return f.rc
		}
	case scSettings, scControls, scHelp:
		if f.back == scPause && f.rc != nil {
			return f.rc
		}
	}
	return f.demo
}

func (f *flow) daily() race.Circuit {
	return race.Generated(store.DailySeed(store.Today(f.now())))
}

// startRace begins a race of the current mode.
func (f *flow) startRace() {
	f.toasts, f.alarm, f.warn, f.count = nil, 0, 0, 0
	f.newBest, f.ending, f.ghost = false, false, nil
	f.coast = race.NewBot(9, 1)
	switch f.mode {
	case modeSeason:
		f.rc = f.season.Start()
	case modeSingle:
		s := f.seed()
		f.rc = race.New(race.NewTrack(race.Circuits[f.circuit], s), s, 2, race.Kit{})
	case modeDaily:
		s := store.DailySeed(store.Today(f.now()))
		f.rc = race.New(race.NewTrack(f.daily(), s), s, 2, race.Kit{})
	case modeTrial:
		f.rc = race.NewTrial(race.NewTrack(race.Circuits[f.circuit], 1))
		f.ghost = f.st.Laps[f.rc.T.Name].Path
	}
	f.opened = true
	f.show(scRace)
	if !f.st.SeenHelp {
		f.st.SeenHelp = true
		f.save()
		f.back = scRace
		f.show(scHelp)
	}
}

func (f *flow) newSeason() {
	f.season = race.NewSeason(f.seed())
	f.seconds = 0
	f.mode = modeSeason
	f.keepSeason(false)
	f.brief()
}

func (f *flow) brief() {
	f.setDemo(race.Circuits[f.season.Round])
	f.show(scBrief)
}

func (f *flow) keepSeason(choosing bool) {
	if f.season.Done {
		f.st.Season = nil
	} else {
		f.st.Season = &store.Saved{Season: *f.season, Choosing: choosing, Seconds: int(f.seconds)}
	}
	f.save()
}

func (f *flow) resumeSeason() {
	s := f.st.Season
	c := s.Season
	f.season, f.seconds, f.mode = &c, float64(s.Seconds), modeSeason
	if s.Choosing {
		f.rc = nil
		f.setDemo(race.Circuits[c.Round])
		f.show(scParts)
		return
	}
	f.brief()
}

// finish takes the race's result to wherever it counts.
func (f *flow) finish() {
	place := f.rc.Ship[0].Place
	today := store.Today(f.now())
	switch f.mode {
	case modeSeason:
		f.seconds += math.Max(0, f.rc.Time)
		f.season.Finish(place, f.rc.Lit)
		if f.season.Done {
			round := f.season.Round
			if f.season.Won {
				round = len(race.Circuits)
			}
			f.topped = f.st.AddSeason(store.Result{Score: f.season.Score, Round: round, Won: f.season.Won, Date: today, Seconds: int(f.seconds)})
		}
		f.keepSeason(f.season.Passed && !f.season.Done)
	case modeDaily:
		f.st.AddDaily(today, place)
		f.save()
	}
	if f.mode == modeSeason && f.season.Won {
		// The last light chooses to see what is inside.
		f.ending = true
		f.show(scFall)
		return
	}
	if !f.rc.Won {
		f.show(scFall)
		return
	}
	f.show(scResult)
}

func (f *flow) toast(t toast) {
	if t.life == 0 {
		t.life = 1.8
	}
	f.toasts = append(f.toasts, t)
	if len(f.toasts) > 3 {
		f.toasts = f.toasts[1:]
	}
}

func ordinal(n int) string {
	switch n {
	case 1:
		return "1st"
	case 2:
		return "2nd"
	case 3:
		return "3rd"
	}
	return fmt.Sprintf("%dth", n)
}

func clock(s float64) string {
	if s >= 60 {
		return fmt.Sprintf("%d:%05.2f", int(s)/60, math.Mod(s, 60))
	}
	return fmt.Sprintf("%.2f", s)
}

// update plays one tick.
func (f *flow) update(k Keys) {
	f.ticks++
	f.stepped, f.clicked = false, false
	if k.Full {
		f.fullWant = !f.fullWant
		f.st.Fullscreen = f.fullWant
		f.save()
		return
	}
	if k.Mute && f.capture < 0 {
		f.st.Muted = !f.st.Muted
		f.save()
	}
	switch f.screen {
	case scTitle, scPick, scBrief, scEnd, scSettings, scControls, scHelp, scParts:
		if f.shown() == f.demo {
			f.demo.Step(f.demoBot.Drive(f.demo))
			if f.demo.Over && f.demo.Ended > 5 {
				c := f.demo.T.Circuit
				f.demoOf = ""
				f.setDemo(c)
			}
		}
	}
	switch f.screen {
	case scRace:
		f.race(k)
	case scFall:
		f.fallK = min(1, max(0, float64(f.ticks)/60-fallWaitFor(f))/fallTime)
		if !f.ending {
			f.rc.Step(race.Input{})
			f.stepped = true
		}
		skip := f.ticks > 40 && (k.Confirm || k.Back || k.Click)
		if skip || f.fallK >= 1 {
			if f.ending {
				f.show(scEnd)
			} else {
				f.show(scResult)
			}
		}
	case scHelp:
		if f.ticks > 20 && (k.Confirm || k.Back || k.Click) {
			f.clicked = true
			f.show(f.back)
		}
	default:
		if f.screen == scResult && f.rc.Won {
			f.coastOn()
		}
		f.menu(k)
	}
}

func fallWaitFor(f *flow) float64 {
	if f.ending {
		return 0
	}
	return fallWait
}

func (f *flow) coastOn() {
	f.rc.Step(f.coast.Drive(f.rc))
	f.stepped = true
}

// race plays a tick of racing.
func (f *flow) race(k Keys) {
	if k.Back || !k.Focused {
		f.back = scRace
		f.show(scPause)
		return
	}
	r := f.rc
	r.Step(k.Race)
	f.stepped = true
	for i := range f.toasts {
		f.toasts[i].age += race.Dt
	}
	for len(f.toasts) > 0 && f.toasts[0].age > f.toasts[0].life {
		f.toasts = f.toasts[1:]
	}
	f.warn = max(0, f.warn-race.Dt)
	f.countAt += race.Dt
	for _, e := range r.Events {
		switch e.Kind {
		case race.EvCount:
			f.count, f.countAt = e.N, 0
		case race.EvTaken, race.EvWreck:
			if e.A == 0 {
				continue
			}
			text := r.Ship[e.A].Name + " is gone"
			if e.Kind == race.EvWreck {
				text = r.Ship[e.A].Name + " broke up"
			}
			sub := fmt.Sprintf("%d left", r.Alive())
			if r.Alive() == 2 {
				sub = "Only two of you now"
			}
			f.toast(toast{text: text, sub: sub})
		case race.EvWarn:
			f.warn, f.warnBy = 1.0, r.Ship[e.A].Name
		case race.EvHit:
			if e.A == 0 {
				if e.Bent {
					f.toast(toast{text: "Round the hole", sub: "Hit " + r.Ship[e.B].Name + ", and 10 flux back", tone: 2})
				}
			}
		case race.EvReflect:
			if e.A == 0 {
				f.toast(toast{text: "Bounced back", tone: 2})
			}
		case race.EvFinish:
			if r.Won {
				f.toast(toast{text: "Last light", sub: "Every other ship is gone", tone: 2, life: 3, big: true})
			}
		case race.EvLap:
			if e.A == 0 && r.Trial && r.Lap(r.Ship[0]) > 1 {
				f.lap(e.N)
			}
		}
	}
	last := !r.Trial && !r.Over && r.Time > 4 && r.Last() == r.Ship[0]
	if last {
		f.alarm = min(1, f.alarm+race.Dt*2)
	} else {
		f.alarm = max(0, f.alarm-race.Dt*3)
	}
	if r.Over && (r.Won && r.Ended > 3 || !r.Won && r.Ended > 0.02) {
		f.finish()
	}
}

// lap records a time trial's lap.
func (f *flow) lap(secs float64) {
	r := f.rc
	path := r.BestLap
	if f.st.AddLap(r.T.Name, secs, store.Today(f.now()), path) {
		f.ghost = path
		f.newBest = true
		f.save()
		f.toast(toast{text: clock(secs), sub: "Your best lap yet", tone: 2, life: 2.5})
		return
	}
	f.toast(toast{text: clock(secs), sub: fmt.Sprintf("%.2f behind your best", secs-f.st.Laps[r.T.Name].Seconds), life: 2.5})
}

// entries are the lines of the screen's menu.
func (f *flow) entries() []entry {
	switch f.screen {
	case scTitle:
		var out []entry
		if s := f.st.Season; s != nil {
			out = append(out, entry{label: "Continue the season", note: fmt.Sprintf("Circuit %d of 5, %d %s", s.Round+1, s.Lives, plural(s.Lives, "life", "lives")), do: f.resumeSeason})
		}
		d := f.daily()
		today := "One circuit, the same for everyone today"
		if p, ok := f.st.Daily[store.Today(f.now())]; ok {
			today = "Your best today: " + ordinal(p)
		}
		return append(out,
			entry{label: "New season", note: "Five circuits. Be the last light at the end.", do: f.newSeason},
			entry{label: "Today's circuit", note: d.Name + ". " + today + ".", do: func() { f.mode = modeDaily; f.startRace() }},
			entry{label: "Single race", note: "Any circuit, eight ships", do: func() { f.mode = modeSingle; f.show(scPick) }},
			entry{label: "Time trial", note: "Alone against your own ghost", do: func() { f.mode = modeTrial; f.show(scPick) }},
			entry{label: "How to play", do: func() { f.back = scTitle; f.show(scHelp) }},
			entry{label: "Settings", do: func() { f.back = scTitle; f.show(scSettings) }},
			entry{label: "Quit", do: func() { f.quit = true }},
		)
	case scPick:
		var out []entry
		for i, c := range race.Circuits {
			note := c.Blurb
			if l, ok := f.st.Laps[c.Name]; ok && f.mode == modeTrial {
				note += " Best lap " + clock(l.Seconds) + "."
			}
			out = append(out, entry{label: c.Name, note: note, do: func() { f.circuit = i; f.startRace() }})
		}
		return append(out, entry{label: "Back", do: f.goBack})
	case scBrief:
		return []entry{
			{label: "Race", do: f.startRace},
			{label: "Save and leave", do: f.goBack},
		}
	case scPause:
		leave := "Leave the race"
		note := ""
		if f.mode == modeSeason {
			note = "Counts as last place"
		}
		return []entry{
			{label: "Carry on", do: f.goBack},
			{label: "How to play", do: func() { f.back = scPause; f.show(scHelp) }},
			{label: "Settings", do: func() { f.back = scPause; f.show(scSettings) }},
			{label: leave, note: note, do: f.leave},
		}
	case scSettings:
		onOff := func(b bool) string {
			if b {
				return "On"
			}
			return "Off"
		}
		vol := fmt.Sprintf("%d%%", int(math.Round(f.st.Volume*100)))
		if f.st.Muted {
			vol = "Muted"
		}
		return []entry{
			{label: "Volume", value: vol, change: func(d int) {
				f.st.Muted = false
				f.st.Volume = min(1, max(0, math.Round(f.st.Volume*10+float64(d))/10))
			}},
			{label: "Music", value: onOff(!f.st.NoMusic), change: func(int) { f.st.NoMusic = !f.st.NoMusic }},
			{label: "Full screen", value: onOff(f.fullWant), change: func(int) { f.fullWant = !f.fullWant; f.st.Fullscreen = f.fullWant }},
			{label: "Shake and flash", value: onOff(!f.st.Calm), change: func(int) { f.st.Calm = !f.st.Calm }},
			{label: "Controls", do: func() { f.show(scControls) }},
			{label: "Back", do: f.goBack},
		}
	case scControls:
		var out []entry
		for a := range numActions {
			for s := range 2 {
				out = append(out, entry{label: actionLabels[a], value: bindLabel(f.binds[a][s]), do: func() { f.capture = int(a)*2 + s }})
			}
		}
		return append(out,
			entry{label: "Put back the usual keys", do: func() { f.binds = defaultBinds(); f.save() }},
			entry{label: "Back", do: f.goBack})
	case scResult:
		switch {
		case f.mode == modeSeason && f.season.Done:
			return []entry{{label: "See how the season ended", do: func() { f.show(scEnd) }}}
		case f.mode == modeSeason && f.season.Passed:
			return []entry{{label: "Choose a part", do: func() { f.show(scParts) }}}
		case f.mode == modeSeason:
			return []entry{{label: "Try again", do: f.brief}, {label: "Save and leave", do: f.home}}
		}
		return []entry{{label: "Race again", do: f.startRace}, {label: "Leave", do: f.home}}
	case scParts:
		var out []entry
		for i, p := range f.season.Offer {
			info := race.Parts[p]
			note := ""
			if n := f.season.Kit[p]; n > 0 {
				note = fmt.Sprintf("You have %d", n)
			}
			out = append(out, entry{label: info.Name, value: info.What, note: note, do: func() {
				f.season.Choose(i)
				f.keepSeason(false)
				f.brief()
			}})
		}
		return out
	case scEnd:
		return []entry{{label: "New season", do: f.newSeason}, {label: "Leave", do: f.home}}
	}
	return nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func (f *flow) home() {
	f.show(scTitle)
}

// leave gives up a race.
func (f *flow) leave() {
	if f.mode != modeSeason || f.rc.Over {
		f.home()
		return
	}
	f.rc.Ship[0].Place = f.rc.Alive()
	f.rc.Over = true
	f.seconds += math.Max(0, f.rc.Time)
	f.season.Finish(race.Ships, f.rc.Lit)
	f.rc.Ship[0].Place = race.Ships
	if f.season.Done {
		f.topped = f.st.AddSeason(store.Result{Score: f.season.Score, Round: f.season.Round, Date: store.Today(f.now()), Seconds: int(f.seconds)})
	}
	f.keepSeason(false)
	f.show(scResult)
}

// goBack leaves a screen for the one before.
func (f *flow) goBack() {
	switch f.screen {
	case scControls:
		f.show(scSettings)
	case scSettings, scHelp:
		f.save()
		f.show(f.back)
		if f.back == scPause {
			f.back = scRace
		}
	case scPause:
		f.show(scRace)
	case scTitle:
	default:
		f.home()
	}
}

// menu moves through a menu and does what is chosen.
func (f *flow) menu(k Keys) {
	es := f.entries()
	if f.capture >= 0 {
		f.captureKey(k)
		return
	}
	if len(es) == 0 {
		return
	}
	f.sel = min(max(f.sel, 0), len(es)-1)
	n := len(es)
	grid := f.screen == scControls
	cards := f.screen == scParts
	step := func(d int) { f.sel = ((f.sel+d)%n + n) % n }
	switch {
	case grid && k.Up:
		if f.sel >= n-1 {
			f.sel--
		} else {
			f.sel = max(0, f.sel-2)
		}
	case grid && k.Down:
		if f.sel == n-2 {
			f.sel++
		} else {
			f.sel = min(n-2, f.sel+2)
		}
	case grid && (k.Left || k.Right) && f.sel < n-2:
		f.sel ^= 1
	case cards && (k.Left || k.Up):
		step(-1)
	case cards && (k.Right || k.Down):
		step(1)
	case k.Up:
		step(-1)
	case k.Down:
		step(1)
	}
	over := -1
	for i := range es {
		x, y, w, h := f.box(i, n)
		if k.MX >= x && k.MX < x+w && k.MY >= y && k.MY < y+h {
			over = i
		}
	}
	if over >= 0 && k.Moved {
		f.sel = over
	}
	if f.screen == scPick && f.sel < len(race.Circuits) {
		f.setDemo(race.Circuits[f.sel])
	}
	// A moment before a screen takes a choice, so a key held in the race
	// doesn't make it. Going back always works.
	wait := f.screen == scResult || f.screen == scParts || f.screen == scEnd
	ready := !wait || f.ticks > 30
	if k.Back {
		f.clicked = true
		f.goBack()
		return
	}
	if !ready {
		return
	}
	choose := -1
	if k.Confirm {
		choose = f.sel
	}
	if k.Click && over >= 0 {
		choose = over
	}
	if cards && k.Number >= 1 && k.Number <= n {
		choose = k.Number - 1
	}
	e := entry{}
	if choose >= 0 {
		f.sel = choose
		e = es[choose]
		f.clicked = true
		switch {
		case e.do != nil:
			e.do()
		case e.change != nil:
			d := 1
			if k.Click {
				x, _, w, _ := f.box(choose, n)
				if k.MX < x+w*0.72 && e.label == "Volume" {
					d = -1
				}
			}
			e.change(d)
			f.save()
		}
		return
	}
	if !grid && !cards && (k.Left || k.Right) && es[f.sel].change != nil {
		d := 1
		if k.Left {
			d = -1
		}
		es[f.sel].change(d)
		f.clicked = true
		f.save()
	}
}

// captureKey waits for the key to give an action.
func (f *flow) captureKey(k Keys) {
	a, s := action(f.capture/2), f.capture%2
	for _, name := range k.Pressed {
		if name == "Escape" {
			f.capture = -1
			return
		}
		if name == "Backspace" || name == "Delete" {
			f.binds.clear(a, s)
			f.capture = -1
			f.save()
			return
		}
		if validBind(name) {
			f.binds.set(a, s, name)
			f.capture = -1
			f.clicked = true
			f.save()
			return
		}
	}
}

// u is a unit of size: one at 1440 × 900.
func (f *flow) u() float64 { return math.Max(0.5, math.Min(f.w/1440, f.h/900)) }

// box is where menu line i of n is on the screen.
func (f *flow) box(i, n int) (x, y, w, h float64) {
	u := f.u()
	switch f.screen {
	case scControls:
		x, w, h = f.w/2-300*u, 600*u, 50*u
		top := f.h/2 - 190*u
		if i >= n-2 {
			return x, top + (float64(i-(n-2))*1.0+6.5)*h, w, h
		}
		return f.w/2 + (float64(i%2)*160-20)*u, top + float64(i/2)*h, 150 * u, h
	case scParts:
		w, h = 320*u, 300*u
		gap := 28 * u
		x = f.w/2 - (3*w+2*gap)/2 + float64(i)*(w+gap)
		return x, f.h/2 - 110*u, w, h
	case scResult:
		return f.w/2 - 190*u, f.h/2 + (170+float64(i)*52)*u, 380 * u, 50 * u
	case scEnd:
		return f.w * 0.07, f.h - (150-float64(i)*52)*u, 380 * u, 50 * u
	case scPause, scSettings:
		return f.w/2 - 220*u, f.h/2 + (float64(i)-float64(n)/2)*56*u + 30*u, 440 * u, 54 * u
	}
	// Down the left, ending a little above the bottom.
	row := 50 * u
	return f.w * 0.07, f.h - 100*u - float64(n-i)*row, 400 * u, row
}
