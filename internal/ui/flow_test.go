package ui

import (
	"testing"
	"time"

	"github.com/vanvonvan/lastlight/internal/race"
	"github.com/vanvonvan/lastlight/internal/store"
)

func testFlow() *flow {
	st := store.Fresh("")
	st.SeenHelp = true
	return newFlow(st, func() time.Time { return time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC) }, func() uint64 { return 7 })
}

var idle = Keys{Focused: true}

func (f *flow) press(k Keys) {
	k.Focused = true
	f.update(k)
	for range 45 {
		if f.screen == scRace {
			break
		}
		f.update(idle)
	}
}

func (f *flow) pick(t *testing.T, label string) {
	t.Helper()
	for i, e := range f.entries() {
		if e.label == label {
			f.sel = i
			f.press(Keys{Confirm: true})
			return
		}
	}
	t.Fatalf("no %q on screen %d", label, f.screen)
}

func TestFirstRaceShowsHelp(t *testing.T) {
	f := testFlow()
	f.st.SeenHelp = false
	f.pick(t, "New season")
	f.pick(t, "Race")
	if f.screen != scHelp {
		t.Fatalf("screen %d", f.screen)
	}
	at := f.rc.Time
	f.press(Keys{Confirm: true})
	if f.screen != scRace || f.rc.Time != at {
		t.Fatalf("screen %d, the race ran behind the help", f.screen)
	}
	f.home()
	f.startRace()
	if f.screen != scRace {
		t.Fatal("help twice")
	}
}

func TestPauseHoldsTheRace(t *testing.T) {
	f := testFlow()
	f.pick(t, "New season")
	f.pick(t, "Race")
	for range 300 {
		f.update(idle)
	}
	f.update(Keys{Back: true, Focused: true})
	if f.screen != scPause {
		t.Fatal("not paused")
	}
	at := f.rc.Time
	for range 100 {
		f.update(idle)
	}
	if f.rc.Time != at {
		t.Fatal("time passed")
	}
	f.pick(t, "Settings")
	f.pick(t, "Controls")
	f.press(Keys{Back: true})
	f.press(Keys{Back: true})
	if f.screen != scPause {
		t.Fatalf("settings went back to screen %d", f.screen)
	}
	f.update(Keys{Back: true, Focused: true})
	if f.screen != scRace {
		t.Fatalf("screen %d", f.screen)
	}
	f.update(Keys{Focused: false})
	if f.screen != scPause {
		t.Fatal("losing focus didn't pause")
	}
}

// Playing on with no hands leads to the fall, the result and another try.
func TestLosingASeason(t *testing.T) {
	f := testFlow()
	f.pick(t, "New season")
	for life := 3; life > 0; life-- {
		f.pick(t, "Race")
		seen := map[screen]bool{}
		for range 60 * 120 {
			seen[f.screen] = true
			if f.screen == scResult {
				break
			}
			k := idle
			k.Race.Brake = true
			f.update(k)
		}
		if f.screen != scResult || !seen[scFall] {
			t.Fatalf("screen %d, fell %v", f.screen, seen[scFall])
		}
		if f.season.Lives != life-1 {
			t.Fatalf("%d lives", f.season.Lives)
		}
		for range 40 {
			f.update(idle)
		}
		if life > 1 {
			if f.st.Season == nil || f.st.Season.Lives != life-1 {
				t.Fatal("not saved")
			}
			f.pick(t, "Try again")
		}
	}
	f.pick(t, "See how the season ended")
	if f.screen != scEnd || f.st.Season != nil || len(f.st.Seasons) != 1 {
		t.Fatalf("screen %d, %d seasons", f.screen, len(f.st.Seasons))
	}
	f.pick(t, "Leave")
	if f.screen != scTitle {
		t.Fatal("not home")
	}
}

func winNow(f *flow) {
	for f.rc.Time < 5 {
		f.update(idle)
	}
	for _, s := range f.rc.Ship[1:] {
		s.S = f.rc.Ship[0].S - 1
		s.Out = true
	}
	f.rc.Over, f.rc.Won = true, true
	f.rc.Ship[0].Place = 1
	for range 60 * 20 {
		if f.screen == scResult || f.screen == scEnd {
			break
		}
		f.update(idle)
	}
	for range 40 {
		f.update(idle)
	}
}

func TestWinningASeason(t *testing.T) {
	f := testFlow()
	f.pick(t, "New season")
	for i := range 5 {
		f.pick(t, "Race")
		winNow(f)
		if i == 4 {
			break
		}
		if f.screen != scResult {
			t.Fatalf("race %d: screen %d", i, f.screen)
		}
		f.pick(t, "Choose a part")
		if i == 1 {
			// Leaving now and coming back, the choice is still there.
			offer := f.season.Offer
			f.home()
			f.pick(t, "Continue the season")
			if f.screen != scParts || f.season.Offer != offer {
				t.Fatalf("screen %d", f.screen)
			}
		}
		f.press(Keys{Number: 2})
		if f.screen != scBrief {
			t.Fatalf("after the part, screen %d", f.screen)
		}
	}
	if f.screen != scEnd || !f.season.Won || !f.st.Seasons[0].Won {
		t.Fatalf("screen %d, won %v", f.screen, f.season.Won)
	}
	n := 0
	for _, k := range f.season.Kit {
		n += k
	}
	if n != 4 {
		t.Errorf("%d parts", n)
	}
}

func TestLeavingASeasonRaceCostsALife(t *testing.T) {
	f := testFlow()
	f.pick(t, "New season")
	f.pick(t, "Race")
	f.update(Keys{Back: true, Focused: true})
	f.pick(t, "Leave the race")
	if f.screen != scResult || f.season.Lives != 2 {
		t.Fatalf("screen %d, %d lives", f.screen, f.season.Lives)
	}
}

func TestSingleDailyAndTrial(t *testing.T) {
	f := testFlow()
	f.pick(t, "Single race")
	f.pick(t, "Catherine")
	if f.rc.T.Name != "Catherine" || f.screen != scRace {
		t.Fatal(f.rc.T.Name)
	}
	winNow(f)
	f.pick(t, "Race again")
	f.home()
	f.pick(t, "Today's circuit")
	a := f.rc.T.Name
	winNow(f)
	if f.st.Daily["2026-12-11"] != 1 {
		t.Error("the day's place wasn't kept")
	}
	f.home()
	f.pick(t, "Today's circuit")
	if f.rc.T.Name != a {
		t.Error("another circuit the same day")
	}
	f.home()
	f.pick(t, "Time trial")
	f.pick(t, "Trefoil")
	b := race.NewBot(1, 1)
	for f.rc.Time < 50 {
		f.update(Keys{Focused: true, Race: b.Drive(f.rc)})
	}
	if l := f.st.Laps["Trefoil"]; l.Seconds < 5 || len(l.Path) < 50 || len(f.ghost) < 50 {
		t.Fatalf("no lap kept: %v", l.Seconds)
	}
}

func TestMouseChoosesWhatItIsOver(t *testing.T) {
	f := testFlow()
	es := f.entries()
	for i, e := range es {
		if e.label != "Settings" {
			continue
		}
		x, y, w, h := f.box(i, len(es))
		f.update(Keys{MX: x + w/2, MY: y + h/2, Moved: true, Focused: true})
		if f.sel != i {
			t.Fatal("hover")
		}
		f.update(Keys{MX: x + w/2, MY: y + h/2, Click: true, Focused: true})
	}
	if f.screen != scSettings {
		t.Fatalf("screen %d", f.screen)
	}
	f.update(Keys{Click: true, Focused: true})
	if f.screen != scSettings {
		t.Fatal("a click on nothing did something")
	}
}

func TestSettings(t *testing.T) {
	f := testFlow()
	f.pick(t, "Settings")
	f.sel = 0
	f.press(Keys{Left: true})
	if f.st.Volume < 0.69 || f.st.Volume > 0.71 {
		t.Error("volume", f.st.Volume)
	}
	f.press(Keys{Mute: true})
	if f.volume() != 0 {
		t.Error("mute")
	}
	f.pick(t, "Music")
	f.pick(t, "Shake and flash")
	f.pick(t, "Full screen")
	if !f.st.NoMusic || !f.st.Calm || !f.fullWant {
		t.Error("switches")
	}
}

func TestRebinding(t *testing.T) {
	f := testFlow()
	f.pick(t, "Settings")
	f.pick(t, "Controls")
	f.sel = int(actLance) * 2
	f.press(Keys{Confirm: true})
	f.press(Keys{Pressed: []string{"Escape"}, Back: true})
	if f.capture >= 0 || f.screen != scControls || f.binds[actLance][0] != "Space" {
		t.Fatal("Escape should only stop waiting")
	}
	f.press(Keys{Confirm: true})
	f.press(Keys{Pressed: []string{"F"}})
	if f.binds[actLance][0] != "F" || f.st.Controls["lance"][0] != "F" {
		t.Fatal("F was not taken")
	}
	f.press(Keys{Confirm: true})
	f.press(Keys{Pressed: []string{"Enter"}})
	if f.capture < 0 {
		t.Fatal("Enter can't be given away")
	}
	f.press(Keys{Pressed: []string{"A"}})
	if f.binds[actLance][0] != "A" || f.binds[actLeft][0] != "F" {
		t.Fatal("a key in use should swap")
	}
	f.pick(t, "Put back the usual keys")
	if f.binds != defaultBinds() {
		t.Fatal("not put back")
	}
	if loadBinds(map[string][]string{"boost": {"Nope"}, "left": {"D"}})[actBoost][0] != "W" {
		t.Error("broken controls should be ignored")
	}
}

// Every line of every menu stays on the screen and apart from the rest, in
// any shape of window.
func TestMenusFit(t *testing.T) {
	for _, size := range [][2]float64{{900, 560}, {1440, 900}, {3440, 1440}, {1000, 1500}, {2880, 1800}, {5120, 1440}} {
		f := testFlow()
		f.w, f.h = size[0], size[1]
		f.season = race.NewSeason(1)
		f.season.Finish(1, 0)
		f.st.Season = &store.Saved{Season: *f.season}
		f.rc = f.season.Start()
		for _, sc := range []screen{scTitle, scPick, scBrief, scPause, scResult, scParts, scEnd, scSettings, scControls} {
			f.show(sc)
			n := len(f.entries())
			type box struct{ x, y, w, h float64 }
			var all []box
			for i := range n {
				x, y, w, h := f.box(i, n)
				if x < 0 || y < 0 || x+w > f.w || y+h > f.h+1 {
					t.Errorf("%v screen %d line %d is off the screen", size, sc, i)
				}
				for _, o := range all {
					if x < o.x+o.w-1 && o.x < x+w-1 && y < o.y+o.h-1 && o.y < y+h-1 {
						t.Errorf("%v screen %d line %d overlaps", size, sc, i)
					}
				}
				all = append(all, box{x, y, w, h})
			}
		}
	}
}

func TestTextFitsCards(t *testing.T) {
	for _, p := range race.Parts {
		if n := len(wrap(p.What, 24, light, 320-56)); n > 3 {
			t.Errorf("%s takes %d lines", p.Name, n)
		}
	}
}
