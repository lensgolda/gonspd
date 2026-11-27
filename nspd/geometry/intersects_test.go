package geometry

import "testing"

func TestIntersectsBoxes(t *testing.T) {
	a := NewBox(0, 0, 10, 10)
	b := NewBox(5, 5, 15, 15)
	c := NewBox(20, 20, 30, 30)
	if !a.Intersects(b) || !b.Intersects(a) {
		t.Error("overlapping boxes must intersect")
	}
	if a.Intersects(c) || c.Intersects(a) {
		t.Error("disjoint boxes must not intersect")
	}
	if !a.Intersects(NewBox(10, 0, 20, 10)) {
		t.Error("touching boxes must intersect")
	}
}

func TestIntersectsPoint(t *testing.T) {
	box := NewBox(0, 0, 10, 10)
	if !box.Intersects(NewPoint(5, 5)) {
		t.Error("point inside must intersect")
	}
	if box.Intersects(NewPoint(15, 5)) {
		t.Error("point outside must not intersect")
	}
	if !box.Intersects(NewPoint(0, 5)) {
		t.Error("point on boundary must intersect")
	}
}

func TestIntersectsHole(t *testing.T) {
	poly := NewPolygon([][][2]float64{
		{{0, 0}, {10, 0}, {10, 10}, {0, 10}, {0, 0}},
		{{4, 4}, {6, 4}, {6, 6}, {4, 6}, {4, 4}},
	})
	if poly.Intersects(NewPoint(5, 5)) {
		t.Error("point inside a hole must not intersect")
	}
	if !poly.Intersects(NewPoint(2, 2)) {
		t.Error("point in the solid part must intersect")
	}
	if !poly.Intersects(NewPoint(4, 5)) {
		t.Error("point on a hole boundary must intersect")
	}
}

func TestIntersectsLine(t *testing.T) {
	box := NewBox(0, 0, 10, 10)
	crossing := NewLineString([][2]float64{{-5, 5}, {15, 5}})
	outside := NewLineString([][2]float64{{20, 20}, {30, 30}})
	if !box.Intersects(crossing) || !crossing.Intersects(box) {
		t.Error("crossing line must intersect")
	}
	if box.Intersects(outside) {
		t.Error("line outside must not intersect")
	}
}

func TestIntersectsPolygons(t *testing.T) {
	box := NewBox(0, 0, 10, 10)
	inside := NewPolygon([][][2]float64{
		{{2, 2}, {3, 2}, {3, 3}, {2, 3}, {2, 2}},
	})
	inHole := NewPolygon([][][2]float64{
		{{4.5, 4.5}, {5.5, 4.5}, {5.5, 5.5}, {4.5, 5.5}, {4.5, 4.5}},
	})
	withHole := NewPolygon([][][2]float64{
		{{0, 0}, {10, 0}, {10, 10}, {0, 10}, {0, 0}},
		{{4, 4}, {6, 4}, {6, 6}, {4, 6}, {4, 4}},
	})
	if !withHole.Intersects(inside) {
		t.Error("polygon inside the solid part must intersect")
	}
	if withHole.Intersects(inHole) {
		t.Error("polygon entirely inside a hole must not intersect")
	}
	if !box.Intersects(inside) || !inside.Intersects(box) {
		t.Error("contained polygon must intersect")
	}
}

func TestIntersectsMultiPolygon(t *testing.T) {
	multi := NewMultiPolygon([][][][2]float64{
		{{{0, 0}, {1, 0}, {1, 1}, {0, 0}}},
		{{{10, 10}, {11, 10}, {11, 11}, {10, 10}}},
	})
	if !multi.Intersects(NewPoint(10.5, 10.5)) {
		t.Error("point in the second polygon must intersect")
	}
	if multi.Intersects(NewPoint(5, 5)) {
		t.Error("point between polygons must not intersect")
	}
}
