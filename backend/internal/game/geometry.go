package game

import "math"

func Dist(x1, y1, x2, y2 float64) float64 {
	return math.Hypot(x2-x1, y2-y1)
}

func Clamp(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func Normalize(dx, dy float64) (float64, float64) {
	l := math.Hypot(dx, dy)
	if l < 1e-6 {
		return 0, 0
	}
	return dx / l, dy / l
}

// SegmentIntersection computes the intersection of segment AB and segment CD.
// Returns intersection (ix, iy), parameter tAB in [0,1], parameter tCD in [0,1], and ok.
func SegmentIntersection(ax, ay, bx, by, cx, cy, dx, dy float64) (ix, iy, tAB, tCD float64, ok bool) {
	rX := bx - ax
	rY := by - ay
	sX := dx - cx
	sY := dy - cy

	denom := rX*sY - rY*sX
	if math.Abs(denom) < 1e-7 {
		return 0, 0, 0, 0, false
	}

	qpx := cx - ax
	qpy := cy - ay

	tAB = (qpx*sY - qpy*sX) / denom
	tCD = (qpx*rY - qpy*rX) / denom

	if tAB >= 0.03 && tAB <= 0.99 && tCD >= 0.02 && tCD <= 0.98 {
		ix = ax + tAB*rX
		iy = ay + tAB*rY
		return ix, iy, tAB, tCD, true
	}
	return 0, 0, 0, 0, false
}

// PointToSegmentDist returns the minimum distance from P(px, py) to segment AB, and parameter t in [0, 1].
func PointToSegmentDist(px, py, ax, ay, bx, by float64) (dist, t float64) {
	dx := bx - ax
	dy := by - ay
	lenSq := dx*dx + dy*dy
	if lenSq < 1e-9 {
		return Dist(px, py, ax, ay), 0
	}
	t = ((px-ax)*dx + (py-ay)*dy) / lenSq
	t = Clamp(t, 0, 1)
	projX := ax + t*dx
	projY := ay + t*dy
	return Dist(px, py, projX, projY), t
}
