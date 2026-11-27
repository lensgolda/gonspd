package geometry

import (
	"encoding/json"
	"testing"
)

func TestUnmarshalReprojectsWebMercator(t *testing.T) {
	const input = `{"type":"Point","coordinates":[4184663.083185216,7522959.438212126],"crs":{"type":"name","properties":{"name":"EPSG:3857"}}}`
	var g Geometry
	if err := json.Unmarshal([]byte(input), &g); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	b := g.Bounds()
	if b.MinX < 37 || b.MinX > 38 || b.MinY < 55 || b.MinY > 56 {
		t.Fatalf("reprojected point = (%v, %v), want Moscow area", b.MinX, b.MinY)
	}
}

func TestUnmarshalKeepsEPSG4326(t *testing.T) {
	const input = `{"type":"Point","coordinates":[37.5,55.7],"crs":{"type":"name","properties":{"name":"EPSG:4326"}}}`
	var g Geometry
	if err := json.Unmarshal([]byte(input), &g); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	b := g.Bounds()
	if b.MinX != 37.5 || b.MinY != 55.7 {
		t.Fatalf("point = (%v, %v), want (37.5, 55.7)", b.MinX, b.MinY)
	}
}

func TestUnmarshalTreatsCRS84AsWGS84(t *testing.T) {
	const input = `{"type":"Point","coordinates":[37.5,55.7],"crs":{"type":"name","properties":{"name":"urn:ogc:def:crs:OGC:1.3:CRS84"}}}`
	var g Geometry
	if err := json.Unmarshal([]byte(input), &g); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if b := g.Bounds(); b.MinX != 37.5 || b.MinY != 55.7 {
		t.Fatalf("point = (%v, %v), want (37.5, 55.7)", b.MinX, b.MinY)
	}
}

func TestMarshalGeometry(t *testing.T) {
	g := NewPoint(37.5, 55.7)
	raw, err := json.Marshal(g)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	const want = `{"type":"Point","coordinates":[37.5,55.7]}`
	if string(raw) != want {
		t.Fatalf("Marshal = %s, want %s", raw, want)
	}
}

func TestNullGeometry(t *testing.T) {
	var g Geometry
	if err := json.Unmarshal([]byte("null"), &g); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if !g.IsEmpty() {
		t.Fatal("geometry should be empty")
	}
	raw, err := json.Marshal(g)
	if err != nil || string(raw) != "null" {
		t.Fatalf("Marshal = %s, %v", raw, err)
	}
}

func TestUnsupportedGeometryType(t *testing.T) {
	var g Geometry
	if err := json.Unmarshal([]byte(`{"type":"GeometryCollection","geometries":[]}`), &g); err == nil {
		t.Fatal("expected an error")
	}
}

func TestToMulti(t *testing.T) {
	cases := []struct {
		in   Geometry
		want string
	}{
		{NewPoint(1, 2), "MultiPoint"},
		{NewMultiPoint([][2]float64{{1, 2}}), "MultiPoint"},
		{NewLineString([][2]float64{{1, 2}, {3, 4}}), "MultiLineString"},
		{NewMultiLineString([][][2]float64{{{1, 2}, {3, 4}}}), "MultiLineString"},
		{NewPolygon([][][2]float64{{{0, 0}, {1, 0}, {1, 1}, {0, 0}}}), "MultiPolygon"},
		{NewMultiPolygon([][][][2]float64{{{{0, 0}, {1, 0}, {1, 1}, {0, 0}}}}), "MultiPolygon"},
	}
	for _, tc := range cases {
		if got := tc.in.ToMulti().Type(); got != tc.want {
			t.Errorf("ToMulti(%s) = %s, want %s", tc.in.Type(), got, tc.want)
		}
	}
}

func TestBounds(t *testing.T) {
	box := NewBox(1, 2, 3, 4)
	if b := box.Bounds(); b.MinX != 1 || b.MinY != 2 || b.MaxX != 3 || b.MaxY != 4 {
		t.Fatalf("Bounds = %+v", b)
	}
}

func TestParseEPSG(t *testing.T) {
	cases := []struct {
		in   string
		code int
		ok   bool
	}{
		{"EPSG:4326", 4326, true},
		{"EPSG:3857", 3857, true},
		{"urn:ogc:def:crs:EPSG::3857", 3857, true},
		{"urn:ogc:def:crs:OGC:1.3:CRS84", 4326, true},
		{"unknown", 0, false},
	}
	for _, tc := range cases {
		code, ok := parseEPSG(tc.in)
		if code != tc.code || ok != tc.ok {
			t.Errorf("parseEPSG(%q) = (%d, %v), want (%d, %v)", tc.in, code, ok, tc.code, tc.ok)
		}
	}
}
