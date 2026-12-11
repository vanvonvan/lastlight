// Command shot runs the real renderer without a visible window and saves
// pictures.
//
//	go run ./tools/shot -out build/shots              every scene
//	go run ./tools/shot -perf race                    time a frame
//	go run ./tools/shot -w 2880 -h 1800 race          at Retina size
package main

import (
	"flag"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/vanvonvan/lastlight/internal/race"
	"github.com/vanvonvan/lastlight/internal/render"
	"github.com/vanvonvan/lastlight/internal/ui"
)

type host struct {
	out  string
	w, h int
	perf bool
	only []string
	done bool
}

// scene sets up "race-CIRCUIT-SECONDS", "orbit-CIRCUIT" or "fall-PERCENT".
func scene(r *render.Renderer, name string) (*race.Race, render.Options) {
	part := strings.Split(name, "-")
	num := func(i, def int) int {
		if i < len(part) {
			if n, err := strconv.Atoi(part[i]); err == nil {
				return n
			}
		}
		return def
	}
	c := num(1, 0)
	if part[0] == "fall" {
		c = 0
	}
	rc := race.New(race.NewTrack(race.Circuits[c%5], 3), 3, 0, race.Kit{})
	b := race.NewBot(1, 0.9)
	r.Reset()
	secs := float64(num(2, 9))
	if part[0] == "orbit" {
		secs = 14
	}
	for rc.Time < secs && !rc.Over {
		rc.Step(b.Drive(rc))
		r.Feed(rc, race.Dt)
		r.Chase(rc, rc.Ship[0], race.Dt)
	}
	switch part[0] {
	case "orbit":
		r.Orbit(rc, 5)
	case "fall":
		r.Plunge(rc.Pos(rc.Ship[0]), 1, float64(num(1, 50))/100)
		return rc, render.Options{Cockpit: true}
	}
	return rc, render.Options{}
}

func (h *host) Update() error {
	if h.done {
		return ebiten.Termination
	}
	h.done = true
	r := render.New()
	for _, name := range h.only {
		if slices.Contains(ui.Arts, name) {
			size := map[string][2]int{"icon": {1024, 1024}, "banner": {1600, 520}, "social-preview": {1280, 640}}[name]
			img := ebiten.NewImage(size[0], size[1])
			ui.PaintArt(name, img)
			h.save(img, name)
			continue
		}
		img := ebiten.NewImage(h.w, h.h)
		if slices.Contains(ui.Stages, name) {
			if err := ui.Stage(name, img); err != nil {
				log.Print(err)
			}
			h.save(img, name)
			img.Deallocate()
			continue
		}
		rc, o := scene(r, name)
		if h.perf {
			px := make([]byte, 4)
			sync := func() { img.SubImage(image.Rect(0, 0, 1, 1)).(*ebiten.Image).ReadPixels(px) }
			r.Draw(img, rc, o)
			sync()
			const n = 40
			start := time.Now()
			for i := range n {
				r.Cam.Eye = r.Cam.Eye.Mul(1 + 0.0001*float64(i%2))
				r.Draw(img, rc, o)
			}
			cpu := time.Since(start)
			sync()
			log.Printf("%s at %dx%d: %.2f ms, of which computing %.2f", name, h.w, h.h, float64(time.Since(start).Microseconds())/1000/n, float64(cpu.Microseconds())/1000/n)
			continue
		}
		r.Draw(img, rc, o)
		h.save(img, name)
		img.Deallocate()
	}
	return ebiten.Termination
}

func (h *host) save(img *ebiten.Image, name string) {
	pix := image.NewRGBA(img.Bounds())
	img.ReadPixels(pix.Pix)
	path := filepath.Join(h.out, name+".png")
	os.MkdirAll(h.out, 0o755)
	f, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, pix); err != nil {
		log.Fatal(err)
	}
}

func (h *host) Draw(*ebiten.Image)          {}
func (h *host) Layout(w, h2 int) (int, int) { return w, h2 }

func main() {
	h := &host{}
	flag.StringVar(&h.out, "out", "build/shots", "folder for the pictures")
	flag.IntVar(&h.w, "w", 1600, "width in pixels")
	flag.IntVar(&h.h, "h", 1000, "height in pixels")
	flag.BoolVar(&h.perf, "perf", false, "time drawing instead of saving pictures")
	flag.Parse()
	h.only = flag.Args()
	if len(h.only) == 0 {
		h.only = ui.Stages
	}
	ebiten.SetWindowVisible(false)
	if err := ebiten.RunGame(h); err != nil {
		log.Fatal(err)
	}
}
