package render

import (
	"math"
	"runtime"
	"sync"
)

// hash is a repeatable random number from 0 to 1 for a grid point.
func hash(x, y int, seed uint32) float64 {
	h := uint32(x)*374761393 + uint32(y)*668265263 + seed*2246822519
	h = (h ^ (h >> 13)) * 1274126177
	h ^= h >> 16
	return float64(h) / math.MaxUint32
}

// noise is smooth noise repeating every px across.
func noise(x, y float64, px int, seed uint32) float64 {
	fx, fy := math.Floor(x), math.Floor(y)
	ix, iy := int(fx), int(fy)
	u, v := x-fx, y-fy
	u, v = u*u*(3-2*u), v*v*(3-2*v)
	w := func(i int) int { return ((i % px) + px) % px }
	a, b := hash(w(ix), iy, seed), hash(w(ix+1), iy, seed)
	c, d := hash(w(ix), iy+1, seed), hash(w(ix+1), iy+1, seed)
	return (a*(1-u)+b*u)*(1-v) + (c*(1-u)+d*u)*v
}

func fbm(x, y float64, px, oct int, seed uint32) float64 {
	s, a, t := 0.0, 0.5, 0.0
	for range oct {
		s += a * noise(x, y, px, seed)
		t += a
		x, y, px, a = x*2, y*2, px*2, a*0.52
		seed++
	}
	return s / t
}

func rowsOf(h int, f func(y int)) {
	var wg sync.WaitGroup
	n := runtime.NumCPU()
	for k := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for y := k; y < h; y += n {
				f(y)
			}
		}()
	}
	wg.Wait()
}

const texW, texH = 1024, 512

// turbulence is the plasma of the disk, 1024 round and 512 outward: strands
// drawn out along the way it turns.
func turbulence() []byte {
	p := make([]byte, texW*texH*4)
	rowsOf(texH, func(y int) {
		for x := range texW {
			u, v := float64(x)/texW, float64(y)/texH
			wx := fbm(u*8, v*14, 8, 4, 91) - 0.5
			wy := fbm(u*8, v*14, 8, 4, 57) - 0.5
			n := fbm(u*10+wx*1.4, v*44+wy*5, 10, 6, 11)
			m := fbm(u*5+wy, v*90+wx*4, 5, 4, 23)
			t := math.Pow(n, 1.2)*0.72 + m*0.38
			t = (t - 0.28) * 1.9
			b := byte(255 * min(max(t, 0), 1))
			i := (y*texW + x) * 4
			p[i], p[i+1], p[i+2], p[i+3] = b, b, b, 255
		}
	})
	return p
}

// farSky is the sky behind everything: a band of galaxy, torn by dust, and
// faint gas in the colours of the circuit. It is stored as a square root.
func farSky(gas [3]float64, seed uint32) []byte {
	p := make([]byte, texW*texH*4)
	rowsOf(texH, func(y int) {
		lat := (0.5 - (float64(y)+0.5)/texH) * math.Pi
		for x := range texW {
			lon := (float64(x) + 0.5) / texW * 2 * math.Pi
			// A tilted band.
			dx, dy, dz := math.Cos(lat)*math.Cos(lon), math.Cos(lat)*math.Sin(lon), math.Sin(lat)
			h := dz*0.72 + dx*0.5 - dy*0.48
			u, v := lon/(2*math.Pi), float64(y)/texH
			wx, wy := fbm(u*6, v*3, 6, 5, seed)-0.5, fbm(u*6, v*3, 6, 5, seed+40)-0.5
			n := fbm(u*8+wx*2, v*5+wy*2, 8, 6, seed+7)
			band := math.Exp(-math.Pow((h+wy*0.35)*3.0, 2))
			dust := fbm(u*12+wy*2, v*8+wx*2, 12, 6, seed+90)
			dark := math.Exp(-math.Pow((h+wx*0.25)*8, 2)) * smooth(0.42, 0.62, dust)
			glow := band * (0.05 + math.Pow(n, 2.2)*1.5) * (1 - 0.93*dark) * 0.5
			g2 := fbm(u*5+wy*1.5, v*3+wx*1.5, 5, 6, seed+60)
			cloud := math.Pow(smooth(0.40, 0.85, g2), 1.5) * (0.35 + 1.1*n) * 0.75
			col := [3]float64{0.003, 0.004, 0.009}
			core := [3]float64{1.0, 0.78, 0.58}
			arm := [3]float64{0.45, 0.60, 1.0}
			for k := range 3 {
				tone := core[k] + (arm[k]-core[k])*smooth(0.35, 0.6, g2)
				col[k] += glow*tone + cloud*gas[k]*0.5
			}
			i := (y*texW + x) * 4
			for k := range 3 {
				p[i+k] = byte(255 * math.Sqrt(min(1, col[k])))
			}
			p[i+3] = 255
		}
	})
	return p
}

func smooth(a, b, x float64) float64 {
	t := min(max((x-a)/(b-a), 0), 1)
	return t * t * (3 - 2*t)
}
