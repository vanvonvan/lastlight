package store

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/vanvonvan/lastlight/internal/race"
)

func TestSaveAndOpen(t *testing.T) {
	p := filepath.Join(t.TempDir(), "deep", "er", "x.json")
	s, err := Open(p)
	if err != nil || s.Volume != 0.8 {
		t.Fatal(err, s.Volume)
	}
	s.Muted = true
	s.AddLap("Halo", 17.5, "2026-12-11", []race.Sample{{S: 1, X: 0.2}})
	s.Season = &Saved{Season: *race.NewSeason(5), Choosing: true}
	s.Season.Kit[race.PartKeel] = 2
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	g, err := Open(p)
	if err != nil || !g.Muted || g.Laps["Halo"].Seconds != 17.5 || g.Laps["Halo"].Path[0].X != 0.2 ||
		g.Season == nil || g.Season.Kit[race.PartKeel] != 2 || g.Season.Seed != 5 || !g.Season.Choosing {
		t.Fatalf("%v %+v", err, g.Data)
	}
	g.Season.Season.Finish(1, 0) // a reopened season goes on
	if g.Season.Round != 1 {
		t.Fatal("season stuck")
	}
}

func TestDamagedFileIsKept(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.json")
	os.WriteFile(p, []byte("{nope"), 0o644)
	s, err := Open(p)
	if err == nil || s.Volume != 0.8 {
		t.Fatal("no warning")
	}
	if raw, _ := os.ReadFile(p + ".damaged"); string(raw) != "{nope" {
		t.Fatal("the old file is gone")
	}
}

func TestNewerFileIsLeftAlone(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.json")
	os.WriteFile(p, []byte(`{"version":99}`), 0o644)
	s, err := Open(p)
	if err == nil {
		t.Fatal("no warning")
	}
	s.Save()
	if raw, _ := os.ReadFile(p); string(raw) != `{"version":99}` {
		t.Fatal("changed")
	}
}

func TestNonsenseIsMended(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.json")
	os.WriteFile(p, []byte(`{"version":1,"volume":7,"width":-4,"laps":{"a":{"seconds":-3}},"season":{"Round":77,"Lives":2}}`), 0o644)
	s, err := Open(p)
	if err != nil || s.Volume != 0.8 || s.Width != 0 || len(s.Laps) != 0 || s.Season != nil || s.Daily == nil {
		t.Fatalf("%v %+v", err, s.Data)
	}
}

func TestRecords(t *testing.T) {
	s := Fresh("")
	if !s.AddLap("a", 20, "d", nil) || s.AddLap("a", 21, "d", nil) || !s.AddLap("a", 19, "d", nil) {
		t.Error("laps")
	}
	if !s.AddSeason(Result{Score: 5}) || s.AddSeason(Result{Score: 4}) || !s.AddSeason(Result{Score: 9}) {
		t.Error("seasons")
	}
	for i := range 20 {
		s.AddSeason(Result{Score: i})
	}
	if len(s.Seasons) != Keep || s.Seasons[0].Score != 19 {
		t.Error("the list", s.Seasons)
	}
	for i := range 40 {
		s.AddDaily(fmt.Sprintf("2026-01-%02d", i), 4)
	}
	s.AddDaily("2026-01-39", 2)
	s.AddDaily("2026-01-39", 6)
	if len(s.Daily) != 31 || s.Daily["2026-01-39"] != 2 || s.Daily["2026-01-00"] != 0 {
		t.Error("daily", s.Daily)
	}
	if DailySeed("2026-12-11") == DailySeed("2026-12-12") {
		t.Error("two days alike")
	}
}

func TestPathCanBeMoved(t *testing.T) {
	t.Setenv("LASTLIGHT_DATA", "/somewhere")
	if p, _ := Path(); p != "/somewhere/lastlight.json" {
		t.Fatal(p)
	}
}
