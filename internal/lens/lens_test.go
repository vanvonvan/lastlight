package lens

import (
	"math"
	"testing"
	"time"
)

func table(r float64) *Table {
	t := new(Table)
	t.Fill(r)
	return t
}

// Far from the hole light bends by 2 rs / b, as Einstein worked out.
func TestWeakDeflection(t *testing.T) {
	tb := table(4000)
	b := 100.0
	a := math.Asin(b / 4000)
	col := tb.column(a)
	c := int(col)
	f := col - float64(c)
	esc := float64(tb.Escape[c])*(1-f) + float64(tb.Escape[c+1])*f
	// Unbent, a ray from distance r sweeps π-a. The extra is the bend.
	got := esc - (math.Pi - a)
	want := 2/b + 15*math.Pi/16/(b*b)
	if math.Abs(got-want) > want*0.1 {
		t.Fatalf("bend %.5f, want %.5f", got, want)
	}
}

// Rays just inside the edge of the shadow fall in and just outside escape.
func TestShadowEdge(t *testing.T) {
	for _, r := range []float64{1.2, 1.5, 2, 4, 10, 50} {
		e := EdgeAt(r)
		falls := func(a float64) bool {
			u, w := start(r, a)
			for range 40000 {
				u, w = step(u, w, 0.002)
				if u >= 1 {
					return true
				}
				if u <= 0 {
					return false
				}
			}
			return true
		}
		if !falls(e-0.004) || falls(e+0.004) {
			t.Errorf("r=%v: the shadow's edge is not at %.4f", r, e)
		}
	}
	if e := EdgeAt(1.5); math.Abs(e-math.Pi/2) > 1e-6 {
		t.Errorf("at the photon sphere the hole fills %.4f, want half the sky", e)
	}
}

func TestColumnsRoundTrip(t *testing.T) {
	tb := table(7)
	for c := range Cols {
		if got := tb.column(tb.angle(c)); math.Abs(got-float64(c)) > 1e-6 {
			t.Fatalf("column %d came back as %v", c, got)
		}
	}
}

// Sight undoes the tracing: a point on a ray is seen along that ray.
func TestSightUndoesTracing(t *testing.T) {
	for _, r := range []float64{2.5, 5, 12} {
		tb := table(r)
		for _, a := range []float64{tb.Edge + 0.02, tb.Edge + 0.1, 0.9, 1.4, 2.2} {
			if a < tb.Edge {
				continue
			}
			for _, phi := range []float64{0.2, 0.7, 1.5, 2.4, 3, 4} {
				p := Path(r, a, phi, 40)
				if len(p) < 41 || p[40] > 60 {
					continue
				}
				got, ok := tb.Sight(p[40], phi)
				if !ok || math.Abs(got-a) > 0.004 {
					t.Errorf("r=%v a=%.3f phi=%.1f: seen at %.4f (%v)", r, a, phi, got, ok)
				}
			}
		}
	}
}

// Straight behind the hole, the two images meet in a ring.
func TestEinsteinRing(t *testing.T) {
	tb := table(10)
	a, ok := tb.Sight(10, math.Pi-0.01)
	b, ok2 := tb.Sight(10, math.Pi+0.01)
	if !ok || !ok2 || a <= tb.Edge || math.Abs(a-b) > 0.02 {
		t.Fatalf("ring at %.3f and %.3f, shadow %.3f", a, b, tb.Edge)
	}
	// A ghost lies between the ring and the shadow.
	g, ok := tb.Sight(10, 2*math.Pi-1)
	if !ok || g >= a || g <= tb.Edge {
		t.Fatalf("ghost at %.3f, ring %.3f, shadow %.3f", g, a, tb.Edge)
	}
}

func TestCloseAndFarNeverBreak(t *testing.T) {
	for _, r := range []float64{0.5, 1, 1.01, 1.49, 1.5, 1.51, 300} {
		tb := table(r)
		for i, u := range tb.U {
			if u != u {
				t.Fatalf("r=%v: entry %d is not a number", r, i)
			}
		}
	}
}

func TestPixelsKeepValues(t *testing.T) {
	tb := table(6)
	p := make([]byte, Cols*(Rows+1)*4)
	tb.Pixels(p)
	for _, i := range []int{0, 5000, Rows*Cols - 1} {
		got := float64(int(p[i*4])<<8|int(p[i*4+1]))/65535*(uHi-uLo) + uLo
		if math.Abs(got-float64(tb.U[i])) > 1e-4 {
			t.Errorf("entry %d: %v became %v", i, tb.U[i], got)
		}
	}
}

func TestFillIsQuick(t *testing.T) {
	tb := table(8)
	s := time.Now()
	for i := range 20 {
		tb.Fill(8 + float64(i)*0.1)
	}
	d := time.Since(s) / 20
	t.Logf("%v a table", d)
	if d > 40*time.Millisecond {
		t.Errorf("a table takes %v", d)
	}
}

// Light that has flown off never comes back.
func TestGoneIsGone(t *testing.T) {
	var tb Table
	for _, r := range []float64{1.3, 2, 3, 4, 6, 10, 20} {
		tb.Fill(r)
		for c := Caught; c < Cols; c++ {
			gone := false
			for row := range Rows {
				u := tb.U[row*Cols+c]
				if gone && u > 0 {
					t.Fatalf("from %v, column %d comes back at row %d", r, c, row)
				}
				gone = gone || u <= 0
			}
		}
	}
}

// Neighbouring rays leave in neighbouring directions, or the stars smear.
func TestEscapeIsSmooth(t *testing.T) {
	var tb Table
	for _, r := range []float64{1.3, 2, 3, 4, 6, 10, 20} {
		tb.Fill(r)
		for c := Caught + 64; c < Cols-2; c++ {
			a, b, d := tb.Escape[c], tb.Escape[c+1], tb.Escape[c+2]
			if bend := a - 2*b + d; bend > 0.01 || bend < -0.01 {
				t.Fatalf("from %v, column %d jumps by %v", r, c, bend)
			}
		}
	}
}
