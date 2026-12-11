package race

// Part is something fitted to the ship between races.
type Part int

// The parts.
const (
	PartCoil Part = iota
	PartSiphon
	PartDrafter
	PartOverburn
	PartColdBurn
	PartPrism
	PartThief
	PartIris
	PartLongSecond
	PartKeel
	PartPlating
	PartTether
	PartMender
	PartMirror
	PartHarvest
	PartOberth
	NumParts
)

// PartInfo describes a part.
type PartInfo struct {
	Name, What string
	Max        int
}

// Parts describes every part.
var Parts = [NumParts]PartInfo{
	PartCoil:       {"Deep coil", "Holds 35 more flux", 2},
	PartSiphon:     {"Siphon", "The hole fills your coil 60% faster", 2},
	PartDrafter:    {"Wake rider", "Slipstreams reach further and pull harder", 2},
	PartOverburn:   {"Overburn", "Boost is 6% faster", 3},
	PartColdBurn:   {"Cold burn", "Boost costs a quarter less", 2},
	PartPrism:      {"Prism", "The lance splits and hits one more rival", 2},
	PartThief:      {"Thief lens", "Each hit brings back 18 flux", 2},
	PartIris:       {"Quick iris", "The lance costs 9 less flux", 2},
	PartLongSecond: {"Long second", "Slip lasts a second longer", 2},
	PartKeel:       {"Keel", "Steers 20% harder", 2},
	PartPlating:    {"Plating", "35 more hull, and rocks hurt half as much", 2},
	PartTether:     {"Silk tether", "Going over the edge costs no hull", 1},
	PartMender:     {"Mender", "The hull slowly repairs itself", 2},
	PartMirror:     {"Mirror skin", "Half the lances that hit you bounce back", 2},
	PartHarvest:    {"Harvest", "Each ship swallowed gives you 40 flux", 2},
	PartOberth:     {"Plunge drive", "Dives give 35% more speed", 2},
}

// Kit is how many of each part a ship has.
type Kit [NumParts]int

// MaxFlux is how much the coil holds.
func (k Kit) MaxFlux() float64 { return coil + 35*float64(k[PartCoil]) }

// MaxHull is a whole hull.
func (k Kit) MaxHull() float64 { return 100 + 35*float64(k[PartPlating]) }

// Need is the place that gets through each circuit of the season.
var Need = [5]int{4, 3, 3, 2, 1}

// Points for each place.
var Points = [Ships + 1]int{0, 100, 60, 40, 25, 15, 10, 5, 0}

// Season is a run through the five circuits.
type Season struct {
	Seed   uint64
	Round  int // 0 to 4
	Lives  int
	Kit    Kit
	Score  int
	Done   bool
	Won    bool
	Offer  [3]Part
	Races  int
	Passed bool // how the last race went
	r      rng
}

// NewSeason starts one.
func NewSeason(seed uint64) *Season {
	return &Season{Seed: seed, Lives: 3, r: rng{seed ^ 0x51ed}}
}

// Start sets up the season's next race.
func (s *Season) Start() *Race {
	seed := s.Seed + uint64(s.Round)*7919 + uint64(s.Races)*104729
	return New(NewTrack(Circuits[s.Round], seed), seed, s.Round, s.Kit)
}

// Finish takes a race's result. After a pass there is a part to choose,
// unless the season is done.
func (s *Season) Finish(place, hits int) {
	s.Races++
	s.Score += Points[min(max(place, 1), Ships)] + hits*2
	s.Passed = place <= Need[s.Round]
	if !s.Passed {
		s.Lives--
		if s.Lives <= 0 {
			s.Done = true
		}
		return
	}
	s.Round++
	if s.Round >= len(Circuits) {
		s.Round = len(Circuits) - 1
		s.Done, s.Won = true, true
		s.Score += 200 + 100*s.Lives
		return
	}
	s.offer()
}

func (s *Season) offer() {
	s.r = rng{s.Seed ^ 0x51ed ^ uint64(s.Races)*0x9e3779b9} // the same after saving
	var pool []Part
	for p := range NumParts {
		if s.Kit[p] < Parts[p].Max {
			pool = append(pool, p)
		}
	}
	for i := range s.Offer {
		j := i + int(s.r.float()*float64(len(pool)-i))
		pool[i], pool[j] = pool[j], pool[i]
		s.Offer[i] = pool[i]
	}
}

// Choose fits one of the three parts on offer.
func (s *Season) Choose(i int) {
	if i >= 0 && i < len(s.Offer) {
		s.Kit[s.Offer[i]]++
	}
}
