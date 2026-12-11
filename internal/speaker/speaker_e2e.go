//go:build ebitenginevmguest

package speaker

import (
	"io"

	"github.com/hajimehoshi/ebiten/v2/audio"
)

var player *audio.Player

// Start hands the sound to the engine, which passes it to the end-to-end
// test instead of the speakers.
func Start(src io.Reader, rate int, name string) error {
	p, err := audio.NewContext(rate).NewPlayerF32(src)
	if err != nil {
		return ErrNoSound
	}
	p.Play()
	player = p
	return nil
}

// Working reports whether sound is playing.
func Working() bool { return player != nil && player.IsPlaying() }
