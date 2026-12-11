// Package store keeps Lastlight's settings and records in one JSON file.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/vanvonvan/lastlight/internal/race"
)

// Lap is the best lap of a circuit.
type Lap struct {
	Seconds float64       `json:"seconds"`
	Date    string        `json:"date"`
	Path    []race.Sample `json:"path,omitempty"`
}

// Result is one finished season.
type Result struct {
	Score   int    `json:"score"`
	Round   int    `json:"round"` // how many circuits were passed
	Won     bool   `json:"won"`
	Date    string `json:"date"`
	Seconds int    `json:"seconds"`
}

// Saved is a season left part way.
type Saved struct {
	race.Season
	Choosing bool `json:"choosing"` // a part is waiting to be chosen
	Seconds  int  `json:"seconds"`
}

// Data is everything that is saved.
type Data struct {
	Version    int                 `json:"version"`
	Volume     float64             `json:"volume"` // 0 to 1
	Muted      bool                `json:"muted"`
	NoMusic    bool                `json:"noMusic"`
	Calm       bool                `json:"calm"` // less shaking and flashing
	Fullscreen bool                `json:"fullscreen"`
	Width      int                 `json:"width,omitempty"`
	Height     int                 `json:"height,omitempty"`
	SeenHelp   bool                `json:"seenHelp"`
	Controls   map[string][]string `json:"controls,omitempty"`
	Laps       map[string]Lap      `json:"laps,omitempty"`
	Seasons    []Result            `json:"seasons,omitempty"` // the best, best first
	Played     int                 `json:"played"`
	Daily      map[string]int      `json:"daily,omitempty"` // the best place each day
	Season     *Saved              `json:"season,omitempty"`
}

const version = 1

// Keep is how many seasons are kept.
const Keep = 8

// Store is the saved data and where it lives.
type Store struct {
	Data
	path string
}

// Path returns where the file is kept. LASTLIGHT_DATA overrides the folder.
func Path() (string, error) {
	if dir := os.Getenv("LASTLIGHT_DATA"); dir != "" {
		return filepath.Join(dir, "lastlight.json"), nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "Lastlight", "lastlight.json"), nil
}

// Fresh returns a store with default settings that saves to path ("" never saves).
func Fresh(path string) *Store {
	return &Store{path: path, Data: Data{Version: version, Volume: 0.8, Laps: map[string]Lap{}, Daily: map[string]int{}}}
}

// Open reads the file. It always returns a usable store. A damaged file is
// set aside, not deleted, and the error says so in plain words.
func Open(path string) (*Store, error) {
	s := Fresh(path)
	if path == "" {
		return s, nil
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		s.path = ""
		return s, fmt.Errorf("Your saved records can't be read, so nothing will be saved this time.")
	}
	if err := json.Unmarshal(raw, &s.Data); err != nil {
		s = Fresh(path)
		if os.Rename(path, path+".damaged") != nil {
			s.path = ""
		}
		return s, fmt.Errorf("Your saved records were damaged, so Lastlight is starting fresh. The old file was kept beside the new one.")
	}
	if s.Version > version {
		s.path = ""
		return s, fmt.Errorf("Your saved records are from a newer Lastlight. They won't be changed.")
	}
	s.tidy()
	return s, nil
}

// tidy mends anything out of range.
func (s *Store) tidy() {
	s.Version = version
	if !(s.Volume >= 0 && s.Volume <= 1) {
		s.Volume = 0.8
	}
	if s.Width < 0 || s.Height < 0 || s.Width > 20000 || s.Height > 20000 {
		s.Width, s.Height = 0, 0
	}
	if s.Laps == nil {
		s.Laps = map[string]Lap{}
	}
	if s.Daily == nil {
		s.Daily = map[string]int{}
	}
	for k, l := range s.Laps {
		if !(l.Seconds > 1) || math.IsInf(l.Seconds, 0) || len(l.Path) > 20000 {
			delete(s.Laps, k)
		}
	}
	sort.SliceStable(s.Seasons, func(i, j int) bool { return s.Seasons[i].Score > s.Seasons[j].Score })
	if len(s.Seasons) > Keep {
		s.Seasons = s.Seasons[:Keep]
	}
	if r := s.Season; r != nil {
		bad := r.Round < 0 || r.Round >= len(race.Circuits) || r.Lives < 1 || r.Lives > 9 || r.Done
		for i, n := range r.Kit {
			bad = bad || n < 0 || n > race.Parts[i].Max
		}
		for _, p := range r.Offer {
			bad = bad || p < 0 || p >= race.NumParts
		}
		if bad {
			s.Season = nil
		}
	}
}

// AddLap records a lap, and reports whether it is the circuit's best.
func (s *Store) AddLap(circuit string, secs float64, date string, path []race.Sample) bool {
	if old, ok := s.Laps[circuit]; ok && old.Seconds <= secs {
		return false
	}
	s.Laps[circuit] = Lap{math.Round(secs*1000) / 1000, date, path}
	return true
}

// AddSeason records a finished season, and reports whether it is the best yet.
func (s *Store) AddSeason(r Result) bool {
	best := len(s.Seasons) == 0 || r.Score > s.Seasons[0].Score
	s.Played++
	s.Seasons = append(s.Seasons, r)
	s.tidy()
	return best
}

// AddDaily records a day's race, and keeps the last month.
func (s *Store) AddDaily(date string, place int) {
	if old, ok := s.Daily[date]; !ok || place < old {
		s.Daily[date] = place
	}
	for len(s.Daily) > 31 {
		first := ""
		for d := range s.Daily {
			if first == "" || d < first {
				first = d
			}
		}
		delete(s.Daily, first)
	}
}

// Save writes the file. It writes a new file and swaps it in, so a crash
// can't leave half a file behind.
func (s *Store) Save() error {
	if s.path == "" {
		return nil
	}
	raw, err := json.Marshal(s.Data)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp := s.path + ".new"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Today is the date in the form records use.
func Today(t time.Time) string { return t.Format("2006-01-02") }

// DailySeed is the seed of a day's circuit: the same everywhere.
func DailySeed(date string) uint64 {
	h := fnv.New64a()
	h.Write([]byte("lastlight daily " + date))
	return h.Sum64()
}
