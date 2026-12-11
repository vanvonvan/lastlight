//go:build !ebitenginevmguest

// Package speaker plays the synth's sound on the computer's speakers. It
// talks to oto directly rather than through the engine's audio package,
// because that one stops the whole program when a computer has no working
// sound. Here a missing sound device only means silence.
package speaker

import (
	"io"
	"sync"
	"time"

	"github.com/ebitengine/oto/v3"
)

// latency is how much sound is made ahead. Small enough that a slider feels
// immediate, big enough not to stutter.
const latency = 80 * time.Millisecond

var (
	mu     sync.Mutex
	player *oto.Player // kept here: a player stops when nothing refers to it
	ctx    *oto.Context
)

// Start plays src, which gives 32-bit float stereo at rate frames a second.
// It waits up to two seconds for the device; an error means silence.
func Start(src io.Reader, rate int, name string) error {
	c, ready, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate: rate, ChannelCount: 2, Format: oto.FormatFloat32LE,
		BufferSize: latency / 2, ApplicationName: name})
	if err != nil {
		return ErrNoSound
	}
	select {
	case <-ready:
	case <-time.After(2 * time.Second):
		return ErrNoSound
	}
	p := c.NewPlayer(src)
	p.SetBufferSize(int(float64(rate)*latency.Seconds()) * 8)
	p.Play()
	mu.Lock()
	ctx, player = c, p
	mu.Unlock()
	return nil
}

// Working reports whether sound is still playing. A device can go away (a
// headset unplugged on some systems); then this turns false.
func Working() bool {
	mu.Lock()
	defer mu.Unlock()
	return ctx != nil && ctx.Err() == nil
}
