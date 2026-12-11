package ui

import (
	"fmt"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/vanvonvan/lastlight/internal/race"
	"github.com/vanvonvan/lastlight/internal/store"
)

// Stages are the screens Stage can set, for pictures.
var Stages = []string{"title", "pick", "trialpick", "help", "brief", "start", "play", "dive", "lance", "last", "trial", "pause",
	"settings", "controls", "drop", "fall", "marble", "won", "lost", "parts", "end", "ended"}

// Stage draws one screen as the game would, after really playing up to it.
func Stage(name string, img *ebiten.Image) error {
	st := store.Fresh("")
	st.SeenHelp = true
	a := newApp(st, nil)
	f := a.f
	f.now = func() time.Time { return time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC) }
	f.seed = func() uint64 { return 3 }
	b := img.Bounds()
	f.w, f.h = float64(b.Dx()), float64(b.Dy())
	none := Keys{Focused: true}
	ticks := func(n int) {
		for range n {
			a.advance(none)
		}
	}
	bot := race.NewBot(1, 0.9)
	playTo := func(until func(r *race.Race) bool) bool {
		for range 60 * 400 {
			if f.screen != scRace {
				return false
			}
			k := none
			k.Race = bot.Drive(f.rc)
			k.Race.Lance = k.Race.Lance && f.rc.Time < 8 // saved for the picture
			a.advance(k)
			if until(f.rc) {
				return true
			}
		}
		return false
	}
	race1 := func(round int) {
		f.newSeason()
		f.season.Round = round
		f.startRace()
	}
	after := func(s float64) func(*race.Race) bool { return func(r *race.Race) bool { return r.Time > s } }
	dist := func(r *race.Race) float64 { return r.Pos(r.Ship[0]).Len() / r.Mass }
	ok := true
	switch name {
	case "title":
		ticks(420)
	case "pick":
		f.mode = modeSingle
		f.show(scPick)
		f.sel = 3
		ticks(200)
	case "trialpick":
		f.st.AddLap("Halo", 24.31, "2026-12-11", nil)
		f.mode = modeTrial
		f.show(scPick)
		f.sel = 1
		ticks(200)
	case "help":
		race1(0)
		f.back = scRace
		f.show(scHelp)
		ticks(60)
	case "brief":
		f.newSeason()
		f.season.Round = 2
		f.season.Kit[race.PartKeel], f.season.Kit[race.PartPrism] = 2, 1
		f.brief()
		ticks(120)
	case "start":
		race1(0)
		ok = playTo(after(-0.8))
	case "play":
		race1(0)
		ok = playTo(func(r *race.Race) bool { return r.Time > 16 && dist(r) < 7 && r.Target > 0 })
	case "dive":
		race1(3)
		ok = playTo(func(r *race.Race) bool { return r.Time > 9 && dist(r) < 4.3 })
	case "lance":
		race1(4)
		ok = playTo(func(r *race.Race) bool { return r.Time > 12 && dist(r) < 6 && r.Target > 0 })
		f.rc.Ship[0].Flux = 100
		k := none
		k.Race.Lance = true
		a.advance(k)
		ticks(2)
	case "last":
		race1(1)
		ok = playTo(after(6))
		f.rc.Ship[0].S = f.rc.Last().S - 0.6
		ticks(40)
		f.warn, f.warnBy = 1, "Kestrel"
	case "trial":
		f.mode, f.circuit = modeTrial, 2
		f.startRace()
		playTo(func(r *race.Race) bool { return f.newBest && r.Time-r.Ship[0].LapAt > 3 })
	case "pause":
		race1(1)
		ok = playTo(after(8))
		k := none
		k.Back = true
		a.advance(k)
		ticks(30)
	case "settings", "controls":
		f.back = scTitle
		f.show(scSettings)
		if name == "controls" {
			f.show(scControls)
			f.sel = 4
		}
		ticks(30)
	case "drop", "fall", "marble", "lost":
		race1(0)
		ok = playTo(after(19))
		f.rc.Ship[0].S -= 40
		for f.screen == scRace {
			a.advance(none)
		}
		n := map[string]float64{"drop": 1.0, "fall": fallWait + fallTime*0.34, "marble": fallWait + fallTime*0.80, "lost": 99}[name]
		for f.screen == scFall && float64(f.ticks)/60 < n {
			a.advance(none)
		}
		ticks(map[bool]int{true: 60}[name == "lost"])
	case "won":
		race1(0)
		ok = playTo(after(20))
		for i, s := range f.rc.Ship[1:] {
			s.Out, s.Place = true, i+2
		}
		f.rc.Over, f.rc.Won, f.rc.Ship[0].Place = true, true, 1
		for f.screen == scRace {
			a.advance(none)
		}
		ticks(60)
	case "parts":
		f.newSeason()
		f.season.Finish(2, 4)
		f.season.Offer = [3]race.Part{race.PartPrism, race.PartCoil, race.PartPlating}
		f.season.Kit[race.PartCoil] = 1
		f.setDemo(race.Circuits[1])
		f.show(scParts)
		f.sel = 1
		ticks(120)
	case "end", "ended":
		f.newSeason()
		for i := range 5 {
			f.st.AddSeason(store.Result{Score: 120 + i*70, Round: i, Date: fmt.Sprintf("2026-12-0%d", i+1)})
		}
		f.seconds = 512
		f.season.Score, f.season.Races = 640, 6
		f.season.Round = 4
		f.season.Done, f.season.Won, f.topped = true, name == "end", true
		f.setDemo(race.Circuits[4])
		f.show(scEnd)
		ticks(120)
	default:
		return fmt.Errorf("no screen %q; they are %v", name, Stages)
	}
	if !ok {
		return fmt.Errorf("%s: never got there", name)
	}
	a.Draw(img)
	return nil
}
