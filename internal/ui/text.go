package ui

import (
	"bytes"
	_ "embed"
	"image/color"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

//go:embed fonts/SairaExtraCondensed-Thin.ttf
var thinTTF []byte

//go:embed fonts/SairaCondensed-Light.ttf
var lightTTF []byte

//go:embed fonts/SairaCondensed-Medium.ttf
var mediumTTF []byte

//go:embed fonts/SairaCondensed-SemiBold.ttf
var boldTTF []byte

type font int

const (
	thin  font = iota // the title and the great numbers
	light             // reading
	medium
	bold
)

var fontSources = func() (out [4]*text.GoTextFaceSource) {
	for i, raw := range [][]byte{thinTTF, lightTTF, mediumTTF, boldTTF} {
		var err error
		if out[i], err = text.NewGoTextFaceSource(bytes.NewReader(raw)); err != nil {
			panic(err) // the fonts are part of the program
		}
	}
	return
}()

type align int

const (
	left align = iota
	center
	right
)

// curly sets apostrophes the way a printer would.
func curly(s string) string { return strings.ReplaceAll(s, "'", "’") }

func face(size float64, f font) *text.GoTextFace {
	return &text.GoTextFace{Source: fontSources[f], Size: size}
}

// drawText draws one line with its baseline at y. Sizes are in pixels.
func drawText(dst *ebiten.Image, s string, x, y, size float64, f font, a align, col color.NRGBA) {
	if col.A == 0 || s == "" {
		return
	}
	fc := face(size, f)
	o := &text.DrawOptions{}
	o.PrimaryAlign = text.Align(a)
	o.GeoM.Translate(math.Round(x), math.Round(y-fc.Metrics().HAscent))
	o.ColorScale.ScaleWithColor(col)
	text.Draw(dst, curly(s), fc, o)
}

// textWidth is the width of s in pixels.
func textWidth(s string, size float64, f font) float64 {
	return text.Advance(curly(s), face(size, f))
}

// wrap breaks s into lines no wider than width.
func wrap(s string, size float64, f font, width float64) []string {
	var lines []string
	for _, para := range strings.Split(s, "\n") {
		line := ""
		for _, w := range strings.Fields(para) {
			try := w
			if line != "" {
				try = line + " " + w
			}
			if line != "" && textWidth(try, size, f) > width {
				lines = append(lines, line)
				line = w
			} else {
				line = try
			}
		}
		lines = append(lines, line)
	}
	return lines
}
