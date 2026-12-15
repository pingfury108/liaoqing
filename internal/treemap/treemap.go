// Package treemap 实现 squarified（方形化）矩形树图布局：
// 把一组数值值映射为填满 width×height 区域的矩形，面积与数值成正比。
package treemap

import "math"

// Rect 是 layout 坐标系中的矩形（x, y, w, h）。
type Rect struct {
	X, Y, W, H float64
}

// Area 返回矩形面积。
func (r Rect) Area() float64 { return r.W * r.H }

// Squarify 计算矩形树图布局。values 应按降序传入（非正值会得到零矩形）。
// 返回的矩形与 values 一一对应，合起来铺满 width×height 区域。
func Squarify(values []float64, width, height float64) []Rect {
	n := len(values)
	out := make([]Rect, n)
	if n == 0 || width <= 0 || height <= 0 {
		return out
	}
	var total float64
	for _, v := range values {
		if v > 0 && !math.IsInf(v, 0) && !math.IsNaN(v) {
			total += v
		}
	}
	if total <= 0 {
		return out
	}
	areas := make([]float64, n)
	for i, v := range values {
		if v > 0 && !math.IsInf(v, 0) && !math.IsNaN(v) {
			areas[i] = v / total * width * height
		}
	}

	x, y, w, h := 0.0, 0.0, width, height
	i := 0
	for i < n {
		if areas[i] <= 0 {
			i++
			continue
		}
		side := math.Min(w, h)
		rowStart := i
		rowEnd := i + 1
		rowSum := areas[i]
		minA, maxA := areas[i], areas[i]
		worst := worstRatio(rowSum, minA, maxA, side)
		for rowEnd < n && areas[rowEnd] > 0 {
			a := areas[rowEnd]
			newSum := rowSum + a
			newMin, newMax := minA, maxA
			if a < newMin {
				newMin = a
			}
			if a > newMax {
				newMax = a
			}
			next := worstRatio(newSum, newMin, newMax, side)
			if next > worst {
				break
			}
			rowSum = newSum
			minA, maxA = newMin, newMax
			worst = next
			rowEnd++
		}

		if w >= h {
			// 左侧竖向条带：宽 thickness，沿高度排列
			thickness := rowSum / h
			if thickness > w {
				thickness = w
			}
			ry := y
			for k := rowStart; k < rowEnd; k++ {
				rh := 0.0
				if thickness > 0 {
					rh = areas[k] / thickness
				}
				if ry+rh > y+h {
					rh = math.Max(0, y+h-ry)
				}
				out[k] = Rect{X: x, Y: ry, W: thickness, H: rh}
				ry += rh
			}
			x += thickness
			w -= thickness
			if w < 0 {
				w = 0
			}
		} else {
			// 顶部横向条带：高 thickness，沿宽度排列
			thickness := rowSum / w
			if thickness > h {
				thickness = h
			}
			rx := x
			for k := rowStart; k < rowEnd; k++ {
				rw := 0.0
				if thickness > 0 {
					rw = areas[k] / thickness
				}
				if rx+rw > x+w {
					rw = math.Max(0, x+w-rx)
				}
				out[k] = Rect{X: rx, Y: y, W: rw, H: thickness}
				rx += rw
			}
			y += thickness
			h -= thickness
			if h < 0 {
				h = 0
			}
		}
		i = rowEnd
	}
	return out
}

func worstRatio(sum, minA, maxA, side float64) float64 {
	if sum <= 0 || minA <= 0 || side <= 0 {
		return math.Inf(1)
	}
	s2 := side * side
	a := s2 * maxA / (sum * sum)
	b := (sum * sum) / (s2 * minA)
	return math.Max(a, b)
}
