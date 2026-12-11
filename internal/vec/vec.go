// Package vec is three-dimensional vectors.
package vec

import "math"

// V is a vector.
type V struct{ X, Y, Z float64 }

func (a V) Add(b V) V             { return V{a.X + b.X, a.Y + b.Y, a.Z + b.Z} }
func (a V) Sub(b V) V             { return V{a.X - b.X, a.Y - b.Y, a.Z - b.Z} }
func (a V) Mul(k float64) V       { return V{a.X * k, a.Y * k, a.Z * k} }
func (a V) Dot(b V) float64       { return a.X*b.X + a.Y*b.Y + a.Z*b.Z }
func (a V) Len() float64          { return math.Sqrt(a.Dot(a)) }
func (a V) Dist(b V) float64      { return a.Sub(b).Len() }
func (a V) Lerp(b V, k float64) V { return a.Add(b.Sub(a).Mul(k)) }

// Cross is the cross product.
func (a V) Cross(b V) V {
	return V{a.Y*b.Z - a.Z*b.Y, a.Z*b.X - a.X*b.Z, a.X*b.Y - a.Y*b.X}
}

// Unit is a at length 1; the zero vector stays zero.
func (a V) Unit() V {
	l := a.Len()
	if l == 0 {
		return a
	}
	return a.Mul(1 / l)
}
