package treemap

import (
	"math"
	"testing"
)

func sumArea(rs []Rect) float64 {
	var s float64
	for _, r := range rs {
		s += r.Area()
	}
	return s
}

func TestSquarifyFillsAreaProportionally(t *testing.T) {
	values := []float64{500, 250, 120, 80, 30, 15, 5}
	rs := Squarify(values, 1000, 600)
	if len(rs) != len(values) {
		t.Fatalf("rects = %d, want %d", len(rs), len(values))
	}
	var total float64
	for _, v := range values {
		total += v
	}
	if got := sumArea(rs); math.Abs(got-600000) > 1e-6 {
		t.Errorf("total area = %f, want 600000", got)
	}
	for i, r := range rs {
		want := values[i] / total * 600000
		if math.Abs(r.Area()-want) > 1e-6 {
			t.Errorf("rect %d area = %f, want %f", i, r.Area(), want)
		}
		if r.X < -1e-9 || r.Y < -1e-9 || r.X+r.W > 1000+1e-6 || r.Y+r.H > 600+1e-6 {
			t.Errorf("rect %d out of bounds: %+v", i, r)
		}
		if r.W < 0 || r.H < 0 {
			t.Errorf("rect %d negative size: %+v", i, r)
		}
	}
}

func TestSquarifyNonOverlap(t *testing.T) {
	values := []float64{40, 30, 20, 10, 5, 3, 2, 1, 1, 1, 1}
	rs := Squarify(values, 800, 500)
	for i := 0; i < len(rs); i++ {
		for j := i + 1; j < len(rs); j++ {
			a, b := rs[i], rs[j]
			ix := math.Min(a.X+a.W, b.X+b.W) - math.Max(a.X, b.X)
			iy := math.Min(a.Y+a.H, b.Y+b.H) - math.Max(a.Y, b.Y)
			if ix > 1e-6 && iy > 1e-6 {
				t.Errorf("rects %d and %d overlap (%+v, %+v)", i, j, a, b)
			}
		}
	}
}

func TestSquarifyEdgeCases(t *testing.T) {
	if got := Squarify(nil, 100, 100); len(got) != 0 {
		t.Errorf("nil values -> %v", got)
	}
	rs := Squarify([]float64{0, 0}, 100, 100)
	if len(rs) != 2 || rs[0].Area() != 0 || rs[1].Area() != 0 {
		t.Errorf("zero values -> %+v", rs)
	}
	rs = Squarify([]float64{1}, 200, 100)
	if len(rs) != 1 || math.Abs(rs[0].Area()-20000) > 1e-6 {
		t.Errorf("single value -> %+v", rs)
	}
	// 零值不应破坏后续布局
	rs = Squarify([]float64{10, 0, 10}, 100, 100)
	if math.Abs(rs[0].Area()-5000) > 1e-6 || math.Abs(rs[2].Area()-5000) > 1e-6 || rs[1].Area() != 0 {
		t.Errorf("zero in middle -> %+v", rs)
	}
}

func TestSquarifyManySmallValues(t *testing.T) {
	values := make([]float64, 200)
	for i := range values {
		values[i] = float64(200 - i)
	}
	rs := Squarify(values, 1000, 760)
	var total float64
	for _, v := range values {
		total += v
	}
	if got := sumArea(rs); math.Abs(got-760000) > 1e-4 {
		t.Errorf("total area = %f, want 760000", got)
	}
}
