// Package render draws the race: the black hole and its disk traced
// through curved space, and the road and ships placed where their light
// really arrives.
package render

import (
	_ "embed"
	"image"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/vanvonvan/lastlight/internal/lens"
	"github.com/vanvonvan/lastlight/internal/race"
	"github.com/vanvonvan/lastlight/internal/vec"
)

//go:embed sky.kage
var skySrc []byte

//go:embed mesh.kage
var meshSrc []byte

//go:embed post.kage
var postSrc []byte

//go:embed bright.kage
var brightSrc []byte

// Look is a circuit's colours.
type Look struct {
	Cool, Warm, Hot [3]float64 // the disk, outside to inside
	Road            [3]float64
	Gas             [3]float64 // faint clouds in the sky
	Inner, Outer    float64
}

// Looks are the colours circuits use, by Circuit.Look.
var Looks = []Look{
	{Cool: rgb(0.55, 0.10, 0.02), Warm: rgb(1.0, 0.46, 0.12), Hot: rgb(1.0, 0.88, 0.68), Road: rgb(0.16, 0.75, 1.0), Gas: rgb(0.10, 0.35, 0.75), Inner: 2.3, Outer: 9.5},
	{Cool: rgb(0.06, 0.16, 0.62), Warm: rgb(0.28, 0.62, 1.0), Hot: rgb(0.90, 0.97, 1.0), Road: rgb(1.0, 0.62, 0.18), Gas: rgb(0.65, 0.22, 0.45), Inner: 2.3, Outer: 9.0},
	{Cool: rgb(0.50, 0.03, 0.22), Warm: rgb(1.0, 0.26, 0.42), Hot: rgb(1.0, 0.86, 0.78), Road: rgb(0.30, 1.0, 0.80), Gas: rgb(0.10, 0.45, 0.50), Inner: 2.1, Outer: 10.5},
	{Cool: rgb(0.26, 0.05, 0.55), Warm: rgb(0.72, 0.34, 1.0), Hot: rgb(0.98, 0.88, 1.0), Road: rgb(1.0, 0.85, 0.30), Gas: rgb(0.15, 0.25, 0.8), Inner: 2.3, Outer: 8.5},
	{Cool: rgb(0.52, 0.22, 0.04), Warm: rgb(1.0, 0.74, 0.34), Hot: rgb(1.0, 0.98, 0.92), Road: rgb(1.0, 0.34, 0.20), Gas: rgb(0.25, 0.35, 0.7), Inner: 1.9, Outer: 10.5},
}

func rgb(r, g, b float64) [3]float64 { return [3]float64{r, g, b} }

// ShipColours are the lights of each ship.
var ShipColours = [race.Ships][3]float64{
	{0.50, 0.90, 1.0}, {1, 0.55, 0.12}, {1, 0.25, 0.60}, {0.55, 1, 0.30},
	{0.68, 0.42, 1}, {1, 0.22, 0.14}, {0.25, 0.55, 1}, {1, 0.88, 0.35},
}

// Cam is where the picture is taken from.
type Cam struct {
	Eye            vec.V
	Fwd, Right, Up vec.V
	FOV            float64 // top to bottom, in radians
}

// Aim points a camera.
func Aim(eye, fwd, up vec.V, fov float64) Cam {
	f := fwd.Unit()
	r := f.Cross(up).Unit()
	if r.Len() == 0 {
		r = f.Cross(vec.V{X: 1}).Unit()
	}
	return Cam{Eye: eye, Fwd: f, Right: r, Up: r.Cross(f), FOV: fov}
}

// Renderer draws.
type Renderer struct {
	sky, mesh, post, bright *ebiten.Shader
	paths, turb, far        *ebiten.Image
	pathPix                 []byte
	scene                   *ebiten.Image
	levels                  []*ebiten.Image
	half                    *ebiten.Image
	look                    int
	tab                     lens.Table
	tabR                    float64

	Cam   Cam
	Time  float64
	Fade  float64 // 1 is full brightness
	Flash [3]float64
	Shake float64
	Beta  float64 // the eye's speed as a share of light's, for the rush
	Split float64
	MaxPx float64 // the most pixels the scene is drawn with

	w, h   float64 // of the scene
	focal  float64
	mass   float64
	out    vec.V
	dist   float64
	vb     []ebiten.Vertex
	ib     []uint32
	items  []item
	order  []uint32
	ship   [3]model
	rock   model
	chase  chase
	trails [race.Ships][]vec.V
	bits   []bit
	rnd    uint32
}

// New makes a renderer.
func New() *Renderer {
	r := &Renderer{look: -1, Fade: 1, MaxPx: 5.2e6, rnd: 1}
	for _, s := range []struct {
		to  **ebiten.Shader
		src []byte
	}{{&r.sky, skySrc}, {&r.mesh, meshSrc}, {&r.post, postSrc}, {&r.bright, brightSrc}} {
		var err error
		if *s.to, err = ebiten.NewShader(s.src); err != nil {
			panic(err) // the shaders are part of the program
		}
	}
	r.paths = ebiten.NewImageWithOptions(image.Rect(0, 0, lens.Cols, lens.Rows+1), nil)
	r.pathPix = make([]byte, lens.Cols*(lens.Rows+1)*4)
	r.turb = ebiten.NewImage(texW, texH)
	r.turb.WritePixels(turbulence())
	r.far = ebiten.NewImage(texW, texH)
	for i := range r.ship {
		r.ship[i] = shipModel(i)
	}
	r.rock = rockModel()
	return r
}

// setLook loads a circuit's sky.
func (r *Renderer) setLook(i int) {
	i = ((i % len(Looks)) + len(Looks)) % len(Looks)
	if i != r.look {
		r.look = i
		r.far.WritePixels(farSky(Looks[i].Gas, uint32(i*17+3)))
	}
}

// size makes the scene's images fit a screen of w × h pixels.
func (r *Renderer) size(w, h int) {
	k := 1.0
	if n := float64(w * h); n > r.MaxPx {
		k = math.Sqrt(r.MaxPx / n)
	}
	sw, sh := max(8, int(float64(w)*k)), max(8, int(float64(h)*k))
	if r.scene != nil && r.scene.Bounds().Dx() == sw && r.scene.Bounds().Dy() == sh {
		return
	}
	if r.scene != nil {
		r.scene.Deallocate()
		r.half.Deallocate()
		for _, l := range r.levels {
			l.Deallocate()
		}
	}
	r.scene = ebiten.NewImage(sw, sh)
	r.half = ebiten.NewImage((sw+1)/2, (sh+1)/2)
	r.levels = nil
	for d := 4; d <= 128; d *= 2 {
		r.levels = append(r.levels, ebiten.NewImage(max(1, (sw+d-1)/d), max(1, (sh+d-1)/d)))
	}
	r.w, r.h = float64(sw), float64(sh)
}

func f3(v [3]float64) []float32 { return []float32{float32(v[0]), float32(v[1]), float32(v[2])} }
func v3(v vec.V) []float32      { return []float32{float32(v.X), float32(v.Y), float32(v.Z)} }

// begin sets up the camera's geometry for a frame.
func (r *Renderer) begin(mass float64) {
	r.mass = mass
	r.focal = r.h / 2 / math.Tan(r.Cam.FOV/2)
	r.dist = max(r.Cam.Eye.Len()/mass, 1.003)
	r.out = r.Cam.Eye.Unit()
	if math.Abs(r.dist-r.tabR) > 1e-5 {
		r.tab.Fill(r.dist)
		r.tabR = r.dist
		r.tab.Pixels(r.pathPix)
		r.paths.WritePixels(r.pathPix)
	}
	r.vb, r.ib, r.items = r.vb[:0], r.ib[:0], r.items[:0]
}

// drawSky traces the hole, the disk and the stars.
func (r *Renderer) drawSky() {
	l := Looks[r.look]
	g := vec.V{}
	if r.Beta > 0 {
		g = r.Cam.Fwd
	}
	op := &ebiten.DrawTrianglesShaderOptions{}
	op.Images[0], op.Images[1], op.Images[2] = r.paths, r.turb, r.far
	op.Uniforms = map[string]any{
		"Right": v3(r.Cam.Right), "Up": v3(r.Cam.Up), "Fwd": v3(r.Cam.Fwd), "Out": v3(r.out),
		"Focal": float32(r.focal), "Center": []float32{float32(r.w / 2), float32(r.h / 2)},
		"Edge": float32(r.tab.Edge), "Dist": float32(r.dist), "Time": float32(math.Mod(r.Time, 26*60)),
		"Inner": float32(l.Inner), "Outer": float32(l.Outer),
		"Cool": f3(l.Cool), "Warm": f3(l.Warm), "Hot": f3(l.Hot), "Tint": []float32{0, 0, 0}, "Glow": float32(1),
		"Beta": float32(r.Beta), "Heading": v3(g),
	}
	w, h := float32(r.w), float32(r.h)
	vs := []ebiten.Vertex{{DstX: 0, DstY: 0}, {DstX: w, DstY: 0}, {DstX: 0, DstY: h}, {DstX: w, DstY: h}}
	r.scene.DrawTrianglesShader(vs, []uint16{0, 1, 2, 1, 3, 2}, r.sky, op)
}

// finish blooms the scene and puts it on the screen.
func (r *Renderer) finish(dst *ebiten.Image) {
	shrink := func(to, from *ebiten.Image) {
		op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear, Blend: ebiten.BlendCopy}
		op.GeoM.Scale(float64(to.Bounds().Dx())/float64(from.Bounds().Dx()), float64(to.Bounds().Dy())/float64(from.Bounds().Dy()))
		to.DrawImage(from, op)
	}
	shrink(r.half, r.scene)
	// What is bright, a quarter of the size.
	lv := r.levels
	hb := r.half.Bounds()
	op := &ebiten.DrawTrianglesShaderOptions{Blend: ebiten.BlendCopy}
	op.Images[0] = r.half
	w, h := float32(lv[0].Bounds().Dx()), float32(lv[0].Bounds().Dy())
	sw, sh := float32(hb.Dx()), float32(hb.Dy())
	vs := []ebiten.Vertex{{}, {DstX: w, SrcX: sw}, {DstY: h, SrcY: sh}, {DstX: w, DstY: h, SrcX: sw, SrcY: sh}}
	lv[0].DrawTrianglesShader(vs, []uint16{0, 1, 2, 1, 3, 2}, r.bright, op)
	for i := 1; i < len(lv); i++ {
		shrink(lv[i], lv[i-1])
	}
	for i := len(lv) - 1; i > 0; i-- {
		o := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear, Blend: ebiten.BlendLighter}
		o.GeoM.Scale(float64(lv[i-1].Bounds().Dx())/float64(lv[i].Bounds().Dx()), float64(lv[i-1].Bounds().Dy())/float64(lv[i].Bounds().Dy()))
		o.ColorScale.Scale(0.72, 0.72, 0.72, 1)
		lv[i-1].DrawImage(lv[i], o)
	}
	b := dst.Bounds()
	po := &ebiten.DrawTrianglesShaderOptions{Blend: ebiten.BlendCopy}
	po.Images[0], po.Images[1] = r.scene, lv[0]
	po.Uniforms = map[string]any{
		"Time": float32(math.Mod(r.Time, 100)), "Split": float32(0.0012 + r.Split), "Bloom": float32(0.62),
		"Fade": float32(r.Fade), "Flash": f3(r.Flash),
	}
	dw, dh := float32(b.Dx()), float32(b.Dy())
	pv := []ebiten.Vertex{{}, {DstX: dw, SrcX: float32(r.w)}, {DstY: dh, SrcY: float32(r.h)}, {DstX: dw, DstY: dh, SrcX: float32(r.w), SrcY: float32(r.h)}}
	dst.DrawTrianglesShader(pv, []uint16{0, 1, 2, 1, 3, 2}, r.post, po)
}

// Draw makes a whole frame of a race.
func (r *Renderer) Draw(dst *ebiten.Image, rc *race.Race, o Options) {
	b := dst.Bounds()
	r.size(b.Dx(), b.Dy())
	r.setLook(rc.T.Look)
	r.begin(rc.Mass)
	r.drawSky()
	if !o.SkyOnly {
		r.build(rc, o)
		r.flush(rc, o)
	}
	r.finish(dst)
}

// Options are what to show.
type Options struct {
	SkyOnly bool
	Alarm   float64 // 0 to 1: the road turns red
	Ghost   []race.Sample
	GhostAt float64
	Cockpit bool // the player's ship isn't drawn
}

// Where is where on the screen a point in space is seen, from 0 to 1 each
// way, and how far off it is. Ghost gives its image round the hole.
func (r *Renderer) Where(p vec.V, ghost bool) (x, y, d float64, ok bool) {
	c, ok := r.seeAs(p, ghost)
	if !ok || c.Z < 0.02 || r.w == 0 {
		return 0, 0, 0, false
	}
	return 0.5 + c.X/c.Z*r.focal/r.w, 0.5 - c.Y/c.Z*r.focal/r.h, c.Len(), true
}
