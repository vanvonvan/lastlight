package ui

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/vanvonvan/lastlight/internal/render"
	"github.com/vanvonvan/lastlight/internal/store"
	"github.com/vanvonvan/lastlight/internal/vec"
)

// Arts are the pictures PaintArt can make.
var Arts = []string{"icon", "banner", "social-preview"}

// PaintArt makes the icon, the banner or the social preview with the game's
// own renderer.
func PaintArt(name string, img *ebiten.Image) {
	a := newApp(store.Fresh(""), nil)
	b := img.Bounds()
	w, h := float64(b.Dx()), float64(b.Dy())
	a.f.w, a.f.h = w, h
	for range 200 {
		a.advance(Keys{Focused: true})
	}
	if name == "icon" {
		// The hole alone, in a rounded square with the margin macOS expects.
		const m = 100
		side := b.Dx() - 2*m
		pic := ebiten.NewImage(side, side)
		eye := vec.V{X: 15, Y: 4, Z: 3.1}
		up := vec.V{Y: -0.28, Z: 1}
		a.r.Cam = render.Aim(eye, eye.Mul(-1), up, 0.74)
		a.r.Draw(pic, a.f.demo, render.Options{SkyOnly: true})
		var p vector.Path
		r, s := float32(side)*0.225, float32(side)
		p.MoveTo(r, 0)
		p.ArcTo(s, 0, s, s, r)
		p.ArcTo(s, s, 0, s, r)
		p.ArcTo(0, s, 0, 0, r)
		p.ArcTo(0, 0, s, 0, r)
		p.Close()
		mask := ebiten.NewImage(side, side)
		vector.FillPath(mask, &p, nil, &vector.DrawPathOptions{AntiAlias: true})
		mask.DrawImage(pic, &ebiten.DrawImageOptions{Blend: ebiten.BlendSourceIn})
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(m, m)
		img.DrawImage(mask, op)
		return
	}
	eye := vec.V{X: 14.5 * math.Cos(1.1), Y: 14.5 * math.Sin(1.1), Z: 3.6}
	right := eye.Unit().Cross(vec.V{Z: 1}).Unit()
	fov := 0.46
	k := -0.36
	if name == "social-preview" {
		fov, k = 0.72, -0.42
	}
	a.r.Cam = render.Aim(eye, eye.Mul(-1).Unit().Add(right.Mul(-k)), vec.V{Z: 1}.Add(right.Mul(0.1)), fov)
	a.r.Draw(img, a.f.demo, render.Options{})
	a.shade(img, 0, 0, w*0.75, h, 0.92, 0, false)
	a.shade(img, 0, 0, w*0.5, h, 0.6, 0, false)
	size := h * 0.42
	if name == "social-preview" {
		size = h * 0.30
	}
	x, base := w*0.06, h*0.60
	for i, r := range "lastlight" {
		c := color.NRGBA{255, 255, 255, uint8(150 + 105*i/8)}
		soft(img, string(r), x-4, base, size, thin, left, c)
		x += textWidth(string(r), size, thin) + size*0.05
	}
	soft(img, "A race round a black hole. The last one through each lap falls in.", w*0.06, base+h*0.15, h*0.056, light, left, pale)
}
