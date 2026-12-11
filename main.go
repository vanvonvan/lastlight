// Lastlight is a race round a black hole.
package main

import (
	"fmt"
	"os"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/vanvonvan/lastlight/internal/sound"
	"github.com/vanvonvan/lastlight/internal/speaker"
	"github.com/vanvonvan/lastlight/internal/store"
	"github.com/vanvonvan/lastlight/internal/ui"
)

// Version is set by the build.
var Version = "dev"

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-v") {
		fmt.Println("Lastlight", Version)
		return
	}
	var st *store.Store
	var startErr error
	if path, err := store.Path(); err != nil {
		st = store.Fresh("")
		startErr = fmt.Errorf("Lastlight can't find a place to save your records, so nothing will be saved this time.")
	} else {
		st, startErr = store.Open(path)
	}
	eng := sound.New(1)
	var p ui.Player = eng
	if err := speaker.Start(eng, sound.Rate, "Lastlight"); err != nil {
		p = nil // no sound device: play silently
	}
	if err := ebiten.RunGame(ui.NewApp(st, p, startErr)); err != nil {
		fmt.Fprintln(os.Stderr, "Lastlight stopped:", err)
		os.Exit(1)
	}
}
