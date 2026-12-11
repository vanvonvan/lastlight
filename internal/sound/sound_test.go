package sound

import (
	"math"
	"testing"
)

func loud(e *Engine, secs float64) float64 {
	b := make([]float32, int(secs*Rate)*2)
	e.Render(b)
	s := 0.0
	for _, v := range b {
		s += float64(v) * float64(v)
	}
	return math.Sqrt(s / float64(len(b)))
}

func quietEngine() *Engine {
	e := New(1)
	e.SetMaster(1)
	loud(e, 0.5)
	return e
}

func TestEverySoundIsHeardAndEnds(t *testing.T) {
	for k := range NumKinds {
		e := quietEngine()
		if base := loud(e, 0.3); base > 1e-6 {
			t.Fatalf("not silent: %v", base)
		}
		e.Play(Event{Kind: k})
		l := loud(e, 0.6)
		t.Logf("sound %2d: %.4f", k, l)
		if l < 0.004 || l > 0.4 {
			t.Errorf("sound %d has loudness %.4f", k, l)
		}
		loud(e, 14)
		if l := loud(e, 0.5); l > 0.002 {
			t.Errorf("sound %d never ends: %.4f", k, l)
		}
	}
}

func TestVolumeZeroIsSilent(t *testing.T) {
	e := New(1)
	e.SetMood(Mood{Music: 1, Drive: 1, Engine: 1, Boost: 1, Hole: 1})
	e.SetMaster(0)
	loud(e, 1)
	if l := loud(e, 2); l > 1e-4 {
		t.Fatalf("loudness %v", l)
	}
}

func TestMusicGrowsWithDrive(t *testing.T) {
	at := func(d float64) float64 {
		e := New(1)
		e.SetMaster(1)
		e.SetMood(Mood{Music: 1, Drive: d})
		loud(e, 5)
		return loud(e, 6)
	}
	a, b, c := at(0), at(0.5), at(1)
	t.Logf("calm %.3f, racing %.3f, flat out %.3f", a, b, c)
	if a < 0.01 || b < a*1.3 || c < b {
		t.Error("the music does not grow")
	}
}

func TestSteadySounds(t *testing.T) {
	at := func(m Mood) float64 {
		e := New(1)
		e.SetMaster(1)
		e.SetMood(m)
		loud(e, 2)
		return loud(e, 2)
	}
	eng, boost := at(Mood{Engine: 0.6}), at(Mood{Engine: 0.6, Boost: 1})
	hole, grind := at(Mood{Hole: 1}), at(Mood{Grind: 1})
	t.Logf("engine %.3f, boosting %.3f, hole %.3f, rail %.3f", eng, boost, hole, grind)
	if eng < 0.008 || boost < eng*1.3 || hole < 0.02 || grind < 0.005 {
		t.Error("too quiet")
	}
	if eng > 0.12 || hole > 0.12 {
		t.Error("the engine or the hole drowns the music")
	}
}

func TestNeverClips(t *testing.T) {
	e := New(3)
	e.SetMaster(1)
	e.SetMood(Mood{Music: 1, Drive: 1, Danger: 1, Engine: 1, Boost: 1, Hole: 1, Grind: 1})
	for k := range NumKinds {
		e.Play(Event{Kind: k})
	}
	b := make([]float32, Rate*2*4)
	e.Render(b)
	for _, v := range b {
		if v != v || v > 1 || v < -1 {
			t.Fatalf("sample %v", v)
		}
	}
}

func TestSlowedTimeIsDull(t *testing.T) {
	bright := func(slow float64) float64 {
		e := New(1)
		e.SetMaster(1)
		e.SetMood(Mood{Music: 1, Drive: 0.8, Slow: slow})
		loud(e, 3)
		b := make([]float32, Rate*2*2)
		e.Render(b)
		d, s := 0.0, 0.0
		for i := 2; i < len(b); i++ {
			d += math.Abs(float64(b[i] - b[i-2]))
			s += math.Abs(float64(b[i]))
		}
		return d / s
	}
	if a, b := bright(0), bright(1); b > a*0.6 {
		t.Fatalf("brightness %.3f, slowed %.3f", a, b)
	}
}
