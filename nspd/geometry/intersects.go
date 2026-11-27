package geometry

import (
	"math"

	"github.com/paulmach/orb"
)

// eps is a tolerance for collinearity checks in degrees.
const eps = 1e-12

func intersects(a, b orb.Geometry) bool {
	switch ga := a.(type) {
	case orb.Point:
		return pointIntersects(ga, b)
	case orb.MultiPoint:
		for _, point := range ga {
			if pointIntersects(point, b) {
				return true
			}
		}
		return false
	case orb.LineString:
		return lineIntersects(ga, b)
	case orb.MultiLineString:
		for _, line := range ga {
			if lineIntersects(line, b) {
				return true
			}
		}
		return false
	case orb.Polygon:
		return polygonIntersects(ga, b)
	case orb.MultiPolygon:
		for _, poly := range ga {
			if polygonIntersects(poly, b) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func pointIntersects(p orb.Point, g orb.Geometry) bool {
	switch other := g.(type) {
	case orb.Point:
		return p == other
	case orb.MultiPoint:
		for _, q := range other {
			if p == q {
				return true
			}
		}
		return false
	case orb.LineString:
		return pointOnLine(p, other)
	case orb.MultiLineString:
		for _, line := range other {
			if pointOnLine(p, line) {
				return true
			}
		}
		return false
	case orb.Polygon:
		return pointInPolygon(p, other)
	case orb.MultiPolygon:
		for _, poly := range other {
			if pointInPolygon(p, poly) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func lineIntersects(line orb.LineString, g orb.Geometry) bool {
	switch other := g.(type) {
	case orb.Point:
		return pointOnLine(other, line)
	case orb.MultiPoint:
		for _, p := range other {
			if pointOnLine(p, line) {
				return true
			}
		}
		return false
	case orb.LineString:
		return linesIntersect(line, other)
	case orb.MultiLineString:
		for _, candidate := range other {
			if linesIntersect(line, candidate) {
				return true
			}
		}
		return false
	case orb.Polygon:
		return lineMeetsPolygon(line, other)
	case orb.MultiPolygon:
		for _, poly := range other {
			if lineMeetsPolygon(line, poly) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func polygonIntersects(poly orb.Polygon, g orb.Geometry) bool {
	switch other := g.(type) {
	case orb.Point:
		return pointInPolygon(other, poly)
	case orb.MultiPoint:
		for _, p := range other {
			if pointInPolygon(p, poly) {
				return true
			}
		}
		return false
	case orb.LineString:
		return lineMeetsPolygon(other, poly)
	case orb.MultiLineString:
		for _, line := range other {
			if lineMeetsPolygon(line, poly) {
				return true
			}
		}
		return false
	case orb.Polygon:
		return polygonsIntersect(poly, other)
	case orb.MultiPolygon:
		for _, candidate := range other {
			if polygonsIntersect(poly, candidate) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func linesIntersect(a, b orb.LineString) bool {
	for i := 0; i+1 < len(a); i++ {
		for j := 0; j+1 < len(b); j++ {
			if segmentsIntersect(a[i], a[i+1], b[j], b[j+1]) {
				return true
			}
		}
	}
	return false
}

func lineMeetsPolygon(line orb.LineString, poly orb.Polygon) bool {
	for _, point := range line {
		if pointInPolygon(point, poly) {
			return true
		}
	}
	for i := 0; i+1 < len(line); i++ {
		for _, ring := range poly {
			if segmentMeetsRing(line[i], line[i+1], ring) {
				return true
			}
		}
	}
	return false
}

func polygonsIntersect(a, b orb.Polygon) bool {
	for _, ringA := range a {
		for _, ringB := range b {
			if ringsIntersect(ringA, ringB) {
				return true
			}
		}
	}
	if len(a) > 0 {
		for _, point := range a[0] {
			if pointInPolygon(point, b) {
				return true
			}
		}
	}
	if len(b) > 0 {
		for _, point := range b[0] {
			if pointInPolygon(point, a) {
				return true
			}
		}
	}
	return false
}

func pointInPolygon(p orb.Point, poly orb.Polygon) bool {
	if len(poly) == 0 {
		return false
	}
	exterior := poly[0]
	if !strictlyInRing(p, exterior) && !pointOnRing(p, exterior) {
		return false
	}
	for _, hole := range poly[1:] {
		if pointOnRing(p, hole) {
			return true
		}
		if strictlyInRing(p, hole) {
			return false
		}
	}
	return true
}

func strictlyInRing(p orb.Point, ring orb.Ring) bool {
	n := len(ring)
	if n < 3 {
		return false
	}
	inside := false
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		pi, pj := ring[i], ring[j]
		if (pi[1] > p[1]) == (pj[1] > p[1]) {
			continue
		}
		x := (pj[0]-pi[0])*(p[1]-pi[1])/(pj[1]-pi[1]) + pi[0]
		if p[0] < x {
			inside = !inside
		}
	}
	return inside
}

func pointOnRing(p orb.Point, ring orb.Ring) bool {
	n := len(ring)
	if n < 2 {
		return false
	}
	for i := 0; i < n; i++ {
		if pointOnSegment(p, ring[i], ring[(i+1)%n]) {
			return true
		}
	}
	return false
}

func pointOnLine(p orb.Point, line orb.LineString) bool {
	for i := 0; i+1 < len(line); i++ {
		if pointOnSegment(p, line[i], line[i+1]) {
			return true
		}
	}
	return false
}

func pointOnSegment(p, a, b orb.Point) bool {
	if math.Abs(orient(a, b, p)) > eps {
		return false
	}
	return p[0] >= math.Min(a[0], b[0])-eps && p[0] <= math.Max(a[0], b[0])+eps &&
		p[1] >= math.Min(a[1], b[1])-eps && p[1] <= math.Max(a[1], b[1])+eps
}

func segmentMeetsRing(a, b orb.Point, ring orb.Ring) bool {
	n := len(ring)
	if n < 2 {
		return false
	}
	for i := 0; i < n; i++ {
		if segmentsIntersect(a, b, ring[i], ring[(i+1)%n]) {
			return true
		}
	}
	return false
}

func ringsIntersect(a, b orb.Ring) bool {
	if len(a) < 2 || len(b) < 2 {
		return false
	}
	for i := 0; i < len(a); i++ {
		for j := 0; j < len(b); j++ {
			if segmentsIntersect(a[i], a[(i+1)%len(a)], b[j], b[(j+1)%len(b)]) {
				return true
			}
		}
	}
	return false
}

func segmentsIntersect(a, b, c, d orb.Point) bool {
	o1 := orient(a, b, c)
	o2 := orient(a, b, d)
	o3 := orient(c, d, a)
	o4 := orient(c, d, b)
	if ((o1 > eps && o2 < -eps) || (o1 < -eps && o2 > eps)) &&
		((o3 > eps && o4 < -eps) || (o3 < -eps && o4 > eps)) {
		return true
	}
	if math.Abs(o1) <= eps && pointOnSegment(c, a, b) {
		return true
	}
	if math.Abs(o2) <= eps && pointOnSegment(d, a, b) {
		return true
	}
	if math.Abs(o3) <= eps && pointOnSegment(a, c, d) {
		return true
	}
	if math.Abs(o4) <= eps && pointOnSegment(b, c, d) {
		return true
	}
	return false
}

func orient(a, b, c orb.Point) float64 {
	return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
}
